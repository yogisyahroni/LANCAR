package repository

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

// F5: jam kontrak tunggu dimulai saat driver TIBA.
//
// Sebelum ini, kontrak punya blok, harga, dan sapuan, tetapi tidak ada yang
// menuliskan kapan kontraknya berjalan. Akibatnya `waiting_contract_ends_at`
// selalu kosong, sapuan tidak pernah menemukan order apa pun, dan auto-cancel
// tidak akan pernah terjadi walaupun semua bagian lain sudah benar. Test ini
// menutup rantai itu: transisi driver_arrived harus mengisi jamnya.
func TestPostgresDriverArrivedStartsWaitingContract(t *testing.T) {
	db := openRideTransitionTestDB(t)
	ctx := context.Background()

	var customerID string
	if err := db.QueryRowContext(ctx, `SELECT id::text FROM users ORDER BY id LIMIT 1`).Scan(&customerID); err != nil {
		t.Fatalf("find fixture user: %v", err)
	}

	orderID := uuid.NewString()
	const blockMinutes = 10
	const prepaid = int64(3_000)

	insertFixtureOrderWithLeg(t, db,
		func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `
				INSERT INTO orders
					(id, order_number, customer_id, model, status, pickup_location, pickup_address,
					 dropoff_location, dropoff_address, base_price_idr, total_price_idr, ppn_idr, mdr_idr,
					 service_category, waiting_block_minutes, waiting_prepaid_idr, waiting_policy_version)
				VALUES ($1, $2, $3, 'can_ride', 'accepted',
					ST_SetSRID(ST_MakePoint(106.8, -6.2), 4326), 'pickup waiting clock',
					ST_SetSRID(ST_MakePoint(106.81, -6.21), 4326), 'dropoff waiting clock',
					100000, 103000, 0, 0, 'ride_hailing', $4, $5, 1)`,
				orderID, "ride-wait-clock-"+orderID[:8], customerID, blockMinutes, prepaid)
			return err
		},
		func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `
				INSERT INTO order_legs (order_id, leg_number, status, courier_id, assigned_fee_idr, assigned_at)
				VALUES ($1, 1, 'assigned', $2, 10000, NOW())`, orderID, customerID)
			return err
		})
	defer func() {
		_, _ = db.ExecContext(ctx, `DELETE FROM order_events WHERE order_id = $1`, orderID)
		deleteFixtureOrderCascade(t, db, orderID)
	}()

	repo := NewPostgresRepository(db, db, nil)
	if _, err := repo.TransitionOrder(ctx, domain.OrderTransitionRequest{
		OrderID:        orderID,
		ActorID:        customerID,
		Actor:          domain.OrderActorCourier,
		TargetStatus:   domain.StatusDriverArrived,
		IdempotencyKey: "ride-arrived:" + orderID,
	}); err != nil {
		t.Fatalf("transisi driver_arrived: %v", err)
	}

	var arrivedAt sql.NullTime
	var startedAt, endsAt sql.NullTime
	if err := db.QueryRowContext(ctx, `
		SELECT driver_arrived_at, waiting_contract_started_at, waiting_contract_ends_at
		  FROM orders WHERE id = $1`, orderID).Scan(&arrivedAt, &startedAt, &endsAt); err != nil {
		t.Fatalf("read waiting clock: %v", err)
	}
	if !arrivedAt.Valid {
		t.Fatal("driver_arrived_at tidak terisi")
	}
	if !startedAt.Valid || !endsAt.Valid {
		t.Fatalf("jam kontrak tidak terisi padahal driver tiba: started=%v ends=%v", startedAt.Valid, endsAt.Valid)
	}
	// Jam kontrak mulai dari kedatangan, bukan dari waktu lain.
	if d := startedAt.Time.Sub(arrivedAt.Time); d > time.Second || d < -time.Second {
		t.Fatalf("kontrak mulai %s dari kedatangan, mau sama", d)
	}
	// Batasnya adalah blok yang dibeli penumpang.
	if d := endsAt.Time.Sub(startedAt.Time); d != blockMinutes*time.Minute {
		t.Fatalf("batas kontrak %s, mau %d menit", d, blockMinutes)
	}

	// Replay transisi yang sama tidak boleh menggeser batas menunggu.
	if _, err := repo.TransitionOrder(ctx, domain.OrderTransitionRequest{
		OrderID:        orderID,
		ActorID:        customerID,
		Actor:          domain.OrderActorCourier,
		TargetStatus:   domain.StatusDriverArrived,
		IdempotencyKey: "ride-arrived-replay:" + orderID,
	}); err != nil {
		t.Fatalf("replay driver_arrived: %v", err)
	}
	var endsAtAfterReplay time.Time
	if err := db.QueryRowContext(ctx, `SELECT waiting_contract_ends_at FROM orders WHERE id = $1`, orderID).Scan(&endsAtAfterReplay); err != nil {
		t.Fatalf("read waiting clock after replay: %v", err)
	}
	if !endsAtAfterReplay.Equal(endsAt.Time) {
		t.Fatalf("replay menggeser batas kontrak dari %s ke %s; penumpang kehilangan waktu karena event ganda",
			endsAt.Time.Format(time.RFC3339), endsAtAfterReplay.Format(time.RFC3339))
	}
}

