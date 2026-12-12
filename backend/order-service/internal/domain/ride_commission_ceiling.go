package domain

import "fmt"

// Perpres 27/2026 Pasal 12 caps the platform's application service fee at 8% of
// the "Biaya Jasa Layanan Transportasi". Pasal 1 angka 7 defines that base as
// the whole amount the consumer pays, which itself consists of the transport-use
// fee AND the application service fee:
//
//	Biaya Jasa Layanan Transportasi = fare + commission
//
// That makes the cap an inequality over a base which contains the capped value:
//
//	commission <= 8% * (fare + commission)
//	commission * 10000 <= 800 * (fare + commission)
//
// Solving it gives the ceiling in terms of the transport fee alone:
//
//	commission <= fare * 800 / 9200  (i.e. 8/92 of fare, about 8.6957%)
//
// Reading the cap as "8% of fare" is the intuitive mistake and it is not merely
// conservative-but-harmless: it also mislabels the receipt, because a commission
// computed that way is 7.41% of what the rider actually pays, not 8%. Pasal 11
// ayat (2) requires the fee to be shown clearly, so the label has to match the
// base.
//
// The ceiling lives in code rather than configuration because it is a legal
// ceiling, not a business preference. The configurable part is where inside the
// ceiling the platform chooses to sit, which is the published commission rate.
const (
	// RideCommissionCeilingBPS is the statutory maximum platform fee in basis
	// points of Biaya Jasa Layanan Transportasi (Perpres 27/2026 Pasal 12).
	RideCommissionCeilingBPS = 800

	rideCeilingBPSDenominator = 10000
	// rideCeilingScale keeps trip amounts in integer rupiah while comparing
	// against a basis-point ceiling without a float round trip.
	rideCeilingBase = rideCeilingBPSDenominator - RideCommissionCeilingBPS // 9200
)

// ErrRideCommissionAboveCeiling is returned when a settlement would book a
// platform commission above the statutory ceiling.
var ErrRideCommissionAboveCeiling = fmt.Errorf(
	"ride platform commission exceeds the %d bps ceiling of the total transport service fee",
	RideCommissionCeilingBPS)

// RideCommissionCeilingFare returns the largest commission the ceiling allows for
// a given transport-use fee, in integer rupiah, rounded down.
//
// Rounding down matters: rounding up would allow a commission a fraction above
// the ceiling, which is the one direction that turns a compliant settlement into
// a non-compliant one.
func RideCommissionCeilingFare(fareIDR int64) int64 {
	if fareIDR <= 0 {
		return 0
	}
	return fareIDR * RideCommissionCeilingBPS / rideCeilingBase
}

// ValidateRideCommissionCeiling rejects a commission above the statutory ceiling.
//
// Both amounts are what the settlement snapshot carries: fareIDR is the
// transport-use fee and commissionIDR the platform fee. The comparison is the
// exact inequality from the statute rather than the derived form, so a future
// change to the ceiling constant stays correct without re-deriving the algebra.
//
// A zero or negative fare with a positive commission cannot occur in a valid
// settlement (the snapshot validator requires a positive fare) and is refused
// here as well, because a commission with no base is unbounded as a ratio.
func ValidateRideCommissionCeiling(fareIDR, commissionIDR int64) error {
	if commissionIDR <= 0 {
		// No platform fee at all is compliant with any ceiling.
		return nil
	}
	if fareIDR <= 0 {
		return fmt.Errorf("%w: fare %d has no base for commission %d",
			ErrRideCommissionAboveCeiling, fareIDR, commissionIDR)
	}
	// commission <= ceiling% * (fare + commission), in integer arithmetic.
	if commissionIDR*rideCeilingBPSDenominator > RideCommissionCeilingBPS*(fareIDR+commissionIDR) {
		return fmt.Errorf("%w: fare %d, commission %d, ceiling %d",
			ErrRideCommissionAboveCeiling, fareIDR, commissionIDR, RideCommissionCeilingFare(fareIDR))
	}
	return nil
}

// RideCommissionShareBPS reports the commission as basis points of the total
// Biaya Jasa Layanan Transportasi, which is the figure Pasal 11 ayat (2) puts on
// the receipt.
//
// It returns 0 when there is no transport fee to take a share of. Guarding on the
// total instead would be wrong in a way that looks plausible: with fare 0 and
// commission 5000 the total is positive but the ratio is 100%, which describes a
// base that does not exist rather than a real receipt.
func RideCommissionShareBPS(fareIDR, commissionIDR int64) int64 {
	if fareIDR <= 0 || commissionIDR <= 0 {
		return 0
	}
	return commissionIDR * rideCeilingBPSDenominator / (fareIDR + commissionIDR)
}

// ValidateRideCommissionCeilingOfTotal is the settlement-layer check, and it takes
// a different pair of inputs than ValidateRideCommissionCeiling on purpose.
//
// The stored `driver_offer_snapshots.fare_amount_idr` is the customer-facing total
// produced by rideSplitFare, which already includes the application fee: the split
// grosses the fare up when the tariff excludes the fee precisely so that the
// commission is `bps` of the total. So at settlement the comparison is directly
// commission <= 8% of totalFareIDR, and reusing the fare-excluding-fee validator
// here would compare against the wrong denominator and wave through a commission
// well over the ceiling.
func ValidateRideCommissionCeilingOfTotal(totalFareIDR, commissionIDR int64) error {
	if commissionIDR <= 0 {
		return nil
	}
	if totalFareIDR <= 0 {
		return fmt.Errorf("%w: total fare %d has no base for commission %d",
			ErrRideCommissionAboveCeiling, totalFareIDR, commissionIDR)
	}
	if commissionIDR*rideCeilingBPSDenominator > RideCommissionCeilingBPS*totalFareIDR {
		return fmt.Errorf("%w: total fare %d, commission %d is above the %d bps ceiling",
			ErrRideCommissionAboveCeiling, totalFareIDR, commissionIDR, RideCommissionCeilingBPS)
	}
	return nil
}
