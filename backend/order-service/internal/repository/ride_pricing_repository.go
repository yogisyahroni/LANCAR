package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/telemetry"
)

// PostgresRidePricingRepo — RH-001: konfigurasi tarif, komisi, dan insentif
// ride-hailing yang ber-versi. Setiap tulis membuat versi/band baru, tidak
// pernah mengubah baris yang sudah dipakai quote yang sedang berjalan.
type PostgresRidePricingRepo struct {
	primaryDB *sqlx.DB
	replicaDB *sqlx.DB
}

func NewPostgresRidePricingRepo(primaryDB, replicaDB *sqlx.DB) *PostgresRidePricingRepo {
	return &PostgresRidePricingRepo{primaryDB: primaryDB, replicaDB: replicaDB}
}

// CurrentPolicy mengembalikan versi konfigurasi tertinggi beserta rate komisi.
// Nil, nil berarti belum ada konfigurasi; pemanggil wajib menolak quote ride
// dalam kondisi itu (fail-closed), bukan memakai nilai default.
func (r *PostgresRidePricingRepo) CurrentPolicy(ctx context.Context) (*domain.RidePricingPolicy, error) {
	query := `
		SELECT version, tariff_includes_app_fee, commission_floor_rate_bps,
		       commission_floor_amount_idr, max_subsidy_per_order_idr,
		       pickup_threshold_m, pickup_incentive_rate_per_km_idr,
		       chain_max_dropoff_to_pickup_m, chain_max_remaining_minutes,
		       chain_reservation_ttl_seconds, driver_insurance_cost_idr,
		       pickup_fee_free_distance_m, pickup_fee_per_km_idr,
		       pickup_fee_max_distance_m, pickup_fee_ceiling_idr,
		       waiting_contract_block10_idr, waiting_contract_block20_idr,
		       waiting_contract_block30_idr, waiting_contract_grace_seconds,
		       change_reason, created_by, created_at
		FROM ride_pricing_policies
		ORDER BY version DESC
		LIMIT 1
	`
	var policy domain.RidePricingPolicy
	if err := r.replicaDB.GetContext(ctx, &policy, query); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	rates, err := r.commissionRates(ctx, policy.Version)
	if err != nil {
		return nil, err
	}
	policy.CommissionRates = rates
	return &policy, nil
}

func (r *PostgresRidePricingRepo) commissionRates(ctx context.Context, version int64) (map[string]int, error) {
	var rows []struct {
		VehicleType string `db:"vehicle_type"`
		RateBPS     int    `db:"rate_bps"`
	}
	query := `SELECT vehicle_type, rate_bps FROM ride_commission_rates WHERE policy_version = $1`
	if err := r.replicaDB.SelectContext(ctx, &rows, query, version); err != nil {
		return nil, err
	}
	rates := make(map[string]int, len(rows))
	for _, row := range rows {
		rates[row.VehicleType] = row.RateBPS
	}
	return rates, nil
}

