package domain

import "fmt"

// L6 / Perpres 27/2026 Pasal 26 huruf c: the cost-information system, income
// reports, and transaction receipts must be adjusted by 31 December 2026, and
// Pasal 11 ayat (2) requires the transport service fee and the application
// service fee to be shown to the driver and the consumer clearly.
//
// A single "total" figure does not satisfy that. A rider who is shown 30.000 and
// a driver who is shown 27.600 cannot tell what the platform took, and a driver
// disputing their share has no document to check. The receipt therefore has to
// itemise, and the itemisation has to come from the settlement snapshot — the
// same immutable row the journal is built from — rather than being recomputed
// from whatever the pricing policy says today.
//
// The arithmetic follows the settlement legs exactly:
//
//	Biaya Jasa Layanan Transportasi (total) = fare
//	Biaya Layanan Aplikasi                  = commission
//	Biaya Jasa Penggunaan Transportasi      = fare - commission
//	fare = (fare - commission) + commission
//
// This mirrors rideSplitFare, where the customer total already includes the
// application fee: the fee is carved out of the total rather than added on top.

// ErrRideReceiptDoesNotBalance is returned when a receipt's components do not add
// up to the total the customer was charged.
var ErrRideReceiptDoesNotBalance = fmt.Errorf("ride receipt components do not sum to the charged total")

// RideReceipt is the itemised view of one settled ride, for both audiences.
//
// All amounts are integer rupiah and come from the settlement snapshot, so a
// receipt shown to a rider and the journal booked for that ride can never
// disagree.
type RideReceipt struct {
	OrderID string

	// Customer-facing components.
	//
	// TransportFeeIDR is "biaya jasa penggunaan transportasi": what the rider pays
	// for the ride itself. ApplicationFeeIDR is "biaya layanan aplikasi platform
	// digital": what the platform charges for connecting them.
	TransportFeeIDR   int64
	ApplicationFeeIDR int64
	// TotalChargedIDR is the sum the rider actually pays. It is carried explicitly
	// rather than derived so a caller cannot silently display a total that differs
	// from what was charged.
	TotalChargedIDR int64

	// Driver-facing components.
	//
	// DriverTransportEarningIDR is the driver's share of the transport fee
	// (transport fee minus the application fee in the settlement). It is NOT the
	// same as TransportFeeIDR: the platform's application fee is taken from it.
	DriverTransportEarningIDR int64
	// DriverIncentiveIDR is the pickup incentive, when one was booked. It is a
	// subsidy and is reported separately so a driver can see that it is not part of
	// the fare, and so it never appears to be a platform fee on the receipt.
	DriverIncentiveIDR int64
	// DriverTotalCreditedIDR is what actually reached the driver's wallet.
	DriverTotalCreditedIDR int64

	// PickupFeeIDR is the passenger pickup fee frozen on the offer snapshot (F9).
	//
	// Owner decision 2026-12-14: it is shown on the receipt but NOT charged yet,
	// because the ride payment is taken from the quote when the order is created
	// and there is no post-ride charge path. It is therefore deliberately outside
	// TotalChargedIDR and outside the driver split: the driver is never paid this.
	// PickupFeeCharged states that explicitly, so a client cannot render the
	// amount as if it had been billed.
	PickupFeeIDR     int64
	PickupFeeCharged bool

	// WaitingFeeIDR adalah biaya kontrak tunggu yang dibeli penumpang di muka (F5).
	//
	// Berbeda dari biaya jemput: nominal ini SUDAH ditagih saat order dibuat dan
	// SUDAH masuk ke pembayaran driver pada settlement. Karena itu ia berada DI
	// DALAM TotalChargedIDR dan ikut menentukan TransportFeeIDR. Menampilkannya
	// sebagai angka di luar total akan membuat struk menyembunyikan uang yang
	// benar-benar berpindah.
	//
	// WaitingFeeCharged menyatakan hal itu secara eksplisit, sehingga klien tidak
	// perlu menyimpulkan dari nominal nol.
	WaitingFeeIDR     int64
	WaitingFeeCharged bool

	// WaitingBlockMinutes adalah durasi blok yang dibeli, supaya struk dapat
	// menjelaskan berapa menit yang dibayar, bukan hanya nominalnya.
	WaitingBlockMinutes int

	Currency          string
	CurrencyMinorUnit int
}

// ApplicationFeeShareBPS reports the application fee as basis points of the
// total charged. It is the figure the rider can verify against the 8% ceiling
// named in Perpres 27/2026 Pasal 12, so it is part of the receipt rather than a
// number an operator has to recompute.
func (r RideReceipt) ApplicationFeeShareBPS() int64 {
	if r.TotalChargedIDR <= 0 || r.ApplicationFeeIDR <= 0 {
		return 0
	}
	return r.ApplicationFeeIDR * rideCeilingBPSDenominator / r.TotalChargedIDR
}

// RideReceiptDisplay is the receipt with the derived percentage attached, ready to
// be serialised to either app.
type RideReceiptDisplay struct {
	RideReceipt
	ApplicationFeeShareBPS int64 `json:"application_fee_share_bps"`
}

// Display returns the receipt plus its derived share, so the client does not
// compute a percentage and drift from the server's arithmetic.
func (r RideReceipt) Display() RideReceiptDisplay {
	return RideReceiptDisplay{RideReceipt: r, ApplicationFeeShareBPS: r.ApplicationFeeShareBPS()}
}

