package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"tembus/order-service/internal/domain"
)

type PostgresSLARepo struct {
	primaryDB *sqlx.DB
	replicaDB *sqlx.DB
}

func NewPostgresSLARepo(primaryDB *sqlx.DB, replicaDB *sqlx.DB) *PostgresSLARepo {
	return &PostgresSLARepo{
		primaryDB: primaryDB,
		replicaDB: replicaDB,
	}
}

func (r *PostgresSLARepo) GetConfig(ctx context.Context, model string, legNumber int) (*domain.SLAConfig, error) {
	query := `
		SELECT id, model, leg_number, max_minutes, warning_minutes, is_active
		FROM sla_configs
		WHERE model = $1 AND leg_number = $2 AND is_active = true
	`
	var config domain.SLAConfig
	err := r.replicaDB.GetContext(ctx, &config, query, model, legNumber)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil // No config found means no SLA enforcement
		}
		return nil, err
	}
	return &config, nil
}

func (r *PostgresSLARepo) ListActiveLegs(ctx context.Context) ([]*domain.OrderLegSLA, error) {
	// Active legs for SLA monitoring (status not in delivered, failed, cancelled)
	// And sla_deadline is not null
	query := `
		SELECT ol.id as leg_id, ol.order_id, ol.courier_id,
		       COALESCE(ol.zone_id::text, 'unknown') as zone_id,
		       o.model, ol.leg_number, ol.status, ol.sla_deadline
		FROM order_legs ol
		JOIN orders o ON ol.order_id = o.id
		WHERE ol.status NOT IN ('delivered', 'failed', 'cancelled')
		AND ol.sla_deadline IS NOT NULL
	`
	var legs []*domain.OrderLegSLA
	err := r.replicaDB.SelectContext(ctx, &legs, query)
	return legs, err
}

func (r *PostgresSLARepo) SaveSLALog(ctx context.Context, log *domain.SLALog) (bool, error) {
	// One breach row per leg: the worker rescans every minute, so a duplicate
	// insert must be a no-op rather than a new row.
	query := `
		INSERT INTO sla_logs (
			id, order_id, order_leg_id, courier_id, sla_deadline,
			breach_detected_at, breach_minutes, penalty_idr, created_at
		) VALUES (
			:id, :order_id, :order_leg_id, :courier_id, :sla_deadline,
			:breach_detected_at, :breach_minutes, :penalty_idr, :created_at
		)
		ON CONFLICT (order_leg_id) DO NOTHING
	`
	res, err := r.primaryDB.NamedExecContext(ctx, query, log)
	if err != nil {
		return false, err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *PostgresSLARepo) GetComplianceRate(ctx context.Context, zoneID string, date string) (float64, error) {
	// Compliance = share of legs completed on that date that finished at or
	// before their SLA deadline. The materialized view cannot answer this: it
	// filters on a leg status ('completed') that this system never writes.
	query := `
		SELECT COALESCE(
			AVG(CASE WHEN ol.completed_at <= ol.sla_deadline THEN 1.0 ELSE 0.0 END),
			1.0
		)
		FROM order_legs ol
		WHERE ol.status IN ('delivered', 'completed')
		  AND ol.completed_at IS NOT NULL
		  AND ol.sla_deadline IS NOT NULL
		  AND ol.completed_at::date = $1::date
		  AND ($2 = '' OR ol.zone_id::text = $2)
	`
	var rate float64
	if err := r.replicaDB.GetContext(ctx, &rate, query, date, zoneID); err != nil {
		return 0, err
	}
	return rate, nil
}

func (r *PostgresSLARepo) GetOnTimeSnapshot(ctx context.Context, since time.Time) ([]*domain.SLAOnTimeSnapshot, error) {
	// Per zone and courier over the window, so the dashboard can slice either
	// way without a second query. Cardinality is bounded by couriers who
	// completed a leg in the window.
	query := `
		SELECT COALESCE(ol.zone_id::text, 'unknown') AS zone_id,
		       COALESCE(ol.courier_id::text, 'unknown') AS courier_id,
		       COUNT(*) AS completed,
		       COUNT(*) FILTER (WHERE ol.completed_at <= ol.sla_deadline) AS on_time
		FROM order_legs ol
		WHERE ol.status IN ('delivered', 'completed')
		  AND ol.completed_at IS NOT NULL
		  AND ol.sla_deadline IS NOT NULL
		  AND ol.completed_at >= $1
		GROUP BY 1, 2
	`
	var rows []*domain.SLAOnTimeSnapshot
	err := r.replicaDB.SelectContext(ctx, &rows, query, since)
	return rows, err
}

func (r *PostgresSLARepo) GetIdleCouriers(ctx context.Context, threshold time.Time) ([]*domain.IdleCourier, error) {
	// Simplified logic for idle couriers waiting at a meeting point
	query := `
		SELECT id as leg_id, order_id, courier_id, meeting_point_id, updated_at as arrived_at
		FROM order_legs
		WHERE status = 'waiting_handover' AND updated_at < $1
	`
	var couriers []*domain.IdleCourier
	err := r.replicaDB.SelectContext(ctx, &couriers, query, threshold)
	return couriers, err
}

func (r *PostgresSLARepo) SetLegSLADeadline(ctx context.Context, legID uuid.UUID, deadline time.Time) error {
	query := `UPDATE order_legs SET sla_deadline = $1 WHERE id = $2`
	_, err := r.primaryDB.ExecContext(ctx, query, deadline, legID)
	return err
}
