package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"

	"tembus/order-service/internal/domain"

	"github.com/google/uuid"
)

// RH-006: a completed ride settles from the finalized offer snapshot. Each
// dispatch mode must book one balanced journal, credit the driver wallet inside
// the same transaction, and replay without a second journal or credit.
func TestRideSettlementBooksBalancedJournalAndReplays(t *testing.T) {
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
			name: "threshold pickup", mode: "THRESHOLD_PICKUP", basis: "live_gps_at_offer",
			fare: 30000, commission: 1200, promo: 300, incentive: 1500, fromComm: 1200,
			funding: "MIXED", maxSubsidy: 5000,
		},
		{
			name: "chained", mode: "CHAINED", basis: "chain_dropoff",
			fare: 50000, commission: 4000, funding: "NONE",
		},
		{
			// CAR is the second active ride class. The journal path is class
			// blind (it reads the snapshot), so this row proves the class only
			// changes the commission baked into the snapshot, not the books.
			name: "car standard", mode: "STANDARD", basis: "live_gps_at_offer",
			fare: 40000, commission: 6000, funding: "NONE",
		},
		{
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
				tc.fare, tc.commission, tc.promo, tc.incentive, tc.fromComm, tc.funding, tc.maxSubsidy)
			payout := tc.fare - tc.commission + tc.promo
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

			var journalType string
			if err := tx.QueryRowContext(ctx, `SELECT journal_type FROM ledger_journals WHERE id = $1`, journalID).Scan(&journalType); err != nil {
				t.Fatalf("read settlement journal: %v", err)
			}
			if journalType != "ride_settled" {
				t.Fatalf("unexpected journal type %q", journalType)
			}

			entries := rideSettlementEntries(t, ctx, tx, journalID)
			var totalDebit, totalCredit int64
			for _, entry := range entries {
				totalDebit += entry.debit
				totalCredit += entry.credit
			}
			if totalDebit != totalCredit {
				t.Fatalf("journal is unbalanced: debit=%d credit=%d entries=%v", totalDebit, totalCredit, entries)
			}
			if totalDebit != tc.fare+tc.promo {
				t.Fatalf("journal total mismatch: got debit=%d want fare+promo=%d", totalDebit, tc.fare+tc.promo)
			}
			assertRideSettlementEntry(t, entries, "unearned_revenue", tc.fare, 0)
			if payout > 0 {
				assertRideSettlementEntry(t, entries, "courier_payable", 0, payout)
			}
			if tc.commission > 0 {
				assertRideSettlementEntry(t, entries, "platform_fee_revenue", 0, tc.commission)
			}
			if tc.promo > 0 {
				assertRideSettlementEntry(t, entries, "pickup_incentive_expense", tc.promo, 0)
			}
			expectedEntries := 1
			if payout > 0 {
				expectedEntries++
			}
			if tc.commission > 0 {
				expectedEntries++
			}
			if tc.promo > 0 {
				expectedEntries++
			}
			if len(entries) != expectedEntries {
				t.Fatalf("unexpected entry count %d: %v", len(entries), entries)
			}

			expectedWalletTxns := 0
			if payout > 0 {
				expectedWalletTxns = 1
			}
			if got := rideDriverWalletBalance(t, ctx, tx, driverID); got != balanceBefore+payout {
				t.Fatalf("wallet not credited: before=%d after=%d payout=%d", balanceBefore, got, payout)
			}
			if got := rideSettlementWalletTransactions(t, ctx, tx, orderID); got != expectedWalletTxns {
				t.Fatalf("expected %d wallet transactions, got %d", expectedWalletTxns, got)
			}

			replayedID, err := insertRideSettlementLedger(ctx, tx, order, request)
			if err != nil {
				t.Fatalf("replay ride settlement: %v", err)
			}
			if replayedID != journalID {
				t.Fatalf("replay must return the booked journal: got %s want %s", replayedID, journalID)
			}
			if got := len(rideSettlementEntries(t, ctx, tx, journalID)); got != expectedEntries {
				t.Fatalf("replay duplicated journal entries: %d", got)
			}
			if got := rideDriverWalletBalance(t, ctx, tx, driverID); got != balanceBefore+payout {
				t.Fatalf("replay double-credited the wallet: %d", got)
			}
			if got := rideSettlementWalletTransactions(t, ctx, tx, orderID); got != expectedWalletTxns {
				t.Fatalf("replay duplicated wallet transactions: %d", got)
			}
			var journalCount int
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM ledger_journals WHERE idempotency_key = $1`, "settle:"+orderID).Scan(&journalCount); err != nil {
				t.Fatalf("count settlement journals: %v", err)
			}
			if journalCount != 1 {
				t.Fatalf("expected one settlement journal for the order, got %d", journalCount)
			}
		})
	}
}

// RH-006: a ride completed without a finalized offer snapshot is fail-closed.
// No journal may be booked and no balance may move.
func TestRideSettlementRejectsMissingSnapshot(t *testing.T) {
	db := openRideTransitionTestDB(t)
	ctx := context.Background()
	customerID, driverID := rideSettlementUsers(t, ctx, db)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin settlement tx: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	orderID := insertRideSettlementOrder(t, ctx, tx, customerID)
	order := lockedOrderTransition{ID: orderID, Currency: "IDR", CurrencyMinorUnit: 0}
	request := domain.OrderTransitionRequest{
		OrderID:        orderID,
		ActorID:        driverID,
		Actor:          domain.OrderActorCourier,
		TargetStatus:   domain.StatusCompleted,
		IdempotencyKey: "ride-complete:" + orderID,
	}

	if _, err := insertRideSettlementLedger(ctx, tx, order, request); !errors.Is(err, domain.ErrTransitionLedgerRequired) {
		t.Fatalf("missing snapshot must fail closed with ErrTransitionLedgerRequired, got %v", err)
	}
	var journalCount int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM ledger_journals WHERE idempotency_key = $1`, "settle:"+orderID).Scan(&journalCount); err != nil {
		t.Fatalf("count settlement journals: %v", err)
	}
	if journalCount != 0 {
		t.Fatalf("fail-closed settlement must not book a journal, got %d", journalCount)
	}
}

