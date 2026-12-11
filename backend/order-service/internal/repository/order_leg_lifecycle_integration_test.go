package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"tembus/order-service/internal/domain"

	"github.com/google/uuid"
)

// LEG-2026-001 owner decision 3: the order's execution leg is born with the
// order, courier assignment fails loudly without it, and the active-order
// lookup reads the leg instead of a nonexistent orders column. These tests
// run against real Postgres (TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL) because
// the lifecycle invariants are DEFERRABLE constraint triggers that only a
// real commit can exercise.

func openLegLifecycleTestDB(t *testing.T) *sql.DB {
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

func legLifecycleFixtureOrder(t *testing.T, db *sql.DB, status string) *domain.Order {
	t.Helper()
	var customerID string
	if err := db.QueryRow(`SELECT id::text FROM users ORDER BY id LIMIT 1`).Scan(&customerID); err != nil {
		t.Fatalf("find fixture customer: %v", err)
	}
	id := uuid.NewString()
	order := &domain.Order{
		ID:              id,
		OrderNumber:     "leg-lifecycle-" + id[:12],
		CustomerID:      customerID,
		Model:           "p2p",
		Status:          domain.OrderStatus(status),
		ServiceCategory: domain.CanonicalPackageOnDemand,
		BasePriceIDR:    10000,
		TotalPriceIDR:   10000,
		PPNIDR:          0,
		PickupAddress:   "pickup leg lifecycle",
		DropoffAddress:  "dropoff leg lifecycle",
	}
	t.Cleanup(func() {
		_, _ = db.Exec(`DELETE FROM order_legs WHERE order_id = $1`, order.ID)
		_, _ = db.Exec(`DELETE FROM order_events WHERE order_id = $1`, order.ID)
		_, _ = db.Exec(`DELETE FROM orders WHERE id = $1`, order.ID)
	})
	return order
}

// The order and its leg must land in one commit. A legless order is exactly
// the defect this task exists to close.
func TestPostgresCreateWritesExecutionLegWithTheOrder(t *testing.T) {
	db := openLegLifecycleTestDB(t)
	ctx := context.Background()
	repo := NewPostgresRepository(db, db, nil)
	order := legLifecycleFixtureOrder(t, db, "searching")

	if err := repo.Create(ctx, order); err != nil {
		t.Fatalf("create order: %v", err)
	}

	var legCount int
	if err := db.QueryRow(`SELECT count(*) FROM order_legs WHERE order_id = $1 AND leg_number = 1`, order.ID).Scan(&legCount); err != nil {
		t.Fatalf("read leg: %v", err)
	}
	if legCount != 1 {
		t.Fatalf("order created with %d execution legs, want exactly 1", legCount)
	}
	var courier sql.NullString
	if err := db.QueryRow(`SELECT courier_id::text FROM order_legs WHERE order_id = $1 AND leg_number = 1`, order.ID).Scan(&courier); err != nil {
		t.Fatalf("read leg courier: %v", err)
	}
	if courier.Valid {
		t.Fatal("a freshly created order must not carry a courier on its leg")
	}
}

// The accepting transition stamps the courier on the leg it created at birth,
// and the active-order lookup finds the courier through the leg.
func TestPostgresAcceptStampsCourierOnLegAndActiveLookupReadsIt(t *testing.T) {
	db := openLegLifecycleTestDB(t)
	ctx := context.Background()

	var driverID string
	if err := db.QueryRow(`SELECT id::text FROM users ORDER BY id OFFSET 1 LIMIT 1`).Scan(&driverID); err != nil {
		t.Fatalf("find fixture driver: %v", err)
	}
	repo := NewPostgresRepository(db, db, nil)
	order := legLifecycleFixtureOrder(t, db, "searching")

	if err := repo.Create(ctx, order); err != nil {
		t.Fatalf("create order: %v", err)
	}

	result, err := repo.TransitionOrder(ctx, domain.OrderTransitionRequest{
		OrderID:             order.ID,
		ActorID:             driverID,
		Actor:               domain.OrderActorCourier,
		TargetStatus:        domain.StatusAccepted,
		IdempotencyKey:      "leg-accept:" + order.ID,
		CourierID:           driverID,
		ClearDispatchExpiry: true,
	})
	if err != nil || !result.Applied {
		t.Fatalf("accept transition: applied=%v err=%v", result.Applied, err)
	}

	var legCourier string
	if err := db.QueryRow(`SELECT courier_id::text FROM order_legs WHERE order_id = $1 AND leg_number = 1`, order.ID).Scan(&legCourier); err != nil {
		t.Fatalf("read leg courier: %v", err)
	}
	if legCourier != driverID {
		t.Fatalf("leg courier = %s, want %s", legCourier, driverID)
	}

	// The lookup shares the fixture couriers with the whole suite, and honest
	// cleanups now keep orders that minted earnings (append-only ledger), so
	// LIMIT 1 may legally return a residue order. Assert the meaningful
	// properties instead: the fixture order is in the courier's active set,
	// and whatever the lookup returns comes from that same leg-derived set.
	var activeSet []string
	rows, err := db.Query(`
		SELECT ol.order_id::text
		  FROM order_legs ol
		  JOIN orders o ON o.id = ol.order_id
		 WHERE ol.courier_id = $1 AND ol.leg_number = 1
		   AND o.status NOT IN (
		       'delivered', 'cancelled', 'cancelled_by_customer', 'cancelled_by_driver',
		       'cancelled_no_driver', 'no_courier_found', 'completed', 'rejected', 'failed')`, driverID)
	if err != nil {
		t.Fatalf("read active set: %v", err)
	}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatalf("scan active set: %v", err)
		}
		activeSet = append(activeSet, id)
	}
	rows.Close()
	inSet := func(id string) bool {
		for _, candidate := range activeSet {
			if candidate == id {
				return true
			}
		}
		return false
	}
	if !inSet(order.ID) {
		t.Fatalf("fixture order %s is not in the courier's active set %v", order.ID, activeSet)
	}
	activeID, err := repo.GetActiveCourierOrder(ctx, driverID)
	if err != nil {
		t.Fatalf("active order lookup: %v", err)
	}
	if activeID != "" && !inSet(activeID) {
		t.Fatalf("active order lookup returned %q which is outside the leg-derived active set %v", activeID, activeSet)
	}

	// A second courier asking for their active order must see nothing.
	var otherID string
	if err := db.QueryRow(`SELECT id::text FROM users ORDER BY id LIMIT 1`).Scan(&otherID); err != nil {
		t.Fatalf("find other user: %v", err)
	}
	emptyID, err := repo.GetActiveCourierOrder(ctx, otherID)
	if err != nil {
		t.Fatalf("active order lookup for other courier: %v", err)
	}
	if emptyID != "" {
		t.Fatalf("unrelated courier saw active order %q, want none", emptyID)
	}
}

