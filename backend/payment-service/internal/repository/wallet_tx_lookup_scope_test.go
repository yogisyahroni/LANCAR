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

// GetTransactionByReferenceID is the read path every money flow uses to ask
// "have I already handled this reference?". Its signature takes only a
// reference_id, so the implementation has to guess which wallet the answer
// belongs to: it looks in customer_wallet_transactions first, then falls back to
// courier_wallet_transactions, both with LIMIT 1.
//
// That guess is wrong in a way that costs money. A reference identifier is
// caller-supplied and scoped by convention, not by the database: the unique
// index is on (wallet_id, type, reference_id), so the same reference may
// legitimately exist under a different wallet or a different transaction type.
// The unscoped read returns the first row it finds and the caller cannot tell
// that it belongs to somebody else's wallet.
//
// The SOS paths were fixed one-by-one to compare WalletID after the fact. That
// left eleven other call sites relying on the unscoped read, so the real fix is a
// scoped read the repository can answer exactly.

// TestGetTransactionByReferenceIDScopedDoesNotReturnAnotherWalletsRow pins the
// contract of the scoped read: it must filter on the wallet too, so a reference
// reused under a different wallet cannot be mistaken for this one's.
func TestGetTransactionByReferenceIDScopedDoesNotReturnAnotherWalletsRow(t *testing.T) {
	repo, mock := newMockWalletRepo(t)
	mock.MatchExpectationsInOrder(true)

	walletID := uuid.New()
	reference := "sos-penalty-shared-ref"

	// The row that exists in the database belongs to a DIFFERENT wallet. A scoped
	// read must not see it.
	mock.ExpectQuery(`(?s)FROM customer_wallet_transactions.*wallet_id = \$1 AND reference_id = \$2.*UNION ALL.*FROM courier_wallet_transactions.*wallet_id = \$1 AND reference_id = \$2`).
		WithArgs(walletID, reference).
		WillReturnError(sql.ErrNoRows)

	tx, err := repo.GetTransactionByReferenceIDScoped(context.Background(), walletID, reference)
	if err != nil {
		t.Fatalf("scoped lookup of a reference owned by another wallet returned an error: %v", err)
	}
	if tx != nil {
		t.Fatalf("scoped lookup returned %s (wallet %s) for wallet %s; a reference reused by another wallet was read as this wallet's row",
			tx.ID, tx.WalletID, walletID)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("scoped lookup did not constrain the query by wallet: %v", err)
	}
}

// TestGetTransactionByReferenceIDScopedReturnsOwnRow is the positive control:
// the scope must not be so tight that it hides the caller's own transaction.
func TestGetTransactionByReferenceIDScopedReturnsOwnRow(t *testing.T) {
	repo, mock := newMockWalletRepo(t)
	mock.MatchExpectationsInOrder(true)

	walletID := uuid.New()
	reference := "sos-penalty-own-ref"
	storedID := uuid.New()
	storedAt := time.Now().Add(-time.Minute)

	mock.ExpectQuery(`(?s)FROM customer_wallet_transactions.*wallet_id = \$1 AND reference_id = \$2.*UNION ALL.*FROM courier_wallet_transactions.*wallet_id = \$1 AND reference_id = \$2`).
		WithArgs(walletID, reference).
		WillReturnRows(sqlmock.NewRows(strings.Split(walletTransactionColumns, ", ")).
			AddRow(storedID, walletID, domain.TypePayment, int64(5000), int64(0),
				domain.StatusCompleted, reference, []byte(`{}`), storedAt, storedAt))

	tx, err := repo.GetTransactionByReferenceIDScoped(context.Background(), walletID, reference)
	if err != nil {
		t.Fatalf("scoped lookup of the wallet's own reference failed: %v", err)
	}
	if tx == nil {
		t.Fatalf("scoped lookup lost the wallet's own transaction")
	}
	if tx.ID != storedID {
		t.Fatalf("scoped lookup returned %s, want %s", tx.ID, storedID)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("scoped lookup did not behave as expected: %v", err)
	}
}

// TestGetTransactionByReferenceIDScopedRejectsEmptyReference keeps the existing
// guard: an empty reference is a caller bug, not a query.
func TestGetTransactionByReferenceIDScopedRejectsEmptyReference(t *testing.T) {
	repo, _ := newMockWalletRepo(t)

	if _, err := repo.GetTransactionByReferenceIDScoped(context.Background(), uuid.New(), ""); err == nil {
		t.Fatalf("empty reference was accepted by the scoped lookup")
	}
}
