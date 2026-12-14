package repository

import (
	"context"
	"time"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

// RH-011: ride passenger-safety monitoring support. The alert table and the
// route lookup are read/written through the same pool as tracking.
func (r *PostgresTrackingRepo) GetRideOrderRoute(ctx context.Context, orderID uuid.UUID) (pickupLat, pickupLng, dropoffLat, dropoffLng float64, status string, err error) {
	err = r.db.QueryRowxContext(ctx, `
		SELECT ST_Y(pickup_location::geometry), ST_X(pickup_location::geometry),
		       ST_Y(dropoff_location::geometry), ST_X(dropoff_location::geometry),
		       status
		FROM orders WHERE id = $1`, orderID).Scan(&pickupLat, &pickupLng, &dropoffLat, &dropoffLng, &status)
	return
}

func (r *PostgresTrackingRepo) GetRecentRideTrace(ctx context.Context, courierID uuid.UUID, since time.Time) ([]domain.RideSafetyFix, error) {
	rows, err := r.db.QueryxContext(ctx, `
		SELECT ST_Y(location::geometry) AS lat, ST_X(location::geometry) AS lng, recorded_at
		FROM courier_gps_logs
		WHERE courier_id = $1 AND recorded_at >= $2
		ORDER BY recorded_at ASC
		LIMIT 50`, courierID, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	trace := []domain.RideSafetyFix{}
	for rows.Next() {
		var f domain.RideSafetyFix
		if err := rows.Scan(&f.Latitude, &f.Longitude, &f.At); err != nil {
			return nil, err
		}
		trace = append(trace, f)
	}
	return trace, rows.Err()
}

func (r *PostgresTrackingRepo) GetLastRideSafetyAlertTimes(ctx context.Context, orderID uuid.UUID) (map[domain.RideSafetyAlertKind]time.Time, error) {
	rows, err := r.db.QueryxContext(ctx, `
		SELECT DISTINCT ON (alert_kind) alert_kind, created_at
		FROM ride_safety_alerts
		WHERE order_id = $1
		ORDER BY alert_kind, created_at DESC`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[domain.RideSafetyAlertKind]time.Time{}
	for rows.Next() {
		var kind string
		var at time.Time
		if err := rows.Scan(&kind, &at); err != nil {
			return nil, err
		}
		out[domain.RideSafetyAlertKind(kind)] = at
	}
	return out, rows.Err()
}

func (r *PostgresTrackingRepo) SaveRideSafetyAlert(ctx context.Context, orderID uuid.UUID, courierID *uuid.UUID, verdict domain.RideSafetyVerdict) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO ride_safety_alerts (order_id, courier_id, alert_kind, detail_km, detail_min, reason)
		VALUES ($1, $2, $3, NULLIF($4, 0), NULLIF($5, 0), $6)`,
		orderID, courierID, string(verdict.Alert), verdict.DetailKM, verdict.DetailMin, verdict.FireReason)
	return err
}

// GetRecentRideSafetyAlerts returns the most recent alerts for an order,
// newest first, for the customer tracking surface (RH-011). Reason text is
// capped to keep the payload small and free of free-form leakage.
func (r *PostgresTrackingRepo) GetRecentRideSafetyAlerts(ctx context.Context, orderID uuid.UUID, since time.Time, limit int) ([]domain.RideSafetyAlertRecord, error) {
	if limit <= 0 || limit > 20 {
		limit = 5
	}
	rows, err := r.db.QueryxContext(ctx, `
		SELECT alert_kind,
		       COALESCE(detail_km, 0) AS detail_km,
		       COALESCE(detail_min, 0) AS detail_min,
		       LEFT(COALESCE(reason, ''), 120) AS reason,
		       created_at
		FROM ride_safety_alerts
		WHERE order_id = $1 AND created_at >= $2
		ORDER BY created_at DESC
		LIMIT $3`, orderID, since, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.RideSafetyAlertRecord{}
	for rows.Next() {
		var rec domain.RideSafetyAlertRecord
		var kind string
		if err := rows.Scan(&kind, &rec.DetailKM, &rec.DetailMin, &rec.Reason, &rec.CreatedAt); err != nil {
			return nil, err
		}
		rec.Kind = domain.RideSafetyAlertKind(kind)
		out = append(out, rec)
	}
	return out, rows.Err()
}
