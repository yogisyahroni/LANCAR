package domain

import (
	"errors"
	"fmt"
	"time"
)

// RH-017: cancellation, no-show, and abuse escalation for ride-hailing.
//
// The delivery vertical already charges a merchant for cancelling on the
// customer (merchant_cancellation_fee.go). A ride is a different bargain: the
// customer is standing on a kerb waiting for a person, so the cost of a late
// cancellation is a stranded driver, not a spoiled order. That asymmetry is why
// this is its own rule set rather than another field on the merchant fee.
//
// Three constraints are enforced here rather than left to callers:
//
//   - Every money amount defaults to zero. The package brief (§2.9) says the
//     nominal must be configured once decided, so the shipped default charges
//     nobody. A fee that quietly appears because a config key is missing would
//     be worse than no fee at all.
//   - The free window is measured from the driver's acceptance, not from order
//     creation. Charging a customer for cancelling while still matching would
//     bill them for the platform's own latency.
//   - No rule in this file may deactivate an account. RH-017 restricts that to a
//     human reviewer, so the strongest automatic outcome is "refer to review".

var (
	ErrRideCancellationInvalidInput = errors.New("invalid ride cancellation input")
	ErrRideNoShowInvalidInput       = errors.New("invalid ride no-show input")
)

// RideCancellationPolicy is the market configuration for ride cancellations.
// Zero fees are the shipped default and mean "free", not "unset".
type RideCancellationPolicy struct {
	// FreeWindowSeconds is how long after acceptance a customer may cancel
	// without charge.
	FreeWindowSeconds int
	// CancellationFeeIDR is charged when a customer cancels after the free
	// window but before the trip starts.
	CancellationFeeIDR int64
	// NoShowWaitSeconds is how long a driver must wait at the pickup point
	// before the passenger counts as a no-show.
	NoShowWaitSeconds int
	// NoShowFeeIDR is charged when the passenger is a no-show.
	NoShowFeeIDR int64
	// PolicyVersion is recorded on every decision so a dispute months later can
	// be judged against the rule that actually applied.
	PolicyVersion string
}

// DefaultRideCancellationPolicy returns the shipped configuration: a two-minute
// free window, and every fee zero until §2.9 is decided. Zero is deliberate.
func DefaultRideCancellationPolicy() RideCancellationPolicy {
	return RideCancellationPolicy{
		FreeWindowSeconds:  120,
		CancellationFeeIDR: 0,
		NoShowWaitSeconds:  300,
		NoShowFeeIDR:       0,
		PolicyVersion:      "ride-cancellation-2026-12-11-v1",
	}
}

// Validate rejects a policy that could charge money or wait forever. A negative
// fee would turn a cancellation credit into a refund the platform owes, which is
// never what an operator means.
func (p RideCancellationPolicy) Validate() error {
	if p.FreeWindowSeconds < 0 || p.NoShowWaitSeconds < 0 {
		return fmt.Errorf("%w: window and wait durations cannot be negative", ErrRideCancellationInvalidInput)
	}
	if p.CancellationFeeIDR < 0 || p.NoShowFeeIDR < 0 {
		return fmt.Errorf("%w: fees cannot be negative", ErrRideCancellationInvalidInput)
	}
	return nil
}

// RideCancellationOutcome is the closed vocabulary a client may present.
type RideCancellationOutcome string

const (
	// RideCancelFree: cancelling costs nothing.
	RideCancelFree RideCancellationOutcome = "FREE"
	// RideCancelCharged: the configured fee applies.
	RideCancelCharged RideCancellationOutcome = "CHARGED"
	// RideCancelRefused: the trip already started, or is already final, so a
	// customer cannot cancel it at all.
	RideCancelRefused RideCancellationOutcome = "REFUSED"
)

// RideCancellationDecision is the outcome for one attempt. It is returned even
// when the cancellation is refused, so a caller can show the reason instead of
// inventing one from a non-zero fee.
type RideCancellationDecision struct {
	Outcome       RideCancellationOutcome
	FeeIDR        int64
	Reason        string
	PolicyVersion string
	// RequiresDriverCompensation is true when a fee was collected for a driver
	// who was already en route. It exists so a later settlement cannot keep the
	// fee while forgetting the driver was the injured party.
	RequiresDriverCompensation bool
}

// RideCancellationInput is everything the rule needs about one attempt. Times
// are passed in rather than read from a clock so the decision is deterministic.
type RideCancellationInput struct {
	Status      OrderStatus
	AcceptedAt  *time.Time
	RequestedAt time.Time
}