// PublishPolicy menulis versi baru + rate komisi + audit dalam satu transaksi.
func (r *PostgresRidePricingRepo) PublishPolicy(ctx context.Context, policy domain.RidePricingPolicy, actorID *uuid.UUID, reason string) (*domain.RidePricingPolicy, error) {
	if err := policy.Validate(); err != nil {
		return nil, err
	}

	tx, err := r.primaryDB.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var previousVersion sql.NullInt64
	var previousConfig []byte
	prevQuery := `
		SELECT version, to_jsonb(p) FROM ride_pricing_policies p
		ORDER BY version DESC LIMIT 1
	`
	if err := tx.QueryRowxContext(ctx, prevQuery).Scan(&previousVersion, &previousConfig); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	insertQuery := `
		INSERT INTO ride_pricing_policies (
			tariff_includes_app_fee, commission_floor_rate_bps, commission_floor_amount_idr,
			max_subsidy_per_order_idr, pickup_threshold_m, pickup_incentive_rate_per_km_idr,
			chain_max_dropoff_to_pickup_m, chain_max_remaining_minutes,
			chain_reservation_ttl_seconds, driver_insurance_cost_idr,
			pickup_fee_free_distance_m, pickup_fee_per_km_idr,
			pickup_fee_max_distance_m, pickup_fee_ceiling_idr,
			waiting_contract_block10_idr, waiting_contract_block20_idr,
			waiting_contract_block30_idr, waiting_contract_grace_seconds,
			change_reason, created_by
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)
		RETURNING version, created_at
	`
	published := policy
	published.ChangeReason = &reason
	published.CreatedBy = actorID
	if err := tx.QueryRowxContext(ctx, insertQuery,
		policy.TariffIncludesAppFee, policy.CommissionFloorRateBPS, policy.CommissionFloorAmountIDR,
		policy.MaxSubsidyPerOrderIDR, policy.PickupThresholdM, policy.PickupIncentiveRatePerKMIDR,
		policy.ChainMaxDropoffToPickupM, policy.ChainMaxRemainingMinutes,
		policy.ChainReservationTTLSeconds, policy.DriverInsuranceCostIDR,
		policy.PickupFeeFreeDistanceM, policy.PickupFeePerKMIDR,
		policy.PickupFeeMaxDistanceM, policy.PickupFeeCeilingIDR,
		policy.WaitingContractBlock10IDR, policy.WaitingContractBlock20IDR,
		policy.WaitingContractBlock30IDR, policy.WaitingContractGraceSeconds,
		reason, actorID,
	).Scan(&published.Version, &published.CreatedAt); err != nil {
		return nil, err
	}

	rateQuery := `
		INSERT INTO ride_commission_rates (policy_version, vehicle_type, rate_bps)
		VALUES ($1, $2, $3)
	`
	for _, vehicleType := range []string{domain.RideVehicleMotor, domain.RideVehicleCar} {
		if _, err := tx.ExecContext(ctx, rateQuery, published.Version, vehicleType, policy.CommissionRates[vehicleType]); err != nil {
			return nil, err
		}
	}

	auditQuery := `
		INSERT INTO ride_pricing_config_audit (
			entity, action, actor_id, reason, previous_version, new_version, previous_config, new_config
		) VALUES ('policy', 'publish', $1, $2, $3, $4, $5, $6::jsonb)
	`
	var previousArg interface{}
	if previousConfig != nil {
		previousArg = string(previousConfig)
	}
	var previousVersionArg interface{}
	if previousVersion.Valid {
		previousVersionArg = previousVersion.Int64
	}
	newConfig, err := ridePricingJSONB(published)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, auditQuery, actorID, reason, previousVersionArg, published.Version, previousArg, newConfig); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &published, nil
}

// TariffBand mengembalikan band yang berlaku pada waktu tertentu. Band yang
// sudah ditutup tidak pernah dipakai lagi, sehingga quote lama tetap sah.
func (r *PostgresRidePricingRepo) TariffBand(ctx context.Context, vehicleType, zoneCode string, at time.Time) (*domain.RideTariffBand, error) {
	query := `
		SELECT id, vehicle_type, zone_code, min_per_km_idr, max_per_km_idr,
		       min_fare_first_4km_idr_min, min_fare_first_4km_idr_max,
		       effective_from, effective_to, source_ref, verified_by, verified_at,
		       is_fixture, created_at, updated_at
		FROM ride_tariff_bands
		WHERE vehicle_type = $1 AND zone_code = $2
		  AND effective_from <= $3
		  AND (effective_to IS NULL OR effective_to > $3)
		ORDER BY effective_from DESC
		LIMIT 1
	`
	var band domain.RideTariffBand
	if err := r.replicaDB.GetContext(ctx, &band, query, vehicleType, zoneCode, at); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &band, nil
}

