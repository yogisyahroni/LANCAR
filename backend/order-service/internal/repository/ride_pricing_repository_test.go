package repository

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"tembus/order-service/internal/domain"
)

func newRidePricingRepo(t *testing.T) (*PostgresRidePricingRepo, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return NewPostgresRidePricingRepo(sqlx.NewDb(db, "sqlmock"), sqlx.NewDb(db, "sqlmock")), mock
}

func TestCurrentPolicyReturnsLatestVersionWithRates(t *testing.T) {
	repo, mock := newRidePricingRepo(t)
	createdAt := time.Now().UTC()

	mock.ExpectQuery("SELECT version, tariff_includes_app_fee").
		WillReturnRows(sqlmock.NewRows([]string{
			"version", "tariff_includes_app_fee", "commission_floor_rate_bps",
			"commission_floor_amount_idr", "max_subsidy_per_order_idr",
			"pickup_threshold_m", "pickup_incentive_rate_per_km_idr",
			"chain_max_dropoff_to_pickup_m", "chain_max_remaining_minutes",
			"chain_reservation_ttl_seconds", "driver_insurance_cost_idr",
			"change_reason", "created_by", "created_at",
		}).AddRow(7, false, 0, 0, 0, 0, 0, 0, 0, 0, 0, nil, nil, createdAt))
	mock.ExpectQuery("SELECT vehicle_type, rate_bps FROM ride_commission_rates").
		WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"vehicle_type", "rate_bps"}).
			AddRow("MOTOR", 800).
			AddRow("CAR", 1500))

	policy, err := repo.CurrentPolicy(context.Background())
	if err != nil {
		t.Fatalf("read current policy: %v", err)
	}
	if policy == nil || policy.Version != 7 {
		t.Fatalf("unexpected policy: %#v", policy)
	}
	if policy.CommissionRateBPS(domain.RideVehicleMotor) != 800 {
		t.Fatalf("motor rate not loaded: %#v", policy.CommissionRates)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCurrentPolicyReturnsNilWhenUnconfigured(t *testing.T) {
	repo, mock := newRidePricingRepo(t)
	mock.ExpectQuery("SELECT version, tariff_includes_app_fee").
		WillReturnError(sql.ErrNoRows)

	policy, err := repo.CurrentPolicy(context.Background())
	if err != nil {
		t.Fatalf("unconfigured policy must not be an error: %v", err)
	}
	if policy != nil {
		t.Fatalf("unconfigured policy must be nil, got %#v", policy)
	}
}

func TestPublishPolicyRejectsMotorCommissionAboveCapBeforeWriting(t *testing.T) {
	repo, mock := newRidePricingRepo(t)

	_, err := repo.PublishPolicy(context.Background(), domain.RidePricingPolicy{
		CommissionRates: map[string]int{domain.RideVehicleMotor: 900, domain.RideVehicleCar: 1500},
	}, nil, "test")
	if err == nil {
		t.Fatal("motor commission above 8% must be rejected")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("validation must fail before any SQL: %v", err)
	}
}

func TestTariffBandReturnsActiveBand(t *testing.T) {
	repo, mock := newRidePricingRepo(t)
	from := time.Now().Add(-24 * time.Hour).UTC()

	mock.ExpectQuery("FROM ride_tariff_bands").
		WithArgs(domain.RideVehicleMotor, "II", sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "vehicle_type", "zone_code", "min_per_km_idr", "max_per_km_idr",
			"min_fare_first_4km_idr_min", "min_fare_first_4km_idr_max",
			"effective_from", "effective_to", "source_ref", "verified_by", "verified_at",
			"is_fixture", "created_at", "updated_at",
		}).AddRow(
			"11111111-1111-1111-1111-111111111111", "MOTOR", "II", 2550, 2800,
			10200, 11200, from, nil, nil, nil, nil, true, from, from,
		))

	band, err := repo.TariffBand(context.Background(), domain.RideVehicleMotor, "II", time.Now().UTC())
	if err != nil {
		t.Fatalf("read tariff band: %v", err)
	}
	if band == nil || band.MinPerKMIDR != 2550 || !band.IsFixture {
		t.Fatalf("unexpected band: %#v", band)
	}
}

func TestSetPromoBudgetRejectsNegativeBudgetBeforeWriting(t *testing.T) {
	repo, mock := newRidePricingRepo(t)

	if _, err := repo.SetPromoBudget(context.Background(), time.Now(), -1, nil, "test"); err == nil {
		t.Fatal("negative promo budget must be rejected")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("validation must fail before any SQL: %v", err)
	}
}

func TestRecentConfigAuditAcceptsNullPreviousConfig(t *testing.T) {
	repo, mock := newRidePricingRepo(t)
	createdAt := time.Now().UTC()
	id := uuid.New()
	newConfig := []byte(`{"version":1}`)

	mock.ExpectQuery("SELECT id, entity, action, actor_id, reason, previous_version, new_version,").
		WithArgs(20).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "entity", "action", "actor_id", "reason", "previous_version",
			"new_version", "previous_config", "new_config", "created_at",
		}).AddRow(id.String(), "policy", "seed", nil, nil, nil, int64(1), nil, newConfig, createdAt))

	audit, err := repo.RecentConfigAudit(context.Background(), 20)
	if err != nil {
		t.Fatalf("seed row with NULL previous_config must scan: %v", err)
	}
	if len(audit) != 1 {
		t.Fatalf("expected one audit row, got %d", len(audit))
	}
	if audit[0].PreviousConfig != nil {
		t.Fatalf("NULL previous_config must scan to nil, got %s", string(*audit[0].PreviousConfig))
	}
	if audit[0].NewConfig == nil || string(*audit[0].NewConfig) != string(newConfig) {
		t.Fatalf("new_config not preserved: %#v", audit[0].NewConfig)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
