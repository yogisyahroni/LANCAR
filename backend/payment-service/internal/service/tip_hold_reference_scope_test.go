package service

import (
	"context"
	"database/sql"
	"testing"

	"github.com/google/uuid"

	"tembus/payment-service/internal/domain"
)

// ProcessTip, RefundTip, dan DeductFromHold sama-sama menanyakan "referensi ini
// sudah dicatat?" sebelum memindahkan uang. Pertanyaan itu dulu dijawab lookup
// tanpa scope, sehingga baris milik dompet lain pada reference yang sama
// terbaca sebagai replay dan operasi yang sebenarnya sah dilewati tanpa suara.
//
// Reference memang sah dipakai beberapa dompet: index unik transaksi wallet
// adalah (wallet_id, type, reference_id), bukan reference_id saja.
//
// Fake di bawah mengembalikan baris dompet lain dari lookup TANPA scope dan
// hanya baris dompet sendiri dari lookup ber-scope. Itulah yang membuat uji
// mutasi bermakna: mengembalikan kode ke lookup lama harus membuat test ini
// merah, bukan hijau kebetulan.

type scopeTransferRepo struct {
	domain.WalletRepository

	byUser   map[uuid.UUID]*domain.Wallet
	foreign  *domain.WalletTransaction
	balances map[uuid.UUID]int64
	created  []*domain.WalletTransaction
}

func newScopeTransferRepo(wallets ...*domain.Wallet) *scopeTransferRepo {
	r := &scopeTransferRepo{
		byUser:   map[uuid.UUID]*domain.Wallet{},
		balances: map[uuid.UUID]int64{},
	}
	for _, w := range wallets {
		r.byUser[w.UserID] = w
		r.balances[w.ID] = w.Balance
	}
	return r
}

func (r *scopeTransferRepo) WithTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func (r *scopeTransferRepo) GetByUserID(ctx context.Context, userID uuid.UUID) (*domain.Wallet, error) {
	w, ok := r.byUser[userID]
	if !ok {
		return nil, nil
	}
	return w, nil
}

func (r *scopeTransferRepo) GetByID(ctx context.Context, walletID uuid.UUID) (*domain.Wallet, error) {
	for _, w := range r.byUser {
		if w.ID == walletID {
			copyOf := *w
			copyOf.Version = w.Version + 1
			copyOf.Balance = r.balances[w.ID]
			return &copyOf, nil
		}
	}
	return nil, sql.ErrNoRows
}

func (r *scopeTransferRepo) UpdateBalance(ctx context.Context, walletID uuid.UUID, amount int64, version int) error {
	r.balances[walletID] += amount
	return nil
}

func (r *scopeTransferRepo) UpdateHold(ctx context.Context, walletID uuid.UUID, amount int64, version int) error {
	return nil
}

func (r *scopeTransferRepo) CreateTransaction(ctx context.Context, tx *domain.WalletTransaction) error {
	r.created = append(r.created, tx)
	return nil
}

// GetTransactionByReferenceID adalah lookup lama: referensi saja, tanpa dompet,
// sehingga baris dompet lain "ditemukan" dan operasi yang sah dilewati.
func (r *scopeTransferRepo) GetTransactionByReferenceID(ctx context.Context, referenceID string) (*domain.WalletTransaction, error) {
	if r.foreign != nil && r.foreign.ReferenceID == referenceID {
		return r.foreign, nil
	}
	return nil, sql.ErrNoRows
}

func (r *scopeTransferRepo) GetTransactionByReferenceIDScoped(ctx context.Context, walletID uuid.UUID, referenceID string) (*domain.WalletTransaction, error) {
	if r.foreign == nil || r.foreign.ReferenceID != referenceID || r.foreign.WalletID != walletID {
		return nil, sql.ErrNoRows
	}
	return r.foreign, nil
}

// reference milik dompet lain: terbaca oleh lookup tanpa scope, tidak oleh
// lookup ber-scope.
func foreignReferenceRow(referenceID string, amount int64) *domain.WalletTransaction {
	return &domain.WalletTransaction{
		WalletID:    uuid.New(),
		Type:        domain.TypeTip,
		Amount:      amount,
		Status:      domain.StatusCompleted,
		ReferenceID: referenceID,
	}
}

