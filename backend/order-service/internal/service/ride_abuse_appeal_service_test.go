package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"tembus/order-service/internal/domain"
)

// RH-017 (paket 10) scope item 2: the rules that live between the escalation
// rule and the database.
//
// Three behaviours matter here and none of them are visible in the domain
// builders:
//
//   - a NONE decision writes no row. Most accounts have not crossed a threshold,
//     and recording "we decided nothing" would put an appeal target in the queue
//     for every uneventful account.
//   - the escalation lookup is scoped to the subject, so an id from another
//     account resolves to not-found instead of confirming that it exists.
//   - a second open appeal surfaces as a sentinel the handler can turn into a
//     409, rather than leaking a Postgres constraint error to the client.

const (
	abuseSubjectID    = "11111111-1111-1111-1111-111111111111"
	abuseStrangerID   = "99999999-9999-9999-9999-999999999999"
	abuseEscalationID = "22222222-2222-2222-2222-222222222222"
	abuseAppealID     = "33333333-3333-3333-3333-333333333333"
	abuseValidReason  = "Dua dari empat kasus itu perjalanan yang sama."
	// Nine runes: one under the floor, so this fixture sits on the rejected side.
	// "tidak adil" would be exactly ten and would silently test the opposite
	// branch.
	abuseTooShortReason = "adil saja"
)

type fakeAbuseAppealRepository struct {
	escalation    *domain.RideAbuseEscalation
	recorded      []domain.RideAbuseEscalation
	created       []domain.RideAbuseAppeal
	recordID      string
	appealID      string
	recordErr     error
	getErr        error
	createErr     error
	lastSubjectID string
}

func (f *fakeAbuseAppealRepository) RecordRideAbuseEscalation(_ context.Context, escalation domain.RideAbuseEscalation) (string, error) {
	f.recorded = append(f.recorded, escalation)
	if f.recordErr != nil {
		return "", f.recordErr
	}
	return f.recordID, nil
}

func (f *fakeAbuseAppealRepository) GetRideAbuseEscalation(_ context.Context, escalationID, subjectID string) (*domain.RideAbuseEscalation, error) {
	f.lastSubjectID = subjectID
	if f.getErr != nil {
		return nil, f.getErr
	}
	if f.escalation == nil {
		return nil, nil
	}
	// Mirror the repository's subject scoping: an id belonging to somebody else
	// does not resolve.
	if f.escalation.ID != escalationID || f.escalation.SubjectID != subjectID {
		return nil, nil
	}
	return f.escalation, nil
}

func (f *fakeAbuseAppealRepository) CreateRideAbuseAppeal(_ context.Context, appeal domain.RideAbuseAppeal) (*domain.RideAbuseAppeal, error) {
	f.created = append(f.created, appeal)
	if f.createErr != nil {
		return nil, f.createErr
	}
	created := appeal
	created.ID = f.appealID
	return &created, nil
}

func newAbuseService() (*RideAbuseAppealService, *fakeAbuseAppealRepository) {
	repo := &fakeAbuseAppealRepository{
		recordID: abuseEscalationID,
		appealID: abuseAppealID,
		escalation: &domain.RideAbuseEscalation{
			ID:            abuseEscalationID,
			SubjectID:     abuseSubjectID,
			Action:        domain.RideAbuseReferToReview,
			CasesInWindow: 4,
			WindowDays:    30,
			Reason:        "repeated cases inside the window; queued for human review",
			RuleVersion:   domain.RideAbuseRuleVersion,
			DecidedAt:     time.Now().UTC(),
		},
	}
	svc := NewRideAbuseAppealService(repo)
	// Pin the clock so the window arithmetic in these tests cannot drift.
	svc.now = func() time.Time { return time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC) }
	return svc, repo
}

// abuseCases returns n case timestamps inside the shipped 30-day window.
func abuseCases(n int, base time.Time) []time.Time {
	cases := make([]time.Time, 0, n)
	for i := 0; i < n; i++ {
		cases = append(cases, base.Add(-time.Duration(i)*24*time.Hour))
	}
	return cases
}

