package repository

import (
	"context"
	"errors"
	"fmt"
	"time"
)

const expireDuePaymentIntentsQuery = `
WITH due AS (
  SELECT id
    FROM payment_intents
   WHERE state IN ('CREATED','REQUIRES_ACTION','PROCESSING','UNKNOWN')
     AND expires_at <= $1
   ORDER BY expires_at
   LIMIT $2
   FOR UPDATE SKIP LOCKED
), expired AS (
  UPDATE payment_intents pi
     SET state = 'EXPIRED',
         version = pi.version + 1,
         updated_at = $1
    FROM due
   WHERE pi.id = due.id
  RETURNING pi.id
), events AS (
  INSERT INTO payment_intent_events
       (intent_id, event_id, source, provider_raw_status, normalized_state, occurred_at)
  SELECT id, 'system-expiry', 'reconciliation', 'EXPIRED', 'EXPIRED', $1
    FROM expired
  ON CONFLICT (intent_id, event_id) DO NOTHING
)
SELECT COUNT(*) FROM expired`

// ExpireDue moves due non-terminal intents to EXPIRED in one statement so the
// state change and its reconciliation event commit or roll back together. Rows
// are locked with SKIP LOCKED so concurrent workers and provider callbacks do
// not expire or advance the same intent twice.
func (r *PostgresPaymentIntentRepository) ExpireDue(ctx context.Context, now time.Time, limit int) (int, error) {
	if limit <= 0 {
		return 0, errors.New("payment intent expiry limit must be positive")
	}
	if now.IsZero() {
		return 0, errors.New("payment intent expiry time is required")
	}
	var expired int
	if err := r.db.QueryRowContext(ctx, expireDuePaymentIntentsQuery, now.UTC(), limit).Scan(&expired); err != nil {
		return 0, fmt.Errorf("expire due payment intents: %w", err)
	}
	return expired, nil
}
