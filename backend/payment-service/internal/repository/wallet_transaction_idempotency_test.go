package repository

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"

	"tembus/payment-service/internal/domain"
)

// CreateTransaction is the single write path for wallet transactions, and it used
// to be a plain INSERT. Two requests carrying the same reference (a provider
// webhook delivered twice, a retry after a timeout, two instances racing on the
// same order) therefore both reached the database and both wrote a row. The
// wallet_transactions tables then hold two rows for one economic event, which is
// exactly what reconciliation sums - so the ledger reports money that does not
// exist.
//
// The uniqueness guard is a partial unique index on (wallet_id, type,
// reference_id) WHERE reference_id <> ''. It is partial because reference_id is
// nullable and rows that legitimately carry no reference (internal adjustments,
// payouts without a provider reference) must stay allowed, several of them.
//
// With the index in place an INSERT can be refused by an already-stored row. That
// is not an error for an idempotent caller: the transaction already exists, so the
// write path must return that stored row instead of failing.

// TestCreateTransactionReturnsStoredRowOnDuplicateReference pins the replay
// contract: when the insert is refused because (wallet_id, type, reference_id)
// already exists, the caller gets the row that was there, not an error.
func TestCreateTransactionReturnsStoredRowOnDuplicateReference(t *testing.T) {
	repo, mock := newMockWalletRepo(t)
	mock.MatchExpectationsInOrder(true)

	walletID := uuid.New()
	reference := "topup-replay-1"
	storedID := uuid.New()
	storedAt := time.Now().Add(-time.Hour)

	mock.ExpectQuery(`SELECT EXISTS\(SELECT 1 FROM customer_wallets`).
		WithArgs(walletID).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

	// The insert is refused by the unique index: RETURNING yields no row.
	mock.ExpectQuery(`INSERT INTO customer_wallet_transactions`).
		WillReturnError(sql.ErrNoRows)

	// The write path must read back what is already stored for that reference.
	// The read-back is scoped by the same three columns as the unique index, so a
	// reference reused across wallets or transaction types does not return the
	// wrong row.
	mock.ExpectQuery(`(?s)FROM customer_wallet_transactions.*reference_id = \$3`).
		WithArgs(walletID, domain.TypeDeposit, reference).
		WillReturnRows(sqlmock.NewRows(strings.Split(walletTransactionColumns, ", ")).
			AddRow(storedID, walletID, domain.TypeDeposit, int64(50000), int64(0),
				domain.StatusCompleted, reference, []byte(`{}`), storedAt, storedAt))

	tx := &domain.WalletTransaction{
		WalletID:    walletID,
		Type:        domain.TypeDeposit,
		Amount:      50000,
		Status:      domain.StatusCompleted,
		ReferenceID: reference,
	}

	if err := repo.CreateTransaction(context.Background(), tx); err != nil {
		t.Fatalf("replay of an already stored reference was reported as an error: %v", err)
	}
	if tx.ID != storedID {
		t.Fatalf("caller received a new transaction (%s) instead of the stored one (%s)", tx.ID, storedID)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("write path did not behave as expected: %v", err)
	}
}

// TestCreateTransactionInsertTargetsTheUniqueIndex is the second half: the INSERT
// must actually name the conflict target, otherwise the unique index refuses the
// row with a raw driver error instead of returning control to the idempotent path.
func TestCreateTransactionInsertTargetsTheUniqueIndex(t *testing.T) {
	repo, mock := newMockWalletRepo(t)
	mock.MatchExpectationsInOrder(true)

	walletID := uuid.New()
	reference := "topup-fresh-1"
	newID := uuid.New()
	now := time.Now()

	mock.ExpectQuery(`SELECT EXISTS\(SELECT 1 FROM customer_wallets`).
		WithArgs(walletID).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

	mock.ExpectQuery(`(?s)INSERT INTO customer_wallet_transactions.*ON CONFLICT.*DO NOTHING`).
		WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).
			AddRow(newID, now, now))

	tx := &domain.WalletTransaction{
		WalletID:    walletID,
		Type:        domain.TypeDeposit,
		Amount:      50000,
		Status:      domain.StatusCompleted,
		ReferenceID: reference,
	}

	if err := repo.CreateTransaction(context.Background(), tx); err != nil {
		t.Fatalf("fresh insert failed: %v", err)
	}
	if tx.ID != newID {
		t.Fatalf("fresh insert returned id %s, want %s", tx.ID, newID)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("insert did not carry the conflict target: %v", err)
	}
}
