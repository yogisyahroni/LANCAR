package domain

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// RH-017 (paket 10) scope item 2: a subject's appeal against a ride abuse
// escalation.
//
// The escalation rule stops at REFER_TO_REVIEW and never deactivates an account
// on its own. That restraint is only meaningful if the subject can contest the
// decision, so this file owns three things and nothing more:
//
//   - what a stored escalation decision looks like (the same numbers the rule
//     produced, so a reviewer re-derives the outcome instead of trusting a flag)
//   - what a valid appeal may contain
//   - the persistence contract, kept explicit rather than a generic "create
//     appeal" entry point that would let a caller write any status
//
// The vocabulary is duplicated from the enforcement appeals on purpose: the
// admin queue already understands SUBMITTED/IN_REVIEW/UPHELD/REVERSED/REJECTED,
// and a second dialect would mean a second interpreter for the same queue.

const (
	// RideAbuseAppealSubmitted is the only status a subject may create.
	RideAbuseAppealSubmitted = "SUBMITTED"

	// RideAbuseRuleVersion pins which revision of the ladder produced an
	// escalation, so an appeal is judged against the rule that actually applied
	// rather than whatever the thresholds happen to be when a reviewer looks.
	RideAbuseRuleVersion = "ride-abuse-2026-12-11-v1"

	// MinRideAbuseAppealReasonRunes matches the enforcement appeal contract: a
	// bare "unfair" is not a reviewable ground. Short strings also make the queue
	// floodable at no cost to the sender.
	MinRideAbuseAppealReasonRunes = 10
	// MaxRideAbuseAppealReasonRunes bounds the field so a pasted document cannot
	// be stored as an argument.
	MaxRideAbuseAppealReasonRunes = 2000
)

var (
	// ErrRideAbuseAppealInvalidInput marks a malformed appeal.
	ErrRideAbuseAppealInvalidInput = errors.New("ride abuse appeal: invalid input")
	// ErrRideAbuseAppealReasonRequired marks an empty or too-short reason.
	ErrRideAbuseAppealReasonRequired = fmt.Errorf(
		"%w: a reason of at least %d characters is required",
		ErrRideAbuseAppealInvalidInput, MinRideAbuseAppealReasonRunes)
	// ErrRideAbuseAppealReasonTooLong marks an oversized reason.
	ErrRideAbuseAppealReasonTooLong = fmt.Errorf(
		"%w: the reason is too long", ErrRideAbuseAppealInvalidInput)
	// ErrRideAbuseAppealNotReferrable marks an attempt to appeal a decision that
	// a human never received. WARN and NONE are not reviewable outcomes: nothing
	// was taken away, so there is nothing to reverse.
	ErrRideAbuseAppealNotReferrable = fmt.Errorf(
		"%w: only a REFER_TO_REVIEW escalation can be appealed", ErrRideAbuseAppealInvalidInput)
)

// RideAbuseEscalation is one recorded escalation decision.
//
// It stores the inputs alongside the verdict because that is what makes an
// appeal reviewable: a reviewer can see that the rule saw, say, 4 cases in 30
// days and can check the claim "two of those were the same trip" against
// something other than the rule's own conclusion.
type RideAbuseEscalation struct {
	ID            string
	SubjectID     string
	Action        RideAbuseAction
	CasesInWindow int
	WindowDays    int
	Reason        string
	RuleVersion   string
	DecidedAt     time.Time
}

// RideAbuseAppeal is the row a subject creates.
type RideAbuseAppeal struct {
	ID           string
	EscalationID string
	SubjectID    string
	Reason       string
	Status       string
}

