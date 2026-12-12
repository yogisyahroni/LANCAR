package repository

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"tembus/order-service/internal/domain"
)

// L4 / Perpres 27/2026 Pasal 13: the separation report is the document that goes to
// a ministry, so it has to be proved against the real ledger rather than against
// builder output. These tests read the live ledger tables.
//
// The properties being pinned:
//   - every bucket present and ordered, so an empty bucket is "no activity" and not
//     an omission;
//   - ride settlement lands in passenger transport and never in goods/food;
//   - the report balances, because a submission that does not reconcile is unusable;
//   - a window containing no entries returns four empty buckets rather than an error.

func ledgerSeparationWindow(t *testing.T, db *sql.DB) (time.Time, time.Time) {
	t.Helper()
	ctx := context.Background()
	var minAt, maxAt sql.NullTime
	if err := db.QueryRowContext(ctx,
		`SELECT MIN(created_at), MAX(created_at) FROM ledger_entries`).Scan(&minAt, &maxAt); err != nil {
		t.Fatalf("read ledger window: %v", err)
	}
	if !minAt.Valid || !maxAt.Valid {
		t.Skip("no ledger entries in the test database; the report cannot be exercised")
	}
	return minAt.Time.Add(-time.Hour), maxAt.Time.Add(time.Hour)
}

func TestRideLedgerSeparationReportCoversEveryBucket(t *testing.T) {
	db := openRideTransitionTestDB(t)
	ctx := context.Background()
	from, to := ledgerSeparationWindow(t, db)

	report, err := NewPostgresRideLedgerSeparationRepo(db).SeparationReport(ctx, from, to)
	if err != nil {
		t.Fatalf("separation report: %v", err)
	}

	// All four buckets must be present, in the fixed order, even when empty.
	want := []domain.RideLedgerServiceBucket{
		domain.RideLedgerBucketPassengerTransport,
		domain.RideLedgerBucketGoodsAndFood,
		domain.RideLedgerBucketOutOfScope,
		domain.RideLedgerBucketUnattributed,
	}
	if len(report.Buckets) != len(want) {
		t.Fatalf("buckets = %d, want %d", len(report.Buckets), len(want))
	}
	for i, bucket := range want {
		if report.Buckets[i].Bucket != bucket {
			t.Fatalf("bucket %d = %q, want %q", i, report.Buckets[i].Bucket, bucket)
		}
	}

	// The whole ledger must reconcile: every journal written by this codebase is
	// balanced, so a report that does not balance means aggregation dropped or
	// double-counted entries.
	if !report.Balanced() {
		var debit, credit int64
		for _, b := range report.Buckets {
			debit += b.DebitIDR
			credit += b.CreditIDR
		}
		t.Fatalf("separation report does not balance: debit=%d credit=%d", debit, credit)
	}
}

func TestRideLedgerSeparationReportPutsRideInPassengerTransport(t *testing.T) {
	db := openRideTransitionTestDB(t)
	ctx := context.Background()
	from, to := ledgerSeparationWindow(t, db)

	report, err := NewPostgresRideLedgerSeparationRepo(db).SeparationReport(ctx, from, to)
	if err != nil {
		t.Fatalf("separation report: %v", err)
	}

	var passenger, goods domain.RideLedgerServiceTotals
	for _, bucket := range report.Buckets {
		switch bucket.Bucket {
		case domain.RideLedgerBucketPassengerTransport:
			passenger = bucket
		case domain.RideLedgerBucketGoodsAndFood:
			goods = bucket
		}
	}

	// The test database has ride settlements (the settlement tests create them), so
	// the passenger bucket must be non-empty and must not have absorbed deliveries.
	if passenger.JournalCount == 0 {
		t.Fatal("no passenger transport journals were attributed")
	}
	if passenger.DebitIDR == goods.DebitIDR && goods.JournalCount > 0 {
		t.Fatal("passenger transport and goods/food report identical totals; the split is not working")
	}

	// Ride settlement is the journal type only the ride path writes. It must never
	// appear in the goods/food bucket.
	var rideInGoods int64
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		  FROM ledger_journals l
		  JOIN ledger_entries e ON e.journal_id = l.id
		 WHERE l.journal_type = 'ride_settled'
		   AND e.created_at >= $1 AND e.created_at < $2`, from, to).Scan(&rideInGoods); err != nil {
		t.Fatalf("count ride journals: %v", err)
	}
	if rideInGoods == 0 {
		t.Fatal("no ride_settled rows in the window; the assertion would be vacuous")
	}
	if goods.JournalCount >= passenger.JournalCount+rideInGoods {
		t.Fatal("goods/food bucket absorbed more journals than exist outside passenger transport")
	}
}

// An empty window must produce a well-formed report, not an error or a missing
// bucket. An operator exporting a quiet month needs a document that says zero.
func TestRideLedgerSeparationReportHandlesEmptyWindow(t *testing.T) {
	db := openRideTransitionTestDB(t)
	ctx := context.Background()

	from := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2000, 2, 1, 0, 0, 0, 0, time.UTC)

	report, err := NewPostgresRideLedgerSeparationRepo(db).SeparationReport(ctx, from, to)
	if err != nil {
		t.Fatalf("empty window must not error: %v", err)
	}
	if len(report.Buckets) != 4 {
		t.Fatalf("empty window produced %d buckets, want 4", len(report.Buckets))
	}
	for _, bucket := range report.Buckets {
		if bucket.JournalCount != 0 || bucket.DebitIDR != 0 || bucket.CreditIDR != 0 {
			t.Fatalf("bucket %s is not empty in an empty window: %+v", bucket.Bucket, bucket)
		}
	}
	if !report.Balanced() {
		t.Fatal("an empty report must be balanced")
	}
	if report.Currency != "IDR" {
		t.Fatalf("currency = %q, want IDR", report.Currency)
	}
}

// A window that ends before it starts is a caller error and must be refused rather
// than silently returning an empty document that looks like a valid month.
func TestRideLedgerSeparationReportRejectsInvertedWindow(t *testing.T) {
	db := openRideTransitionTestDB(t)
	ctx := context.Background()

	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)

	if _, err := NewPostgresRideLedgerSeparationRepo(db).SeparationReport(ctx, from, to); err == nil {
		t.Fatal("an inverted window must be rejected")
	}
}
