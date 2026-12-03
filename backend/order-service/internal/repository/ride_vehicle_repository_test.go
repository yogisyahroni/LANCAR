package repository

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"tembus/order-service/internal/domain"
)

func newRideVehicleRepo(t *testing.T) (*PostgresRideVehicleRepo, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	sqlxDB := sqlx.NewDb(db, "sqlmock")
	return NewPostgresRideVehicleRepo(sqlxDB, sqlxDB), mock
}

func TestClassifyAndStoreDerivesServiceClassFromCatalog(t *testing.T) {
	repo, mock := newRideVehicleRepo(t)
	vehicleID, profileID, actorID, catalogID := uuid.New(), uuid.New(), uuid.New(), uuid.New()

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT cv.id, cv.courier_profile_id").
		WithArgs(vehicleID).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "courier_profile_id", "catalog_id", "verification_status",
			"service_class", "vehicle_type", "powertrain", "engine_cc", "seat_count", "tier_hint",
		}).AddRow(vehicleID, profileID, catalogID, "approved", "", "MOTOR", "ICE", 110, nil, nil))
	mock.ExpectQuery("SELECT version, service_class, vehicle_type").
		WillReturnRows(sqlmock.NewRows([]string{
			"version", "service_class", "vehicle_type", "powertrain",
			"engine_cc_min", "engine_cc_max", "seat_count_min", "seat_count_max",
			"tier_hint", "active", "created_at",
		}).AddRow(1, "RH_MOTOR_HEMAT", "MOTOR", "ICE", nil, 149, nil, nil, nil, true, time.Now()))
	mock.ExpectQuery("UPDATE courier_vehicles").
		WithArgs(vehicleID, "RH_MOTOR_HEMAT", domain.RideServiceClassSourceDerived).
		WillReturnRows(sqlmock.NewRows([]string{"service_class", "service_class_source", "verified_by", "verified_at"}).
			AddRow("RH_MOTOR_HEMAT", domain.RideServiceClassSourceDerived, nil, nil))
	mock.ExpectExec("INSERT INTO audit_logs").
		WithArgs(actorID, "ride.driver_vehicle.classified", vehicleID, sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	got, err := repo.ClassifyAndStore(context.Background(), vehicleID, actorID)
	if err != nil {
		t.Fatalf("classify and store: %v", err)
	}
	if got == nil || got.ServiceClass != "RH_MOTOR_HEMAT" || got.ServiceClassSource != domain.RideServiceClassSourceDerived {
		t.Fatalf("unexpected classification: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestClassifyAndStoreRejectsVehicleWithoutCatalogModel(t *testing.T) {
	repo, mock := newRideVehicleRepo(t)
	vehicleID, actorID := uuid.New(), uuid.New()

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT cv.id, cv.courier_profile_id").
		WithArgs(vehicleID).
		WillReturnError(sql.ErrNoRows)
	mock.ExpectRollback()

	got, err := repo.ClassifyAndStore(context.Background(), vehicleID, actorID)
	if err != nil {
		t.Fatalf("missing catalog model must not be an error: %v", err)
	}
	if got != nil {
		t.Fatalf("missing catalog model must return nil, got %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestOverrideServiceClassRejectsClassOutsideActiveRuleSet(t *testing.T) {
	repo, mock := newRideVehicleRepo(t)
	vehicleID, actorID := uuid.New(), uuid.New()

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT EXISTS").
		WithArgs("RH_CAR_GHOST").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectRollback()

	_, err := repo.OverrideServiceClass(context.Background(), vehicleID, actorID, "RH_CAR_GHOST", "salah ketik")
	if err == nil {
		t.Fatal("override to an undefined class must be rejected")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestOverrideServiceClassRequiresReason(t *testing.T) {
	repo, _ := newRideVehicleRepo(t)
	if _, err := repo.OverrideServiceClass(context.Background(), uuid.New(), uuid.New(), "RH_CAR_XL", "   "); err == nil {
		t.Fatal("override without reason must be rejected")
	}
}

func TestSetVerificationStatusStoresApprovedForVerified(t *testing.T) {
	repo, mock := newRideVehicleRepo(t)
	vehicleID, profileID, actorID := uuid.New(), uuid.New(), uuid.New()

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT id, courier_profile_id, catalog_id").
		WithArgs(vehicleID).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "courier_profile_id", "catalog_id", "service_class",
			"service_class_source", "verification_status", "verified_by", "verified_at",
		}).AddRow(vehicleID, profileID, nil, "", "", "pending", nil, nil))
	mock.ExpectQuery("UPDATE courier_vehicles").
		WithArgs(vehicleID, domain.RideVehicleVerificationApproved, actorID).
		WillReturnRows(sqlmock.NewRows([]string{"verification_status", "verified_by", "verified_at"}).
			AddRow(domain.RideVehicleVerificationApproved, actorID, nil))
	mock.ExpectExec("INSERT INTO audit_logs").
		WithArgs(actorID, "ride.driver_vehicle.verification_changed", vehicleID, sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	got, err := repo.SetVerificationStatus(context.Background(), vehicleID, actorID, "VERIFIED")
	if err != nil {
		t.Fatalf("set verification status: %v", err)
	}
	if got == nil || got.VerificationStatus != domain.RideVehicleVerificationApproved {
		t.Fatalf("VERIFIED must be stored as approved, got %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSetVerificationStatusRejectsUnknownStatus(t *testing.T) {
	repo, _ := newRideVehicleRepo(t)
	_, err := repo.SetVerificationStatus(context.Background(), uuid.New(), uuid.New(), "SOMETIMES")
	if err == nil {
		t.Fatal("unknown verification status must be rejected")
	}
}

func TestRideEligibleVehiclesFiltersApprovedVehicleAndProfile(t *testing.T) {
	repo, mock := newRideVehicleRepo(t)
	profileID, vehicleID := uuid.New(), uuid.New()

	// The matcher asserts the query itself filters both the vehicle and the
	// driver profile to approved; a missing filter would fail this expectation.
	mock.ExpectQuery("cv.verification_status = 'approved' AND cp.verification_status = 'approved'").
		WithArgs("RH_MOTOR_HEMAT", 25).
		WillReturnRows(sqlmock.NewRows([]string{"courier_profile_id", "courier_vehicle_id", "service_class"}).
			AddRow(profileID, vehicleID, "RH_MOTOR_HEMAT"))

	vehicles, err := repo.RideEligibleVehicles(context.Background(), "RH_MOTOR_HEMAT", 25)
	if err != nil {
		t.Fatalf("read eligible vehicles: %v", err)
	}
	if len(vehicles) != 1 || vehicles[0].CourierProfileID != profileID {
		t.Fatalf("unexpected eligible vehicles: %#v", vehicles)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAddCatalogModelRejectsInvalidModelBeforeTouchingDatabase(t *testing.T) {
	repo, mock := newRideVehicleRepo(t)
	_, err := repo.AddCatalogModel(context.Background(), domain.RideCatalogModel{
		Model: "BeAT", VehicleType: domain.RideVehicleMotor, Powertrain: domain.RidePowertrainICE,
	}, nil)
	if err == nil {
		t.Fatal("catalog model without brand must be rejected")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRideVehicleErrorsAreWrappedNotSwallowed(t *testing.T) {
	repo, mock := newRideVehicleRepo(t)
	vehicleID, actorID := uuid.New(), uuid.New()

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT cv.id, cv.courier_profile_id").
		WithArgs(vehicleID).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "courier_profile_id", "catalog_id", "verification_status",
			"service_class", "vehicle_type", "powertrain", "engine_cc", "seat_count", "tier_hint",
		}).AddRow(vehicleID, uuid.New(), uuid.New(), "approved", "", "CAR", "ICE", 1000, 3, "HEMAT"))
	mock.ExpectQuery("SELECT version, service_class, vehicle_type").
		WillReturnRows(sqlmock.NewRows([]string{
			"version", "service_class", "vehicle_type", "powertrain",
			"engine_cc_min", "engine_cc_max", "seat_count_min", "seat_count_max",
			"tier_hint", "active", "created_at",
		}).AddRow(1, "RH_CAR_HEMAT", "CAR", "ICE", nil, nil, 4, 5, "HEMAT", true, time.Now()))
	mock.ExpectRollback()

	_, err := repo.ClassifyAndStore(context.Background(), vehicleID, actorID)
	if !errors.Is(err, domain.ErrRideServiceClassUnmatched) {
		t.Fatalf("3-seat car must be unmatched, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
