package repository

import (
	"database/sql"
	"strings"
	"testing"
)

// deleteFixtureOrderCascade removes a test order and its children in ONE
// transaction. The leg-delete guard (LEG-2026-001 decision 4.4) rejects a
// standalone leg DELETE under a live order, and the deferred triggers are
// judged at COMMIT — where the order no longer exists, so the teardown is
// vacuous and passes. Deleting legs and the order as separate autocommit
// statements is exactly the pattern the guard exists to refuse.
func deleteFixtureOrderCascade(t *testing.T, db *sql.DB, orderID string) {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin cleanup transaction: %v", err)
	}
	for _, q := range []string{
		`DELETE FROM order_events WHERE order_id = $1`,
		`DELETE FROM order_legs WHERE order_id = $1`,
		`DELETE FROM orders WHERE id = $1`,
	} {
		if _, err := tx.Exec(q, orderID); err != nil {
			// Append-only tables (courier_earnings_ledger, driver_offer_snapshots)
			// refuse the teardown of orders that minted money history. That
			// residue is production-shaped reality, not test breakage: keep it,
			// note it, and stop trying — later statements would fail for the
			// same reason.
			if strings.Contains(err.Error(), "append-only") {
				_ = tx.Rollback()
				t.Logf("cleanup skipped for order %s: append-only guard holds the money history (%v)", orderID, err)
				return
			}
			_ = tx.Rollback()
			t.Fatalf("cleanup failed (%s): %v", q, err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit cleanup: %v", err)
	}
}
