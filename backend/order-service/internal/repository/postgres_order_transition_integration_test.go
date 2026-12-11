package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"sync"
	"tembus/order-service/internal/domain"
	"testing"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

// Run this test with TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL pointing at an
// isolated PostgreSQL database. It is skipped by default so unit-only CI does
// not silently claim database coverage.
// insertTransitionFixture writes a fixture order and — when the order is
// non-terminal — its execution leg in ONE statement. The deferred lifecycle
// trigger (LEG-2026-001) judges the pair at commit, so autocommit halves fail.
// Active-work leg statuses also require a courier and assigned_at, so the
// helper resolves a second real user as the courier in that case.
func insertTransitionFixture(t *testing.T, db *sql.DB, ctx context.Context, orderID, label, customerID, status, serviceCategory, legStatus string) {
	t.Helper()
	activeWork := map[string]bool{"assigned": true, "picked_up": true, "in_transit": true, "delivering": true, "handed_over": true}
	if legStatus == "" {
		if _, err := db.ExecContext(ctx, `
			INSERT INTO orders
				(id, order_number, customer_id, model, status, pickup_location, pickup_address,
				 dropoff_location, dropoff_address, base_price_idr, total_price_idr, ppn_idr, mdr_idr,
				 service_category)
			VALUES ($1, $2, $3, 'p2p', $4,
				ST_SetSRID(ST_MakePoint(106.8, -6.2), 4326), $5,
				ST_SetSRID(ST_MakePoint(106.81, -6.21), 4326), $6,
				100000, 100000, 0, 0, $7)`,
			orderID, label, customerID, status, "pickup "+label, "dropoff "+label, serviceCategory); err != nil {
			t.Fatalf("insert fixture order: %v", err)
		}
		return
	}
	courierJoin := ""
	if activeWork[legStatus] {
		courierJoin = "courier"
		var courierID string
		if err := db.QueryRowContext(ctx, `SELECT id FROM users WHERE id <> $1 ORDER BY id LIMIT 1`, customerID).Scan(&courierID); err != nil {
			t.Fatalf("find fixture courier: %v", err)
		}
		if _, err := db.ExecContext(ctx, `
			WITH new_order AS (
				INSERT INTO orders
					(id, order_number, customer_id, model, status, pickup_location, pickup_address,
					 dropoff_location, dropoff_address, base_price_idr, total_price_idr, ppn_idr, mdr_idr,
					 service_category)
				VALUES ($1, $2, $3, 'p2p', $4,
					ST_SetSRID(ST_MakePoint(106.8, -6.2), 4326), $5,
					ST_SetSRID(ST_MakePoint(106.81, -6.21), 4326), $6,
					100000, 100000, 0, 0, $7)
				RETURNING id
			)
			INSERT INTO order_legs (order_id, leg_number, status, courier_id, assigned_at, assigned_fee_idr)
			SELECT id, 1, $8, $9::uuid, NOW(), 10000 FROM new_order`,
			orderID, label, customerID, status, "pickup "+label, "dropoff "+label, serviceCategory, legStatus, courierID); err != nil {
			t.Fatalf("insert fixture order and leg: %v", err)
		}
		return
	}
	if _, err := db.ExecContext(ctx, `
		WITH new_order AS (
			INSERT INTO orders
				(id, order_number, customer_id, model, status, pickup_location, pickup_address,
				 dropoff_location, dropoff_address, base_price_idr, total_price_idr, ppn_idr, mdr_idr,
				 service_category)
			VALUES ($1, $2, $3, 'p2p', $4,
				ST_SetSRID(ST_MakePoint(106.8, -6.2), 4326), $5,
				ST_SetSRID(ST_MakePoint(106.81, -6.21), 4326), $6,
				100000, 100000, 0, 0, $7)
			RETURNING id
		)
		INSERT INTO order_legs (order_id, leg_number, status, assigned_fee_idr)
		SELECT id, 1, $8, 10000 FROM new_order`,
		orderID, label, customerID, status, "pickup "+label, "dropoff "+label, serviceCategory, legStatus); err != nil {
		t.Fatalf("insert fixture order and leg: %v", err)
	}
	_ = courierJoin
}