// Order tanpa kontrak tunggu tidak boleh mendapat jam kontrak: kalau terisi,
// sapuan akan membatalkannya sebagai "penumpang tidak datang" padahal pemesan
// tidak pernah membeli waktu tunggu.
func TestPostgresDriverArrivedWithoutWaitingBlockLeavesNoContractClock(t *testing.T) {
	db := openRideTransitionTestDB(t)
	ctx := context.Background()

	var customerID string
	if err := db.QueryRowContext(ctx, `SELECT id::text FROM users ORDER BY id LIMIT 1`).Scan(&customerID); err != nil {
		t.Fatalf("find fixture user: %v", err)
	}

	orderID := uuid.NewString()
	insertFixtureOrderWithLeg(t, db,
		func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `
				INSERT INTO orders
					(id, order_number, customer_id, model, status, pickup_location, pickup_address,
					 dropoff_location, dropoff_address, base_price_idr, total_price_idr, ppn_idr, mdr_idr,
					 service_category)
				VALUES ($1, $2, $3, 'can_ride', 'accepted',
					ST_SetSRID(ST_MakePoint(106.8, -6.2), 4326), 'pickup no contract',
					ST_SetSRID(ST_MakePoint(106.81, -6.21), 4326), 'dropoff no contract',
					100000, 100000, 0, 0, 'ride_hailing')`,
				orderID, "ride-no-clock-"+orderID[:8], customerID)
			return err
		},
		func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `
				INSERT INTO order_legs (order_id, leg_number, status, courier_id, assigned_fee_idr, assigned_at)
				VALUES ($1, 1, 'assigned', $2, 10000, NOW())`, orderID, customerID)
			return err
		})
	defer func() {
		_, _ = db.ExecContext(ctx, `DELETE FROM order_events WHERE order_id = $1`, orderID)
		deleteFixtureOrderCascade(t, db, orderID)
	}()

	repo := NewPostgresRepository(db, db, nil)
	if _, err := repo.TransitionOrder(ctx, domain.OrderTransitionRequest{
		OrderID:        orderID,
		ActorID:        customerID,
		Actor:          domain.OrderActorCourier,
		TargetStatus:   domain.StatusDriverArrived,
		IdempotencyKey: "ride-no-contract-arrived:" + orderID,
	}); err != nil {
		t.Fatalf("transisi driver_arrived: %v", err)
	}

	var startedAt, endsAt sql.NullTime
	if err := db.QueryRowContext(ctx, `
		SELECT waiting_contract_started_at, waiting_contract_ends_at
		  FROM orders WHERE id = $1`, orderID).Scan(&startedAt, &endsAt); err != nil {
		t.Fatalf("read waiting clock: %v", err)
	}
	if startedAt.Valid || endsAt.Valid {
		t.Fatalf("order tanpa kontrak mendapat jam kontrak: started=%v ends=%v", startedAt.Valid, endsAt.Valid)
	}
}
