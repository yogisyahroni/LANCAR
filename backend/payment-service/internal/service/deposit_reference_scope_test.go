package service

import (
	"context"
	"database/sql"
	"testing"

	"github.com/google/uuid"

	"tembus/payment-service/internal/domain"
)

// Deposit menanyakan "referensi ini sudah dicatat?" sebelum mengkredit saldo.
// Pertanyaan itu dulu dijawab lookup tanpa scope, lalu dompet dibandingkan
// setelah baris terbaca.
//
// Akibatnya bukan teoretis: index unik transaksi wallet adalah
// (wallet_id, type, reference_id), jadi satu reference_id sah dipakai beberapa
// dompet. Baris milik dompet lain terbaca, `depositReplayMatches` menolaknya,
// dan deposit yang sebenarnya sah dikembalikan sebagai KONFLIK — pengguna
// menerima galat untuk uang yang tidak pernah ia terima.
//
// Fake di bawah sengaja mengembalikan baris dompet lain dari lookup TANPA scope,
// persis salah-baca yang terjadi di produksi. Itulah yang membuat uji mutasi
// bermakna: mengembalikan kode ke lookup lama harus membuat test ini merah,
// bukan hijau kebetulan.

type scopeDepositRepo struct {
	domain.WalletRepository

	wallet  *domain.Wallet
	foreign *domain.WalletTransaction
	balance int64
	created []*domain.WalletTransaction
}

func (r *scopeDepositRepo) WithTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func (r *scopeDepositRepo) GetByUserID(ctx context.Context, userID uuid.UUID) (*domain.Wallet, error) {
	return r.wallet, nil
}

func (r *scopeDepositRepo) UpdateBalance(ctx context.Context, walletID uuid.UUID, amount int64, version int) error {
	r.balance += amount
	return nil
}

func (r *scopeDepositRepo) CreateTransaction(ctx context.Context, tx *domain.WalletTransaction) error {
	r.created = append(r.created, tx)
	return nil
}

// GetTransactionByReferenceID adalah lookup lama: ia mencari dengan referensi
// saja, sehingga baris dompet lain "ditemukan" dan deposit yang sah dibatalkan.
func (r *scopeDepositRepo) GetTransactionByReferenceID(ctx context.Context, referenceID string) (*domain.WalletTransaction, error) {
	if r.foreign != nil && r.foreign.ReferenceID == referenceID {
		return r.foreign, nil
	}
	return nil, sql.ErrNoRows
}

func (r *scopeDepositRepo) GetTransactionByReferenceIDScoped(ctx context.Context, walletID uuid.UUID, referenceID string) (*domain.WalletTransaction, error) {
	if r.foreign == nil || r.foreign.ReferenceID != referenceID || r.foreign.WalletID != walletID {
		return nil, sql.ErrNoRows
	}
	return r.foreign, nil
}

// TestDepositIgnoresAnotherWalletsReference: baris dengan reference sama pada
// dompet lain BUKAN riwayat deposit pengguna ini. Deposit harus tetap dibuat.
func TestDepositIgnoresAnotherWalletsReference(t *testing.T) {
	userID := uuid.New()
	repo := &scopeDepositRepo{
		wallet: &domain.Wallet{ID: uuid.New(), UserID: userID, Balance: 0, Version: 1},
		foreign: &domain.WalletTransaction{
			WalletID:    uuid.New(), // dompet lain
			Type:        domain.TypeDeposit,
			Amount:      99999, // jumlah berbeda: kalau terbaca, ini jadi konflik
			Status:      domain.StatusCompleted,
			ReferenceID: "DEP-OTHER-WALLET",
		},
	}
	ledger := &depositLedger{}
	svc := NewWalletService(repo, ledger, nil, nil, nil)

	if err := svc.Deposit(context.Background(), userID, 10000, "DEP-OTHER-WALLET"); err != nil {
		t.Fatalf("deposit sah ditolak karena reference milik dompet lain: %v", err)
	}
	if repo.balance != 10000 {
		t.Fatalf("saldo harus dikredit 10000 untuk deposit baru, dapat %d", repo.balance)
	}
	if len(repo.created) != 1 {
		t.Fatalf("deposit baru harus menulis 1 transaksi, dapat %d", len(repo.created))
	}
	if got := repo.created[0].WalletID; got != repo.wallet.ID {
		t.Fatalf("transaksi tercatat pada dompet %s, want %s", got, repo.wallet.ID)
	}
	if ledger.journals != 1 {
		t.Fatalf("deposit baru harus menulis tepat 1 jurnal, dapat %d", ledger.journals)
	}
}
