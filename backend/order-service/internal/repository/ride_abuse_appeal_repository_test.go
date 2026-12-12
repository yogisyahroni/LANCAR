package repository

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"tembus/order-service/internal/domain"
)

// RH-017 (paket 10) scope item 2: the SQL that backs the abuse ladder.
//
// These pin the three things a refactor could silently break: that an escalation
// is written with the basis the rule used (not just a verdict), that the lookup
// is scoped to the subject inside the WHERE clause rather than compared
// afterwards, and that a new appeal can only be written as SUBMITTED — the
// column a reviewer's decision lives in must not be settable by the caller.

const (
	repoSubjectID    = "11111111-1111-1111-1111-111111111111"
	repoEscalationID = "22222222-2222-2222-2222-222222222222"
	repoAppealID     = "33333333-3333-3333-3333-333333333333"
	// The reviewer is a separate account from the subject: adjudication is a staff
	// action, and the audit column has to name who took it.
	repoReviewerID = "44444444-4444-4444-4444-444444444444"
)

func TestRecordRideAbuseEscalationStoresTheRuleBasis(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("open sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta("INSERT INTO ride_abuse_escalations")).
		WithArgs(
			repoSubjectID,
			string(domain.RideAbuseReferToReview),
			4,
			30,
			"repeated cases inside the window; queued for human review",
			domain.RideAbuseRuleVersion,
		).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(repoEscalationID))

	repo := NewRideAbuseAppealRepository(db)
	id, err := repo.RecordRideAbuseEscalation(context.Background(), domain.RideAbuseEscalation{
		SubjectID:     repoSubjectID,
		Action:        domain.RideAbuseReferToReview,
		CasesInWindow: 4,
		WindowDays:    30,
		Reason:        "repeated cases inside the window; queued for human review",
		RuleVersion:   domain.RideAbuseRuleVersion,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if id != repoEscalationID {
		t.Fatalf("id = %q, want %q", id, repoEscalationID)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

// A row must never be written without a rule version to judge its appeal
// against later, so the repository substitutes the pinned constant.
func TestRecordRideAbuseEscalationDefaultsRuleVersion(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("open sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta("INSERT INTO ride_abuse_escalations")).
		WithArgs(repoSubjectID, string(domain.RideAbuseWarn), 2, 30,
			"repeated cases inside the window; warning issued", domain.RideAbuseRuleVersion).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(repoEscalationID))

	repo := NewRideAbuseAppealRepository(db)
	if _, err := repo.RecordRideAbuseEscalation(context.Background(), domain.RideAbuseEscalation{
		SubjectID:     repoSubjectID,
		Action:        domain.RideAbuseWarn,
		CasesInWindow: 2,
		WindowDays:    30,
		Reason:        "repeated cases inside the window; warning issued",
		// RuleVersion deliberately empty.
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

// NONE is not a recordable decision: there would be nothing to appeal.
func TestRecordRideAbuseEscalationRefusesNoneWithoutTouchingTheDatabase(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("open sqlmock: %v", err)
	}
	defer db.Close()

	repo := NewRideAbuseAppealRepository(db)
	if _, err := repo.RecordRideAbuseEscalation(context.Background(), domain.RideAbuseEscalation{
		SubjectID:     repoSubjectID,
		Action:        domain.RideAbuseNone,
		CasesInWindow: 1,
		WindowDays:    30,
		Reason:        "not enough cases inside the window to act",
	}); err == nil {
		t.Fatal("expected an error for a NONE decision")
	}
	// No query was expected, so any issued query would surface here as an error.
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unexpected query issued: %v", err)
	}
}

// The read a reviewer performs, including the NULL review columns that only get
// filled once a decision lands.
func TestGetRideAbuseAppealLoadsOpenAppeal(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("open sqlmock: %v", err)
	}
	defer db.Close()

	submittedAt := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta("FROM ride_abuse_appeals")).
		WithArgs(repoAppealID).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "escalation_id", "subject_id", "reason", "status",
			"review_note", "reviewed_by", "reviewed_at", "submitted_at",
		}).AddRow(
			repoAppealID, repoEscalationID, repoSubjectID,
			"Dua dari empat kasus itu perjalanan yang sama.",
			domain.RideAbuseAppealSubmitted,
			"", "", nil, submittedAt,
		))

	repo := NewRideAbuseAppealRepository(db)
	appeal, err := repo.GetRideAbuseAppeal(context.Background(), repoAppealID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if appeal == nil {
		t.Fatal("expected an appeal")
	}
	if appeal.Status != domain.RideAbuseAppealSubmitted {
		t.Fatalf("status = %q", appeal.Status)
	}
	if appeal.ReviewedAt != nil {
		t.Fatalf("an open appeal must have no reviewed_at, got %v", appeal.ReviewedAt)
	}
}

func TestGetRideAbuseAppealReturnsNilWhenMissing(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("open sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta("FROM ride_abuse_appeals")).
		WithArgs(repoAppealID).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "escalation_id", "subject_id", "reason", "status",
			"review_note", "reviewed_by", "reviewed_at", "submitted_at",
		}))

	repo := NewRideAbuseAppealRepository(db)
	appeal, err := repo.GetRideAbuseAppeal(context.Background(), repoAppealID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if appeal != nil {
		t.Fatalf("appeal = %+v, want nil", appeal)
	}
}

