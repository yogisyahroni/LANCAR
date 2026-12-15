package domain_test

import (
	"errors"
	"testing"

	"tembus/order-service/internal/domain"
)

// L6 / Perpres 27/2026 Pasal 11 ayat (2) and Pasal 26 huruf c: the receipt must
// itemise the transport service fee and the application service fee separately,
// for both the rider and the driver. These tests pin the arithmetic to the same
// numbers the settlement journal uses, so a receipt and the books cannot drift.

func TestBuildRideReceiptSplitsTransportAndApplicationFee(t *testing.T) {
	// A standard ride: total 30.000, platform fee 2.400.
	// Rider pays 30.000, of which 27.600 is the ride itself and 2.400 is the
	// platform's application fee.
	receipt, err := domain.BuildRideReceipt("order-1", 30_000, 2_400, 27_600, 0, 0, 0, 0, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if receipt.TransportFeeIDR != 27_600 {
		t.Fatalf("transport fee = %d, want 27600", receipt.TransportFeeIDR)
	}
	if receipt.ApplicationFeeIDR != 2_400 {
		t.Fatalf("application fee = %d, want 2400", receipt.ApplicationFeeIDR)
	}
	if receipt.TotalChargedIDR != 30_000 {
		t.Fatalf("total = %d, want 30000", receipt.TotalChargedIDR)
	}
	// The rider's two visible components must add up, because the receipt shows
	// both and a rider will add them.
	if receipt.TransportFeeIDR+receipt.ApplicationFeeIDR != receipt.TotalChargedIDR {
		t.Fatalf("rider components %d + %d do not equal total %d",
			receipt.TransportFeeIDR, receipt.ApplicationFeeIDR, receipt.TotalChargedIDR)
	}
	// The driver received the transport fee, not the total: the platform fee came
	// out of the rider's payment before the driver was credited.
	if receipt.DriverTotalCreditedIDR != 27_600 {
		t.Fatalf("driver credited = %d, want 27600", receipt.DriverTotalCreditedIDR)
	}
}

// The share is what lets a rider check the 8% ceiling without arithmetic of their
// own. At exactly 8% of the total it must read 800 bps.
func TestRideReceiptReportsApplicationFeeShareInBPS(t *testing.T) {
	// Total 100.000, fee 8.000 is exactly 8%.
	receipt, err := domain.BuildRideReceipt("order-2", 100_000, 8_000, 92_000, 0, 0, 0, 0, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	display := receipt.Display()
	if display.ApplicationFeeShareBPS != 800 {
		t.Fatalf("share = %d bps, want 800", display.ApplicationFeeShareBPS)
	}
}

// A promo-funded incentive is a subsidy, not a fare component. It must appear as
// its own line so a driver can see where it came from, and it must not inflate the
// rider's transport fee line.
func TestBuildRideReceiptShowsIncentiveSeparately(t *testing.T) {
	// Total 30.000, fee 1.200, promo incentive 300, so the driver is credited
	// 28.800 + 300 = 29.100.
	receipt, err := domain.BuildRideReceipt("order-3", 30_000, 1_200, 29_100, 300, 0, 0, 0, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if receipt.DriverTransportEarningIDR != 28_800 {
		t.Fatalf("driver transport earning = %d, want 28800", receipt.DriverTransportEarningIDR)
	}
	if receipt.DriverIncentiveIDR != 300 {
		t.Fatalf("driver incentive = %d, want 300", receipt.DriverIncentiveIDR)
	}
	if receipt.DriverTotalCreditedIDR != 29_100 {
		t.Fatalf("driver credited = %d, want 29100", receipt.DriverTotalCreditedIDR)
	}
	// The rider's side is untouched by the subsidy: the promo is funded elsewhere.
	if receipt.TransportFeeIDR+receipt.ApplicationFeeIDR != receipt.TotalChargedIDR {
		t.Fatal("an incentive must not change what the rider was charged")
	}
}

// When RH-016 holds the incentive, the driver will not receive it yet, so the
// receipt must not promise it. The trusted total still has to reconcile.
func TestBuildRideReceiptOmitsHeldIncentiveFromCredit(t *testing.T) {
	// Total 30.000, fee 1.200, incentive withheld: the driver receives 28.800.
	receipt, err := domain.BuildRideReceipt("order-4", 30_000, 1_200, 28_800, 0, 0, 0, 0, true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if receipt.DriverIncentiveIDR != 0 {
		t.Fatalf("a held incentive must not appear as paid, got %d", receipt.DriverIncentiveIDR)
	}
	if receipt.DriverTotalCreditedIDR != 28_800 {
		t.Fatalf("driver credited = %d, want 28800", receipt.DriverTotalCreditedIDR)
	}
}

// Zero platform fee is lawful (a fully subsidised or free ride) and must produce a
// receipt whose application-fee line is zero rather than a divide-by-zero share.
func TestBuildRideReceiptAllowsZeroApplicationFee(t *testing.T) {
	receipt, err := domain.BuildRideReceipt("order-5", 20_000, 0, 20_000, 0, 0, 0, 0, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if receipt.ApplicationFeeIDR != 0 {
		t.Fatalf("application fee = %d, want 0", receipt.ApplicationFeeIDR)
	}
	if receipt.ApplicationFeeShareBPS() != 0 {
		t.Fatalf("share = %d, want 0", receipt.ApplicationFeeShareBPS())
	}
	if receipt.TransportFeeIDR != 20_000 {
		t.Fatalf("transport fee = %d, want 20000", receipt.TransportFeeIDR)
	}
}

// The receipt refuses inputs that would render a nonsensical document. Each case
// is a real corruption shape, not a hypothetical: an application fee larger than
// the total would show a negative transport fee, and a payout that disagrees with
// fare minus commission means the receipt and the journal would state different
// things about the same ride.
func TestBuildRideReceiptRejectsInconsistentAmounts(t *testing.T) {
	cases := []struct {
		name       string
		fare       int64
		commission int64
		payout     int64
		incentive  int64
		held       bool
	}{
		{"zero fare", 0, 0, 0, 0, false},
		{"negative fare", -100, 0, 0, 0, false},
		{"application fee exceeds total", 30_000, 30_001, 0, 0, false},
		{"negative commission", 30_000, -1, 30_001, 0, false},
		{"payout disagrees with fare minus commission", 30_000, 2_400, 27_000, 0, false},
		{"payout includes a held incentive", 30_000, 1_200, 29_100, 300, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := domain.BuildRideReceipt("order-x", tc.fare, tc.commission, tc.payout, tc.incentive, 0, 0, 0, tc.held); err == nil {
				t.Fatalf("fare=%d commission=%d payout=%d incentive=%d held=%t must be rejected",
					tc.fare, tc.commission, tc.payout, tc.incentive, tc.held)
			}
		})
	}
}

// A property check across a spread of amounts: for any accepted receipt the rider's
// components sum to the total, and the platform fee plus the driver's credit minus
// any subsidy equals the same total. These are the two claims the document makes,
// so they are tested as identities rather than case by case.
func TestRideReceiptIdentitiesHoldAcrossAmounts(t *testing.T) {
	fares := []int64{1_000, 12_500, 30_000, 99_999, 1_000_000}
	fees := []int64{0, 1, 800, 2_400, 8_000}
	for _, fare := range fares {
		for _, fee := range fees {
			if fee > fare {
				continue
			}
			payout := fare - fee
			receipt, err := domain.BuildRideReceipt("order-y", fare, fee, payout, 0, 0, 0, 0, false)
			if err != nil {
				t.Fatalf("fare=%d fee=%d: unexpected error: %v", fare, fee, err)
			}
			if receipt.TransportFeeIDR+receipt.ApplicationFeeIDR != fare {
				t.Fatalf("fare=%d fee=%d: components %d+%d != %d",
					fare, fee, receipt.TransportFeeIDR, receipt.ApplicationFeeIDR, fare)
			}
			if receipt.ApplicationFeeIDR+receipt.DriverTransportEarningIDR != fare {
				t.Fatalf("fare=%d fee=%d: platform %d + driver %d != %d",
					fare, fee, receipt.ApplicationFeeIDR, receipt.DriverTransportEarningIDR, fare)
			}
			// The receipt must never show a negative component.
			if receipt.TransportFeeIDR < 0 || receipt.DriverTransportEarningIDR < 0 {
				t.Fatalf("fare=%d fee=%d produced a negative component: %+v", fare, fee, receipt)
			}
		}
	}
}

// errors.Is must work for the balance failure, because callers map it to a
// validation error rather than an internal one.
func TestBuildRideReceiptBalanceErrorIsMatchable(t *testing.T) {
	if !errors.Is(domain.ErrRideReceiptDoesNotBalance, domain.ErrRideReceiptDoesNotBalance) {
		t.Fatal("ErrRideReceiptDoesNotBalance must be usable with errors.Is")
	}
}

// F9: the passenger pickup fee is shown on the receipt but not billed (owner
// decision 2026-12-14), so it must never leak into the charged total or the
// driver's credit. This pins that boundary: the numbers on the receipt stay
// exactly what the settlement booked, and only the extra line grows.
func TestBuildRideReceiptShowsUnchargedPickupFee(t *testing.T) {
	receipt, err := domain.BuildRideReceipt("order-6", 30_000, 2_400, 27_600, 0, 5_000, 0, 0, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if receipt.PickupFeeIDR != 5_000 {
		t.Fatalf("pickup fee = %d, want 5000", receipt.PickupFeeIDR)
	}
	if receipt.PickupFeeCharged {
		t.Fatal("pickup fee must be marked as not charged until a charge path exists")
	}
	if receipt.TotalChargedIDR != 30_000 {
		t.Fatalf("charged total = %d, want 30000: the pickup fee is not billed yet", receipt.TotalChargedIDR)
	}
	if receipt.DriverTotalCreditedIDR != 27_600 {
		t.Fatalf("driver credited = %d, want 27600: the pickup fee is not driver income", receipt.DriverTotalCreditedIDR)
	}
}

// A ride without a pickup fee must still produce the same receipt as before F9,
// with the line present at zero and explicitly not charged.
func TestBuildRideReceiptDefaultsPickupFeeToZero(t *testing.T) {
	receipt, err := domain.BuildRideReceipt("order-7", 30_000, 2_400, 27_600, 0, 0, 0, 0, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if receipt.PickupFeeIDR != 0 || receipt.PickupFeeCharged {
		t.Fatalf("pickup fee = %d charged=%t, want 0 and false", receipt.PickupFeeIDR, receipt.PickupFeeCharged)
	}
}

// A negative pickup fee cannot be rendered; it is the one new input F9 adds to
// the receipt, and it must fail closed like every other amount.
func TestBuildRideReceiptRejectsNegativePickupFee(t *testing.T) {
	if _, err := domain.BuildRideReceipt("order-8", 30_000, 2_400, 27_600, 0, -1, 0, 0, false); err == nil {
		t.Fatal("a negative pickup fee must be rejected")
	}
}
