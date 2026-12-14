package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
)

// F5 sapuan auto-cancel kontrak tunggu.
//
// Yang diuji di sini bukan "apakah kode berjalan", melainkan tiga hal yang kalau
// salah akan merugikan orang: order yang BELUM lewat kelonggaran tidak boleh
// dibatalkan, uangnya harus berpindah ke pihak yang benar, dan menjalankan
// sapuan dua kali tidak boleh mengkredit driver dua kali.

func openSweepTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL tidak diset")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.Ping(); err != nil {
		t.Fatalf("ping db: %v", err)
	}
	return db
}

func sweepUsers(t *testing.T, ctx context.Context, db *sql.DB) (customerID, driverID string) {
	t.Helper()
	if err := db.QueryRowContext(ctx, `SELECT id::text FROM users ORDER BY id LIMIT 1`).Scan(&customerID); err != nil {
		t.Fatalf("find customer fixture: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT id::text FROM users ORDER BY id OFFSET 1 LIMIT 1`).Scan(&driverID); err != nil {
		t.Fatalf("find driver fixture: %v", err)
	}
	return customerID, driverID
}

// insertWaitingContractOrder membuat order ride dengan kontrak tunggu yang
// berakhir pada waktu tertentu, beserta satu leg yang menunjuk ke driver.
func insertWaitingContractOrder(t *testing.T, ctx context.Context, tx *sql.Tx, customerID, driverID string, endsAt time.Time, prepaidIDR, fareIDR int64) string {
	t.Helper()
	orderID := uuid.NewString()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO orders
			(id, order_number, customer_id, model, status, pickup_location, pickup_address,
			 dropoff_location, dropoff_address, base_price_idr, total_price_idr, ppn_idr, mdr_idr,
			 service_category, waiting_block_minutes, waiting_prepaid_idr,
			 waiting_contract_started_at, waiting_contract_ends_at, waiting_policy_version)
		VALUES ($1, $2, $3, 'ride_hailing', 'offered',
			ST_SetSRID(ST_MakePoint(106.8, -6.2), 4326), 'pickup waiting contract',
			ST_SetSRID(ST_MakePoint(106.81, -6.21), 4326), 'dropoff waiting contract',
			$4, $4, 0, 0, 'ride_hailing', 10, $5, $6, $7, 1)`,
		orderID, "ride-waiting-"+orderID[:12], customerID, fareIDR, prepaidIDR,
		endsAt.Add(-10*time.Minute), endsAt); err != nil {
		t.Fatalf("insert waiting contract order: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO order_legs (order_id, leg_number, courier_id, status, assigned_fee_idr, assigned_at)
		VALUES ($1, 1, $2, 'assigned', 0, $3)`, orderID, driverID, endsAt.Add(-10*time.Minute)); err != nil {
		t.Fatalf("insert waiting contract leg: %v", err)
	}
	return orderID
}

