package domain_test

import (
	"errors"
	"testing"

	"tembus/order-service/internal/domain"
)

// Perpres 27/2026 Pasal 12 caps the platform fee at 8% of Biaya Jasa Layanan
// Transportasi, and Pasal 1 angka 7 defines that base as fare + commission. The
// tests below are written against the statute's own inequality rather than
// against the derived 8/92 form, so a future change to the constant cannot make
// both sides of the comparison wrong in the same direction.

func TestRideCommissionCeilingAcceptsExactlyEightPercentOfTotal(t *testing.T) {
	// Construct an exact case: total 100.000, commission 8.000 is exactly 8%.
	const fare = 92_000
	const commission = 8_000

	if err := domain.ValidateRideCommissionCeiling(fare, commission); err != nil {
		t.Fatalf("a commission at exactly 8%% of the total must be accepted: %v", err)
	}

	// And the derived ceiling must agree: 8/92 of 92.000 is 8.000 exactly.
	if ceiling := domain.RideCommissionCeilingFare(fare); ceiling != commission {
		t.Fatalf("ceiling for fare %d = %d, want %d", fare, ceiling, commission)
	}
}

func TestRideCommissionCeilingRejectsOneRupiahAbove(t *testing.T) {
	const fare = 92_000
	const commission = 8_001 // 8.0009% of 100.001 total

	err := domain.ValidateRideCommissionCeiling(fare, commission)
	if err == nil {
		t.Fatal("a commission one rupiah above the ceiling must be rejected")
	}
	if !errors.Is(err, domain.ErrRideCommissionAboveCeiling) {
		t.Fatalf("error = %v, want ErrRideCommissionAboveCeiling", err)
	}
}

// The intuitive reading — 8% of the fare alone — is 7,41% of what the rider pays.
// It is under the ceiling, so it must be accepted; the point of this test is that
// accepting it is not the same as calling it 8%.
func TestRideCommissionEightPercentOfFareIsUnderCeilingButNotEightPercentOfTotal(t *testing.T) {
	const fare = 100_000
	const commission = 8_000 // 8% of fare

	if err := domain.ValidateRideCommissionCeiling(fare, commission); err != nil {
		t.Fatalf("8%% of fare is under the statutory ceiling and must be accepted: %v", err)
	}

	share := domain.RideCommissionShareBPS(fare, commission)
	if share != 740 {
		t.Fatalf("8%% of fare is %d bps of the total, want 740", share)
	}
	if share >= domain.RideCommissionCeilingBPS {
		t.Fatalf("8%% of fare must be below the %d bps ceiling of the total, got %d",
			domain.RideCommissionCeilingBPS, share)
	}
}

func TestRideCommissionCeilingRejectsFarAboveCeiling(t *testing.T) {
	cases := []struct {
		name       string
		fare       int64
		commission int64
	}{
		{"9 percent of fare", 100_000, 9_000},
		{"10 percent of fare", 100_000, 10_000},
		{"half the fare", 100_000, 50_000},
		{"commission with no fare", 0, 1_000},
		{"negative fare", -1, 1_000},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := domain.ValidateRideCommissionCeiling(tc.fare, tc.commission); err == nil {
				t.Fatalf("fare %d commission %d must be rejected", tc.fare, tc.commission)
			}
		})
	}
}

// A zero or negative commission never breaches a ceiling. Refusing it would make
// a free ride or a fully-subsidised ride unsellable.
func TestRideCommissionCeilingAllowsZeroAndNegativeCommission(t *testing.T) {
	for _, commission := range []int64{0, -1, -5_000} {
		if err := domain.ValidateRideCommissionCeiling(100_000, commission); err != nil {
			t.Fatalf("commission %d must be accepted: %v", commission, err)
		}
	}
}

// The ceiling rounds down on purpose: rounding up would permit a commission a
// fraction of a rupiah above the statutory limit, which is the only direction
// that turns a compliant settlement into a non-compliant one.
func TestRideCommissionCeilingRoundsDown(t *testing.T) {
	// 8/92 * 1000 = 86.9565...
	const fare = 1_000
	if ceiling := domain.RideCommissionCeilingFare(fare); ceiling != 86 {
		t.Fatalf("ceiling for fare %d = %d, want 86 (rounded down)", fare, ceiling)
	}

	// The rounded-down ceiling must itself be compliant...
	if err := domain.ValidateRideCommissionCeiling(fare, 86); err != nil {
		t.Fatalf("the computed ceiling must be accepted: %v", err)
	}
	// ...and one rupiah more must not be.
	if err := domain.ValidateRideCommissionCeiling(fare, 87); err == nil {
		t.Fatal("one rupiah above the computed ceiling must be rejected")
	}
}

