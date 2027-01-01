package service

import (
	"context"
	"database/sql"
	"testing"

	"github.com/google/uuid"

	"tembus/payment-service/internal/domain"
)

// Webhook provider hanya menerima referenceID dari Xendit — ia tidak tahu
// dompet mana yang dimaksud. Dua masalah bertumpuk di situ:
//
//  1. Lookup lamanya mencari dengan reference_id saja lalu LIMIT 1, sehingga
//     bila satu referensi ada di dua dompet ia memilih baris yang kebetulan
//     terbaca lebih dulu.
//  2. Baris itu dipakai untuk MENGKREDIT saldo (tx.WalletID), jadi salah-baca
//     bukan sekadar melewati operasi: saldo pengguna lain yang bertambah.
//
// Referensi top-up adalah TOPUP-<kunci idempotensi> yang dikirim klien sebagai
// header, sementara index uniknya hanya (wallet_id, type, reference_id). Dua
// pengguna berbeda karena itu bisa menghasilkan referensi identik di dua dompet.
//
// Test di bawah menuntut perilaku yang aman: bila sebuah referensi tercatat di
// lebih dari satu dompet, webhook harus MENOLAK memproses dan tidak mengubah
// saldo siapa pun, bukan menebak.

// ambiguousCallbackRepo memodelkan keadaan itu: satu referensi, dua baris di
// dua dompet berbeda.
type ambiguousCallbackRepo struct {
	domain.WalletRepository

	pendingA   *domain.WalletTransaction // dompet A (pemilik referensi yang sah)
	pendingB   *domain.WalletTransaction // dompet B (kebetulan memakai referensi sama)
	balances   map[uuid.UUID]int64
	statusSet  map[string]domain.TransactionStatus
	exceptions []domain.WalletReconciliationException
}

func newAmbiguousCallbackRepo(ref string) *ambiguousCallbackRepo {
	a := &domain.WalletTransaction{
		WalletID:    uuid.New(),
		Type:        domain.TypeDeposit,
		Amount:      50000,
		Status:      domain.StatusPending,
		ReferenceID: ref,
	}
	b := &domain.WalletTransaction{
		WalletID:    uuid.New(),
		Type:        domain.TypeDeposit,
		Amount:      75000,
		Status:      domain.StatusPending,
		ReferenceID: ref,
	}
	return &ambiguousCallbackRepo{
		pendingA:  a,
		pendingB:  b,
		balances:  map[uuid.UUID]int64{a.WalletID: 0, b.WalletID: 0},
		statusSet: map[string]domain.TransactionStatus{},
	}
}

func (r *ambiguousCallbackRepo) WithTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

// GetTransactionByReferenceID adalah lookup lama: reference saja, LIMIT 1.
// Ia mengembalikan salah satu baris tanpa memberi tahu pemanggil bahwa ada dua.
func (r *ambiguousCallbackRepo) GetTransactionByReferenceID(ctx context.Context, referenceID string) (*domain.WalletTransaction, error) {
	if r.pendingB.ReferenceID == referenceID {
		return r.pendingB, nil
	}
	return nil, sql.ErrNoRows
}

// GetTransactionsByReferenceID adalah lookup baru yang jujur: ia mengembalikan
// SEMUA baris untuk referensi itu, sehingga pemanggil bisa melihat bahwa
// referensinya ambigu alih-alih menebak.
func (r *ambiguousCallbackRepo) GetTransactionsByReferenceID(ctx context.Context, referenceID string) ([]*domain.WalletTransaction, error) {
	var out []*domain.WalletTransaction
	for _, tx := range []*domain.WalletTransaction{r.pendingA, r.pendingB} {
		if tx.ReferenceID == referenceID {
			out = append(out, tx)
		}
	}
	return out, nil
}

func (r *ambiguousCallbackRepo) GetByID(ctx context.Context, walletID uuid.UUID) (*domain.Wallet, error) {
	for id := range r.balances {
		if id == walletID {
			return &domain.Wallet{ID: id, Balance: r.balances[id], Version: 1}, nil
		}
	}
	return nil, sql.ErrNoRows
}

func (r *ambiguousCallbackRepo) UpdateBalance(ctx context.Context, walletID uuid.UUID, amount int64, version int) error {
	r.balances[walletID] += amount
	return nil
}

func (r *ambiguousCallbackRepo) UpdateTransactionStatus(ctx context.Context, referenceID string, status domain.TransactionStatus) error {
	r.statusSet[referenceID] = status
	return nil
}

