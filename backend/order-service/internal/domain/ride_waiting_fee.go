package domain

import (
	"errors"
	"fmt"
	"time"
)

// F5: waiting time charged on top of the base fare.
//
// A ride is priced for a trip, not for a customer who keeps the driver parked at
// the kerb. The regulating frameworks that describe an e-hailing platform's
// minimum functions name waiting time explicitly as an additional charge on top
// of the base fare, which is why this is modelled rather than left to a manual
// adjustment.
//
// Three constraints are enforced here rather than left to callers:
//
//   - Every money amount defaults to zero. The package brief (§2.9) has not
//     decided the nominal, so the shipped default charges nobody. A fee that
//     appears because a config key was missing would be worse than no fee.
//   - Waiting time is part of the transportation service charge, never an
//     application service fee. That distinction decides whether the amount counts
//     against the L1 eight percent ceiling (it does not), and getting it backwards
//     would silently inflate the commission check.
//   - Time is charged in whole minutes, rounded down. A passenger is not billed
//     for forty seconds, and the floor is what keeps the amount explainable on a
//     receipt written months later.

var ErrRideWaitingFeeInvalidInput = errors.New("invalid ride waiting fee input")

// Configuration keys and bounds for the waiting-time product.
//
// These follow the shape the payout minimum already uses: the domain owns the
// bounds and the clamping, the service reads the value through
// configRepo.GetIntConfig with the default below. A second mechanism would let the
// two drift, so there is only this one.
const (
	// RideWaitingFeePerMinuteKey is the per-minute charge, in whole rupiah.
	RideWaitingFeePerMinuteKey = "ride_waiting_fee_per_minute_idr"
	// RideWaitingFeeGraceSecondsKey is the free waiting period after arrival.
	RideWaitingFeeGraceSecondsKey = "ride_waiting_grace_seconds"
	// RideWaitingFeeCeilingKey caps the total waiting charge for one ride.
	RideWaitingFeeCeilingKey = "ride_waiting_fee_ceiling_idr"

	// RideWaitingFeePerMinuteDefaultIDR is zero because §2.9 has not decided the
	// nominal. Zero means free, not unset.
	RideWaitingFeePerMinuteDefaultIDR = 0
	// RideWaitingFeePerMinuteCeilingIDR bounds a plausible per-minute charge. A
	// rate above this would let one minute of waiting cost more than a short trip.
	RideWaitingFeePerMinuteCeilingIDR = 50_000

	// RideWaitingGraceSecondsDefault matches the no-show wait already shipped, so
	// a driver and a passenger see one number for "how long is reasonable".
	RideWaitingGraceSecondsDefault = 300
	// RideWaitingGraceSecondsCeiling stops an operator from configuring a grace
	// period so long that waiting time could never start.
	RideWaitingGraceSecondsCeiling = 3_600

	// RideWaitingFeeCeilingDefaultIDR is zero, which the policy reads as "no
	// ceiling configured" while the rate is also zero. A non-zero rate demands a
	// ceiling, which Validate enforces.
	RideWaitingFeeCeilingDefaultIDR = 0
	// RideWaitingFeeCeilingMaxIDR bounds the cap itself.
	RideWaitingFeeCeilingMaxIDR = 200_000
)

// ClampRideWaitingFeePerMinuteIDR moves a misconfigured rate to a safe value.
//
// Clamping rather than rejecting is the right failure direction: a negative rate
// would turn waiting time into a credit the platform owes, so it degrades to zero
// (free) rather than to a charge. An absurd rate degrades to the ceiling.
func ClampRideWaitingFeePerMinuteIDR(configured int64) int64 {
	switch {
	case configured < 0:
		return 0
	case configured > RideWaitingFeePerMinuteCeilingIDR:
		return RideWaitingFeePerMinuteCeilingIDR
	default:
		return configured
	}
}

// ClampRideWaitingGraceSeconds keeps a misconfigured grace period usable. A
// negative grace would bill from the instant of arrival; the ceiling stops the
// grace from being set so long that waiting time never begins.
func ClampRideWaitingGraceSeconds(configured int) int {
	switch {
	case configured < 0:
		return 0
	case configured > RideWaitingGraceSecondsCeiling:
		return RideWaitingGraceSecondsCeiling
	default:
		return configured
	}
}

// ClampRideWaitingFeeCeilingIDR keeps a misconfigured cap non-negative. Zero is
// preserved because it carries the meaning "no ceiling configured" for the
// zero-rate default; Validate is what refuses a rate that has no cap.
func ClampRideWaitingFeeCeilingIDR(configured int64) int64 {
	switch {
	case configured < 0:
		return 0
	case configured > RideWaitingFeeCeilingMaxIDR:
		return RideWaitingFeeCeilingMaxIDR
	default:
		return configured
	}
}

