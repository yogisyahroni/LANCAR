package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"github.com/google/uuid"
	_ "github.com/lib/pq"

	"tembus/merchant-service/internal/domain"
)

// Regression for BUG-MERCHANT-TRANSITION-001.
//
// TransitionOrder used `$1` both as an assigned value (SET status = $1) and as
// the right-hand side of string comparisons in CASE arms (`CASE WHEN $1 =
// 'preparing' ...`). Postgres deduced two different types for the same
// parameter and rejected the whole statement with
//
//	inconsistent types deduced for parameter $1 ... (42P08)
//
// so accepting a food order, marking it ready, and cancelling it all failed.
// The bug was invisible because the only test touching this path was skipped in
// CI. These tests exercise every target status that reaches the statement, so a
// future change that reintroduces the type ambiguity fails here immediately.

// transitionTestEnv returns the DSN and fixture IDs, skipping when absent.
func transitionTestEnv(t *testing.T) (string, string, string) {
	t.Helper()
	dsn := os.Getenv("TEMBUS_MERCHANT_FINANCE_TEST_DATABASE_URL")
	merchantID := os.Getenv("TEMBUS_MERCHANT_FINANCE_TEST_MERCHANT_ID")
	ownerID := os.Getenv("TEMBUS_MERCHANT_FINANCE_TEST_USER_ID")
	if dsn == "" || merchantID == "" || ownerID == "" {
		if os.Getenv("CI") != "" {
			t.Fatalf("merchant repository fixture env is required in CI (BUG-MERCHANT-TRANSITION-001 regression)")
		}
		t.Skip("skip: butuh TEMBUS_MERCHANT_FINANCE_TEST_DATABASE_URL + merchant/user fixture; jalankan dengan DSN untuk mengaktifkan")
	}
	return dsn, merchantID, ownerID
}

// insertPendingFoodOrder creates an order the same way the trigger demands: a
// terminal status first (terminal statuses are exempt from the execution-leg
// requirement), then the leg, then the move to pending_merchant.
func insertPendingFoodOrder(t *testing.T, ctx context.Context, db *sql.DB, merchantID, ownerID string) string {
	t.Helper()
	orderID := uuid.NewString()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO orders (
			id, order_number, customer_id, merchant_id, model, status,
			pickup_location, pickup_address, dropoff_location, dropoff_address,
			base_price_idr, total_price_idr, ppn_idr, mdr_idr,
			service_category, service_sub_type, service_code, prep_time_minutes
		) VALUES ($1, $2, $3, $4, 'p2p', 'delivered',
			ST_SetSRID(ST_MakePoint(106.797, -6.261), 4326), 'transition test pickup',
			ST_SetSRID(ST_MakePoint(106.798, -6.262), 4326), 'transition test dropoff',
			27500, 35000, 0, 0, 'food', 'food_delivery', 'food_delivery', 12)`,
		orderID, "mtt-"+orderID[:12], ownerID, merchantID); err != nil {
		t.Fatalf("insert seeded order: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO order_legs (order_id, leg_number, status, assigned_fee_idr)
		VALUES ($1, 1, 'pending', 0)`, orderID); err != nil {
		t.Fatalf("insert execution leg: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		UPDATE orders SET status = 'pending_merchant' WHERE id = $1`, orderID); err != nil {
		t.Fatalf("move order to pending_merchant: %v", err)
	}
	t.Cleanup(func() {
		// Pembersihan ini dulu menelan galatnya, dan galatnya SELALU terjadi:
		// order masih berstatus aktif (pending_merchant), sehingga
		// enforce_order_leg_lifecycle menolak menghapus leg 1 ("the leg is the
		// state of record the earnings ledger was written from"), lalu DELETE
		// orders gagal dengan order_legs_order_id_fkey. Akibatnya setiap order
		// uji tertinggal aktif, dan run berikutnya merah karena
		// refresh_merchant_enforcement_actions() melihat order aktif.
		//
		// Urutan yang benar: status terminal dulu, leg kedua, order terakhir -
		// dalam satu transaksi, karena trigger-nya DEFERRABLE.
		bg := context.Background()
		tx, err := db.BeginTx(bg, nil)
		if err != nil {
			t.Errorf("cleanup order fixture: mulai transaksi: %v", err)
			return
		}
		defer tx.Rollback()
		if _, err := tx.ExecContext(bg, `UPDATE orders SET status = 'cancelled' WHERE id = $1`, orderID); err != nil {
			t.Errorf("cleanup order fixture: set status terminal: %v", err)
			return
		}
		for _, q := range []string{
			`DELETE FROM order_events WHERE order_id = $1`,
			`DELETE FROM order_legs WHERE order_id = $1`,
			`DELETE FROM orders WHERE id = $1`,
		} {
			if _, err := tx.ExecContext(bg, q, orderID); err != nil {
				t.Errorf("cleanup order fixture (%s): %v", q, err)
				return
			}
		}
		if err := tx.Commit(); err != nil {
			t.Errorf("cleanup order fixture: commit: %v", err)
		}
	})
	return orderID
}