// TestProcessTipIgnoresAnotherWalletsReference: reference yang sudah dipakai
// dompet lain bukan replay tip ini. Tip harus tetap memindahkan uang.
func TestProcessTipIgnoresAnotherWalletsReference(t *testing.T) {
	customerID, courierID := uuid.New(), uuid.New()
	custWallet := &domain.Wallet{ID: uuid.New(), UserID: customerID, Balance: 50000, Version: 1}
	courWallet := &domain.Wallet{ID: uuid.New(), UserID: courierID, Balance: 0, Version: 1}

	repo := newScopeTransferRepo(custWallet, courWallet)
	repo.foreign = foreignReferenceRow("TIP-OTHER-WALLET", 12345)
	svc := NewWalletService(repo, &depositLedger{}, nil, nil, nil)

	if err := svc.ProcessTip(context.Background(), customerID, courierID, 10000, "TIP-OTHER-WALLET"); err != nil {
		t.Fatalf("tip sah gagal karena reference milik dompet lain: %v", err)
	}
	if got := repo.balances[custWallet.ID]; got != 40000 {
		t.Fatalf("saldo customer harus 40000 setelah tip 10000, dapat %d", got)
	}
	if got := repo.balances[courWallet.ID]; got != 10000 {
		t.Fatalf("saldo kurir harus 10000, dapat %d", got)
	}
	if len(repo.created) != 2 {
		t.Fatalf("tip harus menulis 2 transaksi (customer + kurir), dapat %d", len(repo.created))
	}
}

// TestDeductFromHoldIgnoresAnotherWalletsReference: hold untuk order lain yang
// kebetulan memakai reference sama tidak boleh membatalkan hold ini.
func TestDeductFromHoldIgnoresAnotherWalletsReference(t *testing.T) {
	driverID := uuid.New()
	driverWallet := &domain.Wallet{ID: uuid.New(), UserID: driverID, Balance: 100000, HoldBalance: 0, Version: 1}

	repo := newScopeTransferRepo(driverWallet)
	repo.foreign = foreignReferenceRow("HOLD-OTHER-WALLET", 20000)
	repo.foreign.Type = domain.TypeAdjustment
	svc := NewWalletService(repo, &depositLedger{}, nil, nil, nil)

	if err := svc.DeductFromHold(context.Background(), driverID, 20000, "HOLD-OTHER-WALLET"); err != nil {
		t.Fatalf("hold sah gagal karena reference milik dompet lain: %v", err)
	}
	if got := repo.balances[driverWallet.ID]; got != 80000 {
		t.Fatalf("saldo driver harus 80000 setelah hold 20000, dapat %d", got)
	}
	if len(repo.created) != 1 {
		t.Fatalf("hold harus menulis 1 transaksi, dapat %d", len(repo.created))
	}
}

// RefundTip menulis transaksi pada dompet customer (penerima dana kembali),
// jadi scope-nya dompet customer. Reference milik dompet lain tidak boleh
// membuat refund dilewati.
func TestRefundTipIgnoresAnotherWalletsReference(t *testing.T) {
	customerID, courierID := uuid.New(), uuid.New()
	custWallet := &domain.Wallet{ID: uuid.New(), UserID: customerID, Balance: 0, Version: 1}
	courWallet := &domain.Wallet{ID: uuid.New(), UserID: courierID, Balance: 50000, Version: 1}

	repo := newScopeTransferRepo(custWallet, courWallet)
	repo.foreign = foreignReferenceRow("TIPREF-OTHER-WALLET", 7777)
	svc := NewWalletService(repo, &depositLedger{}, nil, nil, nil)

	if err := svc.RefundTip(context.Background(), customerID, courierID, 10000, "TIPREF-OTHER-WALLET"); err != nil {
		t.Fatalf("refund tip sah gagal karena reference milik dompet lain: %v", err)
	}
	if got := repo.balances[custWallet.ID]; got != 10000 {
		t.Fatalf("saldo customer harus 10000 setelah refund, dapat %d", got)
	}
	if got := repo.balances[courWallet.ID]; got != 40000 {
		t.Fatalf("saldo kurir harus 40000 setelah refund, dapat %d", got)
	}
}
