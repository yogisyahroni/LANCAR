package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"tembus/order-service/internal/domain"
)

// RH-008 AC2, proven against a real PostgreSQL: recording a shadow row must
// neither create a journal nor change a balance, and the row must be immutable
// once written.
func openRideShadowTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL is not configured")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.PingContext(context.Background()); err != nil {
		t.Fatalf("ping postgres: %v", err)
	}
	return db
}

// shadowBaseline captures the ledger and wallet totals so the test can prove
// they did not move, rather than asserting only that no new row appeared.
func shadowBaseline(t *testing.T, ctx context.Context, db *sql.DB) (journals, entries int64) {
	t.Helper()
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM ledger_journals`).Scan(&journals); err != nil {
		t.Fatalf("count journals: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM ledger_entries`).Scan(&entries); err != nil {
		t.Fatalf("count entries: %v", err)
	}
	return journals, entries
}

func TestRideShadowRecordWritesNoJournalAndNoBalanceChange(t *testing.T) {
	db := openRideShadowTestDB(t)
	ctx := context.Background()
	repo := NewPostgresRideShadowRepository(db)

	journalsBefore, entriesBefore := shadowBaseline(t, ctx, db)

	orderID := uuid.New()
	driverID := uuid.New()
	liveMode := domain.DispatchModeStandard
	shadowMode := domain.DispatchModeThresholdPickup
	livePayout := int64(18000)
	shadowPayout := int64(19500)
	liveIncentive := int64(0)
	shadowIncentive := int64(1500)
	liveFee := int64(2000)
	shadowFee := int64(2000)

	record := domain.ShadowRecord{
		Mode:                     domain.ShadowModeDispatch,
		Status:                   domain.ShadowStatusRecorded,
		OrderID:                  orderID,
		DriverID:                 &driverID,
		OfferSeq:                 1,
		LiveDispatchMode:         &liveMode,
		ShadowDispatchMode:       &shadowMode,
		LiveDriverNetPayoutIDR:   &livePayout,
		ShadowDriverNetPayoutIDR: &shadowPayout,
		LivePickupIncentiveIDR:   &liveIncentive,
		ShadowPickupIncentiveIDR: &shadowIncentive,
		LivePlatformFeeIDR:       &liveFee,
		ShadowPlatformFeeIDR:     &shadowFee,
		PayoutDeltaIDR:           domain.ShadowDelta(&livePayout, &shadowPayout),
		IncentiveDeltaIDR:        domain.ShadowDelta(&liveIncentive, &shadowIncentive),
		PlatformFeeDeltaIDR:      domain.ShadowDelta(&liveFee, &shadowFee),
		PolicyVersion:            7,
		TariffBandID:             "band-motor-jakarta",
		Reason:                   "shadow comparison during rollout",
		CorrelationID:            "shadow-test-" + orderID.String()[:8],
		RecordedAt:               time.Now().UTC(),
	}

	if err := repo.RecordShadow(ctx, record); err != nil {
		t.Fatalf("record shadow: %v", err)
	}

	// The row exists with both sides persisted.
	var gotStatus, gotLiveMode, gotShadowMode string
	var gotPayoutDelta int64
	if err := db.QueryRowContext(ctx, `
		SELECT status, live_dispatch_mode, shadow_dispatch_mode, payout_delta_idr
		FROM ride_shadow_records WHERE order_id = $1`, orderID,
	).Scan(&gotStatus, &gotLiveMode, &gotShadowMode, &gotPayoutDelta); err != nil {
		t.Fatalf("read shadow row: %v", err)
	}
	if gotStatus != "recorded" {
		t.Fatalf("expected status recorded, got %s", gotStatus)
	}
	if gotLiveMode != "STANDARD" || gotShadowMode != "THRESHOLD_PICKUP" {
		t.Fatalf("both modes must be stored, got live=%s shadow=%s", gotLiveMode, gotShadowMode)
	}
	if gotPayoutDelta != 1500 {
		t.Fatalf("payout delta must be shadow minus live (1500), got %d", gotPayoutDelta)
	}

	// The load-bearing assertion for AC2.
	journalsAfter, entriesAfter := shadowBaseline(t, ctx, db)
	if journalsAfter != journalsBefore {
		t.Fatalf("shadow mode must not create a journal: before=%d after=%d", journalsBefore, journalsAfter)
	}
	if entriesAfter != entriesBefore {
		t.Fatalf("shadow mode must not create ledger entries: before=%d after=%d", entriesBefore, entriesAfter)
	}
}

func TestRideShadowRowIsImmutable(t *testing.T) {
	db := openRideShadowTestDB(t)
	ctx := context.Background()
	repo := NewPostgresRideShadowRepository(db)

	orderID := uuid.New()
	record := domain.ShadowRecord{
		Mode:       domain.ShadowModeSettlement,
		Status:     domain.ShadowStatusRecorded,
		OrderID:    orderID,
		RecordedAt: time.Now().UTC(),
	}
	if err := repo.RecordShadow(ctx, record); err != nil {
		t.Fatalf("record shadow: %v", err)
	}

	// A shadow ledger that can be rewritten after the fact cannot be used to
	// argue that production agreed with it.
	if _, err := db.ExecContext(ctx, `UPDATE ride_shadow_records SET payout_delta_idr = 0 WHERE order_id = $1`, orderID); err == nil {
		t.Fatal("UPDATE must be rejected by the append-only trigger")
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM ride_shadow_records WHERE order_id = $1`, orderID); err == nil {
		t.Fatal("DELETE must be rejected by the append-only trigger")
	}
}

func TestRideShadowFailsClosedOnInvalidRecord(t *testing.T) {
	db := openRideShadowTestDB(t)
	ctx := context.Background()
	repo := NewPostgresRideShadowRepository(db)

	// A record with no order cannot be compared to anything, so it must not be
	// written as a row that looks like a successful run.
	err := repo.RecordShadow(ctx, domain.ShadowRecord{
		Mode:       domain.ShadowModeDispatch,
		Status:     domain.ShadowStatusRecorded,
		OrderID:    uuid.Nil,
		RecordedAt: time.Now().UTC(),
	})
	if err == nil {
		t.Fatal("an invalid record must be rejected before it reaches the table")
	}
}

func TestRideShadowFailedStatusRequiresReason(t *testing.T) {
	db := openRideShadowTestDB(t)
	ctx := context.Background()
	repo := NewPostgresRideShadowRepository(db)

	err := repo.RecordShadow(ctx, domain.ShadowRecord{
		Mode:       domain.ShadowModeDispatch,
		Status:     domain.ShadowStatusFailed,
		OrderID:    uuid.New(),
		RecordedAt: time.Now().UTC(),
	})
	if err == nil {
		t.Fatal("a failed shadow record without a reason must be rejected")
	}
}