func orderStatus(t *testing.T, ctx context.Context, db *sql.DB, orderID string) string {
	t.Helper()
	var status string
	if err := db.QueryRowContext(ctx, `SELECT status FROM orders WHERE id = $1`, orderID).Scan(&status); err != nil {
		t.Fatalf("read order status: %v", err)
	}
	return status
}

func TestMerchantOrderTransitionAcceptsPendingOrder(t *testing.T) {
	dsn, merchantID, ownerID := transitionTestEnv(t)
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	// Jangan `defer db.Close()`: defer berjalan SEBELUM t.Cleanup, sehingga
	// setiap pembersihan baris mengenai database yang sudah tertutup
	// ("sql: database is closed") dan - karena galatnya ditelan - sisa barisnya
	// baru terlihat sebagai run kedua yang merah. t.Cleanup berjalan LIFO:
	// pendaftaran paling awal = eksekusi paling akhir.
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()

	orderID := insertPendingFoodOrder(t, ctx, db, merchantID, ownerID)
	repo, ok := NewPostgresMerchantOrderRepository(db, db).(domain.MerchantOrderTransitionRepository)
	if !ok {
		t.Fatal("merchant order repository does not implement the transition capability")
	}

	if err := repo.TransitionOrder(ctx, merchantID, orderID, "preparing", ownerID,
		"", "", "mtt-accept-"+orderID); err != nil {
		t.Fatalf("accept order (42P08 regression): %v", err)
	}
	if got := orderStatus(t, ctx, db, orderID); got != "preparing" {
		t.Fatalf("status after accept = %s, want preparing", got)
	}

	// The same statement runs again for the ready step; if the parameter typing
	// regressed, this second call would fail too.
	if err := repo.TransitionOrder(ctx, merchantID, orderID, "searching", ownerID,
		"", "", "mtt-ready-"+orderID); err != nil {
		t.Fatalf("mark ready (42P08 regression): %v", err)
	}
	if got := orderStatus(t, ctx, db, orderID); got != "searching" {
		t.Fatalf("status after ready = %s, want searching", got)
	}
}

func TestMerchantOrderTransitionCancelStoresReason(t *testing.T) {
	dsn, merchantID, ownerID := transitionTestEnv(t)
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	// Jangan `defer db.Close()`: defer berjalan SEBELUM t.Cleanup, sehingga
	// setiap pembersihan baris mengenai database yang sudah tertutup
	// ("sql: database is closed") dan - karena galatnya ditelan - sisa barisnya
	// baru terlihat sebagai run kedua yang merah. t.Cleanup berjalan LIFO:
	// pendaftaran paling awal = eksekusi paling akhir.
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()

	orderID := insertPendingFoodOrder(t, ctx, db, merchantID, ownerID)
	repo, ok := NewPostgresMerchantOrderRepository(db, db).(domain.MerchantOrderTransitionRepository)
	if !ok {
		t.Fatal("merchant order repository does not implement the transition capability")
	}

	// Cancel binds $2 and $3 as text inside NULLIF. That is the second place the
	// original bug hid, so it gets its own assertion.
	if err := repo.TransitionOrder(ctx, merchantID, orderID, "cancelled", ownerID,
		"out of stock", "bahan habis", "mtt-cancel-"+orderID); err != nil {
		t.Fatalf("cancel order (42P08 regression): %v", err)
	}
	if got := orderStatus(t, ctx, db, orderID); got != "cancelled" {
		t.Fatalf("status after cancel = %s, want cancelled", got)
	}
	var cancellationReason, rejectReason sql.NullString
	if err := db.QueryRowContext(ctx, `
		SELECT cancellation_reason, reject_reason FROM orders WHERE id = $1`, orderID).
		Scan(&cancellationReason, &rejectReason); err != nil {
		t.Fatalf("read cancellation columns: %v", err)
	}
	if !cancellationReason.Valid || cancellationReason.String != "out of stock" {
		t.Errorf("cancellation_reason = %v, want 'out of stock'", cancellationReason)
	}
	if !rejectReason.Valid || rejectReason.String != "bahan habis" {
		t.Errorf("reject_reason = %v, want 'bahan habis'", rejectReason)
	}
}