// EvaluateRideCancellation decides what a customer's cancellation costs.
//
// Rules, in order:
//
//  1. Before a driver accepts, a ride order can always be cancelled for free.
//     There is no driver to compensate and no subsidy spent.
//  2. Once the trip has started, cancellation is refused: the passenger is in
//     the car, and only support may unwind that.
//  3. Arrived-but-not-boarded is a refusal too, because the driver is standing
//     there and the correct action is the no-show path, not a cancellation.
//  4. Inside the free window after acceptance -> free.
//  5. After the free window -> the configured fee, and the driver is owed
//     compensation whenever that fee is non-zero.
//
// A missing AcceptedAt while the status says a driver accepted is a data defect,
// not a free cancellation: treating it as free would let a client erase the
// timestamp to avoid the fee.
func EvaluateRideCancellation(in RideCancellationInput, policy RideCancellationPolicy) (RideCancellationDecision, error) {
	if err := policy.Validate(); err != nil {
		return RideCancellationDecision{}, err
	}
	if in.RequestedAt.IsZero() {
		return RideCancellationDecision{}, fmt.Errorf("%w: requested_at is required", ErrRideCancellationInvalidInput)
	}

	free := func(reason string) (RideCancellationDecision, error) {
		return RideCancellationDecision{
			Outcome:       RideCancelFree,
			Reason:        reason,
			PolicyVersion: policy.PolicyVersion,
		}, nil
	}
	refuse := func(reason string) (RideCancellationDecision, error) {
		return RideCancellationDecision{
			Outcome:       RideCancelRefused,
			Reason:        reason,
			PolicyVersion: policy.PolicyVersion,
		}, nil
	}

	switch in.Status {
	case StatusSearching, StatusPendingAssignment, StatusPending, StatusPendingPayment:
		return free("no driver has accepted this ride yet")
	case StatusOnTrip:
		return refuse("the trip has already started; only support can unwind a ride in progress")
	case StatusCompleted, StatusCancelled, StatusCancelledByCustomer, StatusCancelledByDriver, StatusCancelledNoDriver:
		return refuse("this ride is already final")
	case StatusDriverArrived:
		return refuse("the driver is already at the pickup point; use the no-show flow instead")
	case StatusAccepted:
		// The only status that reaches the free-window test below.
	default:
		return refuse(fmt.Sprintf("status %q does not allow cancellation", in.Status))
	}

	if in.AcceptedAt == nil || in.AcceptedAt.IsZero() {
		return RideCancellationDecision{}, fmt.Errorf(
			"%w: status %q requires accepted_at", ErrRideCancellationInvalidInput, in.Status)
	}
	if in.RequestedAt.Before(*in.AcceptedAt) {
		return RideCancellationDecision{}, fmt.Errorf(
			"%w: requested_at is before accepted_at", ErrRideCancellationInvalidInput)
	}

	elapsed := in.RequestedAt.Sub(*in.AcceptedAt)
	if elapsed <= time.Duration(policy.FreeWindowSeconds)*time.Second {
		return free("cancelled inside the free window after the driver accepted")
	}

	if policy.CancellationFeeIDR == 0 {
		return free("the driver had already accepted, but no cancellation fee is configured")
	}

	return RideCancellationDecision{
		Outcome:                    RideCancelCharged,
		FeeIDR:                     policy.CancellationFeeIDR,
		Reason:                     "cancelled after the free window; the configured fee applies",
		PolicyVersion:              policy.PolicyVersion,
		RequiresDriverCompensation: true,
	}, nil
}

// RideNoShowOutcome is the closed vocabulary for a passenger no-show.
type RideNoShowOutcome string

const (
	// RideNoShowNotYet: the wait time has not elapsed.
	RideNoShowNotYet RideNoShowOutcome = "NOT_YET"
	// RideNoShowConfirmed: the passenger failed to appear within the wait time.
	RideNoShowConfirmed RideNoShowOutcome = "CONFIRMED"
	// RideNoShowAboard: the passenger boarded, so this is not a no-show.
	RideNoShowAboard RideNoShowOutcome = "ABOARD"
)

// RideNoShowDecision is the outcome for one check.
type RideNoShowDecision struct {
	Outcome RideNoShowOutcome
	FeeIDR  int64
	Reason  string
	// RemainingWaitSeconds tells the driver how much longer they must wait, so
	// the app can show a countdown instead of an unexplained "not yet".
	RemainingWaitSeconds int
}

