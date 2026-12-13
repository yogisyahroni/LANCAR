package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/lib/pq"

	"tembus/order-service/internal/domain"
)

const (
	// DefaultRideAbuseAppealQueueLimit is the page the operator queue returns when
	// the caller does not ask for a size.
	DefaultRideAbuseAppealQueueLimit = 50
	// MaxRideAbuseAppealQueueLimit is the ceiling regardless of what is asked for.
	// It exists so the admin endpoint cannot be used to pull the whole table.
	MaxRideAbuseAppealQueueLimit = 200
)

// RH-017 (paket 10) scope item 2: persistence for ride abuse escalations and the
// appeals against them.
//
// Two tables, two narrow operations each, and no generic "create anything"
// helper: a generic entry point would let a caller write an arbitrary status
// into the appeal queue, which is precisely the column a reviewer's decision
// lives in.
//
// The escalation insert stores the numbers the rule actually used rather than a
// boolean "escalated", so a reviewer can re-derive the outcome from the same
// inputs instead of trusting the verdict.
type rideAbuseAppealRepository struct {
	db *sql.DB
}

// NewRideAbuseAppealRepository wires the escalation/appeal store.
func NewRideAbuseAppealRepository(db *sql.DB) domain.RideAbuseAppealRepository {
	return &rideAbuseAppealRepository{db: db}
}

// RecordRideAbuseEscalation inserts a decision the rule produced.
func (r *rideAbuseAppealRepository) RecordRideAbuseEscalation(ctx context.Context, escalation domain.RideAbuseEscalation) (string, error) {
	if escalation.SubjectID == "" {
		return "", fmt.Errorf("%w: subject is required", domain.ErrRideAbuseAppealInvalidInput)
	}
	if escalation.Action != domain.RideAbuseWarn && escalation.Action != domain.RideAbuseReferToReview {
		return "", fmt.Errorf("%w: only WARN or REFER_TO_REVIEW are recordable, got %q",
			domain.ErrRideAbuseAppealInvalidInput, escalation.Action)
	}
	if escalation.CasesInWindow <= 0 || escalation.WindowDays <= 0 {
		return "", fmt.Errorf("%w: the recorded basis must be positive",
			domain.ErrRideAbuseAppealInvalidInput)
	}

	// rule_version falls back to the pinned constant so a row can never be
	// written without a version to judge the appeal against later.
	ruleVersion := escalation.RuleVersion
	if ruleVersion == "" {
		ruleVersion = domain.RideAbuseRuleVersion
	}

	const query = `
		INSERT INTO ride_abuse_escalations
			(subject_id, action, cases_in_window, window_days, reason, rule_version)
		VALUES ($1::uuid, $2, $3, $4, $5, $6)
		RETURNING id::text`

	var id string
	err := r.db.QueryRowContext(ctx, query,
		escalation.SubjectID,
		string(escalation.Action),
		escalation.CasesInWindow,
		escalation.WindowDays,
		escalation.Reason,
		ruleVersion,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("record ride abuse escalation: %w", err)
	}
	return id, nil
}

// GetRideAbuseEscalation loads one decision, scoped to its subject.
//
// The subject is part of the WHERE clause rather than a comparison afterwards,
// so an id belonging to another account simply does not resolve. Returning
// "not found" for someone else's row avoids confirming that the row exists.
func (r *rideAbuseAppealRepository) GetRideAbuseEscalation(ctx context.Context, escalationID, subjectID string) (*domain.RideAbuseEscalation, error) {
	if escalationID == "" || subjectID == "" {
		return nil, fmt.Errorf("%w: escalation and subject are required", domain.ErrRideAbuseAppealInvalidInput)
	}

	const query = `
		SELECT id::text, subject_id::text, action, cases_in_window, window_days, reason, rule_version, decided_at
		  FROM ride_abuse_escalations
		 WHERE id = $1::uuid AND subject_id = $2::uuid`

	var escalation domain.RideAbuseEscalation
	err := r.db.QueryRowContext(ctx, query, escalationID, subjectID).Scan(
		&escalation.ID,
		&escalation.SubjectID,
		&escalation.Action,
		&escalation.CasesInWindow,
		&escalation.WindowDays,
		&escalation.Reason,
		&escalation.RuleVersion,
		&escalation.DecidedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("get ride abuse escalation: %w", err)
	}
	return &escalation, nil
}