// Four cases cross the shipped refer-to-review threshold, so the rule's verdict
// is recorded with the basis that produced it.
func TestEvaluateAndRecordStoresReferToReview(t *testing.T) {
	svc, repo := newAbuseService()
	now := svc.now()

	escalation, err := svc.EvaluateAndRecord(context.Background(), abuseSubjectID, abuseCases(4, now))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if escalation == nil {
		t.Fatal("expected an escalation to be recorded")
	}
	if escalation.Action != domain.RideAbuseReferToReview {
		t.Fatalf("action = %q, want REFER_TO_REVIEW", escalation.Action)
	}
	if escalation.ID != abuseEscalationID {
		t.Fatalf("id = %q, want the id the repository returned", escalation.ID)
	}
	if len(repo.recorded) != 1 {
		t.Fatalf("recorded %d rows, want 1", len(repo.recorded))
	}
	if repo.recorded[0].CasesInWindow != 4 {
		t.Fatalf("stored cases = %d, want 4", repo.recorded[0].CasesInWindow)
	}
}

// Two cases are a warning: recorded, but not appealable.
func TestEvaluateAndRecordStoresWarn(t *testing.T) {
	svc, repo := newAbuseService()

	escalation, err := svc.EvaluateAndRecord(context.Background(), abuseSubjectID, abuseCases(2, svc.now()))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if escalation == nil || escalation.Action != domain.RideAbuseWarn {
		t.Fatalf("escalation = %+v, want a WARN", escalation)
	}
	if len(repo.recorded) != 1 {
		t.Fatalf("recorded %d rows, want 1", len(repo.recorded))
	}
}

// Below the warn threshold nothing is written: most accounts sit here, and a row
// per uneventful account would be a queue of decisions nobody made.
func TestEvaluateAndRecordWritesNothingForNone(t *testing.T) {
	svc, repo := newAbuseService()

	escalation, err := svc.EvaluateAndRecord(context.Background(), abuseSubjectID, abuseCases(1, svc.now()))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if escalation != nil {
		t.Fatalf("escalation = %+v, want nil for a NONE decision", escalation)
	}
	if len(repo.recorded) != 0 {
		t.Fatalf("recorded %d rows, want 0", len(repo.recorded))
	}
}

// Stale cases must not count, so an account with old cases writes nothing.
func TestEvaluateAndRecordIgnoresStaleCases(t *testing.T) {
	svc, repo := newAbuseService()
	now := svc.now()
	stale := []time.Time{
		now.Add(-400 * 24 * time.Hour),
		now.Add(-300 * 24 * time.Hour),
		now.Add(-200 * 24 * time.Hour),
		now.Add(-31 * 24 * time.Hour),
	}

	escalation, err := svc.EvaluateAndRecord(context.Background(), abuseSubjectID, stale)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if escalation != nil || len(repo.recorded) != 0 {
		t.Fatalf("escalation=%+v recorded=%d, want nothing for all-stale cases", escalation, len(repo.recorded))
	}
}

// A valid appeal against a REFER_TO_REVIEW escalation is stored as SUBMITTED.
func TestSubmitAppealStoresSubmitted(t *testing.T) {
	svc, repo := newAbuseService()

	appeal, err := svc.SubmitAppeal(context.Background(), abuseSubjectID, abuseEscalationID, abuseValidReason)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if appeal.Status != domain.RideAbuseAppealSubmitted {
		t.Fatalf("status = %q, want SUBMITTED", appeal.Status)
	}
	if appeal.ID != abuseAppealID {
		t.Fatalf("id = %q", appeal.ID)
	}
	if len(repo.created) != 1 {
		t.Fatalf("created %d appeals, want 1", len(repo.created))
	}
	if repo.lastSubjectID != abuseSubjectID {
		t.Fatalf("lookup subject = %q, want the caller", repo.lastSubjectID)
	}
}

// An escalation belonging to somebody else does not resolve, so the caller
// cannot learn that it exists.
func TestSubmitAppealTreatsForeignEscalationAsNotFound(t *testing.T) {
	svc, repo := newAbuseService()

	_, err := svc.SubmitAppeal(context.Background(), abuseStrangerID, abuseEscalationID, abuseValidReason)
	if !errors.Is(err, ErrRideAbuseAppealEscalationNotFound) {
		t.Fatalf("err = %v, want ErrRideAbuseAppealEscalationNotFound", err)
	}
	if len(repo.created) != 0 {
		t.Fatalf("created %d appeals, want 0", len(repo.created))
	}
}

