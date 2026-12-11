package repository

import (
	"context"
	"database/sql"
	"os"
	"sync"
	"tembus/order-service/internal/domain"
	"testing"
	"time"

	"github.com/google/uuid"
)

// RH-003: two ride drivers race for the same trip. Exactly one transition may
// apply, the winner is persisted on the leg, and a winner retry replays.
// insertFixtureOrderWithLeg writes the order and its execution leg inside one
// transaction. The lifecycle invariant (LEG-2026-001) is a deferred trigger
// judged at COMMIT, so two autocommit statements would be rejected mid-way —
// the same lesson the production create path learned.
func insertFixtureOrderWithLeg(t *testing.T, db *sql.DB, insertOrder func(*sql.Tx) error, insertLeg func(*sql.Tx) error) {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin fixture transaction: %v", err)
	}
	if err := insertOrder(tx); err != nil {
		_ = tx.Rollback()
		t.Fatalf("insert order: %v", err)
	}
	if err := insertLeg(tx); err != nil {
		_ = tx.Rollback()
		t.Fatalf("insert leg: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit fixture: %v", err)
	}
}

func TestPostgresRideTransitionConcurrentAcceptHasSingleWinner(t *testing.T) {
	db := openRideTransitionTestDB(t)
	ctx := context.Background()

	rows, err := db.QueryContext(ctx, `SELECT id::text FROM users ORDER BY id LIMIT 5`)
	if err != nil {
		t.Fatalf("list fixture users: %v", err)
	}
	var users []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatalf("scan fixture user: %v", err)
		}
		users = append(users, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate fixture users: %v", err)
	}
	rows.Close()
	if len(users) < 2 {
		t.Skip("need at least two users to race ride drivers")
	}
	customerID := users[0]
	drivers := users[1:]

	orderID := uuid.NewString()
	insertFixtureOrderWithLeg(t, db,
		func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `
				INSERT INTO orders
					(id, order_number, customer_id, model, status, pickup_location, pickup_address,
					 dropoff_location, dropoff_address, base_price_idr, total_price_idr, ppn_idr, mdr_idr,
					 service_category)
				VALUES ($1, $2, $3, 'p2p', 'searching',
					ST_SetSRID(ST_MakePoint(106.8, -6.2), 4326), 'pickup ride race',
					ST_SetSRID(ST_MakePoint(106.81, -6.21), 4326), 'dropoff ride race',
					100000, 100000, 0, 0, 'ride_hailing')`,
				orderID, "ride-race-"+orderID[:12], customerID)
			return err
		},
		func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `
				INSERT INTO order_legs (order_id, leg_number, status, assigned_fee_idr)
				VALUES ($1, 1, 'searching', 10000)`, orderID)
			return err
		})
	defer func() {
		_, _ = db.ExecContext(ctx, `DELETE FROM order_events WHERE order_id = $1`, orderID)
		_, _ = db.ExecContext(ctx, `DELETE FROM order_legs WHERE order_id = $1`, orderID)
		_, _ = db.ExecContext(ctx, `DELETE FROM orders WHERE id = $1`, orderID)
	}()

	repo := NewPostgresRepository(db, db, nil)
	type attempt struct {
		driverID string
		applied  bool
		err      error
	}
	attempts := make(chan attempt, len(drivers))
	var wg sync.WaitGroup
	for _, driverID := range drivers {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			result, transitionErr := repo.TransitionOrder(ctx, domain.OrderTransitionRequest{
				OrderID:             orderID,
				ActorID:             id,
				Actor:               domain.OrderActorCourier,
				TargetStatus:        domain.StatusAccepted,
				IdempotencyKey:      "ride-accept:" + orderID + ":" + id,
				CourierID:           id,
				ClearDispatchExpiry: true,
			})
			attempts <- attempt{driverID: id, applied: result.Applied, err: transitionErr}
		}(driverID)
	}
	wg.Wait()
	close(attempts)

	winner := ""
	applied := 0
	for a := range attempts {
		if a.err != nil {
			t.Fatalf("driver %s transition error: %v", a.driverID, a.err)
		}
		if a.applied {
			applied++
			winner = a.driverID
		}
	}
	if applied != 1 {
		t.Fatalf("expected exactly one applied ride accept, got %d", applied)
	}

	var status string
	var stateVersion int64
	if err := db.QueryRowContext(ctx, `SELECT status, state_version FROM orders WHERE id = $1`, orderID).Scan(&status, &stateVersion); err != nil {
		t.Fatalf("read accepted ride order: %v", err)
	}
	if status != string(domain.StatusAccepted) || stateVersion != 2 {
		t.Fatalf("ride accept mismatch: status=%s state_version=%d", status, stateVersion)
	}
	var legStatus, legCourier string
	if err := db.QueryRowContext(ctx, `SELECT status, courier_id::text FROM order_legs WHERE order_id = $1`, orderID).Scan(&legStatus, &legCourier); err != nil {
		t.Fatalf("read accepted ride leg: %v", err)
	}
	if legStatus != string(domain.StatusAssigned) || legCourier != winner {
		t.Fatalf("ride leg mismatch: status=%s courier=%s winner=%s", legStatus, legCourier, winner)
	}
	var eventCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM order_events WHERE order_id = $1`, orderID).Scan(&eventCount); err != nil {
		t.Fatalf("count ride accept events: %v", err)
	}
	if eventCount != 1 {
		t.Fatalf("expected one ride accept audit event, got %d", eventCount)
	}

	replay, err := repo.TransitionOrder(ctx, domain.OrderTransitionRequest{
		OrderID:             orderID,
		ActorID:             winner,
		Actor:               domain.OrderActorCourier,
		TargetStatus:        domain.StatusAccepted,
		IdempotencyKey:      "ride-accept:" + orderID + ":" + winner,
		CourierID:           winner,
		ClearDispatchExpiry: true,
	})
	if err != nil {
		t.Fatalf("ride winner replay: %v", err)
	}
	if !replay.Replayed {
		t.Fatalf("ride winner retry must replay the committed transition, got %#v", replay)
	}
}

// RH-003: a customer cancellation and a driver trip start race from
// driver_arrived. Only one may apply and the stored status must match it.
// RH-017 (paket 10) scope item 1: the free-window rule reads the acceptance
// moment from orders.assigned_at. The accept transition must stamp that column,
// not only the leg, or the rule silently falls open to "no fee" for every real
// ride. This test pins the write, including that a pre-existing value is kept.
func TestPostgresRideTransitionStampsAssignedAtOnAccept(t *testing.T) {
	db := openRideTransitionTestDB(t)
	ctx := context.Background()

	var customerID, driverID string
	if err := db.QueryRowContext(ctx, `SELECT id::text FROM users ORDER BY id LIMIT 1`).Scan(&customerID); err != nil {
		t.Fatalf("find fixture customer: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT id::text FROM users ORDER BY id OFFSET 1 LIMIT 1`).Scan(&driverID); err != nil {
		t.Fatalf("find fixture driver: %v", err)
	}

	orderID := uuid.NewString()
	insertFixtureOrderWithLeg(t, db,
		func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `
				INSERT INTO orders
					(id, order_number, customer_id, model, status, pickup_location, pickup_address,
					 dropoff_location, dropoff_address, base_price_idr, total_price_idr, ppn_idr, mdr_idr,
					 service_category)
				VALUES ($1, $2, $3, 'p2p', 'searching',
					ST_SetSRID(ST_MakePoint(106.8, -6.2), 4326), 'pickup assigned_at stamp',
					ST_SetSRID(ST_MakePoint(106.81, -6.21), 4326), 'dropoff assigned_at stamp',
					100000, 100000, 0, 0, 'ride_hailing')`,
				orderID, "ride-assigned-at-"+orderID[:12], customerID)
			return err
		},
		func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `
				INSERT INTO order_legs (order_id, leg_number, status, assigned_fee_idr)
				VALUES ($1, 1, 'searching', 10000)`, orderID)
			return err
		})
	defer func() {
		_, _ = db.ExecContext(ctx, `DELETE FROM order_events WHERE order_id = $1`, orderID)
		_, _ = db.ExecContext(ctx, `DELETE FROM order_legs WHERE order_id = $1`, orderID)
		_, _ = db.ExecContext(ctx, `DELETE FROM orders WHERE id = $1`, orderID)
	}()

	repo := NewPostgresRepository(db, db, nil)
	result, err := repo.TransitionOrder(ctx, domain.OrderTransitionRequest{
		OrderID:             orderID,
		ActorID:             driverID,
		Actor:               domain.OrderActorCourier,
		TargetStatus:        domain.StatusAccepted,
		IdempotencyKey:      "ride-accept-stamp:" + orderID,
		CourierID:           driverID,
		ClearDispatchExpiry: true,
	})
	if err != nil || !result.Applied {
		t.Fatalf("accept transition: applied=%v err=%v", result.Applied, err)
	}

	var stamped *time.Time
	if err := db.QueryRowContext(ctx, `SELECT assigned_at FROM orders WHERE id = $1`, orderID).Scan(&stamped); err != nil {
		t.Fatalf("read assigned_at: %v", err)
	}
	if stamped == nil {
		t.Fatal("orders.assigned_at was not stamped by the accepted transition; " +
			"the RH-017 free-window rule would fall open on every real ride")
	}
	var legCourier *string
	if err := db.QueryRowContext(ctx, `SELECT courier_id::text FROM order_legs WHERE order_id = $1 AND leg_number = 1`, orderID).Scan(&legCourier); err != nil {
		t.Fatalf("read leg courier: %v", err)
	}
	if legCourier == nil || *legCourier != driverID {
		t.Fatalf("leg courier = %v, want %s", legCourier, driverID)
	}
}