// CreateRideAbuseAppeal inserts the appeal and returns the stored row.
//
// A duplicate open appeal is refused by the partial unique index rather than by
// a read-then-write check, which would race under concurrent submissions.
func (r *rideAbuseAppealRepository) CreateRideAbuseAppeal(ctx context.Context, appeal domain.RideAbuseAppeal) (*domain.RideAbuseAppeal, error) {
	if appeal.EscalationID == "" || appeal.SubjectID == "" {
		return nil, fmt.Errorf("%w: escalation and subject are required", domain.ErrRideAbuseAppealInvalidInput)
	}
	if appeal.Status != domain.RideAbuseAppealSubmitted {
		return nil, fmt.Errorf("%w: a new appeal must be SUBMITTED, got %q",
			domain.ErrRideAbuseAppealInvalidInput, appeal.Status)
	}

	const query = `
		INSERT INTO ride_abuse_appeals (escalation_id, subject_id, reason, status)
		VALUES ($1::uuid, $2::uuid, $3, $4)
		RETURNING id::text, escalation_id::text, subject_id::text, reason, status`

	var created domain.RideAbuseAppeal
	err := r.db.QueryRowContext(ctx, query,
		appeal.EscalationID,
		appeal.SubjectID,
		appeal.Reason,
		appeal.Status,
	).Scan(
		&created.ID,
		&created.EscalationID,
		&created.SubjectID,
		&created.Reason,
		&created.Status,
	)
	if err != nil {
		return nil, fmt.Errorf("create ride abuse appeal: %w", err)
	}
	return &created, nil
}

// GetRideAbuseAppeal loads one appeal by id.
//
// It is not subject-scoped: a reviewer is not the subject, so scoping here would
// make review impossible. Which actors may reach this is the service's rule, and
// the service only calls it on the review path.
func (r *rideAbuseAppealRepository) GetRideAbuseAppeal(ctx context.Context, appealID string) (*domain.RideAbuseAppeal, error) {
	if appealID == "" {
		return nil, fmt.Errorf("%w: appeal id is required", domain.ErrRideAbuseAppealInvalidInput)
	}

	const query = `
		SELECT id::text, escalation_id::text, subject_id::text, reason, status,
		       COALESCE(review_note, ''), COALESCE(reviewed_by::text, ''), reviewed_at, submitted_at
		  FROM ride_abuse_appeals
		 WHERE id = $1::uuid`

	var appeal domain.RideAbuseAppeal
	var reviewedAt sql.NullTime
	err := r.db.QueryRowContext(ctx, query, appealID).Scan(
		&appeal.ID,
		&appeal.EscalationID,
		&appeal.SubjectID,
		&appeal.Reason,
		&appeal.Status,
		&appeal.ReviewNote,
		&appeal.ReviewedBy,
		&reviewedAt,
		&appeal.SubmittedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("get ride abuse appeal: %w", err)
	}
	if reviewedAt.Valid {
		at := reviewedAt.Time
		appeal.ReviewedAt = &at
	}
	return &appeal, nil
}

