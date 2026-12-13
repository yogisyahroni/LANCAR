package repository

import (
	"context"
	"testing"

	"tembus/order-service/internal/domain"
)

// RH-015 AC2: the passenger premium books as a balanced expense/payable pair
// inside the settlement journal, and a winner retry must not book it twice.
func TestRideSettlementBooksInsurancePremiumOnce(t *testing.T) {
	db := openRideTransitionTestDB(t)
	ctx := context.Background()
	customerID, driverID := rideSettlementUsers(t, ctx, db)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin settlement tx: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	orderID := insertRideSettlementOrder(t, ctx, tx, customerID)
	// The legacy column is the one the IDR compatibility trigger reads, so this
	// mirrors how a persisted premium reaches orders.insurance_premium_minor.
	if _, err := tx.ExecContext(ctx, `UPDATE orders SET insurance_premium_idr = 1000 WHERE id = $1`, orderID); err != nil {
		t.Fatalf("set order insurance premium: %v", err)
	}
	insertRideSettlementSnapshot(t, ctx, tx, orderID, driverID, "STANDARD", "live_gps_at_offer",
		30000, 2400, 0, 0, 0, 0, "NONE", 0)

	order := lockedOrderTransition{ID: orderID, Currency: "IDR", CurrencyMinorUnit: 0}
	request := domain.OrderTransitionRequest{
		OrderID:        orderID,
		ActorID:        driverID,
		Actor:          domain.OrderActorCourier,
		TargetStatus:   domain.StatusCompleted,
		IdempotencyKey: "ride-complete:" + orderID,
	}

	journalID, err := insertRideSettlementLedger(ctx, tx, order, request)
	if err != nil {
		t.Fatalf("settle ride with premium: %v", err)
	}

	entries := rideSettlementEntries(t, ctx, tx, journalID)
	var totalDebit, totalCredit int64
	for _, entry := range entries {
		totalDebit += entry.debit
		totalCredit += entry.credit
	}
	if len(entries) != 5 || totalDebit != totalCredit || totalDebit != 31000 {
		t.Fatalf("premium journal must be 5 balanced legs totalling 31000: debit=%d credit=%d %v",
			totalDebit, totalCredit, entries)
	}
	assertRideSettlementEntry(t, entries, "unearned_revenue", 30000, 0)
	assertRideSettlementEntry(t, entries, "courier_payable", 0, 27600)
	assertRideSettlementEntry(t, entries, "platform_fee_revenue", 0, 2400)
	assertRideSettlementEntry(t, entries, "insurance_expense", 1000, 0)
	assertRideSettlementEntry(t, entries, "provider_payable", 0, 1000)

	replayedID, err := insertRideSettlementLedger(ctx, tx, order, request)
	if err != nil || replayedID != journalID {
		t.Fatalf("replay must return the booked journal: id=%s err=%v", replayedID, err)
	}
	if got := len(rideSettlementEntries(t, ctx, tx, journalID)); got != 5 {
		t.Fatalf("replay duplicated premium entries: %d", got)
	}
	var journals int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM ledger_journals WHERE idempotency_key = $1`, "settle:"+orderID).Scan(&journals); err != nil {
		t.Fatalf("count premium settlement journals: %v", err)
	}
	if journals != 1 {
		t.Fatalf("premium settlement must book one journal, got %d", journals)
	}
	if got := rideSettlementWalletTransactions(t, ctx, tx, orderID); got != 1 {
		t.Fatalf("premium settlement must credit the wallet once, got %d", got)
	}
}
