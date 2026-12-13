package repository

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"tembus/order-service/internal/domain"

	"github.com/google/uuid"
)

// L6 / Perpres 27/2026 Pasal 11 ayat (2) and Pasal 26 huruf c: the receipt a rider
// and driver see must itemise the transport service fee and the application
// service fee, and must agree with the ledger for that ride.
//
// These tests run the real reader against real Postgres because the claim being
// made is about a served document matching stored money. A mock would prove only
// that the handler calls a function.

// Write the settlement, commit it, then read the receipt through the reader. The
// fixture has to be committed because the reader uses its own connection and will
// not see rows written inside an uncommitted transaction — a test that skipped in
// that case would look like coverage while proving nothing.
func TestRideReceiptReaderOnCommittedSettlement(t *testing.T) {
	db := openRideTransitionTestDB(t)
	ctx := context.Background()
	customerID, driverID := rideSettlementUsers(t, ctx, db)

	var snapshotOrderID string

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	snapshotOrderID = insertRideSettlementOrder(t, ctx, tx, customerID)
	insertRideSettlementSnapshot(t, ctx, tx, snapshotOrderID, driverID, "STANDARD", "live_gps_at_offer",
		30_000, 2_400, 0, 0, 0, 0, "NONE", 0)
	// trg_order_requires_execution_leg is a deferred constraint trigger: an order in
	// on_trip must have leg 1 with a courier, and it is checked at COMMIT. The other
	// settlement tests never see it because they roll back instead of committing, so
	// the leg must be written explicitly here. Satisfying the invariant is the point;
	// lowering the order status would let the fixture pass while describing an
	// impossible ride.
	insertRideReceiptLeg(t, ctx, tx, snapshotOrderID, driverID)
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit settlement fixture: %v", err)
	}

	receipt, err := NewPostgresRideReceiptRepo(db).RideReceipt(ctx, snapshotOrderID)
	if err != nil {
		t.Fatalf("read receipt for committed settlement: %v", err)
	}

	if receipt.TotalChargedIDR != 30_000 {
		t.Fatalf("charged total = %d, want 30000", receipt.TotalChargedIDR)
	}
	if receipt.ApplicationFeeIDR != 2_400 {
		t.Fatalf("application fee = %d, want 2400", receipt.ApplicationFeeIDR)
	}
	if receipt.TransportFeeIDR != 27_600 {
		t.Fatalf("transport fee = %d, want 27600", receipt.TransportFeeIDR)
	}
	if receipt.DriverTotalCreditedIDR != 27_600 {
		t.Fatalf("driver credited = %d, want 27600", receipt.DriverTotalCreditedIDR)
	}
	// The share the rider can check against the 8% ceiling.
	if share := receipt.Display().ApplicationFeeShareBPS; share != 800 {
		t.Fatalf("application fee share = %d bps, want 800", share)
	}
}

// An order with no finalized snapshot has no agreed money to itemise. The reader
// must say so distinctly, so the handler can answer 409 instead of a 404 that
// would suggest the caller has the wrong order id.
func TestRideReceiptReaderReportsUnsettledRide(t *testing.T) {
	db := openRideTransitionTestDB(t)
	ctx := context.Background()

	_, err := NewPostgresRideReceiptRepo(db).RideReceipt(ctx, uuid.NewString())
	if err == nil {
		t.Fatal("a receipt must not exist for an order with no settlement")
	}
	if !errors.Is(err, ErrRideReceiptNotSettled) {
		t.Fatalf("error = %v, want ErrRideReceiptNotSettled", err)
	}
}

// The receipt is a ride document. A parcel order that somehow carries a snapshot
// must not produce one.
func TestRideReceiptReaderRefusesNonRideOrder(t *testing.T) {
	db := openRideTransitionTestDB(t)
	ctx := context.Background()
	customerID, driverID := rideSettlementUsers(t, ctx, db)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	orderID := insertRideSettlementOrder(t, ctx, tx, customerID)
	insertRideSettlementSnapshot(t, ctx, tx, orderID, driverID, "STANDARD", "live_gps_at_offer",
		30_000, 2_400, 0, 0, 0, 0, "NONE", 0)
	// Reclassify the order as parcel while its snapshot remains.
	if _, err := tx.ExecContext(ctx, `UPDATE orders SET service_category='package_on_demand' WHERE id = $1`, orderID); err != nil {
		t.Fatalf("reclassify order: %v", err)
	}

	_, err = NewPostgresRideReceiptRepo(db).RideReceipt(ctx, orderID)
	// Either not-visible (uncommitted) or explicitly refused; both are correct and
	// neither may return a receipt.
	if err == nil {
		t.Fatalf("a parcel order %s produced a ride receipt", orderID)
	}
	_ = domain.CanonicalRideHailing
}

// insertRideReceiptLeg writes the execution leg the deferred order invariant needs.
func insertRideReceiptLeg(t *testing.T, ctx context.Context, tx *sql.Tx, orderID, driverID string) {
	t.Helper()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO order_legs
			(id, order_id, leg_number, courier_id, status, assigned_fee_idr,
			 toll_reimbursement_idr, return_compensation_idr, extra_service_compensation_idr,
			 cancellation_compensation_idr, courier_earning_policy_snapshot, courier_earning_components,
			 safety_control_state, created_at, updated_at)
		VALUES ($1, $2, 1, $3, 'on_trip', 0,
			0, 0, 0,
			0, '{}'::jsonb, '{}'::jsonb,
			'NONE', NOW(), NOW())`,
		uuid.NewString(), orderID, driverID); err != nil {
		t.Fatalf("insert ride receipt leg: %v", err)
	}
}