// RideWaitingFeePolicy is the market configuration for waiting time.
// Zero fees are the shipped default and mean "free", not "unset".
type RideWaitingFeePolicy struct {
	// GraceSeconds is how long the driver waits for free after arriving. It is
	// measured from driver_arrived_at, so a driver stuck in traffic does not
	// consume the passenger's allowance.
	GraceSeconds int
	// PerMinuteIDR is charged for each whole minute past the grace period.
	PerMinuteIDR int64
	// CeilingIDR caps the total waiting charge for one ride. Zero means no
	// ceiling, which is the shipped default until an operator sets a nominal;
	// it is not "free".
	CeilingIDR int64
	// PolicyVersion is recorded on every assessment so a dispute months later
	// can be judged against the rule that actually applied.
	PolicyVersion string
}

// DefaultRideWaitingFeePolicy returns the shipped configuration: a five minute
// grace period and a zero per-minute rate until §2.9 is decided. Zero is
// deliberate.
func DefaultRideWaitingFeePolicy() RideWaitingFeePolicy {
	return RideWaitingFeePolicy{
		GraceSeconds:  300,
		PerMinuteIDR:  0,
		CeilingIDR:    0,
		PolicyVersion: "ride-waiting-fee-2026-12-14-v1",
	}
}

// Validate rejects a policy that could charge money in the wrong direction or
// never stop charging. A negative rate would turn waiting time into a credit the
// platform owes, which is never what an operator means.
func (p RideWaitingFeePolicy) Validate() error {
	if p.GraceSeconds < 0 {
		return fmt.Errorf("%w: grace period cannot be negative", ErrRideWaitingFeeInvalidInput)
	}
	if p.PerMinuteIDR < 0 {
		return fmt.Errorf("%w: per-minute rate cannot be negative", ErrRideWaitingFeeInvalidInput)
	}
	if p.CeilingIDR < 0 {
		return fmt.Errorf("%w: ceiling cannot be negative", ErrRideWaitingFeeInvalidInput)
	}
	// A non-zero rate with no ceiling lets a driver park indefinitely and bill
	// it, so the two settings are validated together rather than separately.
	if p.PerMinuteIDR > 0 && p.CeilingIDR == 0 {
		return fmt.Errorf("%w: a per-minute rate requires a ceiling", ErrRideWaitingFeeInvalidInput)
	}
	if p.PolicyVersion == "" {
		return fmt.Errorf("%w: policy version is required", ErrRideWaitingFeeInvalidInput)
	}
	return nil
}

// RideWaitingFeeInput is the evidence a waiting-time assessment is made from.
//
// ArrivedAt is orders.driver_arrived_at. A nil value means the driver never
// marked arrival, which is a data defect rather than an expired timer: the caller
// learns that instead of being handed a charge derived from a missing timestamp.
type RideWaitingFeeInput struct {
	ArrivedAt *time.Time
	// DepartedAt is the moment the trip started (the on_trip transition). While
	// the ride is still waiting it is nil and the assessment is a running total.
	DepartedAt *time.Time
	// Now is the reference time, injected so a running total can be pinned by a
	// test instead of slept through.
	Now time.Time
}

// RideWaitingFeeAssessment is the result. It is deliberately a value, not an
// action: nothing in this file charges a wallet or moves a ledger entry.
type RideWaitingFeeAssessment struct {
	// WaitedSeconds is the total time between arrival and departure (or now).
	WaitedSeconds int64
	// BillableSeconds is the part after the grace period.
	BillableSeconds int64
	// BillableMinutes is BillableSeconds floored to whole minutes. Charging is
	// per minute, so this is the only figure that may ever be priced.
	BillableMinutes int64
	// AmountIDR is what the policy charges for BillableMinutes, already capped
	// by the ceiling when one is configured.
	AmountIDR int64
	// Running is true when the ride is still waiting and the figure is a
	// snapshot that will grow.
	Running bool
	// CeilingApplied is true when the ceiling, not the clock, decided the amount.
	// Without it a receipt shows a number that does not match the minutes.
	CeilingApplied bool
	// PolicyVersion travels with the assessment so a dispute can be judged
	// against the rule that actually applied.
	PolicyVersion string
}

