package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"tembus/order-service/internal/domain"
)

type serviceReportRepo struct {
	db *sql.DB
}

func NewServiceReportRepository(db *sql.DB) domain.ServiceReportRepository {
	return &serviceReportRepo{db: db}
}

func (r *serviceReportRepo) CreateTambalBanReport(ctx context.Context, report *domain.TambalBanReport) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tambal ban report tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "tambal_ban_report:"+report.OrderID); err != nil {
		return fmt.Errorf("lock tambal ban report: %w", err)
	}

	var orderStatus string
	var requestedHoleCount sql.NullInt64
	if err := tx.QueryRowContext(ctx, `
		SELECT o.status,
		       CASE
		         WHEN (o.package_details->'vehicle_details'->>'requested_hole_count') ~ '^[0-9]+$'
		         THEN (o.package_details->'vehicle_details'->>'requested_hole_count')::bigint
		         ELSE NULL
		       END
		FROM orders o
		JOIN order_legs ol
		  ON ol.order_id = o.id
		 AND ol.leg_number = 1
		 AND ol.courier_id = $2
		WHERE o.id = $1
		FOR UPDATE OF o`, report.OrderID, report.CourierID).Scan(&orderStatus, &requestedHoleCount); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: courier is not the assigned tambal ban technician", domain.ErrInvalidServiceReport)
		}
		return fmt.Errorf("verify tambal ban report assignment: %w", err)
	}

	existing := tx.QueryRowContext(ctx, `
		SELECT id, created_at
		FROM tambal_ban_reports
		WHERE order_id = $1
		ORDER BY created_at ASC
		LIMIT 1`, report.OrderID)
	if err := existing.Scan(&report.ID, &report.CreatedAt); err == nil {
		return tx.Commit()
	} else if !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("check tambal ban report idempotency: %w", err)
	}

	if !domain.CanSubmitTambalBanCompletionReport(domain.OrderStatus(orderStatus)) {
		return fmt.Errorf("%w: tambal ban completion report requires final-proof stage", domain.ErrInvalidServiceReport)
	}
	if requestedHoleCount.Valid {
		requested := int(requestedHoleCount.Int64)
		report.RequestedHoleCount = &requested
		if report.CompletedHoleCount == nil || report.PricePerHoleIDR == nil {
			return fmt.Errorf("%w: jumlah lubang dikerjakan dan harga per lubang wajib diisi", domain.ErrInvalidServiceReport)
		}
		if *report.CompletedHoleCount < 1 || *report.CompletedHoleCount > requested {
			return fmt.Errorf("%w: jumlah lubang dikerjakan harus 1-%d sesuai permintaan customer", domain.ErrInvalidServiceReport, requested)
		}
		total := int64(*report.CompletedHoleCount) * *report.PricePerHoleIDR
		report.ServiceTotalIDR = &total
	}

	query := `
		INSERT INTO tambal_ban_reports 
		    (order_id, courier_id, tire_condition_before, tire_photo_before_url,
		     service_duration_minutes, requested_hole_count, completed_hole_count,
		     price_per_hole_idr, service_total_idr, materials_used, notes,
		     tire_condition_after, tire_photo_after_url, completed_at)
		VALUES ($1, (SELECT id FROM courier_profiles WHERE user_id = $2), $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		RETURNING id, created_at`
	if err := tx.QueryRowContext(ctx, query,
		report.OrderID, report.CourierID,
		report.TireConditionBefore, report.TirePhotoBeforeURL,
		report.ServiceDurationMins, report.RequestedHoleCount, report.CompletedHoleCount,
		report.PricePerHoleIDR, report.ServiceTotalIDR, report.MaterialsUsed, report.Notes,
		report.TireConditionAfter, report.TirePhotoAfterURL, report.CompletedAt,
	).Scan(&report.ID, &report.CreatedAt); err != nil {
		return err
	}

	return tx.Commit()
}

