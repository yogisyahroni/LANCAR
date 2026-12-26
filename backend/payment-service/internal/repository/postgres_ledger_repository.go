package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"tembus/payment-service/internal/domain"
)

type postgresLedgerRepository struct {
	db *sql.DB
}

func NewPostgresLedgerRepository(db *sql.DB) domain.FinanceLedgerRepository {
	return &postgresLedgerRepository{db: db}
}

func (r *postgresLedgerRepository) CreateJournalWithEntries(ctx context.Context, journal *domain.LedgerJournal, entries []domain.LedgerEntry) error {
	// Must execute within an existing transaction to be atomic with wallet updates.
	tx, ok := ctx.Value(txKey{}).(*sql.Tx)
	if !ok {
		return fmt.Errorf("CreateJournalWithEntries must be called within a transaction context")
	}

	// Debits must equal credits before anything is written.
	//
	// BNPL journals always went through domain.ValidateBalancedLedger (bnpl.go:320,
	// called from bnpl_service.go:187,308,378,569). The eleven wallet journals in
	// wallet_service.go did not: Deposit :347, Withdraw :522, wallet payment :695,
	// Refund :771, SOS penalty :845, SOS reward :928, Tip :1040, hold :1149, topup
	// callback :1299, failed disbursement :1375 and tip refund :1485 all landed here
	// unchecked. One wrong figure in one of those entry lists would write an
	// unbalanced ledger that only month-end reconciliation would find, long after
	// the money had already moved.
	//
	// Checked after the transaction guard on purpose: a caller that forgot WithTx
	// must be told it forgot WithTx, not sent chasing a balance bug.
	if err := validateJournalBalance(entries); err != nil {
		return err
	}

	metadataJSON, err := json.Marshal(journal.Metadata)
	if err != nil {
		metadataJSON = []byte("{}")
	}

	// 1. Insert Journal
	var journalID string
	queryJournal := `
		INSERT INTO ledger_journals 
		(journal_type, reference_type, reference_id, idempotency_key, reason, metadata, created_by, actor_role)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id
	`
	err = tx.QueryRowContext(ctx, queryJournal,
		journal.JournalType,
		journal.ReferenceType,
		journal.ReferenceID,
		journal.IdempotencyKey,
		journal.Reason,
		string(metadataJSON),
		journal.CreatedBy,
		journal.ActorRole,
	).Scan(&journalID)

	if err != nil {
		return fmt.Errorf("failed to insert ledger_journal: %w", err)
	}

	// 2. Insert Entries
	queryEntry := `
		INSERT INTO ledger_entries 
		(journal_id, account_name, debit_idr, credit_idr)
		VALUES ($1, $2, $3, $4)
	`
	for _, entry := range entries {
		_, err = tx.ExecContext(ctx, queryEntry,
			journalID,
			entry.AccountName,
			entry.DebitIDR,
			entry.CreditIDR,
		)
		if err != nil {
			return fmt.Errorf("failed to insert ledger_entry (%s): %w", entry.AccountName, err)
		}
	}

	return nil
}

// validateJournalBalance rejects a journal whose debits do not equal its credits,
// and one that has no entries at all.
//
// The empty case is not pedantry: zero entries give debit 0 == credit 0, which
// would pass a naive equality check while recording nothing. A caller that reaches
// here with no entries has a bug, and writing an empty journal hides it behind a
// success return.
func validateJournalBalance(entries []domain.LedgerEntry) error {
	if len(entries) == 0 {
		return fmt.Errorf("%w: journal has no entries", domain.ErrLedgerUnbalanced)
	}

	var debit, credit int64
	for _, entry := range entries {
		if entry.DebitIDR < 0 || entry.CreditIDR < 0 {
			return fmt.Errorf("%w: negative amount on %s", domain.ErrLedgerUnbalanced, entry.AccountName)
		}
		debit += entry.DebitIDR
		credit += entry.CreditIDR
	}

	if debit != credit {
		return fmt.Errorf("%w: debit %d credit %d", domain.ErrLedgerUnbalanced, debit, credit)
	}
	return nil
}