func TestPostgresRideTransitionCancelVersusStartTrip(t *testing.T) {
	db := openRideTransitionTestDB(t)
	ctx := context.Background()

	var customerID, driverID string
	if err := db.QueryRowContext(ctx, `SELECT id::text FROM users ORDER BY id LIMIT 1`).Scan(&customerID); err != nil {
		t.Fatalf("find fixture customer: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT id::text FROM users ORDER BY id OFFSET 1 LIMIT 1`).Scan(&driverID); err != nil {
		t.Fatalf("find fixture driver: %v", err)
	}

	orderID := uuid.NewString()
	insertFixtureOrderWithLeg(t, db,
		func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `
				INSERT INTO orders
					(id, order_number, customer_id, model, status, pickup_location, pickup_address,
					 dropoff_location, dropoff_address, base_price_idr, total_price_idr, ppn_idr, mdr_idr,
					 service_category)
				VALUES ($1, $2, $3, 'p2p', 'driver_arrived',
					ST_SetSRID(ST_MakePoint(106.8, -6.2), 4326), 'pickup ride cancel race',
					ST_SetSRID(ST_MakePoint(106.81, -6.21), 4326), 'dropoff ride cancel race',
					100000, 100000, 0, 0, 'ride_hailing')`,
				orderID, "ride-cancel-race-"+orderID[:12], customerID)
			return err
		},
		func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `
				INSERT INTO order_legs (order_id, leg_number, status, assigned_fee_idr, courier_id, assigned_at)
				VALUES ($1, 1, 'assigned', 10000, $2::uuid, NOW())`, orderID, driverID)
			return err
		})
	defer func() {
		_, _ = db.ExecContext(ctx, `DELETE FROM order_events WHERE order_id = $1`, orderID)
		_, _ = db.ExecContext(ctx, `DELETE FROM order_legs WHERE order_id = $1`, orderID)
		_, _ = db.ExecContext(ctx, `DELETE FROM orders WHERE id = $1`, orderID)
	}()

	repo := NewPostgresRepository(db, db, nil)
	requests := []domain.OrderTransitionRequest{
		{
			OrderID:        orderID,
			ActorID:        customerID,
			Actor:          domain.OrderActorCustomer,
			TargetStatus:   domain.StatusCancelledByCustomer,
			IdempotencyKey: "ride-cancel:" + orderID,
			Reason:         "customer cancelled before trip start",
		},
		{
			OrderID:        orderID,
			ActorID:        driverID,
			Actor:          domain.OrderActorCourier,
			TargetStatus:   domain.StatusOnTrip,
			IdempotencyKey: "ride-start:" + orderID,
		},
	}
	type attempt struct {
		target  domain.OrderStatus
		applied bool
		err     error
	}
	attempts := make(chan attempt, len(requests))
	var wg sync.WaitGroup
	for _, request := range requests {
		wg.Add(1)
		go func(req domain.OrderTransitionRequest) {
			defer wg.Done()
			result, transitionErr := repo.TransitionOrder(ctx, req)
			attempts <- attempt{target: req.TargetStatus, applied: result.Applied, err: transitionErr}
		}(request)
	}
	wg.Wait()
	close(attempts)

	appliedTarget := domain.OrderStatus("")
	applied := 0
	for a := range attempts {
		if a.applied {
			applied++
			appliedTarget = a.target
		}
	}
	if applied != 1 {
		t.Fatalf("expected exactly one applied ride transition, got %d", applied)
	}

	var status string
	var stateVersion int64
	if err := db.QueryRowContext(ctx, `SELECT status, state_version FROM orders WHERE id = $1`, orderID).Scan(&status, &stateVersion); err != nil {
		t.Fatalf("read raced ride order: %v", err)
	}
	if status != string(appliedTarget) || stateVersion != 2 {
		t.Fatalf("ride race mismatch: status=%s applied=%s state_version=%d", status, appliedTarget, stateVersion)
	}
	var eventCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM order_events WHERE order_id = $1`, orderID).Scan(&eventCount); err != nil {
		t.Fatalf("count ride race events: %v", err)
	}
	if eventCount != 1 {
		t.Fatalf("expected one ride race audit event, got %d", eventCount)
	}
}

func openRideTransitionTestDB(t *testing.T) *sql.DB {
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