// The UPDATE is guarded on the status the caller read, which is what stops two
// reviewers from both "winning".
func TestDecideRideAbuseAppealGuardsOnExpectedStatus(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("open sqlmock: %v", err)
	}
	defer db.Close()

	reviewedAt := time.Date(2026, 12, 12, 13, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta("UPDATE ride_abuse_appeals")).
		WithArgs(
			repoAppealID,
			domain.RideAbuseAppealReversed,
			"Dua kasus terbukti perjalanan yang sama.",
			repoReviewerID,
			domain.RideAbuseAppealSubmitted,
		).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "escalation_id", "subject_id", "reason", "status",
			"review_note", "reviewed_by", "reviewed_at", "submitted_at",
		}).AddRow(
			repoAppealID, repoEscalationID, repoSubjectID,
			"Dua dari empat kasus itu perjalanan yang sama.",
			domain.RideAbuseAppealReversed,
			"Dua kasus terbukti perjalanan yang sama.",
			repoReviewerID, reviewedAt, reviewedAt.Add(-time.Hour),
		))

	repo := NewRideAbuseAppealRepository(db)
	decided, err := repo.DecideRideAbuseAppeal(context.Background(), repoAppealID,
		domain.RideAbuseAppealSubmitted, domain.RideAbuseAppealReview{
			Status:     domain.RideAbuseAppealReversed,
			Note:       "Dua kasus terbukti perjalanan yang sama.",
			ReviewedBy: repoReviewerID,
		})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if decided == nil || decided.Status != domain.RideAbuseAppealReversed {
		t.Fatalf("decided = %+v", decided)
	}
	if decided.ReviewedAt == nil {
		t.Fatal("a decided appeal must carry reviewed_at")
	}
}

// No row updated means somebody else already decided: the caller must be told,
// not handed a success.
func TestDecideRideAbuseAppealReportsLostRace(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("open sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta("UPDATE ride_abuse_appeals")).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "escalation_id", "subject_id", "reason", "status",
			"review_note", "reviewed_by", "reviewed_at", "submitted_at",
		}))

	repo := NewRideAbuseAppealRepository(db)
	decided, err := repo.DecideRideAbuseAppeal(context.Background(), repoAppealID,
		domain.RideAbuseAppealSubmitted, domain.RideAbuseAppealReview{
			Status:     domain.RideAbuseAppealUpheld,
			Note:       "Kasusnya terbukti sesuai aturan.",
			ReviewedBy: repoReviewerID,
		})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if decided != nil {
		t.Fatalf("decided = %+v, want nil when the guard matched no row", decided)
	}
}

// A reviewer cannot write SUBMITTED or IN_REVIEW as a verdict.
func TestDecideRideAbuseAppealRejectsNonTerminalOutcome(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("open sqlmock: %v", err)
	}
	defer db.Close()

	repo := NewRideAbuseAppealRepository(db)
	for _, status := range []string{domain.RideAbuseAppealSubmitted, domain.RideAbuseAppealInReview} {
		if _, err := repo.DecideRideAbuseAppeal(context.Background(), repoAppealID,
			domain.RideAbuseAppealSubmitted, domain.RideAbuseAppealReview{
				Status:     status,
				Note:       "Kasusnya terbukti sesuai aturan.",
				ReviewedBy: repoReviewerID,
			}); err == nil {
			t.Fatalf("status %q was accepted as a decision", status)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unexpected query issued: %v", err)
	}
}