func (r *serviceReportRepo) GetTambalBanReportByOrderID(ctx context.Context, orderID string) (*domain.TambalBanReport, error) {
	query := `
		SELECT t.id, t.order_id, t.courier_id, t.tire_condition_before, t.tire_photo_before_url,
		       -- service_duration_minutes ada di KEDUA tabel yang di-join (orders
		       -- dan tambal_ban_reports), jadi tanpa kualifikasi Postgres menolaknya
		       -- dengan 42702 "column reference is ambiguous". Nilai yang dimaksud
		       -- adalah durasi pengerjaan tambal ban, yaitu milik laporan (t).
		       t.service_duration_minutes, requested_hole_count, completed_hole_count,
		       price_per_hole_idr, service_total_idr, materials_used, notes,
		       tire_condition_after, tire_photo_after_url, completed_at, t.created_at,
		       COALESCE(dsp.metadata->>'customer_note', '')
		FROM tambal_ban_reports t
		JOIN orders o ON o.id = t.order_id
		LEFT JOIN delivery_service_products dsp ON dsp.code = o.service_code
		WHERE t.order_id = $1`

	report := &domain.TambalBanReport{}
	err := r.db.QueryRowContext(ctx, query, orderID).Scan(
		&report.ID, &report.OrderID, &report.CourierID,
		&report.TireConditionBefore, &report.TirePhotoBeforeURL,
		&report.ServiceDurationMins, &report.RequestedHoleCount, &report.CompletedHoleCount,
		&report.PricePerHoleIDR, &report.ServiceTotalIDR, &report.MaterialsUsed, &report.Notes,
		&report.TireConditionAfter, &report.TirePhotoAfterURL,
		&report.CompletedAt, &report.CreatedAt, &report.CustomerNote,
	)
	if err != nil {
		return nil, err
	}
	if report.MaterialsUsed != nil {
		var items []string
		if json.Unmarshal([]byte(*report.MaterialsUsed), &items) == nil {
			report.MaterialsUsedItems = items
		}
	}
	return report, nil
}

func (r *serviceReportRepo) GetTambalBanReportForCustomer(ctx context.Context, orderID, customerID string) (*domain.TambalBanReport, error) {
	query := `
		SELECT t.id, t.order_id, t.courier_id, t.tire_condition_before, t.tire_photo_before_url,
		       t.service_duration_minutes, t.requested_hole_count, t.completed_hole_count,
		       t.price_per_hole_idr, t.service_total_idr, t.materials_used, t.notes,
		       t.tire_condition_after, t.tire_photo_after_url, t.completed_at, t.created_at,
		       COALESCE(dsp.metadata->>'customer_note', '')
		FROM tambal_ban_reports t
		JOIN orders o ON o.id = t.order_id AND o.customer_id = $2
		LEFT JOIN delivery_service_products dsp ON dsp.code = o.service_code
		WHERE t.order_id = $1 AND t.completed_at IS NOT NULL`

	report := &domain.TambalBanReport{}
	err := r.db.QueryRowContext(ctx, query, orderID, customerID).Scan(
		&report.ID, &report.OrderID, &report.CourierID,
		&report.TireConditionBefore, &report.TirePhotoBeforeURL,
		&report.ServiceDurationMins, &report.RequestedHoleCount, &report.CompletedHoleCount,
		&report.PricePerHoleIDR, &report.ServiceTotalIDR, &report.MaterialsUsed, &report.Notes,
		&report.TireConditionAfter, &report.TirePhotoAfterURL,
		&report.CompletedAt, &report.CreatedAt, &report.CustomerNote,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrForbidden
		}
		return nil, err
	}
	if report.MaterialsUsed != nil {
		var items []string
		if json.Unmarshal([]byte(*report.MaterialsUsed), &items) == nil {
			report.MaterialsUsedItems = items
		}
	}
	return report, nil
}

