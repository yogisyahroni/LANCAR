package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"tembus/order-service/internal/domain"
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
