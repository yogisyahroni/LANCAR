package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"tembus/order-service/internal/domain"
)

// PostgresRideVehicleRepo — RH-002: katalog kendaraan, aturan kelas layanan
// ber-versi, dan klasifikasi kendaraan driver. Kendaraan driver memakai tabel
// courier_vehicles yang sudah ada; repo ini hanya mengisi kolom ride yang
// nullable sehingga kendaraan kurir lama tidak berubah perilaku.
type PostgresRideVehicleRepo struct {
	primaryDB *sqlx.DB
	replicaDB *sqlx.DB
}

func NewPostgresRideVehicleRepo(primaryDB, replicaDB *sqlx.DB) *PostgresRideVehicleRepo {
	return &PostgresRideVehicleRepo{primaryDB: primaryDB, replicaDB: replicaDB}
}

const rideCatalogColumns = `id, brand, model, vehicle_type, body_type, engine_cc,
	powertrain, seat_count, tier_hint, active, created_at, updated_at`

// CatalogModels mengembalikan model katalog. vehicleType kosong berarti semua
// tipe; activeOnly=false dipakai layar admin yang perlu melihat model nonaktif.
func (r *PostgresRideVehicleRepo) CatalogModels(ctx context.Context, vehicleType string, activeOnly bool) ([]domain.RideCatalogModel, error) {
	query := `SELECT ` + rideCatalogColumns + `
		FROM ride_vehicle_catalog
		WHERE ($1 = '' OR vehicle_type = $1)
		  AND (NOT $2 OR active)
		ORDER BY brand, model`
	var models []domain.RideCatalogModel
	if err := r.replicaDB.SelectContext(ctx, &models, query, vehicleType, activeOnly); err != nil {
		return nil, err
	}
	return models, nil
}

// AddCatalogModel menambah model baru tanpa deploy. Duplikat model ditolak
// oleh unique index dan diteruskan sebagai error agar admin melihat konflik.
func (r *PostgresRideVehicleRepo) AddCatalogModel(ctx context.Context, model domain.RideCatalogModel, actorID *uuid.UUID) (*domain.RideCatalogModel, error) {
	if err := model.Validate(); err != nil {
		return nil, err
	}

	tx, err := r.primaryDB.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	query := `
		INSERT INTO ride_vehicle_catalog
			(brand, model, vehicle_type, body_type, engine_cc, powertrain, seat_count, tier_hint, active)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		RETURNING ` + rideCatalogColumns
	saved := model
	if err := tx.QueryRowxContext(ctx, query,
		strings.TrimSpace(model.Brand), strings.TrimSpace(model.Model), model.VehicleType,
		model.BodyType, model.EngineCC, model.Powertrain, model.SeatCount, model.TierHint, model.Active,
	).Scan(&saved.ID, &saved.Brand, &saved.Model, &saved.VehicleType, &saved.BodyType, &saved.EngineCC,
		&saved.Powertrain, &saved.SeatCount, &saved.TierHint, &saved.Active, &saved.CreatedAt, &saved.UpdatedAt); err != nil {
		return nil, err
	}

	payload, err := json.Marshal(saved)
	if err != nil {
		return nil, err
	}
	auditQuery := `INSERT INTO audit_logs(actor_id, action, target_id, payload)
		VALUES ($1, 'ride.vehicle_catalog.created', $2, $3)`
	var actor interface{}
	if actorID != nil {
		actor = *actorID
	}
	if _, err := tx.ExecContext(ctx, auditQuery, actor, saved.ID, string(payload)); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &saved, nil
}

// CurrentServiceClassRules membaca versi aturan aktif tertinggi. Versi yang
// lebih tinggi selalu menggantikan versi lama secara utuh.
func (r *PostgresRideVehicleRepo) CurrentServiceClassRules(ctx context.Context) ([]domain.RideServiceClassRule, error) {
	query := `
		SELECT version, service_class, vehicle_type, powertrain,
		       engine_cc_min, engine_cc_max, seat_count_min, seat_count_max,
		       tier_hint, position_pct, active, created_at
		FROM ride_service_class_rules
		WHERE version = (SELECT MAX(version) FROM ride_service_class_rules WHERE active)
		  AND active
		ORDER BY service_class`
	var rules []domain.RideServiceClassRule
	if err := r.replicaDB.SelectContext(ctx, &rules, query); err != nil {
		return nil, err
	}
	return rules, nil
}

