package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

// reconciliationExceptionInput is the provider-neutral shape persisted by the
// webhook paths. intentID is nil for wallet top-up anomalies that have no
// payment intent row.
type reconciliationExceptionInput struct {
	intentID          *uuid.UUID
	provider          string
	providerReference string
	exceptionType     string
	expectedState     string
	actualState       string
	expectedAmount    *int64
	actualAmount      *int64
	currency          string
	metadata          []byte
}

// recordReconciliationException serializes dedupe on the logical exception
// (intent, provider, reference, type) and inserts once or bumps last_seen_at.
// It must run inside a transaction so the advisory lock covers the write.
func recordReconciliationException(ctx context.Context, tx *sql.Tx, in reconciliationExceptionInput) error {
	exceptionType := strings.TrimSpace(in.exceptionType)
	if exceptionType == "" {
		return errors.New("reconciliation exception type is required")
	}
	provider := strings.TrimSpace(in.provider)
	if provider == "" {
		provider = "unknown"
	}
	reference := strings.TrimSpace(in.providerReference)
	currency := strings.ToUpper(strings.TrimSpace(in.currency))
	if len(currency) != 3 {
		currency = ""
	}
	metadata := in.metadata
	if len(metadata) == 0 {
		metadata = []byte(`{}`)
	}
	var intentArg any
	intentKey := "-"
	if in.intentID != nil {
		intentArg = *in.intentID
		intentKey = in.intentID.String()
	}
	var expectedAmount, actualAmount any
	if in.expectedAmount != nil {
		expectedAmount = *in.expectedAmount
	}
	if in.actualAmount != nil {
		actualAmount = *in.actualAmount
	}
	lockKey := fmt.Sprintf("payment_exception|%s|%s|%s|%s", intentKey, provider, reference, exceptionType)
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, lockKey); err != nil {
		return fmt.Errorf("lock reconciliation exception: %w", err)
	}
	var existingID uuid.UUID
	err := tx.QueryRowContext(ctx, `
		SELECT id FROM payment_reconciliation_exceptions
		 WHERE intent_id IS NOT DISTINCT FROM $1::uuid
		   AND provider = $2
		   AND provider_reference IS NOT DISTINCT FROM NULLIF($3, '')
		   AND exception_type = $4
		   AND provider_batch_date IS NULL
		 ORDER BY first_seen_at ASC
		 LIMIT 1
		 FOR UPDATE`, intentArg, provider, reference, exceptionType).Scan(&existingID)
	if err == nil {
		_, err = tx.ExecContext(ctx, `UPDATE payment_reconciliation_exceptions SET last_seen_at=NOW(), metadata=$2::jsonb WHERE id=$1`, existingID, string(metadata))
		if err != nil {
			return fmt.Errorf("refresh reconciliation exception: %w", err)
		}
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("lookup reconciliation exception: %w", err)
	}
	if _, err = tx.ExecContext(ctx, `
		INSERT INTO payment_reconciliation_exceptions
		(intent_id, provider, provider_reference, exception_type, expected_state, actual_state,
		 expected_amount_minor, actual_amount_minor, currency, metadata)
		VALUES ($1::uuid,$2,NULLIF($3,''),$4,NULLIF($5,''),NULLIF($6,''),$7,$8,NULLIF($9,''),$10::jsonb)`,
		intentArg, provider, reference, exceptionType, strings.TrimSpace(in.expectedState), strings.TrimSpace(in.actualState),
		expectedAmount, actualAmount, currency, string(metadata)); err != nil {
		return fmt.Errorf("insert reconciliation exception: %w", err)
	}
	return nil
}