// RideAbuseAppealRepository persists escalations and the appeals against them.
type RideAbuseAppealRepository interface {
	// RecordRideAbuseEscalation stores a decision the rule produced and returns
	// its id. Callers pass a value built by NewRideAbuseEscalation, not arbitrary
	// fields, so an unreviewable action cannot reach the table.
	RecordRideAbuseEscalation(ctx context.Context, escalation RideAbuseEscalation) (string, error)

	// GetRideAbuseEscalation loads one decision, scoped to its subject. The
	// subject is part of the lookup rather than a separate check so an id from
	// another account cannot be probed for existence.
	GetRideAbuseEscalation(ctx context.Context, escalationID, subjectID string) (*RideAbuseEscalation, error)

	// CreateRideAbuseAppeal inserts the appeal and returns the stored row.
	CreateRideAbuseAppeal(ctx context.Context, appeal RideAbuseAppeal) (*RideAbuseAppeal, error)
}

// NewRideAbuseEscalation turns a rule decision into a storable record.
//
// A NONE decision is refused: recording "we decided nothing" would create an
// appeal target that has no reason to exist. WARN is refused for the same reason
// an appeal is refused against it — nothing was taken away.
func NewRideAbuseEscalation(subjectID string, decision RideAbuseDecision, thresholds RideAbuseThresholds) (RideAbuseEscalation, error) {
	if strings.TrimSpace(subjectID) == "" {
		return RideAbuseEscalation{}, fmt.Errorf("%w: subject is required", ErrRideAbuseAppealInvalidInput)
	}
	if err := thresholds.Validate(); err != nil {
		return RideAbuseEscalation{}, err
	}
	if decision.Action != RideAbuseWarn && decision.Action != RideAbuseReferToReview {
		return RideAbuseEscalation{}, fmt.Errorf(
			"%w: only WARN or REFER_TO_REVIEW decisions are recorded, got %q",
			ErrRideAbuseAppealInvalidInput, decision.Action)
	}
	if decision.CasesInWindow <= 0 {
		return RideAbuseEscalation{}, fmt.Errorf(
			"%w: a recorded escalation needs at least one case", ErrRideAbuseAppealInvalidInput)
	}

	return RideAbuseEscalation{
		SubjectID:     subjectID,
		Action:        decision.Action,
		CasesInWindow: decision.CasesInWindow,
		WindowDays:    thresholds.WindowDays,
		Reason:        decision.Reason,
		RuleVersion:   RideAbuseRuleVersion,
	}, nil
}

// NewRideAbuseAppeal validates an appeal against the escalation it contests.
//
// The escalation decides most of the answer: an appeal only exists for
// REFER_TO_REVIEW, and only the subject themselves may file one. Doing this in
// the builder rather than in the handler means a future caller cannot skip it.
func NewRideAbuseAppeal(escalation *RideAbuseEscalation, subjectID, reason string) (RideAbuseAppeal, error) {
	if escalation == nil {
		return RideAbuseAppeal{}, fmt.Errorf("%w: escalation is required", ErrRideAbuseAppealInvalidInput)
	}
	if escalation.Action != RideAbuseReferToReview {
		return RideAbuseAppeal{}, ErrRideAbuseAppealNotReferrable
	}
	if strings.TrimSpace(subjectID) == "" {
		return RideAbuseAppeal{}, fmt.Errorf("%w: subject is required", ErrRideAbuseAppealInvalidInput)
	}
	if subjectID != escalation.SubjectID {
		return RideAbuseAppeal{}, fmt.Errorf(
			"%w: an escalation can only be appealed by its own subject", ErrRideAbuseAppealInvalidInput)
	}

	reason = strings.TrimSpace(reason)
	runes := len([]rune(reason))
	if runes < MinRideAbuseAppealReasonRunes {
		return RideAbuseAppeal{}, ErrRideAbuseAppealReasonRequired
	}
	if runes > MaxRideAbuseAppealReasonRunes {
		return RideAbuseAppeal{}, ErrRideAbuseAppealReasonTooLong
	}

	return RideAbuseAppeal{
		EscalationID: escalation.ID,
		SubjectID:    subjectID,
		Reason:       reason,
		Status:       RideAbuseAppealSubmitted,
	}, nil
}