func TestSubmitAppealRejectsUnknownEscalation(t *testing.T) {
	svc, _ := newAbuseService()

	_, err := svc.SubmitAppeal(context.Background(), abuseSubjectID,
		"44444444-4444-4444-4444-444444444444", abuseValidReason)
	if !errors.Is(err, ErrRideAbuseAppealEscalationNotFound) {
		t.Fatalf("err = %v, want ErrRideAbuseAppealEscalationNotFound", err)
	}
}

// A WARN escalation is not appealable: nothing was taken away.
func TestSubmitAppealRefusesWarnEscalation(t *testing.T) {
	svc, repo := newAbuseService()
	repo.escalation.Action = domain.RideAbuseWarn

	_, err := svc.SubmitAppeal(context.Background(), abuseSubjectID, abuseEscalationID, abuseValidReason)
	if !errors.Is(err, domain.ErrRideAbuseAppealNotReferrable) {
		t.Fatalf("err = %v, want ErrRideAbuseAppealNotReferrable", err)
	}
	if len(repo.created) != 0 {
		t.Fatalf("created %d appeals, want 0", len(repo.created))
	}
}

// A too-short reason never reaches the database.
func TestSubmitAppealRejectsShortReason(t *testing.T) {
	svc, repo := newAbuseService()

	_, err := svc.SubmitAppeal(context.Background(), abuseSubjectID, abuseEscalationID, abuseTooShortReason)
	if !errors.Is(err, domain.ErrRideAbuseAppealReasonRequired) {
		t.Fatalf("err = %v, want ErrRideAbuseAppealReasonRequired", err)
	}
	if len(repo.created) != 0 {
		t.Fatalf("created %d appeals, want 0", len(repo.created))
	}
}

// The partial unique index refuses a second open appeal. The service turns that
// driver error into a sentinel the handler can map to 409, because a client
// cannot act on "duplicate key value violates unique constraint".
func TestSubmitAppealMapsDuplicateOpenAppealToSentinel(t *testing.T) {
	svc, repo := newAbuseService()
	repo.createErr = errors.New(`pq: duplicate key value violates unique constraint "uq_ride_abuse_appeals_open_per_escalation"`)

	_, err := svc.SubmitAppeal(context.Background(), abuseSubjectID, abuseEscalationID, abuseValidReason)
	if !errors.Is(err, ErrRideAbuseAppealAlreadyOpen) {
		t.Fatalf("err = %v, want ErrRideAbuseAppealAlreadyOpen", err)
	}
}

func TestSubmitAppealRequiresSubjectAndEscalation(t *testing.T) {
	svc, _ := newAbuseService()

	if _, err := svc.SubmitAppeal(context.Background(), " ", abuseEscalationID, abuseValidReason); !errors.Is(err, domain.ErrRideAbuseAppealInvalidInput) {
		t.Fatalf("blank subject: err = %v", err)
	}
	if _, err := svc.SubmitAppeal(context.Background(), abuseSubjectID, "  ", abuseValidReason); !errors.Is(err, domain.ErrRideAbuseAppealInvalidInput) {
		t.Fatalf("blank escalation: err = %v", err)
	}
}

// GetEscalation is subject-scoped for the same reason the appeal is.
func TestGetEscalationIsSubjectScoped(t *testing.T) {
	svc, _ := newAbuseService()

	escalation, err := svc.GetEscalation(context.Background(), abuseSubjectID, abuseEscalationID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if escalation == nil || escalation.ID != abuseEscalationID {
		t.Fatalf("escalation = %+v", escalation)
	}

	if _, err := svc.GetEscalation(context.Background(), abuseStrangerID, abuseEscalationID); !errors.Is(err, ErrRideAbuseAppealEscalationNotFound) {
		t.Fatalf("foreign lookup: err = %v, want not found", err)
	}
}