func TestPostgresTransitionCommitsEffectsAndReplays(t *testing.T) {
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL is not configured")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	defer db.Close()
	if err := db.PingContext(context.Background()); err != nil {
		t.Fatalf("ping postgres: %v", err)
	}

	ctx := context.Background()
	var customerID string
	if err := db.QueryRowContext(ctx, `SELECT id::text FROM users LIMIT 1`).Scan(&customerID); err != nil {
		t.Fatalf("find fixture customer: %v", err)
	}
	orderID := uuid.NewString()
	insertTransitionFixture(t, db, ctx, orderID, "transition-test-"+orderID[:12], customerID, "delivering", "package_on_demand", "delivering")
	defer func() {
		_, _ = db.ExecContext(ctx, `DELETE FROM order_events WHERE order_id = $1`, orderID)
		_, _ = db.ExecContext(ctx, `DELETE FROM package_scans WHERE order_id = $1`, orderID)
		_, _ = db.ExecContext(ctx, `DELETE FROM order_legs WHERE order_id = $1`, orderID)
		_, _ = db.ExecContext(ctx, `DELETE FROM orders WHERE id = $1`, orderID)
	}()

	photoURL := "https://cdn.example.test/transition-proof.jpg"
	proof := &domain.PackageScan{OrderID: orderID, ScanType: "delivered", ScannedBy: customerID, PhotoURL: &photoURL}
	repo := NewPostgresRepository(db, db, nil)
	request := domain.OrderTransitionRequest{
		OrderID:        orderID,
		ActorID:        customerID,
		Actor:          domain.OrderActorCourier,
		TargetStatus:   domain.StatusDelivered,
		IdempotencyKey: "transition-integration-" + orderID,
		Proof:          proof,
	}
	results := make(chan struct {
		result domain.OrderTransitionResult
		err    error
	}, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			result, transitionErr := repo.TransitionOrder(ctx, request)
			results <- struct {
				result domain.OrderTransitionResult
				err    error
			}{result: result, err: transitionErr}
		}()
	}
	wg.Wait()
	close(results)
	var first domain.OrderTransitionResult
	replayCount := 0
	for attempt := range results {
		if attempt.err != nil {
			t.Fatalf("concurrent transition: %v", attempt.err)
		}
		if attempt.result.Replayed {
			replayCount++
		} else if attempt.result.Applied {
			first = attempt.result
		}
	}
	if !first.Applied || first.LedgerJournalID == nil || first.ProofID == "" || replayCount != 1 {
		t.Fatalf("expected one commit and one replay, result=%#v replay_count=%d", first, replayCount)
	}

	second, err := repo.TransitionOrder(ctx, request)
	if err != nil {
		t.Fatalf("replayed transition: %v", err)
	}
	if !second.Replayed || second.AuditEventID != first.AuditEventID {
		t.Fatalf("expected replay of same audit event, first=%#v second=%#v", first, second)
	}

	var status string
	var eventCount, proofCount, journalCount int
	if err := db.QueryRowContext(ctx, `SELECT status FROM orders WHERE id = $1`, orderID).Scan(&status); err != nil {
		t.Fatalf("read committed order: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM order_events WHERE idempotency_key = $1`, request.IdempotencyKey).Scan(&eventCount); err != nil {
		t.Fatalf("count audit event: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM package_scans WHERE idempotency_key = $1`, request.IdempotencyKey).Scan(&proofCount); err != nil {
		t.Fatalf("count proof: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ledger_journals WHERE idempotency_key = $1`, "LEDGER-DELIVERED-"+orderID).Scan(&journalCount); err != nil {
		t.Fatalf("count ledger: %v", err)
	}
	if status != string(domain.StatusDelivered) || eventCount != 1 || proofCount != 1 || journalCount != 1 {
		t.Fatalf("transactional effects mismatch: status=%s events=%d proofs=%d journals=%d", status, eventCount, proofCount, journalCount)
	}
	scans, err := repo.GetScansForOrder(ctx, orderID)
	if err != nil || len(scans) != 1 || scans[0].PhotoURL == nil {
		t.Fatalf("expected persisted delivery proof to be readable, scans=%#v err=%v", scans, err)
	}
}

func TestPostgresTransitionRejectsMissingDeliveryProof(t *testing.T) {
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL is not configured")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	defer db.Close()
	ctx := context.Background()
	var customerID string
	if err := db.QueryRowContext(ctx, `SELECT id::text FROM users LIMIT 1`).Scan(&customerID); err != nil {
		t.Fatalf("find fixture customer: %v", err)
	}
	orderID := uuid.NewString()
	insertTransitionFixture(t, db, ctx, orderID, "transition-proof-"+orderID[:12], customerID, "delivering", "package_on_demand", "delivering")
	defer func() {
		_, _ = db.ExecContext(ctx, `DELETE FROM order_events WHERE order_id = $1`, orderID)
		_, _ = db.ExecContext(ctx, `DELETE FROM order_legs WHERE order_id = $1`, orderID)
		_, _ = db.ExecContext(ctx, `DELETE FROM orders WHERE id = $1`, orderID)
	}()

	_, err = NewPostgresRepository(db, db, nil).TransitionOrder(ctx, domain.OrderTransitionRequest{
		OrderID:        orderID,
		ActorID:        customerID,
		Actor:          domain.OrderActorCourier,
		TargetStatus:   domain.StatusDelivered,
		IdempotencyKey: "transition-proof-missing-" + orderID,
	})
	if !errors.Is(err, domain.ErrTransitionProofRequired) {
		t.Fatalf("expected proof-required error, got %v", err)
	}
	var status string
	if err := db.QueryRowContext(ctx, `SELECT status FROM orders WHERE id = $1`, orderID).Scan(&status); err != nil {
		t.Fatalf("read order after rejected transition: %v", err)
	}
	if status != string(domain.StatusDelivering) {
		t.Fatalf("rejected transition changed order status to %s", status)
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM order_events WHERE idempotency_key = $1`, "transition-proof-missing-"+orderID).Scan(&count); err != nil {
		t.Fatalf("count rejected audit event: %v", err)
	}
	if count != 0 {
		t.Fatalf("rejected transition wrote %d audit events", count)
	}
}

func TestPostgresTransitionRequiresAdminReason(t *testing.T) {
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL is not configured")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	defer db.Close()
	ctx := context.Background()
	var customerID string
	if err := db.QueryRowContext(ctx, `SELECT id::text FROM users LIMIT 1`).Scan(&customerID); err != nil {
		t.Fatalf("find fixture customer: %v", err)
	}
	orderID := uuid.NewString()
	insertTransitionFixture(t, db, ctx, orderID, "transition-admin-"+orderID[:12], customerID, "delivering", "package_on_demand", "delivering")
	defer func() {
		_, _ = db.ExecContext(ctx, `DELETE FROM order_legs WHERE order_id = $1`, orderID)
		_, _ = db.ExecContext(ctx, `DELETE FROM orders WHERE id = $1`, orderID)
	}()

	_, err = NewPostgresRepository(db, db, nil).TransitionOrder(ctx, domain.OrderTransitionRequest{
		OrderID:      orderID,
		ActorID:      customerID,
		Actor:        domain.OrderActorAdmin,
		TargetStatus: domain.StatusFailedDelivery,
	})
	if !errors.Is(err, domain.ErrAdminOverrideReasonRequired) {
		t.Fatalf("expected admin reason error, got %v", err)
	}
	if err == nil || fmt.Sprint(err) == "" {
		t.Fatal("expected a typed admin override error")
	}

	const reason = "Customer reported verified delivery exception"
	result, err := NewPostgresRepository(db, db, nil).TransitionOrder(ctx, domain.OrderTransitionRequest{
		OrderID:        orderID,
		ActorID:        customerID,
		Actor:          domain.OrderActorAdmin,
		TargetStatus:   domain.StatusFailedDelivery,
		Reason:         reason,
		IdempotencyKey: "transition-admin-reason-" + orderID,
	})
	if err != nil || !result.Applied {
		t.Fatalf("reasoned admin override failed: result=%#v err=%v", result, err)
	}
	var eventType, storedReason string
	if err := db.QueryRowContext(ctx, `
		SELECT event_type, reason FROM order_events WHERE idempotency_key = $1`, "transition-admin-reason-"+orderID).Scan(&eventType, &storedReason); err != nil {
		t.Fatalf("read admin audit event: %v", err)
	}
	if eventType != "order.admin_override" || storedReason != reason {
		t.Fatalf("admin audit reason mismatch: type=%s reason=%s", eventType, storedReason)
	}
}

func TestPostgresAssignCourierAuditsCanonicalTransition(t *testing.T) {
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL is not configured")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	defer db.Close()
	ctx := context.Background()
	var courierID string
	if err := db.QueryRowContext(ctx, `SELECT id::text FROM users LIMIT 1`).Scan(&courierID); err != nil {
		t.Fatalf("find fixture courier: %v", err)
	}
	orderID := uuid.NewString()
	insertTransitionFixture(t, db, ctx, orderID, "transition-assign-"+orderID[:12], courierID, "searching", "package_on_demand", "searching")
	defer func() {
		_, _ = db.ExecContext(ctx, `DELETE FROM order_events WHERE order_id = $1`, orderID)
		_, _ = db.ExecContext(ctx, `DELETE FROM order_legs WHERE order_id = $1`, orderID)
		_, _ = db.ExecContext(ctx, `DELETE FROM orders WHERE id = $1`, orderID)
	}()

	repo := NewPostgresRepository(db, db, nil)
	assignmentErrors := make(chan error, 2)
	var assignmentWG sync.WaitGroup
	for i := 0; i < 2; i++ {
		assignmentWG.Add(1)
		go func() {
			defer assignmentWG.Done()
			assignmentErrors <- repo.AssignCourier(ctx, orderID, courierID)
		}()
	}
	assignmentWG.Wait()
	close(assignmentErrors)
	for assignmentErr := range assignmentErrors {
		if assignmentErr != nil {
			t.Fatalf("concurrent courier assignment: %v", assignmentErr)
		}
	}
	var status string
	if err := db.QueryRowContext(ctx, `SELECT status FROM orders WHERE id = $1`, orderID).Scan(&status); err != nil {
		t.Fatalf("read assigned order: %v", err)
	}
	if status != string(domain.StatusAssigned) {
		t.Fatalf("assignment mismatch: status=%s", status)
	}
	var legStatus, legCourier string
	if err := db.QueryRowContext(ctx, `SELECT status, courier_id::text FROM order_legs WHERE order_id = $1`, orderID).Scan(&legStatus, &legCourier); err != nil {
		t.Fatalf("read assigned leg: %v", err)
	}
	if legStatus != string(domain.StatusAssigned) || legCourier != courierID {
		t.Fatalf("assignment leg mismatch: status=%s courier=%s", legStatus, legCourier)
	}
	var eventCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM order_events
		WHERE order_id = $1 AND idempotency_key = $2`, orderID, "courier-assign:"+orderID+":"+courierID).Scan(&eventCount); err != nil {
		t.Fatalf("count assignment audit: %v", err)
	}
	if eventCount != 1 {
		t.Fatalf("expected one assignment audit event, got %d", eventCount)
	}
}

// AUD-002: the dispatch accept path must be atomic under real row locks. N
// couriers race for the same order; exactly one transition may apply, and the
// winner is the courier persisted on the leg.
func TestPostgresTransitionConcurrentAcceptHasSingleWinner(t *testing.T) {
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL is not configured")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	defer db.Close()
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
		t.Skip("need at least two users to race couriers")
	}
	customerID := users[0]
	couriers := users[1:]

	orderID := uuid.NewString()
	insertTransitionFixture(t, db, ctx, orderID, "transition-race-"+orderID[:12], customerID, "searching", "package_on_demand", "searching")
	defer func() {
		_, _ = db.ExecContext(ctx, `DELETE FROM order_events WHERE order_id = $1`, orderID)
		_, _ = db.ExecContext(ctx, `DELETE FROM order_legs WHERE order_id = $1`, orderID)
		_, _ = db.ExecContext(ctx, `DELETE FROM orders WHERE id = $1`, orderID)
	}()

	repo := NewPostgresRepository(db, db, nil)
	type attempt struct {
		courierID string
		result    domain.OrderTransitionResult
		err       error
	}
	attempts := make(chan attempt, len(couriers))
	var wg sync.WaitGroup
	for _, courierID := range couriers {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			result, transitionErr := repo.TransitionOrder(ctx, domain.OrderTransitionRequest{
				OrderID:             orderID,
				ActorID:             id,
				Actor:               domain.OrderActorCourier,
				TargetStatus:        domain.StatusAccepted,
				IdempotencyKey:      "courier-accept:" + orderID + ":" + id,
				CourierID:           id,
				ClearDispatchExpiry: true,
			})
			attempts <- attempt{courierID: id, result: result, err: transitionErr}
		}(courierID)
	}
	wg.Wait()
	close(attempts)

	winner := ""
	applied := 0
	for a := range attempts {
		if a.err != nil {
			t.Fatalf("courier %s transition error: %v", a.courierID, a.err)
		}
		if a.result.Applied {
			applied++
			winner = a.courierID
		}
	}
	if applied != 1 {
		t.Fatalf("expected exactly one applied accept, got %d", applied)
	}

	var status string
	var stateVersion int64
	if err := db.QueryRowContext(ctx, `SELECT status, state_version FROM orders WHERE id = $1`, orderID).Scan(&status, &stateVersion); err != nil {
		t.Fatalf("read accepted order: %v", err)
	}
	if status != string(domain.StatusAccepted) || stateVersion != 2 {
		t.Fatalf("accept mismatch: status=%s state_version=%d", status, stateVersion)
	}
	var legStatus, legCourier string
	if err := db.QueryRowContext(ctx, `SELECT status, courier_id::text FROM order_legs WHERE order_id = $1`, orderID).Scan(&legStatus, &legCourier); err != nil {
		t.Fatalf("read accepted leg: %v", err)
	}
	if legStatus != string(domain.StatusAssigned) || legCourier != winner {
		t.Fatalf("leg mismatch: status=%s courier=%s winner=%s", legStatus, legCourier, winner)
	}
	var eventCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM order_events WHERE order_id = $1`, orderID).Scan(&eventCount); err != nil {
		t.Fatalf("count accept events: %v", err)
	}
	if eventCount != 1 {
		t.Fatalf("expected one accept audit event, got %d", eventCount)
	}

	replay, err := repo.TransitionOrder(ctx, domain.OrderTransitionRequest{
		OrderID:             orderID,
		ActorID:             winner,
		Actor:               domain.OrderActorCourier,
		TargetStatus:        domain.StatusAccepted,
		IdempotencyKey:      "courier-accept:" + orderID + ":" + winner,
		CourierID:           winner,
		ClearDispatchExpiry: true,
	})
	if err != nil {
		t.Fatalf("winner replay: %v", err)
	}
	if !replay.Replayed {
		t.Fatalf("winner retry must replay the committed transition, got %#v", replay)
	}
}

// AUD-002: a batch accept is all-or-nothing. The second order in this batch is
// terminal, so the whole transaction must roll back and leave the first order
// untouched.
func TestPostgresTransitionBatchRollsBackOnPartialFailure(t *testing.T) {
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL is not configured")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	defer db.Close()
	ctx := context.Background()

	var customerID, courierID string
	if err := db.QueryRowContext(ctx, `SELECT id::text FROM users ORDER BY id LIMIT 1`).Scan(&customerID); err != nil {
		t.Fatalf("find fixture customer: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT id::text FROM users ORDER BY id OFFSET 1 LIMIT 1`).Scan(&courierID); err != nil {
		t.Fatalf("find fixture courier: %v", err)
	}

	batchID := uuid.NewString()
	firstID := uuid.NewString()
	secondID := uuid.NewString()
	insert := func(orderID, status string) {
		// LEG-2026-001: order+leg share one transaction so the deferred trigger
		// sees a complete pair at commit.
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatalf("begin fixture tx: %v", err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO orders
				(id, order_number, customer_id, model, status, pickup_location, pickup_address,
				 dropoff_location, dropoff_address, base_price_idr, total_price_idr, ppn_idr, mdr_idr,
				 service_category, batch_id)
			VALUES ($1, $2, $3, 'p2p', $4,
				ST_SetSRID(ST_MakePoint(106.8, -6.2), 4326), 'pickup batch rollback',
				ST_SetSRID(ST_MakePoint(106.81, -6.21), 4326), 'dropoff batch rollback',
				100000, 100000, 0, 0, 'package_on_demand', $5)`,
			orderID, "transition-batch-"+orderID[:12], customerID, status, batchID); err != nil {
			_ = tx.Rollback()
			t.Fatalf("insert fixture order %s: %v", orderID, err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO order_legs (order_id, leg_number, status, assigned_fee_idr)
			VALUES ($1, 1, $2, 10000)`, orderID, status); err != nil {
			_ = tx.Rollback()
			t.Fatalf("insert fixture leg %s: %v", orderID, err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatalf("commit fixture %s: %v", orderID, err)
		}
	}
	insert(firstID, "searching")
	insert(secondID, "cancelled")
	defer func() {
		_, _ = db.ExecContext(ctx, `DELETE FROM order_events WHERE order_id = ANY($1)`, pq.Array([]string{firstID, secondID}))
		_, _ = db.ExecContext(ctx, `DELETE FROM order_legs WHERE order_id = ANY($1)`, pq.Array([]string{firstID, secondID}))
		_, _ = db.ExecContext(ctx, `DELETE FROM orders WHERE id = ANY($1)`, pq.Array([]string{firstID, secondID}))
	}()

	repo := NewPostgresRepository(db, db, nil)
	_, err = repo.TransitionOrderBatch(ctx, []domain.OrderTransitionRequest{
		{
			OrderID:        firstID,
			ActorID:        courierID,
			Actor:          domain.OrderActorCourier,
			TargetStatus:   domain.StatusAccepted,
			IdempotencyKey: "courier-accept:" + firstID + ":" + courierID,
			CourierID:      courierID,
		},
		{
			OrderID:        secondID,
			ActorID:        courierID,
			Actor:          domain.OrderActorCourier,
			TargetStatus:   domain.StatusAccepted,
			IdempotencyKey: "courier-accept:" + secondID + ":" + courierID,
			CourierID:      courierID,
		},
	})
	if err == nil {
		t.Fatal("batch with a terminal order must fail")
	}

	for _, id := range []string{firstID, secondID} {
		var status string
		var stateVersion int64
		if err := db.QueryRowContext(ctx, `SELECT status, state_version FROM orders WHERE id = $1`, id).Scan(&status, &stateVersion); err != nil {
			t.Fatalf("read order %s: %v", id, err)
		}
		if stateVersion != 1 {
			t.Fatalf("order %s state_version changed to %d on a rolled back batch", id, stateVersion)
		}
		if id == firstID && status != "searching" {
			t.Fatalf("first order must stay searching, got %s", status)
		}
		var courier sql.NullString
		if err := db.QueryRowContext(ctx, `SELECT courier_id::text FROM order_legs WHERE order_id = $1`, id).Scan(&courier); err != nil {
			t.Fatalf("read leg %s: %v", id, err)
		}
		if courier.Valid {
			t.Fatalf("order %s leg must stay unassigned after rollback", id)
		}
	}
	var eventCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM order_events WHERE order_id = ANY($1)`, pq.Array([]string{firstID, secondID})).Scan(&eventCount); err != nil {
		t.Fatalf("count batch events: %v", err)
	}
	if eventCount != 0 {
		t.Fatalf("rolled back batch wrote %d audit events", eventCount)
	}
}