func (r *ambiguousCallbackRepo) RecordWalletReconciliationException(_ context.Context, exception domain.WalletReconciliationException) error {
	r.exceptions = append(r.exceptions, exception)
	return nil
}

// TestTopUpCallbackRefusesAmbiguousReference: referensi yang tercatat di dua
// dompet tidak boleh diproses dengan menebak. Tidak ada saldo yang berubah dan
// status transaksi tidak disentuh.
func TestTopUpCallbackRefusesAmbiguousReference(t *testing.T) {
	const ref = "TOPUP-same-key-two-wallets"
	repo := newAmbiguousCallbackRepo(ref)
	svc := NewWalletService(repo, &depositLedger{}, nil, nil, nil)

	err := svc.HandleTopUpCallback(context.Background(), ref)
	if err == nil {
		t.Fatalf("webhook memproses referensi ambigu tanpa galat; saldo dompet A=%d B=%d",
			repo.balances[repo.pendingA.WalletID], repo.balances[repo.pendingB.WalletID])
	}
	for walletID, balance := range repo.balances {
		if balance != 0 {
			t.Fatalf("referensi ambigu mengubah saldo dompet %s menjadi %d, want 0", walletID, balance)
		}
	}
	if got, ok := repo.statusSet[ref]; ok {
		t.Fatalf("referensi ambigu menandai status transaksi menjadi %s", got)
	}
}

// TestDisbursementCallbackRefusesAmbiguousReference: jalur FAILED di callback
// disbursement MENGEMBALIKAN dana ke wallet yang dibaca dari baris transaksi.
// Kalau barisnya ditebak, uang kembali ke dompet orang lain — kerugian yang
// sama nyatanya dengan pengkreditan ganda, hanya arahnya berlawanan.
func TestDisbursementCallbackRefusesAmbiguousReference(t *testing.T) {
	const ref = "WD-same-key-two-wallets"
	repo := newAmbiguousCallbackRepo(ref)
	for _, tx := range []*domain.WalletTransaction{repo.pendingA, repo.pendingB} {
		tx.Type = domain.TypeWithdrawal
		tx.Fee = 2500
	}
	svc := NewWalletService(repo, &depositLedger{}, nil, nil, nil)

	if err := svc.HandleDisbursementCallback(context.Background(), ref, "FAILED"); err != nil {
		t.Fatalf("callback disbursement referensi ambigu harus di-ack setelah exception durable: %v", err)
	}
	if len(repo.exceptions) != 1 || repo.exceptions[0].ExceptionType != "WALLET_DISBURSEMENT_AMBIGUOUS_REFERENCE" {
		t.Fatalf("exception disbursement ambigu=%+v", repo.exceptions)
	}
	for walletID, balance := range repo.balances {
		if balance != 0 {
			t.Fatalf("referensi ambigu mengembalikan dana ke dompet %s sebesar %d, want 0", walletID, balance)
		}
	}
	if got, ok := repo.statusSet[ref]; ok {
		t.Fatalf("referensi ambigu menandai status withdrawal menjadi %s", got)
	}
}

// Kontrol positif: satu baris saja tetap diproses seperti biasa. Tanpa ini,
// penjagaan ambigu bisa "lulus" hanya karena menolak semuanya.
func TestTopUpCallbackProcessesUnambiguousReference(t *testing.T) {
	const ref = "TOPUP-single-wallet"
	repo := newAmbiguousCallbackRepo(ref)
	repo.pendingB = &domain.WalletTransaction{
		WalletID:    uuid.New(),
		Type:        domain.TypeDeposit,
		Status:      domain.StatusPending,
		ReferenceID: "TOPUP-unrelated",
	}
	svc := NewWalletService(repo, &depositLedger{}, nil, nil, nil)

	if err := svc.HandleTopUpCallback(context.Background(), ref); err != nil {
		t.Fatalf("referensi tunggal yang sah gagal diproses: %v", err)
	}
	if got := repo.balances[repo.pendingA.WalletID]; got != repo.pendingA.Amount {
		t.Fatalf("saldo dompet pemilik referensi harus %d, dapat %d", repo.pendingA.Amount, got)
	}
	if got := repo.statusSet[ref]; got != domain.StatusCompleted {
		t.Fatalf("status transaksi harus %s, dapat %q", domain.StatusCompleted, got)
	}
}
