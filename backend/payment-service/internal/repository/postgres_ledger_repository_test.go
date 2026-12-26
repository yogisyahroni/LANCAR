package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"tembus/payment-service/internal/domain"
)

// TestCreateJournalWithEntriesRequiresTransaction pins the contract that the
// ledger write must join an EXISTING transaction.
//
// Why this matters for money: wallet balance changes and the ledger entry that
// explains them have to commit or fail together. If this check disappeared, the
// repository would happily start writing against a bare *sql.DB, and a crash
// between the wallet update and the ledger insert would leave money moved with
// no record of why.
func TestCreateJournalWithEntriesRequiresTransaction(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer func() { _ = db.Close() }()

	repo := NewPostgresLedgerRepository(db)

	err = repo.CreateJournalWithEntries(context.Background(), &domain.LedgerJournal{
		JournalType:    "payment",
		IdempotencyKey: "k1",
	}, []domain.LedgerEntry{{AccountName: "cash", DebitIDR: 1000}})

	if err == nil {
		t.Fatal("expected an error when no transaction is in the context, got nil")
	}

	// No SQL may run: the point is to refuse before touching the database.
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unexpected SQL executed: %v", err)
	}
}

// TestCreateJournalWithEntriesWritesJournalThenEntries proves the happy path
// issues exactly one journal insert followed by one insert per entry, in order,
// carrying the values it was given and the id returned by the journal insert.
func TestCreateJournalWithEntriesWritesJournalThenEntries(t *testing.T) {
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

	const journalID = "11111111-1111-1111-1111-111111111111"

	mock.ExpectQuery("INSERT INTO ledger_journals").
		WithArgs("refund", "order", "order-1", "idem-1", "customer refund", sqlmock.AnyArg(), "user-1", "finance_admin").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(journalID))

	mock.ExpectExec("INSERT INTO ledger_entries").
		WithArgs(journalID, "cash", int64(5000), int64(0)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO ledger_entries").
		WithArgs(journalID, "revenue", int64(0), int64(5000)).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectCommit()

	repo := NewPostgresLedgerRepository(db)
	ctx := context.WithValue(context.Background(), txKey{}, tx)

	err = repo.CreateJournalWithEntries(ctx, &domain.LedgerJournal{
		JournalType:    "refund",
		ReferenceType:  "order",
		ReferenceID:    "order-1",
		IdempotencyKey: "idem-1",
		Reason:         "customer refund",
		Metadata:       map[string]any{"note": "partial"},
		CreatedBy:      "user-1",
		ActorRole:      "finance_admin",
	}, []domain.LedgerEntry{
		{AccountName: "cash", DebitIDR: 5000},
		{AccountName: "revenue", CreditIDR: 5000},
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

// TestCreateJournalWithEntriesStopsOnEntryFailure proves an entry insert error
// is reported rather than swallowed, and that the error names the account.
//
// Without this, a partial journal could be written and the caller told the
// operation succeeded — the ledger would be silently unbalanced.
func TestCreateJournalWithEntriesStopsOnEntryFailure(t *testing.T) {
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

	mock.ExpectQuery("INSERT INTO ledger_journals").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("22222222-2222-2222-2222-222222222222"))

	mock.ExpectExec("INSERT INTO ledger_entries").
		WithArgs("22222222-2222-2222-2222-222222222222", "cash", int64(7000), int64(0)).
		WillReturnResult(sqlmock.NewResult(0, 1))

	// The second entry fails; the returned error must mention its account.
	mock.ExpectExec("INSERT INTO ledger_entries").
		WithArgs("22222222-2222-2222-2222-222222222222", "revenue", int64(0), int64(7000)).
		WillReturnError(errors.New("deadlock detected"))

	mock.ExpectRollback()

	repo := NewPostgresLedgerRepository(db)
	ctx := context.WithValue(context.Background(), txKey{}, tx)

	err = repo.CreateJournalWithEntries(ctx, &domain.LedgerJournal{
		JournalType:    "payment",
		IdempotencyKey: "idem-2",
	}, []domain.LedgerEntry{
		{AccountName: "cash", DebitIDR: 7000},
		{AccountName: "revenue", CreditIDR: 7000},
	})

	if err == nil {
		t.Fatal("expected an error when an entry insert fails, got nil")
	}
	if !contains(err.Error(), "revenue") {
		t.Fatalf("error must name the failing account, got: %v", err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

// TestCreateJournalWithEntriesFailsWhenJournalInsertFails closes a gap that a
// mutation found (2026-12-20): swallowing the journal-insert error left every
// test green. That mutation would make a failed journal look like a successful
// write, so the ledger would silently miss entries the caller believes exist.
func TestCreateJournalWithEntriesFailsWhenJournalInsertFails(t *testing.T) {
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

	mock.ExpectQuery("INSERT INTO ledger_journals").
		WillReturnError(errors.New("duplicate key value violates unique constraint"))

	mock.ExpectRollback()

	repo := NewPostgresLedgerRepository(db)
	ctx := context.WithValue(context.Background(), txKey{}, tx)

	err = repo.CreateJournalWithEntries(ctx, &domain.LedgerJournal{
		JournalType:    "payment",
		IdempotencyKey: "idem-dup",
	}, []domain.LedgerEntry{
		// Balanced on purpose. This test is about a failed journal insert not being
		// swallowed; it must reach the insert. An unbalanced fixture would now be
		// rejected by the balance guard first and prove nothing about this path.
		{AccountName: "cash", DebitIDR: 1000},
		{AccountName: "revenue", CreditIDR: 1000},
	})

	if err == nil {
		t.Fatal("expected an error when the journal insert fails, got nil")
	}
	if !contains(err.Error(), "ledger_journal") {
		t.Fatalf("error must name the failing insert, got: %v", err)
	}

	// No entry may be written after the journal insert failed. Roll back
	// first, then assert: checking before the rollback leaves the rollback
	// expectation pending and reports "unmet" for a correct implementation.
	if err := tx.Rollback(); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func contains(haystack, needle string) bool {
	return len(haystack) >= len(needle) && (haystack == needle ||
		indexOf(haystack, needle) >= 0)
}

func indexOf(haystack, needle string) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}
