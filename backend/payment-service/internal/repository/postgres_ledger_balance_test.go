package repository

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"tembus/payment-service/internal/domain"
)

// TestCreateJournalWithEntriesRejectsUnbalancedJournal pins the ledger invariant
// that debits must equal credits.
//
// Why this matters for money: every wallet journal in wallet_service.go is
// hand-written (Deposit :347, Withdraw :522, Refund :771, SOS penalty :845,
// SOS reward :928, Tip :1040, hold :1149, topup callback :1299, failed
// disbursement :1375, tip refund :1485) and none of them went through the
// balance check that BNPL uses (domain/bnpl.go:320, called from
// bnpl_service.go:187,308,378,569). This repository method is the single choke
// point every journal passes through, so it is the one place a typo in a wallet
// entry list cannot become a permanently unbalanced ledger — the kind of defect
// that is only noticed during month-end reconciliation, long after money moved.
//
// The check must run BEFORE any SQL: a rejected journal must not leave a
// half-written row behind, even inside a transaction the caller may still commit.
func TestCreateJournalWithEntriesRejectsUnbalancedJournal(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer func() { _ = db.Close() }()

	mock.ExpectBegin()
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin: %v", err)
	}

	repo := NewPostgresLedgerRepository(db)
	ctx := context.WithValue(context.Background(), txKey{}, tx)

	// Debit 5000, credit 4000: the missing 1000 would vanish from the books.
	err = repo.CreateJournalWithEntries(ctx, &domain.LedgerJournal{
		JournalType:    "refund",
		ReferenceType:  "order",
		ReferenceID:    "order-1",
		IdempotencyKey: "idem-unbalanced",
	}, []domain.LedgerEntry{
		{AccountName: "unearned_revenue", DebitIDR: 5000},
		{AccountName: "customer_wallet_liability", CreditIDR: 4000},
	})

	if err == nil {
		t.Fatal("unbalanced journal was written; debits and credits must match")
	}
	if !errors.Is(err, domain.ErrLedgerUnbalanced) {
		t.Fatalf("error = %v, want ErrLedgerUnbalanced", err)
	}

	// Nothing may reach the database: not the journal, not the entries.
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unbalanced journal executed SQL: %v", err)
	}
	_ = tx.Rollback()
}

// TestCreateJournalWithEntriesRejectsEmptyJournal is the second half of the same
// invariant: a journal with no entries has debit 0 == credit 0, which trivially
// "balances" but records nothing. A zero-entry journal is a bug in the caller,
// not an empty-but-valid write.
func TestCreateJournalWithEntriesRejectsEmptyJournal(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer func() { _ = db.Close() }()

	mock.ExpectBegin()
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin: %v", err)
	}

	repo := NewPostgresLedgerRepository(db)
	ctx := context.WithValue(context.Background(), txKey{}, tx)

	err = repo.CreateJournalWithEntries(ctx, &domain.LedgerJournal{
		JournalType:    "refund",
		IdempotencyKey: "idem-empty",
	}, nil)

	if err == nil {
		t.Fatal("journal with no entries was written; it records nothing")
	}
	if !errors.Is(err, domain.ErrLedgerUnbalanced) {
		t.Fatalf("error = %v, want ErrLedgerUnbalanced", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("empty journal executed SQL: %v", err)
	}
	_ = tx.Rollback()
}

// TestCreateJournalWithEntriesStillRequiresTransactionFirst keeps the ordering
// contract explicit: without a transaction in the context the error must be the
// transaction error, not the balance error. Otherwise a caller that forgot WithTx
// would be told "unbalanced", chase the wrong bug, and the atomicity guard would
// silently stop being the first thing enforced.
func TestCreateJournalWithEntriesStillRequiresTransactionFirst(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer func() { _ = db.Close() }()

	repo := NewPostgresLedgerRepository(db)

	// Deliberately balanced: only the missing transaction may cause this error.
	err = repo.CreateJournalWithEntries(context.Background(), &domain.LedgerJournal{
		JournalType:    "refund",
		IdempotencyKey: "idem-no-tx",
	}, []domain.LedgerEntry{
		{AccountName: "cash_main", DebitIDR: 1000},
		{AccountName: "unearned_revenue", CreditIDR: 1000},
	})

	if err == nil {
		t.Fatal("expected an error when no transaction is in the context")
	}
	if errors.Is(err, domain.ErrLedgerUnbalanced) {
		t.Fatalf("error = %v; the transaction requirement must be checked first", err)
	}
}

var _ = sql.ErrNoRows

// TestCreateJournalWithEntriesRejectsNegativeAmounts covers the third branch of
// the balance guard.
//
// A negative debit or credit can still satisfy "debits equal credits" — two
// entries of -500 and -500 balance each other perfectly — while making the books
// nonsense. Worse, a negative credit on a customer payout path reads as a charge
// that never happened, and reconciliation cannot tell it apart from a correction.
// The branch exists, so it gets a test: uncovered guards are the ones that get
// silently deleted later.
func TestCreateJournalWithEntriesRejectsNegativeAmounts(t *testing.T) {
	cases := []struct {
		name    string
		entries []domain.LedgerEntry
	}{
		{
			name: "negative debit",
			entries: []domain.LedgerEntry{
				{AccountName: "cash_main", DebitIDR: -500},
				{AccountName: "unearned_revenue", CreditIDR: -500},
			},
		},
		{
			name: "negative credit",
			entries: []domain.LedgerEntry{
				{AccountName: "customer_wallet_liability", DebitIDR: 700},
				{AccountName: "courier_payable", CreditIDR: 1200},
				{AccountName: "platform_fee_revenue", CreditIDR: -500},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatalf("sqlmock: %v", err)
			}
			defer func() { _ = db.Close() }()

			mock.ExpectBegin()
			tx, err := db.Begin()
			if err != nil {
				t.Fatalf("begin: %v", err)
			}

			repo := NewPostgresLedgerRepository(db)
			ctx := context.WithValue(context.Background(), txKey{}, tx)

			err = repo.CreateJournalWithEntries(ctx, &domain.LedgerJournal{
				JournalType:    "adjustment",
				IdempotencyKey: "idem-negative",
			}, tc.entries)

			if err == nil {
				t.Fatal("journal with a negative amount was written")
			}
			if !errors.Is(err, domain.ErrLedgerUnbalanced) {
				t.Fatalf("error = %v, want ErrLedgerUnbalanced", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatalf("negative-amount journal executed SQL: %v", err)
			}
			_ = tx.Rollback()
		})
	}
}
