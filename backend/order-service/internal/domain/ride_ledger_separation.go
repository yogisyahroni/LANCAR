package domain

import "fmt"

// L4 / Perpres 27/2026 Pasal 13: a company that runs more than one service type in
// one application must keep the accounting for "layanan transportasi orang"
// separate from "layanan pengantaran barang dan makanan", and must submit the
// result of that separation to the ministry.
//
// The statute names exactly two buckets that must be kept apart. Everything else
// in this platform (roadside assistance, towing, BNPL, merchant settlements) is
// outside that pair, and merging it into either one would misstate both. So the
// classification below has three regulated buckets plus one explicit "outside the
// Perpres scope" bucket — and, critically, an "unattributed" outcome that callers
// must report rather than absorb.
//
// Why unattributed is its own outcome: a journal that cannot be tied to an order
// cannot be shown to belong to either regulated service. Folding it into "other"
// would make the export look complete while quietly omitting revenue the ministry
// is entitled to see attributed. Live data has real rows in this state (journals
// whose reference is not an order), so this is not a hypothetical branch.

// RideLedgerServiceBucket is the accounting separation required by Pasal 13.
type RideLedgerServiceBucket string

const (
	// RideLedgerBucketPassengerTransport is "layanan transportasi orang".
	RideLedgerBucketPassengerTransport RideLedgerServiceBucket = "passenger_transport"
	// RideLedgerBucketGoodsAndFood is "layanan pengantaran barang dan makanan".
	RideLedgerBucketGoodsAndFood RideLedgerServiceBucket = "goods_and_food_delivery"
	// RideLedgerBucketOutOfScope is every service the Perpres does not separate,
	// such as roadside assistance, towing, and financing.
	RideLedgerBucketOutOfScope RideLedgerServiceBucket = "outside_perpres_scope"
	// RideLedgerBucketUnattributed is a journal that cannot be tied to an order.
	// It is reported, never merged: see the doc comment above.
	RideLedgerBucketUnattributed RideLedgerServiceBucket = "unattributed"
)

// ErrRideLedgerUnattributed marks a journal that cannot be classified.
var ErrRideLedgerUnattributed = fmt.Errorf("journal cannot be attributed to a service category")

// ClassifyRideLedgerService maps an order service category onto the Pasal 13
// buckets.
//
// An empty category is unattributed rather than out-of-scope. Rows written before
// the category was normalised carry an empty value while still belonging to a
// service, and calling those "outside the Perpres" would understate the buckets
// that must be reported.
func ClassifyRideLedgerService(serviceCategory string) RideLedgerServiceBucket {
	switch CanonicalServiceCategory(serviceCategory) {
	case CanonicalRideHailing:
		return RideLedgerBucketPassengerTransport
	case CanonicalPackageOnDemand, CanonicalFood, CanonicalGrocery, CanonicalAggregator:
		return RideLedgerBucketGoodsAndFood
	case CanonicalTambalBan, CanonicalTowing, CanonicalDineIn:
		return RideLedgerBucketOutOfScope
	default:
		return RideLedgerBucketUnattributed
	}
}

// ClassifyRideLedgerJournal decides the bucket for one journal row.
//
// Two signals are used, and the order matters:
//
//  1. The journal type. `ride_settled` is written only by the ride settlement path,
//     so it is passenger transport even if the order row were later reclassified.
//  2. The linked order's service category, for journals that reference an order but
//     are not ride-specific (`order_delivered`, `order_refund`).
//
// A journal that references something other than an order (BNPL, merchant
// settlement) is out of scope when its type is one the platform genuinely uses
// outside the regulated services, and unattributed when nothing is known about it.
func ClassifyRideLedgerJournal(journalType, referenceType, orderServiceCategory string) RideLedgerServiceBucket {
	switch journalType {
	case "ride_settled":
		return RideLedgerBucketPassengerTransport
	case "roadside_settlement":
		// Roadside assistance is neither of the two services Pasal 13 separates.
		return RideLedgerBucketOutOfScope
	}

	// For order-backed journals, the order's own category is authoritative.
	if referenceType == "order" && orderServiceCategory != "" {
		return ClassifyRideLedgerService(orderServiceCategory)
	}

	// Non-order references that are recognisably financing or merchant settlement
	// are outside the regulated pair. Anything else is honestly unknown.
	switch referenceType {
	case "bnpl_loan", "MERCHANT_SETTLEMENT_HOLDING":
		return RideLedgerBucketOutOfScope
	}
	return RideLedgerBucketUnattributed
}

// RideLedgerServiceTotals is one bucket's totals in a report.
type RideLedgerServiceTotals struct {
	Bucket RideLedgerServiceBucket
	// DebitIDR and CreditIDR are the sums of the bucket's ledger entries. They are
	// reported separately rather than netted, because a report that shows only a net
	// figure cannot be checked against the journals it summarises.
	DebitIDR     int64
	CreditIDR    int64
	JournalCount int64
	// EntryCount is carried because a bucket with journals but no entries is a data
	// problem worth seeing in the export itself.
	EntryCount int64
}

// RideLedgerSeparationReport is the exportable Pasal 13 separation.
//
// It always contains all four buckets, including empty ones. A report that omits a
// bucket makes "no food delivery this month" indistinguishable from "we forgot to
// include it", and this document is meant to be handed to a ministry.
type RideLedgerSeparationReport struct {
	PeriodFrom string
	PeriodTo   string
	Currency   string
	Buckets    []RideLedgerServiceTotals
}

// Balanced reports whether total debits equal total credits across every bucket.
//
// It is a check on the report, not on the ledger: if the buckets do not balance
// then some journal was split across the period boundary or an entry was skipped
// during aggregation, and both make the document unusable as a submission.
func (r RideLedgerSeparationReport) Balanced() bool {
	var debit, credit int64
	for _, bucket := range r.Buckets {
		debit += bucket.DebitIDR
		credit += bucket.CreditIDR
	}
	return debit == credit
}

// Unattributed returns the unattributed bucket, which callers must surface to the
// operator rather than discard.
func (r RideLedgerSeparationReport) Unattributed() RideLedgerServiceTotals {
	for _, bucket := range r.Buckets {
		if bucket.Bucket == RideLedgerBucketUnattributed {
			return bucket
		}
	}
	return RideLedgerServiceTotals{Bucket: RideLedgerBucketUnattributed}
}

// Normalize fills in every bucket and orders them deterministically so two exports
// of the same period are byte-comparable.
func (r *RideLedgerSeparationReport) Normalize() {
	order := []RideLedgerServiceBucket{
		RideLedgerBucketPassengerTransport,
		RideLedgerBucketGoodsAndFood,
		RideLedgerBucketOutOfScope,
		RideLedgerBucketUnattributed,
	}
	byBucket := make(map[RideLedgerServiceBucket]RideLedgerServiceTotals, len(r.Buckets))
	for _, bucket := range r.Buckets {
		byBucket[bucket.Bucket] = bucket
	}
	r.Buckets = make([]RideLedgerServiceTotals, 0, len(order))
	for _, bucket := range order {
		totals, ok := byBucket[bucket]
		if !ok {
			totals = RideLedgerServiceTotals{Bucket: bucket}
		}
		r.Buckets = append(r.Buckets, totals)
	}
	if r.Currency == "" {
		r.Currency = "IDR"
	}
}
