package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"tembus/order-service/internal/domain"
)

// rideCatalogRow adalah bentuk baris katalog untuk pembacaan. Ia ada karena
// `domain.RideCatalogModel.Accessibility` bertipe []string, sedangkan lib/pq
// mengembalikan `text[]` sebagai nilai yang hanya bisa dipindai lewat tipe
// driver-aware. Memindai langsung ke []string gagal dengan
// "unsupported Scan, storing driver.Value type []uint8 into type *[]string",
// dan kegagalan itu terjadi pada SETIAP pembacaan katalog begitu kolom
// accessibility ditambahkan — bukan hanya pada baris yang punya nilai.
//
// Tipe ini sengaja tinggal di repositori: layer domain tidak boleh mengimpor
// driver database hanya untuk bentuk penyimpanan.
type rideCatalogRow struct {
	ID            uuid.UUID      `db:"id"`
	Brand         string         `db:"brand"`
	Model         string         `db:"model"`
	VehicleType   string         `db:"vehicle_type"`
	BodyType      *string        `db:"body_type"`
	EngineCC      *int           `db:"engine_cc"`
	Powertrain    string         `db:"powertrain"`
	SeatCount     *int           `db:"seat_count"`
	TierHint      *string        `db:"tier_hint"`
	Accessibility pq.StringArray `db:"accessibility"`
	Active        bool           `db:"active"`
	CreatedAt     time.Time      `db:"created_at"`
	UpdatedAt     time.Time      `db:"updated_at"`
}

func (row rideCatalogRow) toDomain() domain.RideCatalogModel {
	// Salinan eksplisit: pq.StringArray adalah alias []string, dan mengembalikan
	// slice milik baris akan membuat pemanggil berbagi memori dengan hasil query.
	accessibility := make([]string, len(row.Accessibility))
	copy(accessibility, row.Accessibility)
	return domain.RideCatalogModel{
		ID:            row.ID,
		Brand:         row.Brand,
		Model:         row.Model,
		VehicleType:   row.VehicleType,
		BodyType:      row.BodyType,
		EngineCC:      row.EngineCC,
		Powertrain:    row.Powertrain,
		SeatCount:     row.SeatCount,
		TierHint:      row.TierHint,
		Accessibility: accessibility,
		Active:        row.Active,
		CreatedAt:     row.CreatedAt,
		UpdatedAt:     row.UpdatedAt,
	}
}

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
	powertrain, seat_count, tier_hint, accessibility, active, created_at, updated_at`

// CatalogModels mengembalikan model katalog. vehicleType kosong berarti semua
// tipe; activeOnly=false dipakai layar admin yang perlu melihat model nonaktif.
func (r *PostgresRideVehicleRepo) CatalogModels(ctx context.Context, vehicleType string, activeOnly bool) ([]domain.RideCatalogModel, error) {
	query := `SELECT ` + rideCatalogColumns + `
		FROM ride_vehicle_catalog
		WHERE ($1 = '' OR vehicle_type = $1)
		  AND (NOT $2 OR active)
		ORDER BY brand, model`
	var rows []rideCatalogRow
	if err := r.replicaDB.SelectContext(ctx, &rows, query, vehicleType, activeOnly); err != nil {
		return nil, err
	}
	models := make([]domain.RideCatalogModel, len(rows))
	for i, row := range rows {
		models[i] = row.toDomain()
	}
	return models, nil
}

// AddCatalogModel menambah model baru tanpa deploy. Duplikat model ditolak
// oleh unique index dan diteruskan sebagai error agar admin melihat konflik.
func (r *PostgresRideVehicleRepo) AddCatalogModel(ctx context.Context, model domain.RideCatalogModel, actorID *uuid.UUID) (*domain.RideCatalogModel, error) {
	if err := model.Validate(); err != nil {
		return nil, err
	}
	// Ditolak di awal, bukan dibiarkan gagal di tengah transaksi: audit_logs
	// mensyaratkan actor_id, sehingga nil akan muncul sebagai pelanggaran NOT
	// NULL dari tabel lain — pesan yang tidak menjelaskan apa pun bagi pemanggil.
	if actorID == nil {
		return nil, fmt.Errorf("ride catalog change requires an actor")
	}

	tx, err := r.primaryDB.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	// Normalisasi sebelum menulis: katalog tertutup, terurut, tanpa duplikat.
	// Menyimpan nilai mentah dari klien akan membuat dua pernyataan yang sama
	// tersimpan berbeda, dan pencocokan kebutuhan penumpang menjadi rapuh.
	normalizedAccessibility, err := domain.NormalizeRideAccessibilityFeatures(model.Accessibility)
	if err != nil {
		return nil, err
	}
	if normalizedAccessibility == nil {
		normalizedAccessibility = []string{}
	}

	query := `
		INSERT INTO ride_vehicle_catalog
			(brand, model, vehicle_type, body_type, engine_cc, powertrain, seat_count, tier_hint, accessibility, active)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		RETURNING ` + rideCatalogColumns
	saved := model
	if err := tx.QueryRowxContext(ctx, query,
		strings.TrimSpace(model.Brand), strings.TrimSpace(model.Model), model.VehicleType,
		model.BodyType, model.EngineCC, model.Powertrain, model.SeatCount, model.TierHint,
		pq.Array(normalizedAccessibility), model.Active,
	).Scan(&saved.ID, &saved.Brand, &saved.Model, &saved.VehicleType, &saved.BodyType, &saved.EngineCC,
		&saved.Powertrain, &saved.SeatCount, &saved.TierHint, pq.Array(&saved.Accessibility),
		&saved.Active, &saved.CreatedAt, &saved.UpdatedAt); err != nil {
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

	// $2 is assigned to verification_status and also compared with the literal
	// 'approved' in the CASE arms. Without the casts Postgres deduces two types
	// for the same parameter (`text` versus `character varying`) and rejects the
	// statement with 42P08.
	//
	// $3 also needs an explicit cast: it is the new verified_by value, and
	// courier_vehicles.verified_by is uuid. With `ELSE NULL` in the CASE, the
	// arm's type was resolved to text and Postgres rejected it with 42804
	// ("column verified_by is of type uuid but expression is of type text").
	// Both errors happen before execution, so vehicle verification never worked.
	update := `UPDATE courier_vehicles
		SET verification_status = $2::text,
		    verified_by = CASE WHEN $2::text = 'approved' THEN $3::uuid ELSE NULL END,
		    verified_at = CASE WHEN $2::text = 'approved' THEN NOW() ELSE NULL END,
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

