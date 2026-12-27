package service

// ─── Deposit Idempotency Tests (AUD-007) ─────────────────────────────────────
//
// Webhook gateway bisa mengirim event yang sama lebih dari sekali, dan dua
// request paralel bisa lolos pre-check bersamaan. Test di file ini menjaga:
//  A. replay referensi + jumlah sama hanya mengkredit sekali, tetap sukses
//  B. reference_id kosong ditolak sebelum menyentuh database
//  C. referensi sama dengan jumlah berbeda menjadi konflik, bukan 500
//  D. pelanggaran unique index (23505) dari race tidak menjadi error 500

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"tembus/payment-service/internal/domain"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

// depositRepo adalah wallet repository in-memory yang meniru semantik
// transaksi nyata: WithTx mengembalikan saldo ke kondisi awal saat gagal.
type depositRepo struct {
	domain.WalletRepository // method yang tidak dipakai test ini
	wallet                  *domain.Wallet
	balance                 int64
	transactions            map[string]*domain.WalletTransaction
	lookups                 int
	createErr               error
}

func newDepositRepo(userID uuid.UUID) *depositRepo {
	return &depositRepo{
		wallet:       &domain.Wallet{ID: uuid.New(), UserID: userID},
		transactions: map[string]*domain.WalletTransaction{},
	}
}

func (r *depositRepo) WithTx(ctx context.Context, fn func(context.Context) error) error {
	balanceBefore := r.balance
	if err := fn(ctx); err != nil {
		r.balance = balanceBefore
		return err
	}
	return nil
}

func (r *depositRepo) GetByUserID(ctx context.Context, userID uuid.UUID) (*domain.Wallet, error) {
	return r.wallet, nil
}

func (r *depositRepo) UpdateBalance(ctx context.Context, walletID uuid.UUID, amount int64, version int) error {
	r.balance += amount
	return nil
}

func (r *depositRepo) CreateTransaction(ctx context.Context, tx *domain.WalletTransaction) error {
	if r.createErr != nil {
		err := r.createErr
		r.createErr = nil
		return err
	}
	r.transactions[tx.ReferenceID] = tx
	return nil
}

func (r *depositRepo) GetTransactionByReferenceID(ctx context.Context, referenceID string) (*domain.WalletTransaction, error) {
	r.lookups++
	// Panggilan pertama = pre-check sebelum tx (belum ada baris). Panggilan
	// berikutnya melihat baris pemenang race, meniru commit request paralel.
	if r.lookups == 1 {
		return nil, sql.ErrNoRows
	}
	if tx, ok := r.transactions[referenceID]; ok {
		return tx, nil
	}
	return nil, sql.ErrNoRows
}

// GetTransactionByReferenceIDScoped meniru query ber-scope yang kini dipakai
// Deposit: baris dikembalikan hanya bila memang milik dompet yang ditanya.
// Urutan lookup (pertama kosong, berikutnya melihat pemenang) dipertahankan
// supaya test race tetap menguji hal yang sama.
func (r *depositRepo) GetTransactionByReferenceIDScoped(ctx context.Context, walletID uuid.UUID, referenceID string) (*domain.WalletTransaction, error) {
	r.lookups++
	if r.lookups == 1 {
		return nil, sql.ErrNoRows
	}
	tx, ok := r.transactions[referenceID]
	if !ok || tx.WalletID != walletID {
		return nil, sql.ErrNoRows
	}
	return tx, nil
}

// depositLedger mencatat jumlah jurnal supaya test bisa memastikan replay tidak
// menulis jurnal kedua.
type depositLedger struct {
	domain.FinanceLedgerRepository
	journals int
}

func (l *depositLedger) CreateJournalWithEntries(ctx context.Context, journal *domain.LedgerJournal, entries []domain.LedgerEntry) error {
	l.journals++
	return nil
}

