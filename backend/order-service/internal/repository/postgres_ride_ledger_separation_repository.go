package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"tembus/order-service/internal/domain"
)

// L4 / Perpres 27/2026 Pasal 13: accounting for passenger transport must be kept
// separate from goods and food delivery, and the result of that separation must be
// submittable to the ministry.
//
// The separation cannot be done with a column filter, because ledger_journals has
// no service-category column. Attribution therefore comes from two joined signals,
// in this order of authority:
//
//   - the journal type, for journals only one path writes (`ride_settled`);
//   - the linked order's service_category, for journals that reference an order.
//
// Journals that reference something other than an order are classified by
// reference type, and anything unrecognised is reported as unattributed rather
// than being folded into a bucket. Live data contains such rows, so the export has
// to be honest about them instead of looking complete.

// RideLedgerSeparationRepository produces the Pasal 13 separation report.
type RideLedgerSeparationRepository interface {
	SeparationReport(ctx context.Context, from, to time.Time) (*domain.RideLedgerSeparationReport, error)
}

// PostgresRideLedgerSeparationRepo reads from the ledger.
type PostgresRideLedgerSeparationRepo struct {
	readDB *sql.DB
}

// NewPostgresRideLedgerSeparationRepo builds the reader over the replica.
func NewPostgresRideLedgerSeparationRepo(readDB *sql.DB) *PostgresRideLedgerSeparationRepo {
	return &PostgresRideLedgerSeparationRepo{readDB: readDB}
}

// separationRow is one aggregated (journal_type, reference_type, category) group.
type separationRow struct {
	JournalType   string
	ReferenceType string
	Category      string
	JournalCount  int64
	EntryCount    int64
	DebitIDR      int64
	CreditIDR     int64
}

// SeparationReport aggregates entries into the buckets Pasal 13 requires.
//
// The window is applied to the ENTRY date, not the journal date, so a journal
// whose entries straddle a period boundary lands in the period its money actually
// moved. Grouping by journal date instead would produce a report whose buckets do
// not balance against the entries, and a submission that cannot be reconciled is
// unusable.
func (r *PostgresRideLedgerSeparationRepo) SeparationReport(ctx context.Context, from, to time.Time) (*domain.RideLedgerSeparationReport, error) {
	if !to.After(from) {
		return nil, fmt.Errorf("separation report window must end after it starts")
	}

	rows, err := r.readDB.QueryContext(ctx, `
		SELECT l.journal_type,
		       COALESCE(l.reference_type, '') AS reference_type,
		       COALESCE(o.service_category, '') AS category,
		       COUNT(DISTINCT l.id) AS journal_count,
		       COUNT(e.id) AS entry_count,
		       COALESCE(SUM(e.debit_idr), 0) AS debit_idr,
		       COALESCE(SUM(e.credit_idr), 0) AS credit_idr
		  FROM ledger_journals l
		  LEFT JOIN ledger_entries e ON e.journal_id = l.id
		  LEFT JOIN orders o
		         ON l.reference_type = 'order'
		        AND o.id::text = l.reference_id
		 WHERE e.created_at >= $1 AND e.created_at < $2
		 GROUP BY 1, 2, 3`, from, to)
	if err != nil {
		return nil, fmt.Errorf("aggregate ledger separation: %w", err)
	}
	defer rows.Close()

	totals := make(map[domain.RideLedgerServiceBucket]domain.RideLedgerServiceTotals)
	for rows.Next() {
		var row separationRow
		if err := rows.Scan(&row.JournalType, &row.ReferenceType, &row.Category,
			&row.JournalCount, &row.EntryCount, &row.DebitIDR, &row.CreditIDR); err != nil {
			return nil, fmt.Errorf("scan ledger separation row: %w", err)
		}

		bucket := domain.ClassifyRideLedgerJournal(row.JournalType, row.ReferenceType, row.Category)
		acc := totals[bucket]
		acc.Bucket = bucket
		acc.JournalCount += row.JournalCount
		acc.EntryCount += row.EntryCount
		acc.DebitIDR += row.DebitIDR
		acc.CreditIDR += row.CreditIDR
		totals[bucket] = acc
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate ledger separation rows: %w", err)
	}

	report := &domain.RideLedgerSeparationReport{
		PeriodFrom: from.Format(time.RFC3339),
		PeriodTo:   to.Format(time.RFC3339),
		Currency:   "IDR",
		Buckets:    make([]domain.RideLedgerServiceTotals, 0, len(totals)),
	}
	for _, acc := range totals {
		report.Buckets = append(report.Buckets, acc)
	}
	// Normalize guarantees all four buckets are present and in a fixed order, so an
	// empty bucket reads as "no activity" rather than "forgotten".
	report.Normalize()
	return report, nil
}
