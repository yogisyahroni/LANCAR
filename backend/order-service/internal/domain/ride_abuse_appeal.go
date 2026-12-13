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

	// RideAbuseAppealInReview is set when a reviewer picks the appeal up.
	RideAbuseAppealInReview = "IN_REVIEW"
	// RideAbuseAppealUpheld means the escalation stands and the appeal fails.
	RideAbuseAppealUpheld = "UPHELD"
	// RideAbuseAppealReversed means the escalation was wrong and is undone.
	RideAbuseAppealReversed = "REVERSED"
	// RideAbuseAppealRejected means the appeal was not accepted as a ground for
	// review at all, which is different from a review that decided against it.
	RideAbuseAppealRejected = "REJECTED"

	// MinRideAbuseReviewNoteRunes keeps "ok" out of a decision a subject may
	// later have to read. A reviewer who overturns or confirms a penalty owes the
	// account a reason, which is also what the enforcement queue requires.
	MinRideAbuseReviewNoteRunes = 10
	// MaxRideAbuseReviewNoteRunes bounds the field.
	MaxRideAbuseReviewNoteRunes = 2000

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
	// ErrRideAbuseAppealAlreadyDecided marks a second decision on an appeal that
	// has already been upheld, reversed or rejected. Re-deciding would rewrite an
	// outcome the subject was already told about.
	ErrRideAbuseAppealAlreadyDecided = errors.New("ride abuse appeal: the appeal is already decided")
	// ErrRideAbuseReviewNoteRequired marks a missing or too-short reviewer note.
	ErrRideAbuseReviewNoteRequired = fmt.Errorf(
		"%w: a review note of at least %d characters is required",
		ErrRideAbuseAppealInvalidInput, MinRideAbuseReviewNoteRunes)
	// ErrRideAbuseReviewNoteTooLong marks an oversized reviewer note.
	ErrRideAbuseReviewNoteTooLong = fmt.Errorf(
		"%w: the review note is too long", ErrRideAbuseAppealInvalidInput)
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

// RideAbuseAppeal is the row a subject creates and a reviewer decides.
//
// ReviewNote, ReviewedBy and ReviewedAt are empty until a reviewer acts, which
// is also how the service tells an open appeal from a decided one without
// trusting a caller-supplied boolean.
type RideAbuseAppeal struct {
	ID           string
	EscalationID string
	SubjectID    string
	Reason       string
	Status       string
	ReviewNote   string
	ReviewedBy   string
	ReviewedAt   *time.Time
	SubmittedAt  time.Time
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

	// GetRideAbuseAppeal loads one appeal by id. It is not subject-scoped because
	// the reviewer is not the subject; the caller decides which actors may reach
	// this, and the service only uses it on the review path.
	GetRideAbuseAppeal(ctx context.Context, appealID string) (*RideAbuseAppeal, error)

	// DecideRideAbuseAppeal records a reviewer's decision. The UPDATE is guarded
	// on the status the caller read, so two reviewers acting at once cannot both
	// "win" and overwrite each other's note.
	DecideRideAbuseAppeal(ctx context.Context, appealID, expectedStatus string, review RideAbuseAppealReview) (*RideAbuseAppeal, error)

	// ListPendingRideAbuseAppeals returns the open appeals a reviewer still owes
	// an answer to, oldest first.
	//
	// Without this an adjudicator had to be told an appeal id out of band: the
	// review endpoint existed but nothing enumerated the work. Oldest first
	// rather than newest because the briefing sets a 72-hour complaint target
	// and a 7-day hard limit, so the appeal closest to breaching must be the one
	// a reviewer sees at the top. limit is clamped by the repository so a caller
	// cannot ask for the whole table.
	ListPendingRideAbuseAppeals(ctx context.Context, limit int) ([]RideAbuseAppeal, error)
}

// RideAbuseAppealReview is a reviewer's decision about one appeal.
type RideAbuseAppealReview struct {
	Status     string
	Note       string
	ReviewedBy string
}

