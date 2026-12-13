package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"tembus/order-service/internal/domain"
)

// RH-017 (paket 10) scope item 2: the application layer for ride abuse
// escalations and appeals.
//
// Until now EvaluateRideAbuseEscalation had no caller: the ladder was a tested
// library rather than enforced behaviour, and an appeal against REFER_TO_REVIEW
// had nothing to appeal. This service closes both gaps in one place so they
// cannot drift apart again — the escalation is recorded by the same code path
// that later serves the appeal.
//
// Two rules live here rather than in the builders:
//
//   - a subject may only appeal their own escalation. The builder enforces the
//     same thing, but the lookup is already subject-scoped, so an id belonging
//     to somebody else resolves to "not found" instead of confirming it exists.
//   - an open appeal blocks a second one. The partial unique index is the real
//     guarantee; this check exists to return a clear 409 instead of surfacing a
//     constraint violation.

var (
	// ErrRideAbuseAppealEscalationNotFound means the id does not resolve for
	// this subject.
	ErrRideAbuseAppealEscalationNotFound = errors.New("ride abuse appeal: escalation not found")
	// ErrRideAbuseAppealAlreadyOpen means an appeal is still awaiting review.
	ErrRideAbuseAppealAlreadyOpen = errors.New("ride abuse appeal: an appeal is already awaiting review")
	// ErrRideAbuseAppealNotFound means the appeal id does not resolve.
	ErrRideAbuseAppealNotFound = errors.New("ride abuse appeal: appeal not found")
	// "Already decided" deliberately has no local declaration: the domain owns
	// that sentinel because the rule itself raises it, and a second copy with the
	// same message would be a different value — errors.Is compares identity, not
	// text, so the handler would fall through to 500 for half the cases. Use
	// domain.ErrRideAbuseAppealAlreadyDecided.
)

// RideAbuseAppealService records escalations and accepts appeals against them.
type RideAbuseAppealService struct {
	repo       domain.RideAbuseAppealRepository
	thresholds domain.RideAbuseThresholds
	// now is injectable so the window boundary can be pinned by a test instead
	// of slept through.
	now func() time.Time
}

func NewRideAbuseAppealService(repo domain.RideAbuseAppealRepository) *RideAbuseAppealService {
	return &RideAbuseAppealService{
		repo:       repo,
		thresholds: domain.DefaultRideAbuseThresholds(),
		now:        time.Now,
	}
}

// SetThresholds replaces the shipped ladder. Exposed so an operator can move the
// warn/refer counts without a code change; an invalid ladder is rejected by the
// rule itself on the next evaluation.
func (s *RideAbuseAppealService) SetThresholds(thresholds domain.RideAbuseThresholds) {
	s.thresholds = thresholds
}

// EvaluateAndRecord runs the escalation rule and stores the decision.
//
// The decision is derived from the cases the caller passes, not read back from
// storage, so the recorded numbers are exactly what the rule saw. A NONE result
// is not stored: recording "we decided nothing" would create an appeal target
// with no reason to exist, and it would put a row in the operator queue for
// every uneventful account.
func (s *RideAbuseAppealService) EvaluateAndRecord(ctx context.Context, subjectID string, caseTimes []time.Time) (*domain.RideAbuseEscalation, error) {
	decision, err := domain.EvaluateRideAbuseEscalation(caseTimes, s.now(), s.thresholds)
	if err != nil {
		return nil, err
	}

	if decision.Action == domain.RideAbuseNone {
		// Not an error: most accounts simply have not crossed a threshold.
		return nil, nil
	}

	escalation, err := domain.NewRideAbuseEscalation(subjectID, decision, s.thresholds)
	if err != nil {
		return nil, err
	}

	id, err := s.repo.RecordRideAbuseEscalation(ctx, escalation)
	if err != nil {
		return nil, err
	}
	escalation.ID = id
	return &escalation, nil
}