// UpsertTariffBand menulis band pada effective_from tertentu; band lain dengan
// effective_from berbeda tetap utuh sehingga riwayat tarif tidak hilang.
func (r *PostgresRidePricingRepo) UpsertTariffBand(ctx context.Context, band domain.RideTariffBand, actorID *uuid.UUID, reason string) (*domain.RideTariffBand, error) {
	if err := band.Validate(); err != nil {
		return nil, err
	}

	tx, err := r.primaryDB.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	// The audit row is the only record of what a band used to be. Capture the
	// previous row before the upsert overwrites it, otherwise "before" is lost
	// the moment the write succeeds.
	var previousConfig []byte
	previousQuery := `
		SELECT to_jsonb(b) FROM ride_tariff_bands b
		WHERE b.vehicle_type = $1 AND b.zone_code = $2 AND b.effective_from = $3
	`
	if err := tx.QueryRowxContext(ctx, previousQuery, band.VehicleType, band.ZoneCode, band.EffectiveFrom).
		Scan(&previousConfig); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	query := `
		INSERT INTO ride_tariff_bands (
			vehicle_type, zone_code, min_per_km_idr, max_per_km_idr,
			min_fare_first_4km_idr_min, min_fare_first_4km_idr_max,
			effective_from, effective_to, source_ref, verified_by, verified_at, is_fixture
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		ON CONFLICT (vehicle_type, zone_code, effective_from) DO UPDATE SET
			min_per_km_idr = EXCLUDED.min_per_km_idr,
			max_per_km_idr = EXCLUDED.max_per_km_idr,
			min_fare_first_4km_idr_min = EXCLUDED.min_fare_first_4km_idr_min,
			min_fare_first_4km_idr_max = EXCLUDED.min_fare_first_4km_idr_max,
			effective_to = EXCLUDED.effective_to,
			source_ref = EXCLUDED.source_ref,
			verified_by = EXCLUDED.verified_by,
			verified_at = EXCLUDED.verified_at,
			is_fixture = EXCLUDED.is_fixture,
			updated_at = NOW()
		RETURNING id, created_at, updated_at
	`
	saved := band
	if err := tx.QueryRowxContext(ctx, query,
		band.VehicleType, band.ZoneCode, band.MinPerKMIDR, band.MaxPerKMIDR,
		band.MinFareFirst4KMIDRMin, band.MinFareFirst4KMIDRMax,
		band.EffectiveFrom, band.EffectiveTo, band.SourceRef, band.VerifiedBy,
		band.VerifiedAt, band.IsFixture,
	).Scan(&saved.ID, &saved.CreatedAt, &saved.UpdatedAt); err != nil {
		return nil, err
	}

	newConfig, err := ridePricingJSONB(saved)
	if err != nil {
		return nil, err
	}
	auditQuery := `
		INSERT INTO ride_pricing_config_audit (entity, action, actor_id, reason, previous_config, new_config)
		VALUES ('tariff_band', 'upsert', $1, $2, $3, $4::jsonb)
	`
	var previousArg interface{}
	if previousConfig != nil {
		previousArg = string(previousConfig)
	}
	if _, err := tx.ExecContext(ctx, auditQuery, actorID, reason, previousArg, newConfig); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &saved, nil
}

// PromoBudget mengembalikan anggaran promo satu bulan. Nil, nil berarti belum
// dianggarkan; pemanggil memperlakukannya sebagai nol, bukan tak terbatas.
func (r *PostgresRidePricingRepo) PromoBudget(ctx context.Context, month time.Time) (*domain.RidePromoBudget, error) {
	query := `
		SELECT period_month, budget_idr, used_idr, config_version, updated_at
		FROM ride_promo_budgets
		WHERE period_month = $1
	`
	var budget domain.RidePromoBudget
	if err := r.replicaDB.GetContext(ctx, &budget, query, monthOf(month)); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// No row means nothing was allocated for this month: publish a
			// zero budget so the utilization alert does not fire on a stale
			// previous-month value.
			telemetry.Default().SetPromoBudget(0, 0)
			return nil, nil
		}
		return nil, err
	}
	telemetry.Default().SetPromoBudget(budget.BudgetIDR, budget.UsedIDR)
	return &budget, nil
}

