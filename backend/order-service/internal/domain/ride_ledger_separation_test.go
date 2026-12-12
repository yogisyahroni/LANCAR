package domain_test

import (
	"testing"

	"tembus/order-service/internal/domain"
)

// L4 / Perpres 27/2026 Pasal 13 requires the accounting for passenger transport to
// be kept separate from goods and food delivery, and submitted to the ministry.
// These tests pin the classification because a mis-bucketed journal is not a
// cosmetic error: it overstates one regulated service and understates the other in
// a document that goes to a regulator.

func TestClassifyRideLedgerServiceRegulatedBuckets(t *testing.T) {
	cases := map[string]domain.RideLedgerServiceBucket{
		"ride_hailing":      domain.RideLedgerBucketPassengerTransport,
		"package_on_demand": domain.RideLedgerBucketGoodsAndFood,
		"food":              domain.RideLedgerBucketGoodsAndFood,
		"grocery":           domain.RideLedgerBucketGoodsAndFood,
		"aggregator":        domain.RideLedgerBucketGoodsAndFood,
		"tambal_ban":        domain.RideLedgerBucketOutOfScope,
		"towing":            domain.RideLedgerBucketOutOfScope,
		"dine_in":           domain.RideLedgerBucketOutOfScope,
	}
	for category, want := range cases {
		if got := domain.ClassifyRideLedgerService(category); got != want {
			t.Fatalf("ClassifyRideLedgerService(%q) = %q, want %q", category, got, want)
		}
	}
}

// An empty category must not be read as "outside the Perpres". Old rows carry an
// empty value while still belonging to a service, and calling them out-of-scope
// would understate the buckets that have to be reported.
func TestClassifyRideLedgerServiceTreatsEmptyAsUnattributed(t *testing.T) {
	for _, category := range []string{"", "   ", "something_new"} {
		if got := domain.ClassifyRideLedgerService(category); got != domain.RideLedgerBucketUnattributed {
			t.Fatalf("category %q = %q, want unattributed", category, got)
		}
	}
}

// The journal type is the strongest signal for ride settlement: `ride_settled` is
// written only by the ride path, so it is passenger transport regardless of what
// the order row says afterwards.
func TestClassifyRideLedgerJournalPrefersRideSettlementType(t *testing.T) {
	got := domain.ClassifyRideLedgerJournal("ride_settled", "order", "package_on_demand")
	if got != domain.RideLedgerBucketPassengerTransport {
		t.Fatalf("a ride_settled journal was classified %q", got)
	}
}

func TestClassifyRideLedgerJournalUsesOrderCategoryForOrderJournals(t *testing.T) {
	cases := []struct {
		journalType string
		category    string
		want        domain.RideLedgerServiceBucket
	}{
		{"order_delivered", "package_on_demand", domain.RideLedgerBucketGoodsAndFood},
		{"order_delivered", "food", domain.RideLedgerBucketGoodsAndFood},
		{"order_refund", "food", domain.RideLedgerBucketGoodsAndFood},
		{"order_refund", "tambal_ban", domain.RideLedgerBucketOutOfScope},
	}
	for _, tc := range cases {
		if got := domain.ClassifyRideLedgerJournal(tc.journalType, "order", tc.category); got != tc.want {
			t.Fatalf("%s/%s = %q, want %q", tc.journalType, tc.category, got, tc.want)
		}
	}
}

// Roadside assistance and financing are outside the pair Pasal 13 separates, and
// merging them into either bucket would misstate both.
func TestClassifyRideLedgerJournalOutOfScopeReferences(t *testing.T) {
	cases := []struct{ journalType, referenceType string }{
		{"roadside_settlement", "order"},
		{"bnpl_loan_creation", "bnpl_loan"},
		{"bnpl_installment_payment", "bnpl_loan"},
		{"SETTLEMENT", "MERCHANT_SETTLEMENT_HOLDING"},
	}
	for _, tc := range cases {
		got := domain.ClassifyRideLedgerJournal(tc.journalType, tc.referenceType, "")
		if got != domain.RideLedgerBucketOutOfScope {
			t.Fatalf("%s/%s = %q, want out of scope", tc.journalType, tc.referenceType, got)
		}
	}
}

// A journal nothing is known about stays unattributed. Live data contains rows
// whose reference is not an order, and guessing a bucket for them would be worse
// than reporting that they could not be placed.
func TestClassifyRideLedgerJournalReportsUnknownAsUnattributed(t *testing.T) {
	got := domain.ClassifyRideLedgerJournal("order_delivered", "order", "")
	if got != domain.RideLedgerBucketUnattributed {
		t.Fatalf("an order journal with no category = %q, want unattributed", got)
	}
	got = domain.ClassifyRideLedgerJournal("something_unknown", "mystery", "")
	if got != domain.RideLedgerBucketUnattributed {
		t.Fatalf("an unknown journal = %q, want unattributed", got)
	}
}

// Normalize guarantees all four buckets appear and in a fixed order, so two exports
// of the same period are comparable and an empty bucket cannot look like an
// omission.
func TestRideLedgerSeparationReportNormalizeCoversEveryBucket(t *testing.T) {
	report := domain.RideLedgerSeparationReport{
		PeriodFrom: "2026-12-01",
		PeriodTo:   "2026-12-31",
		Buckets: []domain.RideLedgerServiceTotals{
			{Bucket: domain.RideLedgerBucketPassengerTransport, DebitIDR: 30_000, CreditIDR: 30_000, JournalCount: 1},
		},
	}
	report.Normalize()

	if len(report.Buckets) != 4 {
		t.Fatalf("buckets = %d, want 4", len(report.Buckets))
	}
	want := []domain.RideLedgerServiceBucket{
		domain.RideLedgerBucketPassengerTransport,
		domain.RideLedgerBucketGoodsAndFood,
		domain.RideLedgerBucketOutOfScope,
		domain.RideLedgerBucketUnattributed,
	}
	for i, bucket := range want {
		if report.Buckets[i].Bucket != bucket {
			t.Fatalf("bucket %d = %q, want %q", i, report.Buckets[i].Bucket, bucket)
		}
	}
	if report.Currency != "IDR" {
		t.Fatalf("currency = %q, want IDR", report.Currency)
	}
	if !report.Balanced() {
		t.Fatal("a report whose only bucket balances must report balanced")
	}
}

// Balance is a check on the report itself: if the buckets do not net to zero,
// entries were split across the period boundary or skipped during aggregation, and
// the document cannot be submitted.
func TestRideLedgerSeparationReportDetectsImbalance(t *testing.T) {
	report := domain.RideLedgerSeparationReport{
		Buckets: []domain.RideLedgerServiceTotals{
			{Bucket: domain.RideLedgerBucketPassengerTransport, DebitIDR: 30_000, CreditIDR: 29_000},
		},
	}
	if report.Balanced() {
		t.Fatal("an unbalanced report must not claim to balance")
	}
}

func TestRideLedgerSeparationReportExposesUnattributed(t *testing.T) {
	report := domain.RideLedgerSeparationReport{
		Buckets: []domain.RideLedgerServiceTotals{
			{Bucket: domain.RideLedgerBucketUnattributed, JournalCount: 7},
		},
	}
	if got := report.Unattributed(); got.JournalCount != 7 {
		t.Fatalf("unattributed journals = %d, want 7", got.JournalCount)
	}
}