// SubmitAppeal validates and stores a subject's appeal.
func (s *RideAbuseAppealService) SubmitAppeal(ctx context.Context, subjectID, escalationID, reason string) (*domain.RideAbuseAppeal, error) {
	subjectID = strings.TrimSpace(subjectID)
	if subjectID == "" {
		return nil, fmt.Errorf("%w: subject is required", domain.ErrRideAbuseAppealInvalidInput)
	}
	if strings.TrimSpace(escalationID) == "" {
		return nil, fmt.Errorf("%w: escalation is required", domain.ErrRideAbuseAppealInvalidInput)
	}

	escalation, err := s.repo.GetRideAbuseEscalation(ctx, escalationID, subjectID)
	if err != nil {
		return nil, err
	}
	if escalation == nil {
		return nil, ErrRideAbuseAppealEscalationNotFound
	}

	appeal, err := domain.NewRideAbuseAppeal(escalation, subjectID, reason)
	if err != nil {
		return nil, err
	}

	created, err := s.repo.CreateRideAbuseAppeal(ctx, appeal)
	if err != nil {
		// The partial unique index rejects a second open appeal. Translate that
		// into the sentinel the handler maps to a 409 rather than leaking a
		// driver-specific error to the client.
		if isUniqueViolation(err) {
			return nil, ErrRideAbuseAppealAlreadyOpen
		}
		return nil, err
	}
	return created, nil
}

// GetEscalation returns one decision for its own subject.
func (s *RideAbuseAppealService) GetEscalation(ctx context.Context, subjectID, escalationID string) (*domain.RideAbuseEscalation, error) {
	escalation, err := s.repo.GetRideAbuseEscalation(ctx, escalationID, subjectID)
	if err != nil {
		return nil, err
	}
	if escalation == nil {
		return nil, ErrRideAbuseAppealEscalationNotFound
	}
	return escalation, nil
}

// ReviewAppeal records a reviewer's decision about one appeal.
//
// This is the step that makes the appeal record mean something: without it every
// appeal stays SUBMITTED forever and the subject never learns the outcome. The
// rules live in domain.NewRideAbuseAppealReview (only UPHELD/REVERSED/REJECTED,
// never a second decision, and a note long enough to be an explanation); this
// method adds the two things that need the repository.
//
// A guarded UPDATE that matches no row means either the appeal is gone or
// somebody else already decided it. Both are reported as a conflict rather than
// as success, because telling a reviewer their decision landed when it did not is
// worse than making them retry.
func (s *RideAbuseAppealService) ReviewAppeal(ctx context.Context, appealID, reviewerID, status, note string) (*domain.RideAbuseAppeal, error) {
	appealID = strings.TrimSpace(appealID)
	if appealID == "" {
		return nil, fmt.Errorf("%w: appeal is required", domain.ErrRideAbuseAppealInvalidInput)
	}

	appeal, err := s.repo.GetRideAbuseAppeal(ctx, appealID)
	if err != nil {
		return nil, err
	}
	if appeal == nil {
		return nil, ErrRideAbuseAppealNotFound
	}

	review, err := domain.NewRideAbuseAppealReview(appeal, status, note, reviewerID)
	if err != nil {
		return nil, err
	}

	decided, err := s.repo.DecideRideAbuseAppeal(ctx, appealID, appeal.Status, review)
	if err != nil {
		return nil, err
	}
	if decided == nil {
		return nil, domain.ErrRideAbuseAppealAlreadyDecided
	}
	return decided, nil
}

// ListPendingAppeals returns the appeals a reviewer still owes an answer to.
//
// This is the queue the review endpoint was always missing. Adjudication already
// worked over HTTP, but nothing enumerated the outstanding work, so a reviewer had
// to be told an appeal id out of band and an unreviewed appeal could sit
// indefinitely without anybody noticing — which is also what the L7 complaint timer
// measures against.
//
// The limit is not validated here: the repository clamps it, because the ceiling is
// a storage concern and a second copy of it in the service would let the two drift.
// A caller asking for a negative size gets the default page.
func (s *RideAbuseAppealService) ListPendingAppeals(ctx context.Context, limit int) ([]domain.RideAbuseAppeal, error) {
	appeals, err := s.repo.ListPendingRideAbuseAppeals(ctx, limit)
	if err != nil {
		return nil, err
	}
	// An empty queue is a normal answer, not an error: the caller renders "nothing
	// waiting" instead of handling a nil slice as a special case.
	if appeals == nil {
		return []domain.RideAbuseAppeal{}, nil
	}
	return appeals, nil
}

// isUniqueViolation reports whether an error is a Postgres unique-index
// violation (SQLSTATE 23505).
func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), "23505") ||
		strings.Contains(err.Error(), "duplicate key value violates unique constraint")
}