// ClassifyAndStore menghitung kelas layanan dari atribut model katalog lalu
// menyimpannya sebagai DERIVED. Kendaraan tanpa model katalog tidak pernah
// diklasifikasi, sehingga tidak bisa masuk kandidat dispatch ride.
func (r *PostgresRideVehicleRepo) ClassifyAndStore(ctx context.Context, courierVehicleID, actorID uuid.UUID) (*domain.RideVehicleClassification, error) {
	tx, err := r.primaryDB.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var before domain.RideVehicleClassification
	var attrs domain.RideVehicleAttributes
	query := `
		SELECT cv.id, cv.courier_profile_id, cv.catalog_id, cv.verification_status,
		       COALESCE(cv.service_class, ''), c.vehicle_type, c.powertrain,
		       c.engine_cc, c.seat_count, c.tier_hint
		FROM courier_vehicles cv
		JOIN ride_vehicle_catalog c ON c.id = cv.catalog_id
		WHERE cv.id = $1`
	err = tx.QueryRowxContext(ctx, query, courierVehicleID).Scan(
		&before.CourierVehicleID, &before.CourierProfileID, &before.CatalogID,
		&before.VerificationStatus, &before.ServiceClass, &attrs.VehicleType,
		&attrs.Powertrain, &attrs.EngineCC, &attrs.SeatCount, &attrs.TierHint,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	rules, err := rideServiceClassRulesTx(ctx, tx)
	if err != nil {
		return nil, err
	}
	serviceClass, err := domain.ClassifyVehicle(attrs, rules)
	if err != nil {
		return nil, err
	}

	update := `UPDATE courier_vehicles
		SET service_class = $2, service_class_source = $3, updated_at = NOW()
		WHERE id = $1
		RETURNING service_class, service_class_source, verified_by, verified_at`
	after := before
	if err := tx.QueryRowxContext(ctx, update, courierVehicleID, serviceClass,
		domain.RideServiceClassSourceDerived).Scan(
		&after.ServiceClass, &after.ServiceClassSource, &after.VerifiedBy, &after.VerifiedAt,
	); err != nil {
		return nil, err
	}

	if err := insertRideVehicleClassAudit(ctx, tx, actorID, "ride.driver_vehicle.classified", before, after); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &after, nil
}

// OverrideServiceClass menetapkan kelas secara manual. Kelas tujuan harus ada
// di versi aturan aktif supaya salah ketik tidak menciptakan kelas hantu.
func (r *PostgresRideVehicleRepo) OverrideServiceClass(ctx context.Context, courierVehicleID, actorID uuid.UUID, serviceClass, reason string) (*domain.RideVehicleClassification, error) {
	serviceClass = strings.TrimSpace(serviceClass)
	if serviceClass == "" {
		return nil, fmt.Errorf("ride service_class is required")
	}
	if strings.TrimSpace(reason) == "" {
		return nil, fmt.Errorf("ride service_class override requires a reason")
	}

	tx, err := r.primaryDB.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var known bool
	exists := `SELECT EXISTS (
		SELECT 1 FROM ride_service_class_rules
		WHERE version = (SELECT MAX(version) FROM ride_service_class_rules WHERE active)
		  AND active AND service_class = $1)`
	if err := tx.QueryRowxContext(ctx, exists, serviceClass).Scan(&known); err != nil {
		return nil, err
	}
	if !known {
		return nil, fmt.Errorf("ride service_class %q is not defined in the active rule set", serviceClass)
	}

	before, err := rideVehicleClassificationTx(ctx, tx, courierVehicleID)
	if err != nil {
		return nil, err
	}
	if before == nil {
		return nil, nil
	}

	update := `UPDATE courier_vehicles
		SET service_class = $2, service_class_source = $3, updated_at = NOW()
		WHERE id = $1
		RETURNING service_class, service_class_source, verified_by, verified_at`
	after := *before
	if err := tx.QueryRowxContext(ctx, update, courierVehicleID, serviceClass,
		domain.RideServiceClassSourceAdminOverride).Scan(
		&after.ServiceClass, &after.ServiceClassSource, &after.VerifiedBy, &after.VerifiedAt,
	); err != nil {
		return nil, err
	}

	if err := insertRideVehicleClassAudit(ctx, tx, actorID, "ride.driver_vehicle.class_changed", *before, after); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &after, nil
}

// SetVerificationStatus menyimpan status verifikasi kendaraan. RH-002 menyebut
// VERIFIED; nilai tersimpan tetap approved agar konsisten dengan tabel kurir.
func (r *PostgresRideVehicleRepo) SetVerificationStatus(ctx context.Context, courierVehicleID, actorID uuid.UUID, status string) (*domain.RideVehicleClassification, error) {
	normalized, ok := domain.NormalizeRideVerificationStatus(status)
	if !ok {
		return nil, fmt.Errorf("ride verification status %q is not supported", status)
	}

	tx, err := r.primaryDB.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	before, err := rideVehicleClassificationTx(ctx, tx, courierVehicleID)
	if err != nil {
		return nil, err
	}
	if before == nil {
		return nil, nil
	}

	update := `UPDATE courier_vehicles
		SET verification_status = $2,
		    verified_by = CASE WHEN $2 = 'approved' THEN $3 ELSE NULL END,
		    verified_at = CASE WHEN $2 = 'approved' THEN NOW() ELSE NULL END,
		    updated_at = NOW()
		WHERE id = $1
		RETURNING verification_status, verified_by, verified_at`
	after := *before
	after.VerificationStatus = normalized
	if err := tx.QueryRowxContext(ctx, update, courierVehicleID, normalized, actorID).Scan(
		&after.VerificationStatus, &after.VerifiedBy, &after.VerifiedAt,
	); err != nil {
		return nil, err
	}

	if err := insertRideVehicleClassAudit(ctx, tx, actorID, "ride.driver_vehicle.verification_changed", *before, after); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &after, nil
}

// RideEligibleVehicles mengembalikan kendaraan yang boleh menerima order ride
// untuk satu kelas: punya model katalog, kelas cocok, kendaraan dan profil
// driver sama-sama approved.
func (r *PostgresRideVehicleRepo) RideEligibleVehicles(ctx context.Context, serviceClass string, limit int) ([]domain.RideEligibleVehicle, error) {
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	query := `
		SELECT cv.courier_profile_id, cv.id AS courier_vehicle_id, cv.service_class
		FROM courier_vehicles cv
		JOIN courier_profiles cp ON cp.id = cv.courier_profile_id
		WHERE cv.catalog_id IS NOT NULL
		  AND cv.service_class = $1
		  AND cv.verification_status = 'approved'
		  AND cp.verification_status = 'approved'
		ORDER BY cv.updated_at DESC
		LIMIT $2`
	var vehicles []domain.RideEligibleVehicle
	if err := r.replicaDB.SelectContext(ctx, &vehicles, query, serviceClass, limit); err != nil {
		return nil, err
	}
	return vehicles, nil
}

func rideServiceClassRulesTx(ctx context.Context, tx *sqlx.Tx) ([]domain.RideServiceClassRule, error) {
	query := `
		SELECT version, service_class, vehicle_type, powertrain,
		       engine_cc_min, engine_cc_max, seat_count_min, seat_count_max,
		       tier_hint, position_pct, active, created_at
		FROM ride_service_class_rules
		WHERE version = (SELECT MAX(version) FROM ride_service_class_rules WHERE active)
		  AND active
		ORDER BY service_class`
	var rules []domain.RideServiceClassRule
	if err := tx.SelectContext(ctx, &rules, query); err != nil {
		return nil, err
	}
	return rules, nil
}

func rideVehicleClassificationTx(ctx context.Context, tx *sqlx.Tx, courierVehicleID uuid.UUID) (*domain.RideVehicleClassification, error) {
	query := `
		SELECT id, courier_profile_id, catalog_id, COALESCE(service_class, ''),
		       COALESCE(service_class_source, ''), verification_status, verified_by, verified_at
		FROM courier_vehicles
		WHERE id = $1`
	var vehicle domain.RideVehicleClassification
	err := tx.QueryRowxContext(ctx, query, courierVehicleID).Scan(
		&vehicle.CourierVehicleID, &vehicle.CourierProfileID, &vehicle.CatalogID,
		&vehicle.ServiceClass, &vehicle.ServiceClassSource, &vehicle.VerificationStatus,
		&vehicle.VerifiedBy, &vehicle.VerifiedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &vehicle, nil
}

func insertRideVehicleClassAudit(ctx context.Context, tx *sqlx.Tx, actorID uuid.UUID, action string, before, after domain.RideVehicleClassification) error {
	payload, err := json.Marshal(map[string]interface{}{
		"before": before,
		"after":  after,
	})
	if err != nil {
		return err
	}
	query := `INSERT INTO audit_logs(actor_id, action, target_id, payload) VALUES ($1,$2,$3,$4)`
	_, err = tx.ExecContext(ctx, query, actorID, action, before.CourierVehicleID, string(payload))
	return err
}