// BuildRideReceipt derives the itemised receipt from the settlement snapshot.
//
// The inputs are the same four numbers the journal is built from, which is what
// keeps the receipt and the books in agreement. It validates the same identity the
// settlement path validates (payout agrees with fare minus commission plus any
// booked incentive) and adds the receipt-specific identity that the two customer
// components must sum to the total.
//
// holdIncentive follows the settlement convention: dispatch zeroes the subsidy
// before the snapshot is written when RH-016 holds it, so a zero incentive is the
// held case and the receipt must not show an incentive the driver will not receive.
//
// pickupFeeIDR is display-only (owner decision 2026-12-14): it is carried through
// to the receipt but is not part of the charged total and not part of the driver
// payout, so it is never validated against either.
//
// waitingFeeIDR is the opposite: the passenger paid it up front when the order was
// created, and settlement credits it to the driver. It therefore sits INSIDE the
// charged total and inside the driver's transport earning, which is why the two
// identities below include it. With waitingFeeIDR zero every figure reduces to
// exactly what it was before the contract existed.
func BuildRideReceipt(orderID string, fareIDR, commissionIDR, driverPayoutIDR, incentiveIDR, pickupFeeIDR, waitingFeeIDR int64, waitingBlockMinutes int, holdIncentive bool) (RideReceipt, error) {
	if fareIDR <= 0 {
		return RideReceipt{}, fmt.Errorf("ride receipt requires a positive total fare, got %d", fareIDR)
	}
	if commissionIDR < 0 || driverPayoutIDR < 0 || incentiveIDR < 0 || pickupFeeIDR < 0 || waitingFeeIDR < 0 {
		return RideReceipt{}, fmt.Errorf("ride receipt amounts cannot be negative")
	}
	if waitingFeeIDR > 0 && waitingBlockMinutes <= 0 {
		// Biaya tunggu tanpa blok berarti struk akan menagih menunggu tanpa dapat
		// menjelaskan berapa lama. Itu data rusak, bukan struk yang perlu ditutupi.
		return RideReceipt{}, fmt.Errorf("ride receipt waiting fee %d without a waiting block", waitingFeeIDR)
	}
	// Total yang dibayar penumpang. Sebelum kontrak ada, ini sama dengan fare.
	totalChargedIDR := fareIDR + waitingFeeIDR
	if commissionIDR > totalChargedIDR {
		// The application fee is carved out of the total, so it can never exceed it.
		// Allowing that would render a negative transport fee on the rider's receipt.
		return RideReceipt{}, fmt.Errorf(
			"ride receipt application fee %d exceeds total charged %d", commissionIDR, totalChargedIDR)
	}

	// Uang tunggu adalah biaya jasa transportasi, jadi ia menjadi hak driver dan
	// ikut menentukan payout yang diharapkan — sama seperti yang dikreditkan
	// settlement.
	expectedPayout := totalChargedIDR - commissionIDR
	if !holdIncentive {
		expectedPayout += incentiveIDR
	}
	if driverPayoutIDR != expectedPayout {
		return RideReceipt{}, fmt.Errorf(
			"ride receipt payout %d does not match fare %d + waiting %d - commission %d (+ incentive %d held=%t) = %d",
			driverPayoutIDR, fareIDR, waitingFeeIDR, commissionIDR, incentiveIDR, holdIncentive, expectedPayout)
	}

	receipt := RideReceipt{
		OrderID:                   orderID,
		TransportFeeIDR:           totalChargedIDR - commissionIDR,
		ApplicationFeeIDR:         commissionIDR,
		TotalChargedIDR:           totalChargedIDR,
		DriverTransportEarningIDR: totalChargedIDR - commissionIDR,
		DriverIncentiveIDR:        incentiveIDR,
		DriverTotalCreditedIDR:    driverPayoutIDR,
		PickupFeeIDR:              pickupFeeIDR,
		PickupFeeCharged:          false,
		WaitingFeeIDR:             waitingFeeIDR,
		WaitingFeeCharged:         waitingFeeIDR > 0,
		WaitingBlockMinutes:       waitingBlockMinutes,
		Currency:                  "IDR",
		CurrencyMinorUnit:         0,
	}

	// The identity the rider can check on the receipt itself. A receipt whose
	// visible components do not sum to the visible total is worse than no receipt,
	// because it looks authoritative.
	if receipt.TransportFeeIDR+receipt.ApplicationFeeIDR != receipt.TotalChargedIDR {
		return RideReceipt{}, ErrRideReceiptDoesNotBalance
	}
	// And the driver's side must reconcile to the same total: what the rider paid
	// equals the platform fee plus the driver's share OF THE FARE. The incentive is
	// deliberately excluded here, because it is funded from its own expense account
	// (pickup_incentive_expense) rather than out of the rider's payment — adding it
	// would make the identity fail by exactly the subsidy on every promo-funded
	// ride, which is how this check first went wrong.
	driverSide := receipt.ApplicationFeeIDR + receipt.DriverTransportEarningIDR
	if driverSide != receipt.TotalChargedIDR {
		return RideReceipt{}, fmt.Errorf(
			"%w: platform fee %d + driver fare share %d = %d, charged %d",
			ErrRideReceiptDoesNotBalance, receipt.ApplicationFeeIDR,
			receipt.DriverTransportEarningIDR, driverSide, receipt.TotalChargedIDR)
	}
	// Separately, what reached the driver must equal their fare share plus the
	// incentive, so the receipt's own lines add up to the credited amount.
	expectedCredit := receipt.DriverTransportEarningIDR
	if !holdIncentive {
		expectedCredit += receipt.DriverIncentiveIDR
	}
	if expectedCredit != receipt.DriverTotalCreditedIDR {
		return RideReceipt{}, fmt.Errorf(
			"%w: driver fare share %d + incentive %d = %d, credited %d",
			ErrRideReceiptDoesNotBalance, receipt.DriverTransportEarningIDR,
			receipt.DriverIncentiveIDR, expectedCredit, receipt.DriverTotalCreditedIDR)
	}

	return receipt, nil
}