func TestRecordRideAbuseEscalationRejectsNonPositiveBasis(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("open sqlmock: %v", err)
	}
	defer db.Close()

	repo := NewRideAbuseAppealRepository(db)
	if _, err := repo.RecordRideAbuseEscalation(context.Background(), domain.RideAbuseEscalation{
		SubjectID:     repoSubjectID,
		Action:        domain.RideAbuseReferToReview,
		CasesInWindow: 0,
		WindowDays:    30,
	}); err == nil {
		t.Fatal("expected an error for a zero-case escalation")
	}
}

func TestGetRideAbuseEscalationIsScopedToTheSubject(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("open sqlmock: %v", err)
	}
	defer db.Close()

	decidedAt := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta("FROM ride_abuse_escalations")).
		WithArgs(repoEscalationID, repoSubjectID).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "subject_id", "action", "cases_in_window", "window_days", "reason", "rule_version", "decided_at",
		}).AddRow(
			repoEscalationID, repoSubjectID, string(domain.RideAbuseReferToReview), 4, 30,
			"repeated cases inside the window; queued for human review", domain.RideAbuseRuleVersion, decidedAt,
		))

	repo := NewRideAbuseAppealRepository(db)
	escalation, err := repo.GetRideAbuseEscalation(context.Background(), repoEscalationID, repoSubjectID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if escalation == nil {
		t.Fatal("expected an escalation")
	}
	if escalation.Action != domain.RideAbuseReferToReview {
		t.Fatalf("action = %q", escalation.Action)
	}
	if escalation.CasesInWindow != 4 || escalation.WindowDays != 30 {
		t.Fatalf("basis = %d/%d, want 4/30", escalation.CasesInWindow, escalation.WindowDays)
	}
	if !escalation.DecidedAt.Equal(decidedAt) {
		t.Fatalf("decided_at = %v", escalation.DecidedAt)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

// A row belonging to somebody else resolves to nil, not to an error: the caller
// must not be able to distinguish "not yours" from "does not exist".
func TestGetRideAbuseEscalationReturnsNilWhenScopedOut(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("open sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta("FROM ride_abuse_escalations")).
		WithArgs(repoEscalationID, "99999999-9999-9999-9999-999999999999").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "subject_id", "action", "cases_in_window", "window_days", "reason", "rule_version", "decided_at",
		}))

	repo := NewRideAbuseAppealRepository(db)
	escalation, err := repo.GetRideAbuseEscalation(context.Background(), repoEscalationID,
		"99999999-9999-9999-9999-999999999999")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if escalation != nil {
		t.Fatalf("escalation = %+v, want nil", escalation)
	}
}

func TestCreateRideAbuseAppealInsertsSubmitted(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("open sqlmock: %v", err)
	}
	defer db.Close()

	const reason = "Dua dari empat kasus itu perjalanan yang sama."
	mock.ExpectQuery(regexp.QuoteMeta("INSERT INTO ride_abuse_appeals")).
		WithArgs(repoEscalationID, repoSubjectID, reason, domain.RideAbuseAppealSubmitted).
		WillReturnRows(sqlmock.NewRows([]string{"id", "escalation_id", "subject_id", "reason", "status"}).
			AddRow(repoAppealID, repoEscalationID, repoSubjectID, reason, domain.RideAbuseAppealSubmitted))

	repo := NewRideAbuseAppealRepository(db)
	appeal, err := repo.CreateRideAbuseAppeal(context.Background(), domain.RideAbuseAppeal{
		EscalationID: repoEscalationID,
		SubjectID:    repoSubjectID,
		Reason:       reason,
		Status:       domain.RideAbuseAppealSubmitted,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if appeal.ID != repoAppealID || appeal.Status != domain.RideAbuseAppealSubmitted {
		t.Fatalf("appeal = %+v", appeal)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

// The caller may not choose the status: an appeal submitted straight into
// UPHELD or REJECTED would bypass review entirely.
func TestCreateRideAbuseAppealRefusesToSetTheStatus(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("open sqlmock: %v", err)
	}
	defer db.Close()

	repo := NewRideAbuseAppealRepository(db)
	for _, status := range []string{"IN_REVIEW", "UPHELD", "REVERSED", "REJECTED"} {
		if _, err := repo.CreateRideAbuseAppeal(context.Background(), domain.RideAbuseAppeal{
			EscalationID: repoEscalationID,
			SubjectID:    repoSubjectID,
			Reason:       "Dua dari empat kasus itu perjalanan yang sama.",
			Status:       status,
		}); err == nil {
			t.Fatalf("status %q was accepted; only SUBMITTED may be created", status)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unexpected query issued: %v", err)
	}
}
