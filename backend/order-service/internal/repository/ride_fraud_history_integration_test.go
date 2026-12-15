package repository

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

// RH-016 scope item 4: the fraud rule now looks at boarding-PIN lockouts and
// route-deviation alerts, so `ListRecentTripsByCourier` has to actually return
// those two facts.
//
// This is an integration test on purpose. The rule is pure and already unit
// tested, but a rule can only fire if the read path supplies the data. Without
// this test the signals would pass in unit tests and stay dead in production —
// which is exactly the failure mode this test exists to prevent.

func TestListRecentTripsByCourierReportsPINLockoutAndRouteDeviation(t *testing.T) {
	db := openRideTransitionTestDB(t)
	ctx := context.Background()

	customerID := uuid.NewString()
	driverID := uuid.NewString()
	lockedOrderID := uuid.NewString()
	cleanOrderID := uuid.NewString()
	suffix := lockedOrderID[:8]

	if _, err := db.ExecContext(ctx, `
		INSERT INTO users (id, full_name, phone_number, password_hash, email, role)
		VALUES ($1, 'Fraud Customer', '+6281' || $3 || '11', 'x', 'fraud-cust-' || $3 || '@test.id', 'customer'),
		       ($2, 'Fraud Driver',   '+6281' || $3 || '12', 'x', 'fraud-drv-'  || $3 || '@test.id', 'courier')
		ON CONFLICT (id) DO NOTHING`, customerID, driverID, suffix); err != nil {
		t.Fatalf("seed users: %v", err)
	}

	// One completed ride whose PIN ended up locked.
	if _, err := db.ExecContext(ctx, `
		WITH new_order AS (
			INSERT INTO orders
				(id, order_number, customer_id, model, status, pickup_location, pickup_address,
				 dropoff_location, dropoff_address, base_price_idr, total_price_idr, ppn_idr, mdr_idr,
				 service_category, route_distance_meters, boarding_pin_locked_until)
			VALUES ($1, $2, $3, 'p2p', 'completed',
				ST_SetSRID(ST_MakePoint(106.8, -6.2), 4326), 'pickup fraud test',
				ST_SetSRID(ST_MakePoint(106.81, -6.21), 4326), 'dropoff fraud test',
				100000, 100000, 0, 0, 'ride_hailing', 9000, NOW())
			RETURNING id
		)
		INSERT INTO order_legs (order_id, leg_number, status, courier_id, assigned_at, assigned_fee_idr)
		SELECT id, 1, 'completed', $4, NOW(), 10000 FROM new_order`,
		lockedOrderID, "ride-fraud-"+suffix, customerID, driverID); err != nil {
		t.Fatalf("insert locked-pin order: %v", err)
	}

	// One completed ride with no lockout and no alert, as the control case.
	if _, err := db.ExecContext(ctx, `
		WITH new_order AS (
			INSERT INTO orders
				(id, order_number, customer_id, model, status, pickup_location, pickup_address,
				 dropoff_location, dropoff_address, base_price_idr, total_price_idr, ppn_idr, mdr_idr,
				 service_category, route_distance_meters)
			VALUES ($1, $2, $3, 'p2p', 'completed',
				ST_SetSRID(ST_MakePoint(106.8, -6.2), 4326), 'pickup clean test',
				ST_SetSRID(ST_MakePoint(106.81, -6.21), 4326), 'dropoff clean test',
				100000, 100000, 0, 0, 'ride_hailing', 9000)
			RETURNING id
		)
		INSERT INTO order_legs (order_id, leg_number, status, courier_id, assigned_at, assigned_fee_idr)
		SELECT id, 1, 'completed', $4, NOW(), 10000 FROM new_order`,
		cleanOrderID, "ride-clean-"+suffix, customerID, driverID); err != nil {
		t.Fatalf("insert clean order: %v", err)
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO ride_safety_alerts (order_id, courier_id, alert_kind, reason)
		VALUES ($1, $2, $3, 'pengujian deviasi rute')`,
		lockedOrderID, driverID, domain.RideSafetyAlertRouteDeviation); err != nil {
		t.Fatalf("insert route deviation alert: %v", err)
	}

	t.Cleanup(func() {
		_, _ = db.ExecContext(ctx, `DELETE FROM ride_safety_alerts WHERE order_id = $1`, lockedOrderID)
		deleteFixtureOrderCascade(t, db, lockedOrderID)
		deleteFixtureOrderCascade(t, db, cleanOrderID)
		_, _ = db.ExecContext(ctx, `DELETE FROM users WHERE id IN ($1, $2)`, customerID, driverID)
	})

	repo := NewPostgresRepository(db, db, nil)
	trips, err := repo.ListRecentTripsByCourier(ctx, driverID, time.Now().Add(-48*time.Hour), 50)
	if err != nil {
		t.Fatalf("ListRecentTripsByCourier: %v", err)
	}

	byOrder := map[string]domain.CourierTripSummary{}
	for _, trip := range trips {
		byOrder[trip.OrderID] = trip
	}

	locked, ok := byOrder[lockedOrderID]
	if !ok {
		t.Fatalf("trip dengan PIN terkunci tidak muncul di histori; dapat %d trip", len(trips))
	}
	if !locked.BoardingPINLocked {
		t.Error("BoardingPINLocked = false padahal boarding_pin_locked_until terisi; sinyal fraud tidak akan pernah menyala")
	}
	if !locked.RouteDeviationAlerted {
		t.Error("RouteDeviationAlerted = false padahal ada alert route_deviation; sinyal fraud tidak akan pernah menyala")
	}

	clean, ok := byOrder[cleanOrderID]
	if !ok {
		t.Fatalf("trip kontrol tidak muncul di histori")
	}
	if clean.BoardingPINLocked || clean.RouteDeviationAlerted {
		t.Errorf("trip tanpa lockout/alert dilaporkan lockout=%t deviasi=%t; ini akan memicu hold palsu",
			clean.BoardingPINLocked, clean.RouteDeviationAlerted)
	}
}