// EvaluateRideNoShow decides whether a passenger has failed to appear.
//
// The wait clock starts when the driver marks arrival, never when the driver
// accepts: a driver stuck in traffic must not burn the passenger's patience.
// A passenger who is aboard always wins, whatever the clock says.
func EvaluateRideNoShow(arrivedAt *time.Time, now time.Time, passengerAboard bool, policy RideCancellationPolicy) (RideNoShowDecision, error) {
	if err := policy.Validate(); err != nil {
		return RideNoShowDecision{}, err
	}
	if now.IsZero() {
		return RideNoShowDecision{}, fmt.Errorf("%w: now is required", ErrRideNoShowInvalidInput)
	}
	if passengerAboard {
		return RideNoShowDecision{Outcome: RideNoShowAboard, Reason: "the passenger is aboard"}, nil
	}
	if arrivedAt == nil || arrivedAt.IsZero() {
		return RideNoShowDecision{}, fmt.Errorf("%w: arrived_at is required", ErrRideNoShowInvalidInput)
	}
	if now.Before(*arrivedAt) {
		return RideNoShowDecision{}, fmt.Errorf("%w: now is before arrived_at", ErrRideNoShowInvalidInput)
	}

	waited := now.Sub(*arrivedAt)
	required := time.Duration(policy.NoShowWaitSeconds) * time.Second
	if waited < required {
		remaining := int((required - waited).Seconds())
		return RideNoShowDecision{
			Outcome:              RideNoShowNotYet,
			Reason:               "the passenger still has time to arrive",
			RemainingWaitSeconds: remaining,
		}, nil
	}

	return RideNoShowDecision{
		Outcome: RideNoShowConfirmed,
		FeeIDR:  policy.NoShowFeeIDR,
		Reason:  "the passenger did not appear within the configured wait",
	}, nil
}

// RideAbuseAction is the closed vocabulary for abuse escalation.
//
// There is no "DEACTIVATE" member. RH-017 restricts account deactivation to a
// human reviewer, so a rule that could emit it would be a governance hole — the
// same reasoning as RH-016's fraud vocabulary.
type RideAbuseAction string

const (
	// RideAbuseNone: not enough cases to act.
	RideAbuseNone RideAbuseAction = "NONE"
	// RideAbuseWarn: warn the account, take nothing away.
	RideAbuseWarn RideAbuseAction = "WARN"
	// RideAbuseReferToReview: queue for a human. The account keeps working
	// until a reviewer decides otherwise.
	RideAbuseReferToReview RideAbuseAction = "REFER_TO_REVIEW"
)

// RideAbuseThresholds is how many cases in the window move an account along the
// ladder. Warning comes first, review second; both are counts, never automatic
// punishment.
type RideAbuseThresholds struct {
	WarnAfter          int
	ReferToReviewAfter int
	WindowDays         int
}

// DefaultRideAbuseThresholds is the shipped ladder: 2 cases to warn, 4 to refer.
func DefaultRideAbuseThresholds() RideAbuseThresholds {
	return RideAbuseThresholds{WarnAfter: 2, ReferToReviewAfter: 4, WindowDays: 30}
}

// Validate rejects a ladder that cannot escalate or that skips the warning.
func (t RideAbuseThresholds) Validate() error {
	if t.WarnAfter <= 0 || t.ReferToReviewAfter <= 0 || t.WindowDays <= 0 {
		return fmt.Errorf("%w: abuse thresholds must be positive", ErrRideCancellationInvalidInput)
	}
	if t.ReferToReviewAfter <= t.WarnAfter {
		return fmt.Errorf("%w: refer-to-review must come after the warning threshold",
			ErrRideCancellationInvalidInput)
	}
	return nil
}

// RideAbuseDecision is the outcome for one account.
type RideAbuseDecision struct {
	Action RideAbuseAction
	Reason string
	// CasesInWindow is echoed so an operator sees the number the decision was
	// based on, not just its consequence.
	CasesInWindow int
	// DeactivatesAccount is always false. It exists so a caller cannot quietly
	// start treating escalation as a ban, and so the test can assert it.
	DeactivatesAccount bool
}

// EvaluateRideAbuseEscalation walks the warning-then-review ladder.
//
// A case counts only when it happened inside the window; stale cases have
// already had whatever response they earned and re-counting them would be a
// second, undocumented punishment for the same behaviour.
func EvaluateRideAbuseEscalation(caseTimes []time.Time, now time.Time, thresholds RideAbuseThresholds) (RideAbuseDecision, error) {
	if err := thresholds.Validate(); err != nil {
		return RideAbuseDecision{}, err
	}
	if now.IsZero() {
		return RideAbuseDecision{}, fmt.Errorf("%w: now is required", ErrRideCancellationInvalidInput)
	}

	cutoff := now.Add(-time.Duration(thresholds.WindowDays) * 24 * time.Hour)
	count := 0
	for _, at := range caseTimes {
		if at.IsZero() || at.After(now) {
			continue
		}
		if at.Before(cutoff) {
			continue
		}
		count++
	}

	decision := RideAbuseDecision{CasesInWindow: count, DeactivatesAccount: false}
	switch {
	case count >= thresholds.ReferToReviewAfter:
		decision.Action = RideAbuseReferToReview
		decision.Reason = "repeated cases inside the window; queued for human review"
	case count >= thresholds.WarnAfter:
		decision.Action = RideAbuseWarn
		decision.Reason = "repeated cases inside the window; warning issued"
	default:
		decision.Action = RideAbuseNone
		decision.Reason = "not enough cases inside the window to act"
	}
	return decision, nil
}