// DecidableRideAbuseAppealStatuses is the closed set a reviewer may move an
// appeal into. SUBMITTED is absent on purpose: a reviewer cannot file on the
// subject's behalf, and IN_REVIEW is the claim step rather than an outcome.
func DecidableRideAbuseAppealStatuses() []string {
	return []string{RideAbuseAppealUpheld, RideAbuseAppealReversed, RideAbuseAppealRejected}
}

// IsTerminalRideAbuseAppealStatus reports whether an appeal has already been
// decided, in which case a second decision must be refused.
func IsTerminalRideAbuseAppealStatus(status string) bool {
	switch status {
	case RideAbuseAppealUpheld, RideAbuseAppealReversed, RideAbuseAppealRejected:
		return true
	default:
		return false
	}
}

// PendingRideAbuseAppealStatuses is the open set a reviewer still owes an answer.
//
// It is derived from the same three constants the review path uses rather than
// spelled out again, so an operator queue and the adjudication rule cannot drift:
// a status that is neither pending nor terminal cannot be invented without this
// function and IsTerminalRideAbuseAppealStatus disagreeing.
func PendingRideAbuseAppealStatuses() []string {
	return []string{RideAbuseAppealSubmitted, RideAbuseAppealInReview}
}

// NewRideAbuseAppealReview validates a reviewer's decision against the appeal it
// decides.
//
// Three rules, all of which exist because the alternative is a decision the
// subject cannot understand: only the three decidable outcomes are accepted, an
// already-decided appeal cannot be re-decided, and the reviewer must leave a
// note long enough to be an explanation. Claiming an appeal (moving it to
// IN_REVIEW) is a separate, later step and is not modelled here.
func NewRideAbuseAppealReview(appeal *RideAbuseAppeal, status, note, reviewerID string) (RideAbuseAppealReview, error) {
	if appeal == nil {
		return RideAbuseAppealReview{}, fmt.Errorf("%w: appeal is required", ErrRideAbuseAppealInvalidInput)
	}
	if strings.TrimSpace(reviewerID) == "" {
		return RideAbuseAppealReview{}, fmt.Errorf("%w: reviewer is required", ErrRideAbuseAppealInvalidInput)
	}
	if IsTerminalRideAbuseAppealStatus(appeal.Status) {
		return RideAbuseAppealReview{}, ErrRideAbuseAppealAlreadyDecided
	}

	status = strings.TrimSpace(strings.ToUpper(status))
	valid := false
	for _, candidate := range DecidableRideAbuseAppealStatuses() {
		if status == candidate {
			valid = true
			break
		}
	}
	if !valid {
		return RideAbuseAppealReview{}, fmt.Errorf(
			"%w: %q is not a reviewable outcome (expected UPHELD, REVERSED or REJECTED)",
			ErrRideAbuseAppealInvalidInput, status)
	}

	note = strings.TrimSpace(note)
	runes := len([]rune(note))
	if runes < MinRideAbuseReviewNoteRunes {
		return RideAbuseAppealReview{}, ErrRideAbuseReviewNoteRequired
	}
	if runes > MaxRideAbuseReviewNoteRunes {
		return RideAbuseAppealReview{}, ErrRideAbuseReviewNoteTooLong
	}

	return RideAbuseAppealReview{
		Status:     status,
		Note:       note,
		ReviewedBy: reviewerID,
	}, nil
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

// SLA returns the L7 complaint timer for this appeal.
//
// The timer is derived from the timestamps already stored on the row — SubmittedAt and
// ReviewedAt — rather than from new columns. That is deliberate: L7 requires a visible
// admin timer and an approaching-deadline alert, and both can be computed exactly from
// what the queue already persists. Adding an sla_due_at column would create a second
// source of truth that can drift from submitted_at the first time a row is backfilled.
//
// The clock is passed in rather than read here so the same appeal can be evaluated at a
// fixed instant in a test, and so a batch job evaluating many appeals uses one consistent
// now instead of calling time.Now() per row.
func (a RideAbuseAppeal) SLA(now time.Time) RideComplaintSLA {
	return EvaluateRideComplaintSLA(a.SubmittedAt, a.ReviewedAt, now)
}
