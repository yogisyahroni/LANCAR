package repository

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"tembus/order-service/internal/domain"

	"github.com/google/uuid"
)

// L1 / Perpres 27/2026 Pasal 12: settlement is the second enforcement layer for
// the 8% application-fee ceiling. The publish-time check refuses a rate above the
// cap, but the snapshot is a stored row — it can predate a policy change or be
// altered outside the admin console — so money must not move on an unlawful one.
//
// These tests exist because the ceiling being present in the code is not the same
// as the ceiling stopping a journal. The settlement suite passed unchanged when the
// check was added, precisely because no existing fixture marks its order as MOTOR;
// without a test that sets the class, the check could be deleted and nothing would
// notice.

// insertRideSettlementOrderWithClass mirrors insertRideSettlementOrder but records
// the vehicle class, which is what scopes the motorcycle ceiling.
func insertRideSettlementOrderWithClass(t *testing.T, ctx context.Context, tx *sql.Tx, customerID, vehicleClass string) string {
	t.Helper()
	orderID := uuid.NewString()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO orders
			(id, order_number, customer_id, model, status, pickup_location, pickup_address,
			 dropoff_location, dropoff_address, base_price_idr, total_price_idr, ppn_idr, mdr_idr,
			 service_category, vehicle_type_target)
		VALUES ($1, $2, $3, 'ride_hailing', 'on_trip',
			ST_SetSRID(ST_MakePoint(106.8, -6.2), 4326), 'pickup commission ceiling',
			ST_SetSRID(ST_MakePoint(106.81, -6.21), 4326), 'dropoff commission ceiling',
			30000, 30000, 0, 0, 'ride_hailing', $4)`,
		orderID, "ride-ceiling-"+orderID[:12], customerID, vehicleClass); err != nil {
		t.Fatalf("insert ride order with class %s: %v", vehicleClass, err)
	}
	return orderID
}

func rideCeilingRequest(orderID, driverID string) domain.OrderTransitionRequest {
	return domain.OrderTransitionRequest{
		OrderID:        orderID,
		ActorID:        driverID,
		Actor:          domain.OrderActorCourier,
		TargetStatus:   domain.StatusCompleted,
		IdempotencyKey: "ride-complete:" + orderID,
	}
}

// A motorcycle settlement whose platform fee is above 8% of the customer total must
// be refused and must book nothing.
func TestRideSettlementRefusesMotorCommissionAboveCeiling(t *testing.T) {
	db := openRideTransitionTestDB(t)
	ctx := context.Background()
	customerID, driverID := rideSettlementUsers(t, ctx, db)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	orderID := insertRideSettlementOrderWithClass(t, ctx, tx, customerID, domain.RideVehicleMotor)

	// Measured before the settlement attempt, not assumed to be zero. This driver is
	// the shared fixture pair every test in this package uses (rideSettlementUsers
	// picks ORDER BY id), and fixture_cleanup_test.go deliberately keeps money
	// residue for orders that minted history rather than deleting it. Asserting an
	// absolute zero therefore tests the database's accumulated leftovers, not this
	// settlement: it passed locally where the wallet row was absent and failed in CI
	// where an earlier test had left 20.000 on the same driver.
	balanceBefore := rideDriverWalletBalance(t, ctx, tx, driverID)

	// Total 100.000, commission 9.000: 9% of the total, above the 8% ceiling.
	// The snapshot balances (100.000 = payout 91.000 + commission 9.000), so the
	// only rule that can refuse it is the ceiling.
	const fare, commission = 100_000, 9_000
	insertRideSettlementSnapshot(t, ctx, tx, orderID, driverID, "STANDARD", "live_gps_at_offer",
		fare, commission, 0, 0, 0, 0, "NONE", 0)

	order := lockedOrderTransition{ID: orderID, Currency: "IDR", CurrencyMinorUnit: 0}
	_, err = insertRideSettlementLedger(ctx, tx, order, rideCeilingRequest(orderID, driverID))
	if err == nil {
		t.Fatal("a 9% motorcycle commission settled; the ceiling is not enforced at settlement")
	}
	if !errors.Is(err, domain.ErrRideCommissionAboveCeiling) {
		t.Fatalf("error = %v, want ErrRideCommissionAboveCeiling", err)
	}

	// Refusing is not enough: no journal and no wallet movement may survive.
	var journalCount int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM ledger_journals WHERE idempotency_key = $1`, "settle:"+orderID).Scan(&journalCount); err != nil {
		t.Fatalf("count journals: %v", err)
	}
	if journalCount != 0 {
		t.Fatalf("an over-ceiling settlement booked %d journals", journalCount)
	}
	// The invariant is that this refused settlement moved nothing. Checking the
	// delta proves exactly that while staying independent of whatever residue other
	// tests legitimately left behind; the previous absolute-zero form was strictly
	// weaker because it could only hold in an empty database.
	balanceAfter := rideDriverWalletBalance(t, ctx, tx, driverID)
	if balanceAfter != balanceBefore {
		t.Fatalf("an over-ceiling settlement moved the driver wallet from %d to %d", balanceBefore, balanceAfter)
	}
}

// Exactly at the ceiling must settle. A cap that also refuses the lawful boundary
// would block compliant configurations.
func TestRideSettlementAcceptsMotorCommissionExactlyAtCeiling(t *testing.T) {
	db := openRideTransitionTestDB(t)
	ctx := context.Background()
	customerID, driverID := rideSettlementUsers(t, ctx, db)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	orderID := insertRideSettlementOrderWithClass(t, ctx, tx, customerID, domain.RideVehicleMotor)

	// Total 100.000, commission 8.000: exactly 8%.
	const fare, commission = 100_000, 8_000
	insertRideSettlementSnapshot(t, ctx, tx, orderID, driverID, "STANDARD", "live_gps_at_offer",
		fare, commission, 0, 0, 0, 0, "NONE", 0)

	order := lockedOrderTransition{ID: orderID, Currency: "IDR", CurrencyMinorUnit: 0}
	journalID, err := insertRideSettlementLedger(ctx, tx, order, rideCeilingRequest(orderID, driverID))
	if err != nil {
		t.Fatalf("a commission exactly at the ceiling must settle: %v", err)
	}
	if journalID == uuid.Nil {
		t.Fatal("settlement at the ceiling must book a journal")
	}
}

// Cars are outside the Perpres cap (L2). A car commission above 8% must still
// settle: the ceiling is a motorcycle rule, and applying it fleet-wide would break
// the car vertical on its first lawful rate above 8%.
func TestRideSettlementAllowsCarCommissionAboveCeiling(t *testing.T) {
	db := openRideTransitionTestDB(t)
	ctx := context.Background()
	customerID, driverID := rideSettlementUsers(t, ctx, db)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	orderID := insertRideSettlementOrderWithClass(t, ctx, tx, customerID, domain.RideVehicleCar)

	// Total 100.000, commission 15.000: above the motorcycle ceiling and lawful
	// for a car.
	const fare, commission = 100_000, 15_000
	insertRideSettlementSnapshot(t, ctx, tx, orderID, driverID, "STANDARD", "live_gps_at_offer",
		fare, commission, 0, 0, 0, 0, "NONE", 0)

	order := lockedOrderTransition{ID: orderID, Currency: "IDR", CurrencyMinorUnit: 0}
	if _, err := insertRideSettlementLedger(ctx, tx, order, rideCeilingRequest(orderID, driverID)); err != nil {
		t.Fatalf("a car commission above 8%% must still settle: %v", err)
	}
}
