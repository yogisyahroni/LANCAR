package repository

import (
	"context"
	"fmt"
	"tembus/order-service/internal/domain"
	"time"
)

// ListTrackingPollTargets returns active aggregator shipments with a provider
// AWB. The integration gateway uses this as its durable polling queue source.
func (r *postgresRepo) ListTrackingPollTargets(ctx context.Context) ([]domain.TrackingPollTarget, error) {
	const query = `
		SELECT LOWER(TRIM(logistics_provider)), TRIM(awb_number)
		FROM orders
		WHERE NULLIF(TRIM(logistics_provider), '') IS NOT NULL
		  AND NULLIF(TRIM(awb_number), '') IS NOT NULL
		  AND status NOT IN ('delivered', 'completed', 'cancelled', 'failed', 'rejected')
		ORDER BY updated_at ASC
		LIMIT 500`

	rows, err := r.readDB.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list tracking poll targets: %w", err)
	}
	defer rows.Close()

	targets := make([]domain.TrackingPollTarget, 0)
	for rows.Next() {
		var target domain.TrackingPollTarget
		if err := rows.Scan(&target.Provider, &target.AWB); err != nil {
			return nil, fmt.Errorf("scan tracking poll target: %w", err)
		}
		targets = append(targets, target)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tracking poll targets: %w", err)
	}
	return targets, nil
}

func (r *postgresRepo) SaveEvent(ctx context.Context, e domain.OrderEvent) error {
	query := `INSERT INTO order_events (order_id, user_id, event_type, description, created_at, version, correlation_id)
			  VALUES ($1, $2, $3, $4, $5, $6, $7)`
	_, err := r.db.ExecContext(ctx, query,
		e.OrderID, e.UserID, e.Status, e.Message, time.Now(), e.Version, e.CorrelationID,
	)
	return err
}

// NextEventVersion returns the next monotonic version for the given order
// (CORE-2026-007). Callers stamp the version on the event before SaveEvent.
func (r *postgresRepo) NextEventVersion(ctx context.Context, orderID string) (uint64, error) {
	var v uint64
	err := r.db.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(version), 0) + 1 FROM order_events WHERE order_id = $1`,
		orderID,
	).Scan(&v)
	if err != nil {
		return 0, err
	}
	return v, nil
}

func (r *postgresRepo) ListEventsByUserID(ctx context.Context, userID string, since time.Time) ([]domain.OrderEvent, error) {
	query := `SELECT id, order_id, user_id, event_type, description, created_at
			  FROM order_events WHERE user_id = $1 AND created_at > $2 ORDER BY created_at ASC`

	rows, err := r.readDB.QueryContext(ctx, query, userID, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	events := []domain.OrderEvent{}
	for rows.Next() {
		var e domain.OrderEvent
		err := rows.Scan(&e.ID, &e.OrderID, &e.UserID, &e.Status, &e.Message, &e.CreatedAt)
		if err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, nil
}

func (r *postgresRepo) ListEventsByOrderID(ctx context.Context, orderID string) ([]domain.OrderEvent, error) {
	query := `SELECT id, order_id, user_id, event_type, description, created_at
			  FROM order_events WHERE order_id = $1 ORDER BY created_at ASC`

	rows, err := r.readDB.QueryContext(ctx, query, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	events := []domain.OrderEvent{}
	for rows.Next() {
		var e domain.OrderEvent
		err := rows.Scan(&e.ID, &e.OrderID, &e.UserID, &e.Status, &e.Message, &e.CreatedAt)
		if err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, nil
}