// SetPromoBudget menetapkan anggaran bulan berjalan. Menurunkan anggaran di
// bawah pemakaian yang sudah terjadi ditolak oleh CHECK database, bukan
// dipotong diam-diam.
func (r *PostgresRidePricingRepo) SetPromoBudget(ctx context.Context, month time.Time, budgetIDR int64, actorID *uuid.UUID, reason string) (*domain.RidePromoBudget, error) {
	if budgetIDR < 0 {
		return nil, fmt.Errorf("ride promo budget_idr must not be negative")
	}
	period := monthOf(month)

	tx, err := r.primaryDB.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	query := `
		INSERT INTO ride_promo_budgets (period_month, budget_idr, used_idr, config_version)
		VALUES ($1, $2, 0, (SELECT MAX(version) FROM ride_pricing_policies))
		ON CONFLICT (period_month) DO UPDATE SET
			budget_idr = EXCLUDED.budget_idr,
			config_version = EXCLUDED.config_version,
			updated_at = NOW()
		RETURNING period_month, budget_idr, used_idr, config_version, updated_at
	`
	var saved domain.RidePromoBudget
	if err := tx.QueryRowxContext(ctx, query, period, budgetIDR).Scan(
		&saved.PeriodMonth, &saved.BudgetIDR, &saved.UsedIDR, &saved.ConfigVersion, &saved.UpdatedAt,
	); err != nil {
		return nil, err
	}

	newConfig, err := ridePricingJSONB(saved)
	if err != nil {
		return nil, err
	}
	auditQuery := `
		INSERT INTO ride_pricing_config_audit (entity, action, actor_id, reason, new_config)
		VALUES ('promo_budget', 'set', $1, $2, $3::jsonb)
	`
	if _, err := tx.ExecContext(ctx, auditQuery, actorID, reason, newConfig); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	telemetry.Default().SetPromoBudget(saved.BudgetIDR, saved.UsedIDR)
	return &saved, nil
}

// ListTariffBands mengembalikan band yang berlaku pada satu waktu. Band yang
// sudah tidak berlaku tetap tersimpan untuk audit, jadi filter dilakukan di
// SQL (dan diuji lewat ApplicableTariffBands untuk jalur tanpa database).
func (r *PostgresRidePricingRepo) ListTariffBands(ctx context.Context, at time.Time) ([]domain.RideTariffBand, error) {
	query := `
		SELECT id, vehicle_type, zone_code, min_per_km_idr, max_per_km_idr,
		       min_fare_first_4km_idr_min, min_fare_first_4km_idr_max,
		       effective_from, effective_to, source_ref, verified_by, verified_at,
		       is_fixture, created_at, updated_at
		FROM ride_tariff_bands
		WHERE effective_from <= $1
		  AND (effective_to IS NULL OR effective_to > $1)
		ORDER BY vehicle_type, zone_code
	`
	bands := []domain.RideTariffBand{}
	if err := r.replicaDB.SelectContext(ctx, &bands, query, at); err != nil {
		return nil, err
	}
	return bands, nil
}

// RecentConfigAudit membaca jejak audit konfigurasi terbaru. Tabelnya
// append-only, jadi tidak ada jalur tulis di sini secara sengaja.
func (r *PostgresRidePricingRepo) RecentConfigAudit(ctx context.Context, limit int) ([]domain.RidePricingConfigAudit, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 200 {
		limit = 200
	}
	query := `
		SELECT id, entity, action, actor_id, reason, previous_version, new_version,
		       previous_config, new_config, created_at
		FROM ride_pricing_config_audit
		ORDER BY created_at DESC
		LIMIT $1
	`
	rows := []domain.RidePricingConfigAudit{}
	if err := r.replicaDB.SelectContext(ctx, &rows, query, limit); err != nil {
		return nil, err
	}
	return rows, nil
}

func monthOf(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// ridePricingJSONB serialises an audit snapshot. The audit column is jsonb, so
// the driver receives a JSON string and lets PostgreSQL validate it.
func ridePricingJSONB(v interface{}) (string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}
