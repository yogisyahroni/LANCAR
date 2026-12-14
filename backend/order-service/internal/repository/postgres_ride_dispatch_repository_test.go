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

func newRideDispatchRepo(t *testing.T) (*PostgresRideDispatchRepo, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return NewPostgresRideDispatchRepo(sqlx.NewDb(db, "sqlmock"), sqlx.NewDb(db, "sqlmock")), mock
}

var rideOfferSnapshotRowColumns = []string{
	"id", "order_id", "driver_id", "offer_seq", "dispatch_mode", "distance_basis",
	"pickup_distance_m", "fare_amount_idr", "commission_rate_bps",
	"commission_floor_amount_idr", "max_subsidy_per_order_idr",
	"pickup_incentive_amount_idr", "incentive_from_commission_idr",
	"incentive_from_promo_idr", "incentive_unfunded_idr", "funding_source",
	"platform_commission_amount_idr", "driver_net_payout_idr",
	"pricing_policy_version", "tariff_band_id", "status", "reservation_expires_at",
	"release_reason", "offered_at", "finalized_at", "released_at", "created_at",
	"active_trip_remaining_minutes", "incentive_held_idr",
	"pickup_fee_idr", "pickup_fee_policy_version",
}

func rideOfferSnapshotFixtureRow() *sqlmock.Rows {
	offeredAt := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	return sqlmock.NewRows(rideOfferSnapshotRowColumns).AddRow(
		uuid.New(), uuid.New(), uuid.New(), 1, "STANDARD", "live_gps_at_offer",
		3200, 30000, 800, 1200, 5000, 1500, 1200, 300, 0, "MIXED",
		1200, 29100, 3, nil, "offered", nil, nil, offeredAt, nil, nil, offeredAt, 0, 0, 5000, 3,
	)
}

func validRideOfferSnapshot() domain.RideOfferSnapshot {
	return domain.RideOfferSnapshot{
		OrderID:                    uuid.New(),
		DriverID:                   uuid.New(),
		OfferSeq:                   1,
		DispatchMode:               domain.DispatchModeStandard,
		DistanceBasis:              domain.DispatchDistanceLiveGPSAtOffer,
		PickupDistanceM:            3200,
		FareIDR:                    30000,
		CommissionRateBPS:          800,
		CommissionFloorIDR:         1200,
		MaxSubsidyIDR:              5000,
		PickupIncentiveIDR:         1500,
		IncentiveFromCommissionIDR: 1200,
		IncentiveFromPromoIDR:      300,
		FundingSource:              domain.RideFundingMixed,
		PlatformCommissionIDR:      1200,
		DriverNetPayoutIDR:         29100,
		PricingPolicyVersion:       3,
		PickupFeeIDR:               5000,
		PickupFeePolicyVersion:     3,
		Status:                     domain.RideOfferStatusOffered,
		OfferedAt:                  time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC),
	}
}

