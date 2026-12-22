package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"tembus/order-service/internal/domain"
)

// Integration regressions for the placeholder-type sweep.
//
// The existing tests for these two methods use sqlmock, which matches SQL as a
// regular expression and never sends it to Postgres. That is exactly why the
// 42P08 failures survived: the statement was never parsed by the server. These
// tests execute the real statements, so a placeholder whose type cannot be
// deduced fails here immediately.
//
// Covered:
//   - UpdateStatusOptimistic (postgres_order_status_repository.go): the only
//     one of the pair that actually failed, because it has no
//     `AND status = $1` clause to pin the parameter type.
//   - SetVerificationStatus (ride_vehicle_repository.go): assigns
//     verification_status from $2 and compares $2 with 'approved'.

func openOrderStatusDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("TEMBUS_TEST_DATABASE_URL")
	}
	if dsn == "" {
		if os.Getenv("CI") != "" {
			t.Fatalf("database DSN is required in CI for the order status placeholder regression")
		}
		t.Skip("skip: butuh TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL / TEMBUS_TEST_DATABASE_URL; jalankan dengan DSN untuk mengaktifkan")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.Ping(); err != nil {
		t.Fatalf("ping db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// insertTransitionOrder seeds a food order in a terminal status first, then
// gives it an execution leg and moves it to the live status. Inserting a live
// status directly is refused by enforce_order_leg_lifecycle.
func insertTransitionOrder(t *testing.T, ctx context.Context, db *sql.DB) (string, int64) {
	t.Helper()
	orderID := uuid.NewString()
	merchantID := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_MERCHANT_ID")
	if merchantID == "" {
		merchantID = os.Getenv("TEMBUS_MERCHANT_FINANCE_TEST_MERCHANT_ID")
	}
	customerID := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_CUSTOMER_ID")
	if customerID == "" {
		customerID = os.Getenv("TEMBUS_MERCHANT_FINANCE_TEST_USER_ID")
	}
	// Resolve a real customer instead of failing later with
	// `invalid input syntax for type uuid: ""`. The merchant fixture's owner is
	// a merchant user, not a customer, so a query fallback is used when the env
	// var is absent.
	if customerID == "" {
		if err := db.QueryRowContext(ctx, `
			SELECT id::text FROM users WHERE role = 'customer' LIMIT 1`).Scan(&customerID); err != nil {
			if os.Getenv("CI") != "" {
				t.Fatalf("a customer fixture is required in CI: %v", err)
			}
			t.Skip("skip: tidak ada customer fixture")
		}
	}
	if merchantID == "" {
		if err := db.QueryRowContext(ctx, `
			SELECT id::text FROM merchants LIMIT 1`).Scan(&merchantID); err != nil {
			if os.Getenv("CI") != "" {
				t.Fatalf("a merchant fixture is required in CI: %v", err)
			}
			t.Skip("skip: tidak ada merchant fixture")
		}
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO orders (
			id, order_number, customer_id, merchant_id, model, status,
			pickup_location, pickup_address, dropoff_location, dropoff_address,
			base_price_idr, total_price_idr, ppn_idr, mdr_idr,
			service_category, service_sub_type, service_code, prep_time_minutes
		) VALUES ($1, $2, $3, $4, 'p2p', 'delivered',
			ST_SetSRID(ST_MakePoint(106.797, -6.261), 4326), 'sweep pickup',
			ST_SetSRID(ST_MakePoint(106.798, -6.262), 4326), 'sweep dropoff',
			27500, 35000, 0, 0, 'food', 'food_delivery', 'food_delivery', 12)`,
		orderID, "swp-"+orderID[:12], customerID, merchantID); err != nil {
		t.Fatalf("insert order: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO order_legs (order_id, leg_number, status, assigned_fee_idr)
		VALUES ($1, 1, 'pending', 0)`, orderID); err != nil {
		t.Fatalf("insert leg: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		UPDATE orders SET status = 'searching' WHERE id = $1`, orderID); err != nil {
		t.Fatalf("move order to searching: %v", err)
	}
	// state_version is bumped by a trigger, so the optimistic transition must be
	// given the value the database actually holds - assuming 1 here would turn a
	// correct implementation into a false failure.
	var currentVersion int64
	if err := db.QueryRowContext(ctx, `
		SELECT COALESCE(state_version, 1) FROM orders WHERE id = $1`, orderID).
		Scan(&currentVersion); err != nil {
		t.Fatalf("read state_version: %v", err)
	}
	t.Cleanup(func() {
		// Pembersihan ini dulu menelan galatnya, dan galatnya SELALU terjadi:
		// order masih berstatus aktif (searching/picked_up), sehingga
		// enforce_order_leg_lifecycle menolak menghapus leg 1 dan DELETE orders
		// gagal order_legs_order_id_fkey. Akibatnya order "swp-…" tertinggal
		// aktif pada merchant fixture BERSAMA, dan itu membuat
		// TestMerchantEnforcementIntegration di merchant-service merah pada
		// `make test` (refresh_merchant_enforcement_actions melihat order aktif
		// sehingga aksi paksa tetap pending_safe_completion) - padahal test itu
		// lulus bila merchant-service dijalankan sendiri.
		//
		// Urutan yang benar: status terminal dulu, lalu anak-anaknya, lalu
		// order, dalam satu transaksi (trigger-nya DEFERRABLE).
		bg := context.Background()
		tx, err := db.BeginTx(bg, nil)
		if err != nil {
			t.Errorf("cleanup order placeholder: mulai transaksi: %v", err)
			return
		}
		defer tx.Rollback()
		if _, err := tx.ExecContext(bg, `UPDATE orders SET status = 'cancelled' WHERE id = $1`, orderID); err != nil {
			t.Errorf("cleanup order placeholder: set status terminal: %v", err)
			return
		}
		for _, q := range []string{
			`DELETE FROM order_events WHERE order_id = $1`,
			`DELETE FROM order_legs WHERE order_id = $1`,
			`DELETE FROM orders WHERE id = $1`,
		} {
			if _, err := tx.ExecContext(bg, q, orderID); err != nil {
				t.Errorf("cleanup order placeholder (%s): %v", q, err)
				return
			}
		}
		if err := tx.Commit(); err != nil {
			t.Errorf("cleanup order placeholder: commit: %v", err)
		}
	})
	return orderID, currentVersion
}

func TestUpdateStatusOptimisticExecutesAgainstPostgres(t *testing.T) {
	db := openOrderStatusDB(t)
	ctx := context.Background()
	orderID, version := insertTransitionOrder(t, ctx, db)

	// If the placeholder typing regressed, this call returns 42P08 instead of
	// updating a row.
	ok, err := newStatusRepo(t, db).UpdateStatusOptimistic(ctx, orderID, domain.StatusPickedUp, version)
	if err != nil {
		t.Fatalf("UpdateStatusOptimistic must execute (42P08 regression): %v", err)
	}
	if !ok {
		t.Fatal("expected the transition to win with the matching version")
	}

	var status string
	var pickedUpAt sql.NullTime
	if err := db.QueryRowContext(ctx, `
		SELECT status, picked_up_at FROM orders WHERE id = $1`, orderID).
		Scan(&status, &pickedUpAt); err != nil {
		t.Fatalf("read order: %v", err)
	}
	if status != string(domain.StatusPickedUp) {
		t.Fatalf("status = %q, want %q", status, domain.StatusPickedUp)
	}
	// The CASE arm is the other half of the same statement: it could only have
	// run if the parameter typing was consistent.
	if !pickedUpAt.Valid {
		t.Error("picked_up_at must be set by the CASE arm for a picked_up transition")
	}
}

func TestUpdateStatusOptimisticReportsStaleVersion(t *testing.T) {
	db := openOrderStatusDB(t)
	ctx := context.Background()
	orderID, version := insertTransitionOrder(t, ctx, db)

	// A stale version must be a clean loss, not an error and not a write.
	ok, err := newStatusRepo(t, db).UpdateStatusOptimistic(ctx, orderID, domain.StatusPickedUp, version+1)
	if err != nil {
		t.Fatalf("stale version must not error: %v", err)
	}
	if ok {
		t.Fatal("stale version must not win the transition")
	}
	var status string
	if err := db.QueryRowContext(ctx, `SELECT status FROM orders WHERE id = $1`, orderID).Scan(&status); err != nil {
		t.Fatalf("read order: %v", err)
	}
	if status != "searching" {
		t.Fatalf("stale attempt changed status to %q", status)
	}
}

func TestSetVerificationStatusExecutesAgainstPostgres(t *testing.T) {
	db := openOrderStatusDB(t)
	ctx := context.Background()

	// The vehicle needs a courier profile; reuse whichever fixture exists.
	courierProfileID := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_COURIER_PROFILE_ID")
	if courierProfileID == "" {
		if err := db.QueryRowContext(ctx, `SELECT id::text FROM courier_profiles LIMIT 1`).
			Scan(&courierProfileID); err != nil {
			if os.Getenv("CI") != "" {
				t.Fatalf("a courier_profiles fixture is required in CI: %v", err)
			}
			t.Skip("skip: tidak ada courier_profiles fixture")
		}
	}
	vehicleID := uuid.New()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO courier_vehicles (id, courier_profile_id, plate_number)
		VALUES ($1, $2, $3)`,
		vehicleID, courierProfileID, "SWEEP-"+vehicleID.String()[:8]); err != nil {
		t.Fatalf("insert courier vehicle: %v", err)
	}
	t.Cleanup(func() {
		if _, err := db.ExecContext(context.Background(),
			`DELETE FROM courier_vehicles WHERE id = $1`, vehicleID); err != nil {
			t.Errorf("cleanup courier_vehicles: %v", err)
		}
	})

	sqlxDB := sqlx.NewDb(db, "postgres")
	repo := NewPostgresRideVehicleRepo(sqlxDB, sqlxDB)
	// MustParse on an unset env var would panic instead of skipping, so the
	// actor is resolved with a real query fallback.
	var actorID uuid.UUID
	if raw := os.Getenv("TEMBUS_MERCHANT_FINANCE_TEST_USER_ID"); raw != "" {
		parsed, parseErr := uuid.Parse(raw)
		if parseErr != nil {
			t.Fatalf("TEMBUS_MERCHANT_FINANCE_TEST_USER_ID bukan uuid: %v", parseErr)
		}
		actorID = parsed
	} else {
		var actorText string
		if err := db.QueryRowContext(ctx, `SELECT id::text FROM users LIMIT 1`).Scan(&actorText); err != nil {
			if os.Getenv("CI") != "" {
				t.Fatalf("users fixture required in CI: %v", err)
			}
			t.Skip("skip: tidak ada users fixture")
		}
		actorID = uuid.MustParse(actorText)
	}

	// This is the regression: before the fix the statement was rejected with
	// 42P08, so a courier vehicle could never be verified or rejected.
	classification, err := repo.SetVerificationStatus(ctx, vehicleID, actorID, "approved")
	if err != nil {
		t.Fatalf("SetVerificationStatus must execute (42P08 regression): %v", err)
	}
	if classification == nil {
		t.Fatal("expected a classification result")
	}
	var storedStatus string
	var verifiedAt sql.NullTime
	if err := db.QueryRowContext(ctx, `
		SELECT verification_status, verified_at FROM courier_vehicles WHERE id = $1`, vehicleID).
		Scan(&storedStatus, &verifiedAt); err != nil {
		t.Fatalf("read courier vehicle: %v", err)
	}
	if storedStatus != "approved" {
		t.Fatalf("verification_status = %q, want approved", storedStatus)
	}
	if !verifiedAt.Valid {
		t.Error("verified_at must be set by the CASE arm for an approval")
	}
}

// placeholderSweepConfig satisfies domain.ConfigRepository; the status
// statement never reads configuration, so the embedded interface is enough -
// the same pattern the other integration tests in this package use.
type placeholderSweepConfig struct{ domain.ConfigRepository }

func newStatusRepo(t *testing.T, db *sql.DB) *postgresRepo {
	t.Helper()
	repo := NewPostgresRepository(db, db, placeholderSweepConfig{})
	if repo == nil {
		t.Fatal("NewPostgresRepository returned nil")
	}
	return repo
}
