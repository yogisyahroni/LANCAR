package repository

import (
	"context"
	"database/sql"
	"testing"

	"tembus/order-service/internal/domain"

	"github.com/google/uuid"
)

// RH-009 butir 6: reconciliation between the ride journal and the driver wallet.
//
// The existing settlement test proves the journal balances and that the wallet is
// credited by the payout the test itself computed. That is not reconciliation: it
// compares the wallet against the test's arithmetic, so a journal that books one
// amount while the wallet receives another would still pass.
//
// This test derives the expected balance from the journal rows that were actually
// written — the `courier_payable` credit — and asserts the wallet equals it. The
// two sides are then independent: the journal is the ledger of record, the wallet
// is the derived balance an operator pays from, and they must agree.
//
// It also checks that every wallet movement has exactly one transaction row whose
// amount matches the journal, because a wallet that moved money without a
// referenceable transaction is unauditable even when the balance happens to be
// right.

func TestRideSettlementReconcilesWalletAgainstJournal(t *testing.T) {
	db := openRideTransitionTestDB(t)
	ctx := context.Background()
	customerID, driverID := rideSettlementUsers(t, ctx, db)

	cases := []struct {
		name       string
		mode       string
		basis      string
		fare       int64
		commission int64
		promo      int64
		incentive  int64
		fromComm   int64
		funding    string
		maxSubsidy int64
	}{
		{
			name: "standard", mode: "STANDARD", basis: "live_gps_at_offer",
			fare: 30000, commission: 2400, funding: "NONE",
		},
		{
			// Promo-funded pickup incentive: the wallet gets fare - commission + promo,
			// which is the case where a naive reconciliation could disagree with the
			// journal by exactly the subsidy.
			name: "threshold pickup with promo", mode: "THRESHOLD_PICKUP", basis: "live_gps_at_offer",
			fare: 30000, commission: 1200, promo: 300, incentive: 1500, fromComm: 1200,
			funding: "MIXED", maxSubsidy: 5000,
		},
		{
			name: "chained", mode: "CHAINED", basis: "chain_dropoff",
			fare: 50000, commission: 4000, funding: "NONE",
		},
		{
			// Zero payout must produce no wallet movement and no transaction row.
			// Reconciling a zero credit against a missing row is where "sum of
			// nothing equals zero" hides an unbalanced wallet.
			name: "zero payout", mode: "STANDARD", basis: "live_gps_at_offer",
			fare: 10000, commission: 10000, funding: "NONE",
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatalf("begin settlement tx: %v", err)
			}
			defer func() { _ = tx.Rollback() }()

			orderID := insertRideSettlementOrder(t, ctx, tx, customerID)
			insertRideSettlementSnapshot(t, ctx, tx, orderID, driverID, tc.mode, tc.basis,
				tc.fare, tc.commission, tc.promo, tc.incentive, 0, tc.fromComm, tc.funding, tc.maxSubsidy)

			balanceBefore := rideDriverWalletBalance(t, ctx, tx, driverID)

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
				t.Fatalf("settle ride: %v", err)
			}
			if journalID == uuid.Nil {
				t.Fatal("settlement must return a journal id")
			}

			// Side A: the journal of record.
			entries := rideSettlementEntries(t, ctx, tx, journalID)
			var journalCourierPayable int64
			for _, entry := range entries {
				if entry.account == "courier_payable" {
					journalCourierPayable += entry.credit
				}
			}

			// Side B: the derived balance an operator would pay from.
			balanceAfter := rideDriverWalletBalance(t, ctx, tx, driverID)
			walletMoved := balanceAfter - balanceBefore

			if walletMoved != journalCourierPayable {
				t.Fatalf("wallet and journal disagree: wallet moved %d, journal credited courier_payable %d (entries=%v)",
					walletMoved, journalCourierPayable, entries)
			}

			// The movement must also be referenceable. A balance that moved without a
			// transaction row cannot be explained to a driver asking where the money
			// came from, even though the sum is correct.
			transactions := rideSettlementWalletTransactionAmounts(t, ctx, tx, orderID)
			if journalCourierPayable > 0 {
				if len(transactions) != 1 {
					t.Fatalf("expected exactly one wallet transaction for a non-zero payout, got %d: %v",
						len(transactions), transactions)
				}
				if transactions[0] != journalCourierPayable {
					t.Fatalf("wallet transaction amount %d does not match journal credit %d",
						transactions[0], journalCourierPayable)
				}
			} else if len(transactions) != 0 {
				t.Fatalf("a zero payout must not write a wallet transaction, got %v", transactions)
			}

			// Replay must not move either side. A reconciliation that only checks the
			// first write passes even when a retry double-credits the wallet.
			if _, err := insertRideSettlementLedger(ctx, tx, order, request); err != nil {
				t.Fatalf("replay ride settlement: %v", err)
			}
			if got := rideDriverWalletBalance(t, ctx, tx, driverID); got != balanceAfter {
				t.Fatalf("replay moved the wallet: before replay=%d after=%d", balanceAfter, got)
			}
			if got := rideSettlementWalletTransactionAmounts(t, ctx, tx, orderID); len(got) != len(transactions) {
				t.Fatalf("replay wrote a second wallet transaction: %v", got)
			}

			// And after replay, both sides still agree.
			journalAfterReplay := int64(0)
			for _, entry := range rideSettlementEntries(t, ctx, tx, journalID) {
				if entry.account == "courier_payable" {
					journalAfterReplay += entry.credit
				}
			}
			if walletAfterReplay := rideDriverWalletBalance(t, ctx, tx, driverID) - balanceBefore; walletAfterReplay != journalAfterReplay {
				t.Fatalf("after replay wallet moved %d but journal holds %d", walletAfterReplay, journalAfterReplay)
			}
		})
	}
}

// rideSettlementWalletTransactionAmounts returns the amount of every wallet
// transaction booked for one ride settlement.
//
// amounts are numeric in the schema, so they are read through int64 to compare
// against the journal's integer rupiah without a float round-trip.
func rideSettlementWalletTransactionAmounts(t *testing.T, ctx context.Context, tx *sql.Tx, orderID string) []int64 {
	t.Helper()
	rows, err := tx.QueryContext(ctx, `
		SELECT amount::bigint
		  FROM courier_wallet_transactions
		 WHERE reference_id = $1
		 ORDER BY created_at ASC`, "ride-settle:"+orderID)
	if err != nil {
		t.Fatalf("read wallet transactions: %v", err)
	}
	defer rows.Close()

	amounts := make([]int64, 0, 1)
	for rows.Next() {
		var amount int64
		if err := rows.Scan(&amount); err != nil {
			t.Fatalf("scan wallet transaction amount: %v", err)
		}
		amounts = append(amounts, amount)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate wallet transactions: %v", err)
	}
	return amounts
}