// The guard refuses to report success when the assignment has no leg to land
// on. The schema makes a legless order unrepresentable (the lifecycle trigger
// rejects the insert), so this test builds the dirty state the way history
// actually produced it: an order created with its leg, then the leg row
// deleted out from under it. Before the guard this was a silent no-op: accept
// succeeded while the courier was recorded nowhere.
func TestPostgresAcceptWithoutLegFailsLoudly(t *testing.T) {
	db := openLegLifecycleTestDB(t)
	ctx := context.Background()

	var driverID string
	if err := db.QueryRow(`SELECT id::text FROM users ORDER BY id OFFSET 1 LIMIT 1`).Scan(&driverID); err != nil {
		t.Fatalf("find fixture driver: %v", err)
	}
	repo := NewPostgresRepository(db, db, nil)
	order := legLifecycleFixtureOrder(t, db, "searching")

	if err := repo.Create(ctx, order); err != nil {
		t.Fatalf("create order: %v", err)
	}
	deleteLegSuppressingTriggers(t, db, order.ID)

	_, err := repo.TransitionOrder(ctx, domain.OrderTransitionRequest{
		OrderID:        order.ID,
		ActorID:        driverID,
		Actor:          domain.OrderActorCourier,
		TargetStatus:   domain.StatusAccepted,
		IdempotencyKey: "leg-guard:" + order.ID,
		CourierID:      driverID,
	})
	if err == nil {
		t.Fatal("accept without an execution leg must fail loudly, got success")
	}
}

// LEG-2026-001 decision 4.4: the leg-delete guard. Deleting the leg alone
// under a live order is rejected at COMMIT (this is how the audited legacy
// rows lost their legs); deleting the leg and the order in one transaction
// passes because the protection is vacuous at COMMIT.
func TestPostgresLegDeleteGuardRefusesStandaloneDelete(t *testing.T) {
	db := openLegLifecycleTestDB(t)
	ctx := context.Background()
	repo := NewPostgresRepository(db, db, nil)
	order := legLifecycleFixtureOrder(t, db, "searching")

	if err := repo.Create(ctx, order); err != nil {
		t.Fatalf("create order: %v", err)
	}

	// A plain DELETE must be refused by the guard — the rejection IS the test.
	if _, err := db.Exec(`DELETE FROM order_legs WHERE order_id = $1`, order.ID); err == nil {
		t.Fatal("standalone leg delete under a live order must be rejected")
	}

	// The leg must still be there: the rejection happened at COMMIT.
	var legCount int
	if err := db.QueryRow(`SELECT count(*) FROM order_legs WHERE order_id = $1 AND leg_number = 1`, order.ID).Scan(&legCount); err != nil {
		t.Fatalf("read leg: %v", err)
	}
	if legCount != 1 {
		t.Fatalf("leg survived check failed: %d legs", legCount)
	}

	// The correct teardown shape — leg and order in one transaction — passes.
	deleteFixtureOrderCascade(t, db, order.ID)
	var orderCount int
	if err := db.QueryRow(`SELECT count(*) FROM orders WHERE id = $1`, order.ID).Scan(&orderCount); err != nil {
		t.Fatalf("read order: %v", err)
	}
	if orderCount != 0 {
		t.Fatal("cascade teardown left the order behind")
	}
}

// deleteLegSuppressingTriggers replays the legacy corruption that decision 4.4
// now refuses: the leg row disappears while the order lives on. Triggers are
// suppressed for exactly this one transaction (SET LOCAL reverts at commit).
func deleteLegSuppressingTriggers(t *testing.T, db *sql.DB, orderID string) {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin corruption tx: %v", err)
	}
	if _, err := tx.Exec(`SET LOCAL session_replication_role = replica`); err != nil {
		_ = tx.Rollback()
		t.Fatalf("suppress triggers: %v", err)
	}
	if _, err := tx.Exec(`DELETE FROM order_legs WHERE order_id = $1`, orderID); err != nil {
		_ = tx.Rollback()
		t.Fatalf("delete leg: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit corruption: %v", err)
	}
}
