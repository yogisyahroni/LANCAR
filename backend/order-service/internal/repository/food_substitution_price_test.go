package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"github.com/google/uuid"
	_ "github.com/lib/pq"
)

// Regression for the PREPARE gate (docs/bug-sweep/PREPARE-ALL.md), bug #1.
//
// UpdateFoodOrderItemPrice assigned $3 to item_price (bigint) and also used it
// inside `$3 * quantity`, where Postgres infers integer. The two inferences
// cannot be unified, so the whole statement was rejected before executing:
//
//	inconsistent types deduced for parameter $3 ... integer versus bigint (42P08)
//
// The user-visible effect: an approved food substitution never applied the
// replacement price. Fixed with $3::bigint on both uses.
//
// The same defect existed in ResolveFoodSubstitutionAndApply, so this test pins
// the shared statement the way the repository actually issues it.

func openFoodSubstitutionDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("TEMBUS_TEST_DATABASE_URL")
	}
	if dsn == "" {
		if os.Getenv("CI") != "" {
			t.Fatalf("database DSN is required in CI for the food substitution regression")
		}
		t.Skip("skip: butuh TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL / TEMBUS_TEST_DATABASE_URL")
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

// insertFoodOrderItem seeds the order/item pair the price update targets,
// returning the ids the repository call needs.
func insertFoodOrderItem(t *testing.T, ctx context.Context, db *sql.DB) (orderID, itemID string) {
	t.Helper()

	merchantID := os.Getenv("TEMBUS_MERCHANT_FINANCE_TEST_MERCHANT_ID")
	if merchantID == "" {
		merchantID = "00000000-0000-4000-8000-00000000f010"
	}
	customerID := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_CUSTOMER_ID")
	if customerID == "" {
		if err := db.QueryRowContext(ctx, `SELECT id::text FROM users WHERE role = 'customer' LIMIT 1`).
			Scan(&customerID); err != nil {
			t.Fatalf("customer fixture: %v", err)
		}
	}

	orderID = uuid.NewString()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO orders (
			id, order_number, customer_id, merchant_id, model, status,
			pickup_location, pickup_address, dropoff_location, dropoff_address,
			base_price_idr, total_price_idr, ppn_idr, mdr_idr,
			service_category, service_sub_type, service_code, prep_time_minutes
		) VALUES ($1, $2, $3, $4, 'p2p', 'delivered',
			ST_SetSRID(ST_MakePoint(106.797, -6.261), 4326), 'substitution pickup',
			ST_SetSRID(ST_MakePoint(106.798, -6.262), 4326), 'substitution dropoff',
			20000, 20000, 0, 0, 'food', 'food_delivery', 'food_delivery', 12)`,
		orderID, "sub-"+orderID[:12], customerID, merchantID); err != nil {
		t.Fatalf("seed order: %v", err)
	}

	itemID = uuid.NewString()
	// food_order_items.menu_item_id ber-FK ke merchant_menu_items, jadi menu item
	// harus benar-benar ada sebelum baris order item disisipkan. Dibuat di sini,
	// bukan mengandalkan fixture bersama, supaya test mandiri.
	var branchID string
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM merchant_branches WHERE merchant_id = $1 LIMIT 1`, merchantID).
		Scan(&branchID); err != nil {
		t.Fatalf("merchant branch fixture: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO merchant_menu_items (id, merchant_id, branch_id, nama, harga)
		VALUES ($1, $2, $3, 'Substitution Menu Item', 20000)`,
		itemID, merchantID, branchID); err != nil {
		t.Fatalf("seed menu item: %v", err)
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO food_order_items (id, order_id, menu_item_id, item_name, item_price, quantity, subtotal)
		VALUES ($1, $2, $3, 'Original Item', 20000, 2, 40000)`,
		uuid.NewString(), orderID, itemID); err != nil {
		t.Fatalf("seed order item: %v", err)
	}

	t.Cleanup(func() {
		// Urutan FK: item pesanan menunjuk menu item dan order; leg menunjuk
		// order. Anak dulu, induk belakangan. Setiap galat dilaporkan supaya
		// sisa data tidak lolos diam-diam ke run berikutnya.
		bg := context.Background()
		steps := []struct {
			label string
			query string
			arg   interface{}
		}{
			{"food_order_items", `DELETE FROM food_order_items WHERE order_id = $1`, orderID},
			{"order_legs", `DELETE FROM order_legs WHERE order_id = $1`, orderID},
			{"orders", `DELETE FROM orders WHERE id = $1`, orderID},
			{"merchant_menu_items", `DELETE FROM merchant_menu_items WHERE id = $1`, itemID},
		}
		for _, s := range steps {
			if _, err := db.ExecContext(bg, s.query, s.arg); err != nil {
				t.Errorf("cleanup %s: %v", s.label, err)
				return
			}
		}
	})
	return orderID, itemID
}

func TestUpdateFoodOrderItemPriceAppliesReplacementAndSubtotal(t *testing.T) {
	db := openFoodSubstitutionDB(t)
	ctx := context.Background()
	orderID, itemID := insertFoodOrderItem(t, ctx, db)

	repo := NewFoodRepository(db, db, nil)

	// This call is the regression: before the cast it returned 42P08
	// (integer versus bigint) and changed nothing.
	if err := repo.UpdateFoodOrderItemPrice(ctx, orderID, itemID, 27500); err != nil {
		t.Fatalf("UpdateFoodOrderItemPrice must execute (42P08 regression): %v", err)
	}

	var price, subtotal int64
	var quantity int
	if err := db.QueryRowContext(ctx, `
		SELECT item_price, subtotal, quantity FROM food_order_items
		WHERE order_id = $1 AND menu_item_id = $2`, orderID, itemID).
		Scan(&price, &subtotal, &quantity); err != nil {
		t.Fatalf("read order item: %v", err)
	}
	if price != 27500 {
		t.Fatalf("item_price = %d, want 27500", price)
	}
	// subtotal is computed by the same statement; if the parameter typing were
	// still broken, this column would never have been written either.
	if want := int64(27500 * quantity); subtotal != want {
		t.Fatalf("subtotal = %d, want %d (price * quantity)", subtotal, want)
	}
}