// EvaluateRideWaitingFee computes the waiting charge for one ride.
//
// A nil ArrivedAt returns ErrRideWaitingFeeInvalidInput rather than a zero
// assessment: "the driver never marked arrival" and "the driver waited no time"
// are different facts, and collapsing them would hide the first.
func EvaluateRideWaitingFee(input RideWaitingFeeInput, policy RideWaitingFeePolicy) (RideWaitingFeeAssessment, error) {
	if err := policy.Validate(); err != nil {
		return RideWaitingFeeAssessment{}, err
	}
	if input.ArrivedAt == nil {
		return RideWaitingFeeAssessment{}, fmt.Errorf(
			"%w: driver arrival is not recorded, so waiting time cannot be measured",
			ErrRideWaitingFeeInvalidInput)
	}
	if input.Now.IsZero() {
		return RideWaitingFeeAssessment{}, fmt.Errorf("%w: a reference time is required", ErrRideWaitingFeeInvalidInput)
	}

	end := input.Now
	running := true
	if input.DepartedAt != nil {
		end = *input.DepartedAt
		running = false
	}
	// A departure stamped before arrival is a corrupt pair of timestamps. Clamping
	// it to zero would silently produce a free ride, so it is refused.
	if end.Before(*input.ArrivedAt) {
		return RideWaitingFeeAssessment{}, fmt.Errorf(
			"%w: departure cannot precede arrival", ErrRideWaitingFeeInvalidInput)
	}

	waited := int64(end.Sub(*input.ArrivedAt).Seconds())
	if waited < 0 {
		waited = 0
	}

	billable := waited - int64(policy.GraceSeconds)
	if billable < 0 {
		billable = 0
	}
	minutes := billable / 60

	amount := minutes * policy.PerMinuteIDR
	ceilingApplied := false
	if policy.CeilingIDR > 0 && amount > policy.CeilingIDR {
		amount = policy.CeilingIDR
		ceilingApplied = true
	}

	return RideWaitingFeeAssessment{
		WaitedSeconds:   waited,
		BillableSeconds: billable,
		BillableMinutes: minutes,
		AmountIDR:       amount,
		Running:         running,
		CeilingApplied:  ceilingApplied,
		PolicyVersion:   policy.PolicyVersion,
	}, nil
}

// RideFareWithWaitingFee is the fare a ride is settled at once waiting time is
// folded in, together with the sub-line a receipt needs to show it separately.
//
// Waiting time is part of the transportation service charge, so it belongs INSIDE
// the fare the customer is charged, not on top of it as a fourth component. That
// is also what keeps the receipt identity intact: TotalCharged = TransportFee +
// ApplicationFee still holds, because BaseFareIDR and WaitingFeeIDR are two
// sub-lines of TransportFee rather than two more terms in the sum.
type RideFareWithWaitingFee struct {
	// BaseFareIDR is the fare before waiting time.
	BaseFareIDR int64
	// WaitingFeeIDR is the waiting-time charge, zero when the product is off.
	WaitingFeeIDR int64
	// TotalFareIDR is what the customer is charged for the trip. It is the figure
	// that goes into the settlement snapshot and the journal.
	TotalFareIDR int64
}

// ApplyRideWaitingFeeToFare folds a waiting-time assessment into the base fare.
//
// It exists instead of letting callers add the two numbers themselves because the
// combination has a failure mode that is invisible afterwards: a waiting charge
// larger than the fare would produce a total that looks plausible on a receipt
// while the transport line underneath it is negative. A running assessment is
// refused outright, since a trip that has not started has no settled fare yet.
func ApplyRideWaitingFeeToFare(baseFareIDR int64, assessment RideWaitingFeeAssessment) (RideFareWithWaitingFee, error) {
	if baseFareIDR <= 0 {
		return RideFareWithWaitingFee{}, fmt.Errorf(
			"%w: base fare must be positive, got %d", ErrRideWaitingFeeInvalidInput, baseFareIDR)
	}
	if assessment.AmountIDR < 0 {
		return RideFareWithWaitingFee{}, fmt.Errorf(
			"%w: waiting fee cannot be negative", ErrRideWaitingFeeInvalidInput)
	}
	if assessment.Running {
		return RideFareWithWaitingFee{}, fmt.Errorf(
			"%w: a ride still waiting has no settled fare", ErrRideWaitingFeeInvalidInput)
	}
	// A waiting charge at or above the fare means the customer would be charged
	// mostly for standing still. The ceiling in the policy is meant to prevent
	// that; this check is the backstop for a policy that was misconfigured.
	if assessment.AmountIDR >= baseFareIDR {
		return RideFareWithWaitingFee{}, fmt.Errorf(
			"%w: waiting fee %d is not below the base fare %d",
			ErrRideWaitingFeeInvalidInput, assessment.AmountIDR, baseFareIDR)
	}
	return RideFareWithWaitingFee{
		BaseFareIDR:   baseFareIDR,
		WaitingFeeIDR: assessment.AmountIDR,
		TotalFareIDR:  baseFareIDR + assessment.AmountIDR,
	}, nil
}