func TestMerchantOrderTransitionReplayIsIdempotent(t *testing.T) {
	dsn, merchantID, ownerID := transitionTestEnv(t)
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	// Jangan `defer db.Close()`: defer berjalan SEBELUM t.Cleanup, sehingga
	// setiap pembersihan baris mengenai database yang sudah tertutup
	// ("sql: database is closed") dan - karena galatnya ditelan - sisa barisnya
	// baru terlihat sebagai run kedua yang merah. t.Cleanup berjalan LIFO:
	// pendaftaran paling awal = eksekusi paling akhir.
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()

	orderID := insertPendingFoodOrder(t, ctx, db, merchantID, ownerID)
	repo, ok := NewPostgresMerchantOrderRepository(db, db).(domain.MerchantOrderTransitionRepository)
	if !ok {
		t.Fatal("merchant order repository does not implement the transition capability")
	}
	key := "mtt-replay-" + orderID

	// A replayed transition must be a no-op: the merchant's browser can retry
	// after a timeout, and replaying must not emit a second state change or a
	// second audit event for one decision.
	if err := repo.TransitionOrder(ctx, merchantID, orderID, "preparing", ownerID, "", "", key); err != nil {
		t.Fatalf("first accept: %v", err)
	}
	if err := repo.TransitionOrder(ctx, merchantID, orderID, "preparing", ownerID, "", "", key); err != nil {
		t.Fatalf("replayed accept must succeed as a no-op: %v", err)
	}
	var acceptedEvents int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM order_events WHERE order_id = $1 AND idempotency_key = $2`,
		orderID, key).Scan(&acceptedEvents); err != nil {
		t.Fatalf("count audit events: %v", err)
	}
	if acceptedEvents != 1 {
		t.Fatalf("replay produced %d audit events for one decision, want 1", acceptedEvents)
	}
	if got := orderStatus(t, ctx, db, orderID); got != "preparing" {
		t.Fatalf("status after replay = %s, want preparing", got)
	}
}

func TestMerchantOrderTransitionRejectsInvalidTarget(t *testing.T) {
	dsn, merchantID, ownerID := transitionTestEnv(t)
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	// Jangan `defer db.Close()`: defer berjalan SEBELUM t.Cleanup, sehingga
	// setiap pembersihan baris mengenai database yang sudah tertutup
	// ("sql: database is closed") dan - karena galatnya ditelan - sisa barisnya
	// baru terlihat sebagai run kedua yang merah. t.Cleanup berjalan LIFO:
	// pendaftaran paling awal = eksekusi paling akhir.
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()

	orderID := insertPendingFoodOrder(t, ctx, db, merchantID, ownerID)
	repo, ok := NewPostgresMerchantOrderRepository(db, db).(domain.MerchantOrderTransitionRepository)
	if !ok {
		t.Fatal("merchant order repository does not implement the transition capability")
	}

	// A merchant must not be able to jump straight to a delivered/paid state.
	for _, target := range []string{"delivered", "completed", "accepted"} {
		if err := repo.TransitionOrder(ctx, merchantID, orderID, target, ownerID,
			"", "", "mtt-bad-"+target+"-"+orderID); err == nil {
			t.Errorf("transition pending_merchant -> %s must be rejected", target)
		}
	}
	if got := orderStatus(t, ctx, db, orderID); got != "pending_merchant" {
		t.Fatalf("rejected transitions changed the status to %s", got)
	}
}