func TestDeposit_ReplaySameReferenceCreditsOnce(t *testing.T) {
	userID := uuid.New()
	repo := newDepositRepo(userID)
	ledger := &depositLedger{}
	svc := NewWalletService(repo, ledger, nil, nil, nil)

	if err := svc.Deposit(context.Background(), userID, 10000, "DEP-REPLAY-1"); err != nil {
		t.Fatalf("deposit pertama harus sukses: %v", err)
	}
	if err := svc.Deposit(context.Background(), userID, 10000, "DEP-REPLAY-1"); err != nil {
		t.Fatalf("replay identik harus sukses idempoten: %v", err)
	}

	if repo.balance != 10000 {
		t.Fatalf("saldo harus dikredit tepat sekali, dapat %d", repo.balance)
	}
	if len(repo.transactions) != 1 {
		t.Fatalf("hanya boleh ada satu transaksi, dapat %d", len(repo.transactions))
	}
	if ledger.journals != 1 {
		t.Fatalf("hanya boleh ada satu jurnal, dapat %d", ledger.journals)
	}
}

func TestDeposit_EmptyReferenceRejected(t *testing.T) {
	userID := uuid.New()
	repo := newDepositRepo(userID)
	svc := NewWalletService(repo, &depositLedger{}, nil, nil, nil)

	if err := svc.Deposit(context.Background(), userID, 10000, "   "); err == nil {
		t.Fatal("reference_id kosong harus ditolak")
	}
	if repo.lookups != 0 || repo.balance != 0 {
		t.Fatalf("reference_id kosong tidak boleh menyentuh database (lookups=%d, saldo=%d)", repo.lookups, repo.balance)
	}
}

func TestDeposit_DifferentAmountSameReferenceIsConflict(t *testing.T) {
	userID := uuid.New()
	repo := newDepositRepo(userID)
	svc := NewWalletService(repo, &depositLedger{}, nil, nil, nil)

	if err := svc.Deposit(context.Background(), userID, 10000, "DEP-CONFLICT-1"); err != nil {
		t.Fatalf("deposit pertama harus sukses: %v", err)
	}
	err := svc.Deposit(context.Background(), userID, 20000, "DEP-CONFLICT-1")
	if !errors.Is(err, domain.ErrDepositReferenceConflict) {
		t.Fatalf("jumlah berbeda dengan reference_id sama harus konflik, dapat: %v", err)
	}
	if repo.balance != 10000 {
		t.Fatalf("konflik tidak boleh mengkredit saldo, dapat %d", repo.balance)
	}
}

// TestDeposit_UniqueViolationRaceIsIdempotent meniru dua webhook paralel yang
// sama-sama lolos pre-check. Yang kalah balapan mendapat 23505 dari unique
// index; hasilnya harus sukses idempoten bila payload identik, bukan 500.
func TestDeposit_UniqueViolationRaceIsIdempotent(t *testing.T) {
	userID := uuid.New()
	repo := newDepositRepo(userID)
	ledger := &depositLedger{}
	winner := &domain.WalletTransaction{
		WalletID:    repo.wallet.ID,
		Type:        domain.TypeDeposit,
		Amount:      10000,
		Status:      domain.StatusCompleted,
		ReferenceID: "DEP-RACE-1",
	}
	repo.transactions["DEP-RACE-1"] = winner
	repo.createErr = &pq.Error{Code: "23505"}
	svc := NewWalletService(repo, ledger, nil, nil, nil)

	if err := svc.Deposit(context.Background(), userID, 10000, "DEP-RACE-1"); err != nil {
		t.Fatalf("replay setelah 23505 harus sukses idempoten: %v", err)
	}
	if repo.balance != 0 {
		t.Fatalf("percobaan yang kalah race tidak boleh mengkredit saldo, dapat %d", repo.balance)
	}
	if ledger.journals != 0 {
		t.Fatalf("percobaan yang kalah race tidak boleh menulis jurnal, dapat %d", ledger.journals)
	}
}

func TestDeposit_UniqueViolationWithDifferentAmountIsConflict(t *testing.T) {
	userID := uuid.New()
	repo := newDepositRepo(userID)
	repo.transactions["DEP-RACE-2"] = &domain.WalletTransaction{
		WalletID:    repo.wallet.ID,
		Type:        domain.TypeDeposit,
		Amount:      10000,
		Status:      domain.StatusCompleted,
		ReferenceID: "DEP-RACE-2",
	}
	repo.createErr = &pq.Error{Code: "23505"}
	svc := NewWalletService(repo, &depositLedger{}, nil, nil, nil)

	err := svc.Deposit(context.Background(), userID, 20000, "DEP-RACE-2")
	if !errors.Is(err, domain.ErrDepositReferenceConflict) {
		t.Fatalf("23505 dengan payload berbeda harus konflik, dapat: %v", err)
	}
}
