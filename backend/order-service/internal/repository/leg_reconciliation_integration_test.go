package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"github.com/google/uuid"
)

// LEG-2026-001 decision 4.2: the reconciliation sweep must find exactly the
// dirty rows it claims to find. The lifecycle triggers make fresh dirty data
// unrepresentable, so each test constructs the legacy state the way history
// produced it (leg deleted, courier column nulled) and asserts the sweep sees
// it — then cleans up.
func TestLegReconciliationSweepFindsDirtyRows(t *testing.T) {
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL is not configured")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		t.Fatalf("ping postgres: %v", err)
	}
	ctx := context.Background()
	repo := NewLegReconciliationRepo(db)

	// Baseline on the live database before the fixture: whatever exists is
	// pre-existing reality, and the assertions below are deltas against it.
	base, err := repo.Reconcile(ctx)
	if err != nil {
		t.Fatalf("baseline reconcile: %v", err)
	}

	var customerID, courierID string
	if err := db.QueryRow(`SELECT id::text FROM users ORDER BY id LIMIT 1`).Scan(&customerID); err != nil {
		t.Fatalf("find fixture customer: %v", err)
	}
	if err := db.QueryRow(`SELECT id::text FROM users ORDER BY id OFFSET 1 LIMIT 1`).Scan(&courierID); err != nil {
		t.Fatalf("find fixture courier: %v", err)
	}

	orderID := uuid.NewString()
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin fixture tx: %v", err)
	}
	if _, err := tx.Exec(`
		INSERT INTO orders
			(id, order_number, customer_id, model, status, pickup_location, pickup_address,
			 dropoff_location, dropoff_address, base_price_idr, total_price_idr, ppn_idr, mdr_idr,
			 service_category)
		VALUES ($1, $2, $3, 'p2p', 'searching',
			ST_SetSRID(ST_MakePoint(106.8, -6.2), 4326), 'pickup recon sweep',
			ST_SetSRID(ST_MakePoint(106.81, -6.21), 4326), 'dropoff recon sweep',
			100000, 100000, 0, 0, 'package_on_demand')`,
		orderID, "leg-recon-"+orderID[:12], customerID); err != nil {
		t.Fatalf("insert fixture order: %v", err)
	}
	if _, err := tx.Exec(`
		INSERT INTO order_legs (order_id, leg_number, status, assigned_fee_idr)
		VALUES ($1, 1, 'searching', 10000)`, orderID); err != nil {
		t.Fatalf("insert fixture leg: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit fixture: %v", err)
	}
	cleanup := func() {
		_, _ = db.Exec(`DELETE FROM order_legs WHERE order_id = $1`, orderID)
		_, _ = db.Exec(`DELETE FROM orders WHERE id = $1`, orderID)
	}
	defer cleanup()

	// Move the pair to assigned-with-courier in one transaction: the deferred
	// rule-3 trigger only passes an accepted order whose leg carries a courier.
	tx2, err := db.Begin()
	if err != nil {
		t.Fatalf("begin advance tx: %v", err)
	}
	if _, err := tx2.Exec(`UPDATE orders SET status = 'accepted' WHERE id = $1`, orderID); err != nil {
		t.Fatalf("advance order: %v", err)
	}
	if _, err := tx2.Exec(`
		UPDATE order_legs SET status = 'assigned', courier_id = $2, assigned_at = NOW()
		WHERE order_id = $1`, orderID, courierID); err != nil {
		t.Fatalf("advance leg: %v", err)
	}
	if err := tx2.Commit(); err != nil {
		t.Fatalf("commit advance: %v", err)
	}

	// Corrupt the row the way legacy data got that way: remove the leg under
	// a live order. The lifecycle triggers never fire on leg DELETE, so this
	// state is constructible — and the live database's non-zero baseline
	// proves it actually exists in the wild.
	if _, err := db.Exec(`DELETE FROM order_legs WHERE order_id = $1`, orderID); err != nil {
		t.Fatalf("delete leg: %v", err)
	}
	legless, err := repo.Reconcile(ctx)
	if err != nil {
		t.Fatalf("legless reconcile: %v", err)
	}
	if legless.ActiveOrdersWithoutLeg.Count != base.ActiveOrdersWithoutLeg.Count+1 {
		t.Fatalf("sweep missed the legless active order: base=%d dirty=%d",
			base.ActiveOrdersWithoutLeg.Count, legless.ActiveOrdersWithoutLeg.Count)
	}
	foundIt := false
	for _, id := range legless.ActiveOrdersWithoutLeg.SampleIDs {
		if id == orderID {
			foundIt = true
		}
	}
	if !foundIt {
		t.Fatalf("sweep sample does not name the legless order: %v", legless.ActiveOrdersWithoutLeg.SampleIDs)
	}
}
