package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"tembus/order-service/internal/domain"
)

// uniquePhoneSuffix derives 8 stable digits from the order id so repeated
// runs never collide with the users_phone_number_key unique index.
func uniquePhoneSuffix(orderID string) string {
	hex := strings.ReplaceAll(orderID, "-", "")
	n, err := strconv.ParseUint(hex[:12], 16, 64)
	if err != nil {
		n = 0
	}
	return fmt.Sprintf("%08d", n%100000000)
}

// RH-011: boarding PIN gate on the ride driver_arrived -> on_trip edge, and
// auto-expiry of safety share tokens when the trip ends. Requires a real
// PostgreSQL with the migrations applied (see docs/task-evidence/RH-011.md);
// skipped when TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL is not configured.

func TestPostgresRideBoardingPINGate(t *testing.T) {
	db := openRideTransitionTestDB(t)
	ctx := context.Background()

	customerID := uuid.NewString()
	orderID := uuid.NewString()
	driverID := uuid.NewString()
	pinCustomerPhone := "+6281" + uniquePhoneSuffix(orderID) + "01"
	pinDriverPhone := "+6281" + uniquePhoneSuffix(orderID) + "02"
	if _, err := db.ExecContext(ctx, `
		INSERT INTO users (id, full_name, phone_number, password_hash, email, role)
		VALUES ($1, 'PIN Customer', $3, 'x', 'pin-customer-' || $4 || '@test.id', 'customer'),
		       ($2, 'PIN Driver', $5, 'x', 'pin-driver-' || $4 || '@test.id', 'courier')
		ON CONFLICT (id) DO NOTHING`, customerID, driverID, pinCustomerPhone, orderID[:8], pinDriverPhone); err != nil {
		t.Fatalf("seed users: %v", err)
	}

	// Ride order with a boarding PIN hash (as insertOrder would store it).
	pin := "7391"
	hash, err := domain.HashBoardingPIN(pin)
	if err != nil {
		t.Fatalf("hash pin: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO orders
			(id, order_number, customer_id, model, status, pickup_location, pickup_address,
			 dropoff_location, dropoff_address, base_price_idr, total_price_idr, ppn_idr, mdr_idr,
			 service_category, boarding_pin_hash)
		VALUES ($1, $2, $3, 'p2p', 'driver_arrived',
			ST_SetSRID(ST_MakePoint(106.8, -6.2), 4326), 'pickup pin test',
			ST_SetSRID(ST_MakePoint(106.81, -6.21), 4326), 'dropoff pin test',
			100000, 100000, 0, 0, 'ride_hailing', $4)`,
		orderID, "ride-pin-"+orderID[:12], customerID, hash); err != nil {
		t.Fatalf("insert ride order: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO order_legs (order_id, leg_number, status, courier_id, assigned_fee_idr)
		VALUES ($1, 1, 'assigned', $2, 10000)`, orderID, driverID); err != nil {
		t.Fatalf("insert ride leg: %v", err)
	}
	defer func() {
		_, _ = db.ExecContext(ctx, `DELETE FROM ride_boarding_pin_events WHERE order_id = $1`, orderID)
		_, _ = db.ExecContext(ctx, `DELETE FROM order_events WHERE order_id = $1`, orderID)
		_, _ = db.ExecContext(ctx, `DELETE FROM order_legs WHERE order_id = $1`, orderID)
		_, _ = db.ExecContext(ctx, `DELETE FROM orders WHERE id = $1`, orderID)
		_, _ = db.ExecContext(ctx, `DELETE FROM users WHERE id IN ($1, $2)`, customerID, driverID)
	}()

	repo := NewPostgresRepository(db, db, nil)
	transition := func(target domain.OrderStatus, boardingPIN string) error {
		_, err := repo.TransitionOrder(ctx, domain.OrderTransitionRequest{
			OrderID:      orderID,
			ActorID:      driverID,
			Actor:        domain.OrderActorCourier,
			TargetStatus: target,
			BoardingPIN:  boardingPIN,
		})
		return err
	}

	// 1) Missing PIN must fail closed.
	if err := transition(domain.StatusOnTrip, ""); !isBoardingPINError(err, domain.ErrBoardingPINRequired) {
		t.Fatalf("missing PIN must be rejected with ErrBoardingPINRequired, got %v", err)
	}

	// 2) Wrong PINs below the limit: invalid but not locked. The count follows
	// domain.DefaultBoardingPINMaxAttempts so tuning the policy does not leave
	// this test describing the old number.
	limit := domain.DefaultBoardingPINMaxAttempts
	for i := 0; i < limit-1; i++ {
		if err := transition(domain.StatusOnTrip, "0000"); !isBoardingPINError(err, domain.ErrBoardingPINInvalid) {
			t.Fatalf("wrong PIN attempt %d must be ErrBoardingPINInvalid, got %v", i+1, err)
		}
	}
	var attempts int
	if err := db.QueryRowContext(ctx, `SELECT boarding_pin_attempts FROM orders WHERE id = $1`, orderID).Scan(&attempts); err != nil {
		t.Fatalf("read attempts: %v", err)
	}
	if attempts != limit-1 {
		t.Fatalf("%d failed attempts must be counted, got %d", limit-1, attempts)
	}

	// 3) The wrong PIN that reaches the limit locks the edge, signal recorded.
	if err := transition(domain.StatusOnTrip, "0000"); !isBoardingPINError(err, domain.ErrBoardingPINLocked) {
		t.Fatalf("wrong PIN reaching the %d attempt limit must lock, got %v", limit, err)
	}
	var lockedUntil sql.NullTime
	if err := db.QueryRowContext(ctx, `SELECT boarding_pin_locked_until FROM orders WHERE id = $1`, orderID).Scan(&lockedUntil); err != nil {
		t.Fatalf("read lock: %v", err)
	}
	if !lockedUntil.Valid || !lockedUntil.Time.After(time.Now().UTC()) {
		t.Fatalf("lock must be in the future, got %v", lockedUntil)
	}
	var signals int
	if err := db.QueryRowContext(ctx,
		`SELECT count(*) FROM ride_boarding_pin_events WHERE order_id = $1 AND event = 'pin_locked'`, orderID).Scan(&signals); err != nil {
		t.Fatalf("read signals: %v", err)
	}
	if signals != 1 {
		t.Fatalf("lock transition must record exactly one signal, got %d", signals)
	}

	// 4) While locked, even the correct PIN is rejected.
	if err := transition(domain.StatusOnTrip, pin); !isBoardingPINError(err, domain.ErrBoardingPINLocked) {
		t.Fatalf("correct PIN while locked must still be rejected, got %v", err)
	}

	// 5) Admin clears the lock (manual review path) -> correct PIN passes and
	// the transition lands on on_trip.
	if _, err := db.ExecContext(ctx,
		`UPDATE orders SET boarding_pin_locked_until = NULL, boarding_pin_attempts = 0 WHERE id = $1`, orderID); err != nil {
		t.Fatalf("clear lock: %v", err)
	}
	if err := transition(domain.StatusOnTrip, pin); err != nil {
		t.Fatalf("correct PIN must start the trip: %v", err)
	}
	var status string
	if err := db.QueryRowContext(ctx, `SELECT status FROM orders WHERE id = $1`, orderID).Scan(&status); err != nil {
		t.Fatalf("read status: %v", err)
	}
	if status != string(domain.StatusOnTrip) {
		t.Fatalf("order must be on_trip after correct PIN, got %q", status)
	}
}

func TestPostgresRideShareTokenExpiresOnCompletion(t *testing.T) {
	db := openRideTransitionTestDB(t)
	ctx := context.Background()

	customerID := uuid.NewString()
	orderID := uuid.NewString()
	driverID := uuid.NewString()
	shareCustomerPhone := "+6281" + uniquePhoneSuffix(orderID) + "03"
	shareDriverPhone := "+6281" + uniquePhoneSuffix(orderID) + "04"
	if _, err := db.ExecContext(ctx, `
		INSERT INTO users (id, full_name, phone_number, password_hash, email, role)
		VALUES ($1, 'Share Customer', $3, 'x', 'share-customer-' || $4 || '@test.id', 'customer'),
		       ($2, 'Share Driver', $5, 'x', 'share-driver-' || $4 || '@test.id', 'courier')
		ON CONFLICT (id) DO NOTHING`, customerID, driverID, shareCustomerPhone, orderID[:8], shareDriverPhone); err != nil {
		t.Fatalf("seed users: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO orders
			(id, order_number, customer_id, model, status, pickup_location, pickup_address,
			 dropoff_location, dropoff_address, base_price_idr, total_price_idr, ppn_idr, mdr_idr,
			 service_category)
		VALUES ($1, $2, $3, 'p2p', 'on_trip',
			ST_SetSRID(ST_MakePoint(106.8, -6.2), 4326), 'pickup share test',
			ST_SetSRID(ST_MakePoint(106.81, -6.21), 4326), 'dropoff share test',
			100000, 100000, 0, 0, 'ride_hailing')`,
		orderID, "ride-share-"+orderID[:12], customerID); err != nil {
		t.Fatalf("insert ride order: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO order_legs (order_id, leg_number, status, courier_id, assigned_fee_idr)
		VALUES ($1, 1, 'assigned', $2, 10000)`, orderID, driverID); err != nil {
		t.Fatalf("insert ride leg: %v", err)
	}
	// RH-006 gate: completion settles from a finalized offer snapshot, so the
	// fixture must provide one (same shape as the settlement integration test).
	if _, err := db.ExecContext(ctx, `
		INSERT INTO driver_offer_snapshots
			(order_id, driver_id, offer_seq, dispatch_mode, distance_basis, pickup_distance_m,
			 fare_amount_idr, commission_rate_bps, commission_floor_amount_idr, max_subsidy_per_order_idr,
			 pickup_incentive_amount_idr, incentive_from_commission_idr, incentive_from_promo_idr,
			 incentive_unfunded_idr, funding_source, platform_commission_amount_idr, driver_net_payout_idr,
			 pricing_policy_version, status, finalized_at)
		VALUES ($1, $2, 1, 'STANDARD', 'live_gps_at_offer', 1500,
			 100000, 800, 0, 0,
			 0, 0, 0,
			 0, 'NONE', 80000, 20000,
			 1, 'finalized', NOW())`, orderID, driverID); err != nil {
		t.Fatalf("insert offer snapshot: %v", err)
	}
	// A live share token with a far-future TTL.
	tokenHash := "deadbeef" + orderID[:8]
	farFuture := time.Now().UTC().Add(24 * time.Hour)
	if _, err := db.ExecContext(ctx, `
		INSERT INTO safety_share_tokens (order_id, issuer_id, token_hash, expires_at)
		VALUES ($1, $2, $3, $4)`, orderID, customerID, tokenHash, farFuture); err != nil {
		t.Fatalf("insert share token: %v", err)
	}
	defer func() {
		_, _ = db.ExecContext(ctx, `DELETE FROM driver_offer_snapshots WHERE order_id = $1`, orderID)
		_, _ = db.ExecContext(ctx, `DELETE FROM safety_share_tokens WHERE order_id = $1`, orderID)
		_, _ = db.ExecContext(ctx, `DELETE FROM order_events WHERE order_id = $1`, orderID)
		_, _ = db.ExecContext(ctx, `DELETE FROM order_legs WHERE order_id = $1`, orderID)
		_, _ = db.ExecContext(ctx, `DELETE FROM orders WHERE id = $1`, orderID)
		_, _ = db.ExecContext(ctx, `DELETE FROM users WHERE id IN ($1, $2)`, customerID, driverID)
	}()

	repo := NewPostgresRepository(db, db, nil)
	if _, err := repo.TransitionOrder(ctx, domain.OrderTransitionRequest{
		OrderID:      orderID,
		ActorID:      customerID,
		Actor:        domain.OrderActorPlatform,
		TargetStatus: domain.StatusCompleted,
	}); err != nil {
		t.Fatalf("complete trip: %v", err)
	}

	var expiresAt time.Time
	if err := db.QueryRowContext(ctx,
		`SELECT expires_at FROM safety_share_tokens WHERE order_id = $1 AND revoked_at IS NULL`, orderID).Scan(&expiresAt); err != nil {
		t.Fatalf("read share token: %v", err)
	}
	if expiresAt.After(time.Now().UTC().Add(time.Minute)) {
		t.Fatalf("share token must expire at trip completion, got %v", expiresAt)
	}
}

func isBoardingPINError(err error, target error) bool {
	if err == nil {
		return false
	}
	return err.Error() == target.Error()
}