func driverWalletBalance(ctx context.Context, tx *sql.Tx, driverID string) (int64, error) {
	var balance int64
	err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(balance), 0) FROM courier_wallets WHERE courier_id = $1`, driverID).Scan(&balance)
	return balance, err
}

func TestRideWaitingContractSweepOnlyTakesExpiredContracts(t *testing.T) {
	db := openSweepTestDB(t)
	defer func() { _ = db.Close() }()
	ctx := context.Background()
	customerID, driverID := sweepUsers(t, ctx, db)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	// Sudah lewat jauh: harus tersapu.
	expiredID := insertWaitingContractOrder(t, ctx, tx, customerID, driverID, now.Add(-10*time.Minute), 3_000, 13_260)
	// Baru habis, masih di dalam kelonggaran 60 detik: TIDAK boleh tersapu.
	withinGraceID := insertWaitingContractOrder(t, ctx, tx, customerID, driverID, now.Add(-30*time.Second), 3_000, 13_260)
	// Masih berjalan: TIDAK boleh tersapu.
	runningID := insertWaitingContractOrder(t, ctx, tx, customerID, driverID, now.Add(5*time.Minute), 3_000, 13_260)

	candidates, err := FindExpiredRideWaitingContracts(ctx, tx, now, 60, 100)
	if err != nil {
		t.Fatalf("find expired: %v", err)
	}

	found := make(map[string]bool, len(candidates))
	for _, c := range candidates {
		found[c.OrderID] = true
		// Pemilik refund harus ikut terbaca dari sapuan; tanpa ini refund tidak
		// punya tujuan dan kolom refunds.user_id akan menolaknya.
		if c.CustomerID == "" {
			t.Fatalf("kandidat %s tidak membawa CustomerID", c.OrderID)
		}
	}
	if !found[expiredID] {
		t.Fatal("kontrak yang sudah lewat kelonggaran tidak tersapu")
	}
	if found[withinGraceID] {
		t.Fatal("kontrak yang masih di dalam kelonggaran ikut tersapu — penumpang kehilangan perjalanan karena selisih detik")
	}
	if found[runningID] {
		t.Fatal("kontrak yang masih berjalan ikut tersapu")
	}
}

func TestRideWaitingContractSweepSplitsMoneyCorrectly(t *testing.T) {
	db := openSweepTestDB(t)
	defer func() { _ = db.Close() }()
	ctx := context.Background()
	customerID, driverID := sweepUsers(t, ctx, db)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	const prepaid, fare = int64(3_000), int64(13_260)

	balanceBefore, err := driverWalletBalance(ctx, tx, driverID)
	if err != nil {
		t.Fatalf("wallet before: %v", err)
	}

	orderID := insertWaitingContractOrder(t, ctx, tx, customerID, driverID, now.Add(-10*time.Minute), prepaid, fare)
	candidate := RideWaitingContractSweepCandidate{
		OrderID:        orderID,
		DriverID:       driverID,
		CustomerID:     customerID,
		BlockMinutes:   10,
		PrepaidIDR:     prepaid,
		FarePrepaidIDR: fare,
		PolicyVersion:  1,
	}

	result, err := CancelRideWaitingContract(ctx, tx, candidate, now)
	if err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if result.DriverWaitingIDR != prepaid {
		t.Fatalf("driver menerima %d, mau %d (uang tunggu penuh)", result.DriverWaitingIDR, prepaid)
	}
	if result.CustomerRefundIDR != fare {
		t.Fatalf("penumpang dikembalikan %d, mau %d (fare penuh)", result.CustomerRefundIDR, fare)
	}

	// Dompet driver bertambah tepat sebesar uang tunggu — tidak lebih.
	balanceAfter, err := driverWalletBalance(ctx, tx, driverID)
	if err != nil {
		t.Fatalf("wallet after: %v", err)
	}
	if balanceAfter-balanceBefore != prepaid {
		t.Fatalf("dompet driver berubah %d, mau %d", balanceAfter-balanceBefore, prepaid)
	}

	// Refund tercatat dengan pembagian yang bisa dibaca rekonsiliasi.
	var refundAmount, cancellationFee int64
	var status string
	if err := tx.QueryRowContext(ctx, `
		SELECT amount_idr, cancellation_fee_idr, status FROM refunds WHERE order_id = $1`, orderID).
		Scan(&refundAmount, &cancellationFee, &status); err != nil {
		t.Fatalf("read refund: %v", err)
	}
	if refundAmount != fare {
		t.Fatalf("refund amount = %d, mau %d", refundAmount, fare)
	}
	if cancellationFee != prepaid {
		t.Fatalf("cancellation fee = %d, mau %d (uang tunggu milik driver)", cancellationFee, prepaid)
	}
	if status != "pending" {
		t.Fatalf("status refund = %q, mau pending (belum diproses gateway)", status)
	}

	// Order ditandai batal beserta angka pembagiannya.
	var orderStatus string
	var forfeited, refunded int64
	var cancelledAt sql.NullTime
	if err := tx.QueryRowContext(ctx, `
		SELECT status, waiting_forfeited_idr, waiting_refunded_idr, waiting_cancelled_at
		  FROM orders WHERE id = $1`, orderID).Scan(&orderStatus, &forfeited, &refunded, &cancelledAt); err != nil {
		t.Fatalf("read order: %v", err)
	}
	if orderStatus != "cancelled" {
		t.Fatalf("status order = %q, mau cancelled", orderStatus)
	}
	if forfeited != prepaid || refunded != fare {
		t.Fatalf("pembagian tersimpan forfeited=%d refunded=%d, mau %d/%d", forfeited, refunded, prepaid, fare)
	}
	if !cancelledAt.Valid {
		t.Fatal("waiting_cancelled_at tidak terisi")
	}
}

func TestRideWaitingContractSweepIsIdempotent(t *testing.T) {
	// Worker bisa berjalan dua kali, atau dua replika bersamaan. Pembatalan kedua
	// tidak boleh mengkredit driver dua kali.
	db := openSweepTestDB(t)
	defer func() { _ = db.Close() }()
	ctx := context.Background()
	customerID, driverID := sweepUsers(t, ctx, db)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	const prepaid, fare = int64(5_000), int64(20_000)
	orderID := insertWaitingContractOrder(t, ctx, tx, customerID, driverID, now.Add(-10*time.Minute), prepaid, fare)

	candidate := RideWaitingContractSweepCandidate{
		OrderID: orderID, DriverID: driverID, CustomerID: customerID, BlockMinutes: 20,
		PrepaidIDR: prepaid, FarePrepaidIDR: fare, PolicyVersion: 1,
	}
	if _, err := CancelRideWaitingContract(ctx, tx, candidate, now); err != nil {
		t.Fatalf("first cancel: %v", err)
	}
	balanceAfterFirst, err := driverWalletBalance(ctx, tx, driverID)
	if err != nil {
		t.Fatalf("wallet after first: %v", err)
	}

	// Percobaan kedua harus ditolak, bukan menghasilkan kredit baru.
	if _, err := CancelRideWaitingContract(ctx, tx, candidate, now); err == nil {
		t.Fatal("pembatalan kedua diterima, mau ditolak")
	}
	balanceAfterSecond, err := driverWalletBalance(ctx, tx, driverID)
	if err != nil {
		t.Fatalf("wallet after second: %v", err)
	}
	if balanceAfterSecond != balanceAfterFirst {
		t.Fatalf("pembatalan kedua mengubah dompet: %d -> %d (driver dikredit dua kali)",
			balanceAfterFirst, balanceAfterSecond)
	}

	var refundCount int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM refunds WHERE order_id = $1`, orderID).Scan(&refundCount); err != nil {
		t.Fatalf("count refunds: %v", err)
	}
	if refundCount != 1 {
		t.Fatalf("refund tercatat %d kali, mau 1", refundCount)
	}
}

func TestRideWaitingContractSweepRefusesNegativeAmounts(t *testing.T) {
	db := openSweepTestDB(t)
	defer func() { _ = db.Close() }()
	ctx := context.Background()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	candidate := RideWaitingContractSweepCandidate{
		OrderID: uuid.NewString(), DriverID: uuid.NewString(), BlockMinutes: 10,
		PrepaidIDR: -1, FarePrepaidIDR: 1000,
	}
	if _, err := CancelRideWaitingContract(ctx, tx, candidate, now); err == nil {
		t.Fatal("nominal negatif diterima, mau ditolak")
	}
}