func TestCreateOfferSnapshotPersistsAndScansRow(t *testing.T) {
	repo, mock := newRideDispatchRepo(t)
	snapshot := validRideOfferSnapshot()

	mock.ExpectQuery("INSERT INTO driver_offer_snapshots").
		WithArgs(
			snapshot.OrderID, snapshot.DriverID, snapshot.OfferSeq, snapshot.DispatchMode,
			snapshot.DistanceBasis, snapshot.PickupDistanceM, snapshot.FareIDR,
			snapshot.CommissionRateBPS, snapshot.CommissionFloorIDR, snapshot.MaxSubsidyIDR,
			snapshot.PickupIncentiveIDR, snapshot.IncentiveFromCommissionIDR,
			snapshot.IncentiveFromPromoIDR, snapshot.IncentiveUnfundedIDR,
			snapshot.FundingSource, snapshot.PlatformCommissionIDR, snapshot.DriverNetPayoutIDR,
			snapshot.PricingPolicyVersion, snapshot.TariffBandID, snapshot.Status,
			snapshot.ReservationExpiresAt, snapshot.OfferedAt, snapshot.ActiveTripRemainingMinutes,
			snapshot.IncentiveHeldIDR, snapshot.PickupFeeIDR, snapshot.PickupFeePolicyVersion,
		).
		WillReturnRows(rideOfferSnapshotFixtureRow())

	saved, err := repo.CreateOfferSnapshot(context.Background(), snapshot)
	if err != nil {
		t.Fatalf("create offer snapshot: %v", err)
	}
	if saved == nil || saved.DriverNetPayoutIDR != 29100 || saved.PlatformCommissionIDR != 1200 {
		t.Fatalf("unexpected snapshot: %#v", saved)
	}
	if saved.IncentiveFromPromoIDR != 300 {
		t.Fatalf("promo leg not scanned: %#v", saved)
	}
	if saved.PickupFeeIDR != 5000 || saved.PickupFeePolicyVersion != 3 {
		t.Fatalf("pickup fee columns not scanned: %#v", saved)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCreateOfferSnapshotRejectsInvalidSnapshotBeforeWriting(t *testing.T) {
	repo, mock := newRideDispatchRepo(t)
	bad := validRideOfferSnapshot()
	bad.DriverNetPayoutIDR = 30000 // must be fare - commission + promo

	if _, err := repo.CreateOfferSnapshot(context.Background(), bad); err == nil {
		t.Fatal("expected invalid snapshot to be rejected")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("invalid snapshot must not reach the database: %v", err)
	}
}

func TestFinalizeOfferSnapshotReturnsNilWhenNothingLive(t *testing.T) {
	repo, mock := newRideDispatchRepo(t)
	mock.ExpectQuery("UPDATE driver_offer_snapshots").
		WillReturnError(sql.ErrNoRows)

	saved, err := repo.FinalizeOfferSnapshot(context.Background(), uuid.New(), uuid.New(), time.Now().UTC())
	if err != nil {
		t.Fatalf("missing live offer must not be an error: %v", err)
	}
	if saved != nil {
		t.Fatalf("expected nil snapshot, got %#v", saved)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestFinalizeOfferSnapshotReturnsFinalizedRow(t *testing.T) {
	repo, mock := newRideDispatchRepo(t)
	mock.ExpectQuery("UPDATE driver_offer_snapshots").
		WillReturnRows(rideOfferSnapshotFixtureRow())

	saved, err := repo.FinalizeOfferSnapshot(context.Background(), uuid.New(), uuid.New(), time.Now().UTC())
	if err != nil {
		t.Fatalf("finalize offer snapshot: %v", err)
	}
	if saved == nil || saved.OfferSeq != 1 {
		t.Fatalf("unexpected finalized snapshot: %#v", saved)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestReleaseOfferSnapshotTreatsMissingAsNoOp(t *testing.T) {
	repo, mock := newRideDispatchRepo(t)
	mock.ExpectExec("UPDATE driver_offer_snapshots").
		WillReturnResult(sqlmock.NewResult(0, 0))

	if err := repo.ReleaseOfferSnapshot(context.Background(), uuid.New(), uuid.New(), "driver_declined", time.Now().UTC()); err != nil {
		t.Fatalf("releasing an already-released offer must be a no-op: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestActiveOfferSnapshotReturnsNilWhenAbsent(t *testing.T) {
	repo, mock := newRideDispatchRepo(t)
	mock.ExpectQuery("FROM driver_offer_snapshots").
		WillReturnError(sql.ErrNoRows)

	saved, err := repo.ActiveOfferSnapshot(context.Background(), uuid.New())
	if err != nil {
		t.Fatalf("absent offer must not be an error: %v", err)
	}
	if saved != nil {
		t.Fatalf("expected nil snapshot, got %#v", saved)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestActiveOfferSnapshotReturnsLiveRow(t *testing.T) {
	repo, mock := newRideDispatchRepo(t)
	mock.ExpectQuery("FROM driver_offer_snapshots").
		WillReturnRows(rideOfferSnapshotFixtureRow())

	saved, err := repo.ActiveOfferSnapshot(context.Background(), uuid.New())
	if err != nil {
		t.Fatalf("read active offer snapshot: %v", err)
	}
	if saved == nil || saved.Status != domain.RideOfferStatusOffered {
		t.Fatalf("unexpected snapshot: %#v", saved)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestReleaseChainedReservationsForDriverReleasesOtherOrders(t *testing.T) {
	repo, mock := newRideDispatchRepo(t)
	driverID := uuid.New()
	exceptOrderID := uuid.New()
	releasedAt := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)

	mock.ExpectExec("UPDATE driver_offer_snapshots").
		WithArgs(driverID, exceptOrderID, "driver_accepted_other_order", releasedAt).
		WillReturnResult(sqlmock.NewResult(0, 1))

	released, err := repo.ReleaseChainedReservationsForDriver(context.Background(), driverID, exceptOrderID, "driver_accepted_other_order", releasedAt)
	if err != nil {
		t.Fatalf("release chained reservations: %v", err)
	}
	if released != 1 {
		t.Fatalf("expected 1 released reservation, got %d", released)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestExpireReservationsReportsAffectedRows(t *testing.T) {
	repo, mock := newRideDispatchRepo(t)
	mock.ExpectExec("UPDATE driver_offer_snapshots").
		WillReturnResult(sqlmock.NewResult(0, 2))

	expired, err := repo.ExpireReservations(context.Background(), time.Now().UTC())
	if err != nil {
		t.Fatalf("expire reservations: %v", err)
	}
	if expired != 2 {
		t.Fatalf("expected 2 expired reservations, got %d", expired)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