func rideSettlementUsers(t *testing.T, ctx context.Context, db *sql.DB) (string, string) {
	t.Helper()
	var customerID, driverID string
	if err := db.QueryRowContext(ctx, `SELECT id::text FROM users ORDER BY id LIMIT 1`).Scan(&customerID); err != nil {
		t.Fatalf("find fixture customer: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT id::text FROM users ORDER BY id OFFSET 1 LIMIT 1`).Scan(&driverID); err != nil {
		t.Fatalf("find fixture driver: %v", err)
	}
	return customerID, driverID
}

func insertRideSettlementOrder(t *testing.T, ctx context.Context, tx *sql.Tx, customerID string) string {
	t.Helper()
	orderID := uuid.NewString()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO orders
			(id, order_number, customer_id, model, status, pickup_location, pickup_address,
			 dropoff_location, dropoff_address, base_price_idr, total_price_idr, ppn_idr, mdr_idr,
			 service_category)
		VALUES ($1, $2, $3, 'p2p', 'on_trip',
			ST_SetSRID(ST_MakePoint(106.8, -6.2), 4326), 'pickup ride settlement',
			ST_SetSRID(ST_MakePoint(106.81, -6.21), 4326), 'dropoff ride settlement',
			30000, 30000, 0, 0, 'ride_hailing')`,
		orderID, "ride-settle-"+orderID[:12], customerID); err != nil {
		t.Fatalf("insert ride order: %v", err)
	}
	return orderID
}

func insertRideSettlementSnapshot(t *testing.T, ctx context.Context, tx *sql.Tx, orderID, driverID, mode, basis string,
	fare, commission, promo, incentive, fromComm int64, funding string, maxSubsidy int64) {
	t.Helper()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO driver_offer_snapshots
			(order_id, driver_id, offer_seq, dispatch_mode, distance_basis, pickup_distance_m,
			 fare_amount_idr, commission_rate_bps, commission_floor_amount_idr, max_subsidy_per_order_idr,
			 pickup_incentive_amount_idr, incentive_from_commission_idr, incentive_from_promo_idr,
			 incentive_unfunded_idr, funding_source, platform_commission_amount_idr, driver_net_payout_idr,
			 pricing_policy_version, status, finalized_at)
		VALUES ($1, $2, 1, $3, $4, 1500,
			$5, 800, 0, $6,
			$7, $8, $9,
			0, $10, $11, $12,
			1, 'finalized', NOW())`,
		orderID, driverID, mode, basis,
		fare, maxSubsidy,
		incentive, fromComm, promo,
		funding, commission, fare-commission+promo); err != nil {
		t.Fatalf("insert ride offer snapshot: %v", err)
	}
}

type rideSettlementEntryRow struct {
	account string
	debit   int64
	credit  int64
}

func rideSettlementEntries(t *testing.T, ctx context.Context, tx *sql.Tx, journalID uuid.UUID) []rideSettlementEntryRow {
	t.Helper()
	rows, err := tx.QueryContext(ctx, `
		SELECT account_name, debit_minor, credit_minor
		  FROM ledger_entries
		 WHERE journal_id = $1
		 ORDER BY account_name`, journalID)
	if err != nil {
		t.Fatalf("list settlement entries: %v", err)
	}
	defer rows.Close()
	var entries []rideSettlementEntryRow
	for rows.Next() {
		var entry rideSettlementEntryRow
		if err := rows.Scan(&entry.account, &entry.debit, &entry.credit); err != nil {
			t.Fatalf("scan settlement entry: %v", err)
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate settlement entries: %v", err)
	}
	return entries
}

func assertRideSettlementEntry(t *testing.T, entries []rideSettlementEntryRow, account string, debit, credit int64) {
	t.Helper()
	for _, entry := range entries {
		if entry.account != account {
			continue
		}
		if entry.debit != debit || entry.credit != credit {
			t.Fatalf("account %s mismatch: got debit=%d credit=%d want debit=%d credit=%d", account, entry.debit, entry.credit, debit, credit)
		}
		return
	}
	t.Fatalf("account %s missing from settlement entries: %v", account, entries)
}

func rideDriverWalletBalance(t *testing.T, ctx context.Context, tx *sql.Tx, driverID string) int64 {
	t.Helper()
	var balance int64
	err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(balance), 0)
		  FROM courier_wallets
		 WHERE courier_id = $1`, driverID).Scan(&balance)
	if err != nil {
		t.Fatalf("read driver wallet balance: %v", err)
	}
	return balance
}

func rideSettlementWalletTransactions(t *testing.T, ctx context.Context, tx *sql.Tx, orderID string) int {
	t.Helper()
	var count int
	err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*)
		  FROM courier_wallet_transactions
		 WHERE reference_id = $1`, fmt.Sprintf("ride-settle:%s", orderID)).Scan(&count)
	if err != nil {
		t.Fatalf("count driver wallet transactions: %v", err)
	}
	return count
}