// DeclaredAccessibilityForCouriers mengembalikan kemampuan aksesibilitas yang
// dinyatakan katalog kendaraan untuk setiap courier, dikunci per
// `courier_profiles.id` — id space yang sama dengan kandidat dispatch dari
// FindCouriersByCapability.
//
// Satu courier bisa punya lebih dari satu baris kendaraan; kemampuannya
// digabung, karena yang dibutuhkan dispatch adalah "apakah ada kendaraan yang
// memenuhi kebutuhan ini", bukan kendaraan mana. Couriers tanpa kendaraan
// katalog tidak muncul di hasil — dan pemanggil memperlakukannya sebagai
// "tidak menyatakan apa pun", yaitu tidak memenuhi kebutuhan apa pun.
//
// Dibaca dari replika: keputusan dispatch tidak boleh bergantung pada primary,
// dan kemampuan kendaraan bukan data yang berubah di tengah satu penawaran.
func (r *PostgresRideVehicleRepo) DeclaredAccessibilityForCouriers(ctx context.Context, courierIDs []string) (map[string][]string, error) {
	out := make(map[string][]string, len(courierIDs))
	if len(courierIDs) == 0 {
		return out, nil
	}

	query := `
		SELECT cv.courier_profile_id::text AS courier_id, cat.accessibility
		FROM courier_vehicles cv
		JOIN ride_vehicle_catalog cat ON cat.id = cv.catalog_id
		WHERE cv.courier_profile_id::text = ANY($1::text[])`

	type row struct {
		CourierID     string         `db:"courier_id"`
		Accessibility pq.StringArray `db:"accessibility"`
	}
	var rows []row
	if err := r.replicaDB.SelectContext(ctx, &rows, query, pq.Array(courierIDs)); err != nil {
		return nil, err
	}

	// Digabung dan dideduplikasi: dua kendaraan yang sama-sama menyatakan
	// wheelchair_ramp bukan dua kemampuan, dan mengirimkannya dua kali akan
	// membuat pembaca yang menghitung entri salah menilai.
	seen := make(map[string]map[string]struct{}, len(rows))
	for _, r := range rows {
		if seen[r.CourierID] == nil {
			seen[r.CourierID] = make(map[string]struct{}, len(r.Accessibility))
		}
		for _, code := range r.Accessibility {
			seen[r.CourierID][code] = struct{}{}
		}
	}
	for courierID, codes := range seen {
		merged := make([]string, 0, len(codes))
		for code := range codes {
			merged = append(merged, code)
		}
		sort.Strings(merged)
		out[courierID] = merged
	}
	return out, nil
}