// ListPendingRideAbuseAppeals returns the open appeals a reviewer still owes an
// answer to, oldest first.
//
// The status set comes from the domain rather than being spelled out here, so the
// queue and the adjudication rule cannot disagree about what "open" means. Oldest
// first is deliberate: the briefing sets a 72-hour target and a 7-day hard limit,
// so the appeal nearest to breaching has to be the one at the top of the list.
//
// The limit is clamped rather than rejected. A caller asking for 10 000 rows is
// not making a mistake worth an error, but it is a way to pull the whole table
// through an admin endpoint, so the repository decides the ceiling.
func (r *rideAbuseAppealRepository) ListPendingRideAbuseAppeals(ctx context.Context, limit int) ([]domain.RideAbuseAppeal, error) {
	if limit <= 0 {
		limit = DefaultRideAbuseAppealQueueLimit
	}
	if limit > MaxRideAbuseAppealQueueLimit {
		limit = MaxRideAbuseAppealQueueLimit
	}

	const query = `
		SELECT id::text, escalation_id::text, subject_id::text, reason, status,
		       COALESCE(review_note, ''), COALESCE(reviewed_by::text, ''), reviewed_at, submitted_at
		  FROM ride_abuse_appeals
		 WHERE status = ANY($1)
		 ORDER BY submitted_at ASC, id ASC
		 LIMIT $2`

	rows, err := r.db.QueryContext(ctx, query, pq.Array(domain.PendingRideAbuseAppealStatuses()), limit)
	if err != nil {
		return nil, fmt.Errorf("list pending ride abuse appeals: %w", err)
	}
	defer rows.Close()

	appeals := make([]domain.RideAbuseAppeal, 0, limit)
	for rows.Next() {
		var appeal domain.RideAbuseAppeal
		var reviewedAt sql.NullTime
		if err := rows.Scan(
			&appeal.ID,
			&appeal.EscalationID,
			&appeal.SubjectID,
			&appeal.Reason,
			&appeal.Status,
			&appeal.ReviewNote,
			&appeal.ReviewedBy,
			&reviewedAt,
			&appeal.SubmittedAt,
		); err != nil {
			return nil, fmt.Errorf("scan pending ride abuse appeal: %w", err)
		}
		if reviewedAt.Valid {
			at := reviewedAt.Time
			appeal.ReviewedAt = &at
		}
		appeals = append(appeals, appeal)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list pending ride abuse appeals: %w", err)
	}
	return appeals, nil
}

// DecideRideAbuseAppeal records a reviewer's decision.
//
// The WHERE clause pins the status the caller read, so two reviewers acting at
// the same time cannot both overwrite the outcome: the second UPDATE matches no
// row and reports a conflict instead of silently replacing the first note. That
// is why expectedStatus is a parameter rather than a read-then-write in Go.
func (r *rideAbuseAppealRepository) DecideRideAbuseAppeal(ctx context.Context, appealID, expectedStatus string, review domain.RideAbuseAppealReview) (*domain.RideAbuseAppeal, error) {
	if appealID == "" || expectedStatus == "" {
		return nil, fmt.Errorf("%w: appeal and expected status are required", domain.ErrRideAbuseAppealInvalidInput)
	}
	if review.ReviewedBy == "" {
		return nil, fmt.Errorf("%w: reviewer is required", domain.ErrRideAbuseAppealInvalidInput)
	}
	if !domain.IsTerminalRideAbuseAppealStatus(review.Status) {
		return nil, fmt.Errorf("%w: %q is not a decidable outcome",
			domain.ErrRideAbuseAppealInvalidInput, review.Status)
	}

	const query = `
		UPDATE ride_abuse_appeals
		   SET status = $2,
		       review_note = $3,
		       reviewed_by = $4::uuid,
		       reviewed_at = NOW(),
		       updated_at = NOW()
		 WHERE id = $1::uuid AND status = $5
		RETURNING id::text, escalation_id::text, subject_id::text, reason, status,
		          review_note, reviewed_by::text, reviewed_at, submitted_at`

	var appeal domain.RideAbuseAppeal
	var reviewedAt sql.NullTime
	err := r.db.QueryRowContext(ctx, query,
		appealID, review.Status, review.Note, review.ReviewedBy, expectedStatus,
	).Scan(
		&appeal.ID,
		&appeal.EscalationID,
		&appeal.SubjectID,
		&appeal.Reason,
		&appeal.Status,
		&appeal.ReviewNote,
		&appeal.ReviewedBy,
		&reviewedAt,
		&appeal.SubmittedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// The row either does not exist or is no longer in expectedStatus.
			return nil, nil
		}
		return nil, fmt.Errorf("decide ride abuse appeal: %w", err)
	}
	if reviewedAt.Valid {
		at := reviewedAt.Time
		appeal.ReviewedAt = &at
	}
	return &appeal, nil
}