func (r *serviceReportRepo) CreateTowingReport(ctx context.Context, report *domain.TowingReport) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin towing report tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "towing_report:"+report.OrderID); err != nil {
		return fmt.Errorf("lock towing report: %w", err)
	}

	if err := tx.QueryRowContext(ctx, `
		SELECT ol.vehicle_id
		FROM order_legs ol
		JOIN courier_profiles cp ON cp.user_id = ol.courier_id AND cp.user_id = $2
		WHERE ol.order_id = $1
		  AND ol.leg_number = 1
		  AND ol.vehicle_id IS NOT NULL
		FOR UPDATE`, report.OrderID, report.CourierID).Scan(&report.VehicleID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("towing report vehicle binding is required: %w", domain.ErrInvalidServiceReport)
		}
		return fmt.Errorf("resolve towing report vehicle binding: %w", err)
	}

	existing := tx.QueryRowContext(ctx, `
		SELECT id, created_at
		FROM towing_reports
		WHERE order_id = $1
		ORDER BY created_at ASC
		LIMIT 1`, report.OrderID)
	if err := existing.Scan(&report.ID, &report.CreatedAt); err == nil {
		return tx.Commit()
	} else if !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("check towing report idempotency: %w", err)
	}

	var damageReportJSON []byte
	if report.DamageReport != nil {
		var err error
		damageReportJSON, err = json.Marshal(report.DamageReport)
		if err != nil {
			return fmt.Errorf("encode towing damage report: %w", err)
		}
	}

	query := `
		INSERT INTO towing_reports 
		    (order_id, courier_id, vehicle_id, vehicle_condition_before, vehicle_photo_before_url, odometer_reading,
		     loading_photo_url, loading_started_at,
		     transit_started_at, transit_ended_at,
		     unloading_photo_url, unloading_completed_at, odometer_after,
		     completion_photo_url, signature_url, damage_report, completed_at, notes)
		VALUES ($1, (SELECT id FROM courier_profiles WHERE user_id = $2), $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
		RETURNING id, created_at`
	if err := tx.QueryRowContext(ctx, query,
		report.OrderID, report.CourierID, report.VehicleID,
		report.VehicleConditionBefore, report.VehiclePhotoBeforeURL, report.OdometerReading,
		report.LoadingPhotoURL, report.LoadingStartedAt,
		report.TransitStartedAt, report.TransitEndedAt,
		report.UnloadingPhotoURL, report.UnloadingCompletedAt, report.OdometerAfter,
		report.CompletionPhotoURL, report.SignatureURL, damageReportJSON, report.CompletedAt, report.Notes,
	).Scan(&report.ID, &report.CreatedAt); err != nil {
		return err
	}

	damageAudit := map[string]any{
		"damage_report_present": report.DamageReport != nil,
	}
	if report.DamageReport != nil {
		damageAudit["severity"] = report.DamageReport.Severity
		damageAudit["safe_to_transport"] = report.DamageReport.SafeToTransport
		damageAudit["areas_count"] = len(report.DamageReport.Areas)
	}
	damageAuditJSON, err := json.Marshal(damageAudit)
	if err != nil {
		return fmt.Errorf("encode towing damage audit: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO audit_logs (actor_id, action, target_id, payload)
		VALUES ($1, 'towing.damage_report.recorded', $2, $3)`,
		report.CourierID, report.OrderID, damageAuditJSON); err != nil {
		return fmt.Errorf("audit towing damage report: %w", err)
	}
	return tx.Commit()
}

func (r *serviceReportRepo) GetTowingReportByOrderID(ctx context.Context, orderID string) (*domain.TowingReport, error) {
	query := `
		SELECT id, order_id, courier_id, vehicle_id, vehicle_condition_before, vehicle_photo_before_url, odometer_reading,
		       loading_photo_url, loading_started_at,
		       transit_started_at, transit_ended_at,
		       unloading_photo_url, unloading_completed_at, odometer_after,
		       completion_photo_url, signature_url, damage_report, completed_at, notes, created_at
		FROM towing_reports WHERE order_id = $1`

	report := &domain.TowingReport{}
	var damageReportJSON []byte
	err := r.db.QueryRowContext(ctx, query, orderID).Scan(
		&report.ID, &report.OrderID, &report.CourierID,
		&report.VehicleID,
		&report.VehicleConditionBefore, &report.VehiclePhotoBeforeURL, &report.OdometerReading,
		&report.LoadingPhotoURL, &report.LoadingStartedAt,
		&report.TransitStartedAt, &report.TransitEndedAt,
		&report.UnloadingPhotoURL, &report.UnloadingCompletedAt, &report.OdometerAfter,
		&report.CompletionPhotoURL, &report.SignatureURL, &damageReportJSON, &report.CompletedAt, &report.Notes,
		&report.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	if len(damageReportJSON) > 0 {
		report.DamageReport = &domain.TowingDamageReport{}
		if err := json.Unmarshal(damageReportJSON, report.DamageReport); err != nil {
			return nil, fmt.Errorf("decode towing damage report: %w", err)
		}
	}
	return report, nil
}