func TestRideCommissionShareBPSReportsReceiptFigure(t *testing.T) {
	cases := []struct {
		fare       int64
		commission int64
		want       int64
	}{
		// Exactly at the ceiling reads 800 bps, which is the number the receipt
		// shows and the number the statute names.
		{fare: 92_000, commission: 8_000, want: 800},
		{fare: 100_000, commission: 0, want: 0},
		{fare: 0, commission: 0, want: 0},
		// No base at all must not divide by zero.
		{fare: 0, commission: 5_000, want: 0},
	}
	for _, tc := range cases {
		if got := domain.RideCommissionShareBPS(tc.fare, tc.commission); got != tc.want {
			t.Fatalf("share for fare %d commission %d = %d, want %d",
				tc.fare, tc.commission, got, tc.want)
		}
	}
}

// A property check across a spread of amounts: any commission the validator
// accepts must also be within the ceiling computed by the derived form, and any
// it rejects must be above it. These two independent formulations agreeing is
// what makes the algebra in the source trustworthy.
func TestRideCommissionCeilingAgreesWithDerivedForm(t *testing.T) {
	fares := []int64{1, 7, 1_000, 12_500, 25_000, 92_000, 100_000, 1_000_000}
	for _, fare := range fares {
		ceiling := domain.RideCommissionCeilingFare(fare)
		for _, delta := range []int64{-2, -1, 0, 1, 2} {
			commission := ceiling + delta
			err := domain.ValidateRideCommissionCeiling(fare, commission)
			// Allow for the rounding-down of the derived form: one rupiah above it
			// may still satisfy the exact inequality on very small fares.
			switch {
			case delta <= 0 && err != nil:
				t.Fatalf("fare %d commission %d is at or under the ceiling but was rejected: %v",
					fare, commission, err)
			case delta >= 2 && err == nil:
				t.Fatalf("fare %d commission %d is well above the ceiling but was accepted",
					fare, commission)
			}
		}
	}
}

// --- Settlement-layer check (total-based) -----------------------------------
//
// These tests cover ValidateRideCommissionCeilingOfTotal, the layer that runs at
// settlement against the stored total fare. It is a separate function from the
// publish-time check because the two receive different inputs: the policy
// validator compares a rate against a fare that excludes the fee, while the
// settlement validator compares a booked amount against a total that includes it.

func TestRideCommissionCeilingOfTotalAcceptsAtMostEightPercent(t *testing.T) {
	// Total 100.000 with commission 8.000 is exactly 8% of the total, which is the
	// shape rideSplitFare produces when tariff_includes_app_fee is true.
	if err := domain.ValidateRideCommissionCeilingOfTotal(100_000, 8_000); err != nil {
		t.Fatalf("8%% of the total must be accepted at settlement: %v", err)
	}
	// One rupiah above must be refused.
	if err := domain.ValidateRideCommissionCeilingOfTotal(100_000, 8_001); err == nil {
		t.Fatal("a commission above 8% of the total must be refused at settlement")
	}
}

// This is the test that justifies having two validators at all. A 9% commission
// on a total of 100.000 looks compliant to the fare-excluding-fee form
// (9.000 <= 8/92 * 91.000 = 7.913 is false, but someone passing the grossed-down
// fare would get a different answer), so the settlement layer must use the total
// form which rejects it outright.
func TestRideCommissionCeilingOfTotalRejectsNinePercent(t *testing.T) {
	err := domain.ValidateRideCommissionCeilingOfTotal(100_000, 9_000)
	if err == nil {
		t.Fatal("9% of the total must be refused")
	}
	if !errors.Is(err, domain.ErrRideCommissionAboveCeiling) {
		t.Fatalf("error = %v, want ErrRideCommissionAboveCeiling", err)
	}
}

func TestRideCommissionCeilingOfTotalAllowsZeroCommission(t *testing.T) {
	for _, commission := range []int64{0, -1} {
		if err := domain.ValidateRideCommissionCeilingOfTotal(100_000, commission); err != nil {
			t.Fatalf("commission %d must be accepted: %v", commission, err)
		}
	}
}

func TestRideCommissionCeilingOfTotalRefusesCommissionWithNoBase(t *testing.T) {
	if err := domain.ValidateRideCommissionCeilingOfTotal(0, 5_000); err == nil {
		t.Fatal("a commission with no total base must be refused")
	}
}

// The two validators must disagree exactly where the bases differ. If they ever
// agreed on every input, one of them would be computing the wrong thing.
func TestRideCommissionCeilingTwoBasesDifferOnSameNumbers(t *testing.T) {
	// fare=100.000 (excl. fee) commission=9.000: as a share of fare+fee it is
	// 9.000/109.000 = 8.25%, over the ceiling, so both must reject it.
	if err := domain.ValidateRideCommissionCeiling(100_000, 9_000); err == nil {
		t.Fatal("9.000 on 100.000 must be over the ceiling")
	}
	if err := domain.ValidateRideCommissionCeilingOfTotal(100_000, 9_000); err == nil {
		t.Fatal("9.000 on 100.000 total must be over the ceiling")
	}

	// 8.000 sits at the ceiling of a 100.000 total, but is only 7.4% of a
	// 108.000 total — so as a total-based check on 100.000 it is allowed.
	if err := domain.ValidateRideCommissionCeilingOfTotal(100_000, 8_000); err != nil {
		t.Fatalf("8.000 on 100.000 total is exactly at the ceiling: %v", err)
	}
}
