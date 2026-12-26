package service

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/lib/pq"

	"tembus/payment-service/internal/domain"
)

// B2: idempotensi penerima harus dibuktikan oleh fake yang MENOLAK duplikat,
// bukan oleh fake yang hanya mengembalikan transaksi lama saat ditanya.
//
// Bedanya bukan akademis. Pada operasi uang yang berjalan paralel, dua
// permintaan dengan reference_id sama bisa sama-sama lolos pre-check
// (`GetTransactionByReferenceID` mengembalikan nil untuk keduanya), lalu
// balapan di dalam transaksi. Yang kalah menerima pelanggaran unique index
// 23505 dari database — bukan dari pre-check. Kalau jalur itu tidak ditangani,
// pemanggil menerima galat mentah yang tampak seperti kegagalan server,
// padahal uangnya sudah berpindah tepat sekali oleh pemenang.
//
// Pembanding yang sudah ada di paket ini: Deposit menanganinya lewat
// `isUniqueViolation` (wallet_service.go) dan dibuktikan oleh
// TestDeposit_UniqueViolationRaceIsIdempotent. SOS penalty dan reward memakai
// reference_id dengan cara yang sama, sehingga menuntut perlakuan yang sama.

// raceRepo mensimulasikan pihak yang kalah balapan. Pre-check PERTAMA
// mengembalikan nil (pemenang belum terlihat oleh goroutine ini); pemeriksaan
// berikutnya melihat transaksi pemenang. Persis urutan yang terjadi sungguhan.
type raceRepo struct {
	sosRepo
	mu        sync.Mutex
	lookups   int
	winner    *domain.WalletTransaction
	balanceOK []int64
	// walletID dipatok supaya scoping deterministik: GetByUserID di bawah tidak
	// boleh membangkitkan UUID baru tiap panggilan, kalau tidak dompet yang
	// ditanya berubah dan pencocokan WalletID tidak bisa diuji.
	walletID uuid.UUID
}

func (r *raceRepo) GetByUserID(ctx context.Context, userID uuid.UUID) (*domain.Wallet, error) {
	id := r.walletID
	if id == uuid.Nil {
		id = uuid.MustParse("11111111-1111-1111-1111-111111111111")
	}
	return &domain.Wallet{ID: id, UserID: userID, Balance: 100000, Version: 1}, nil
}

// GetTransactionByReferenceIDScoped meniru urutan sungguhan pada jalur replay:
// lookup pertama belum melihat baris pemenang, lookup berikutnya melihatnya —
// tetapi hanya bila baris itu memang milik dompet yang ditanya. Tanpa override
// ini raceRepo mewarisi versi sosRepo yang membaca existing (nil di sini),
// sehingga replay setelah 23505 tidak akan menemukan pemenang.
func (r *raceRepo) GetTransactionByReferenceIDScoped(ctx context.Context, walletID uuid.UUID, referenceID string) (*domain.WalletTransaction, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lookups++
	if r.lookups == 1 {
		return nil, nil
	}
	if r.winner == nil || r.winner.WalletID != walletID {
		return nil, nil
	}
	return r.winner, nil
}

func (r *raceRepo) WithTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return fn(ctx)
}

func (r *raceRepo) UpdateBalance(ctx context.Context, walletID uuid.UUID, amount int64, version int) error {
	r.balanceOK = append(r.balanceOK, amount)
	return nil
}

func (r *raceRepo) CreateTransaction(ctx context.Context, tx *domain.WalletTransaction) error {
	return nil
}

// raceLedger menolak jurnal dengan 23505 — inilah "fake yang menolak duplikat".
type raceLedger struct {
	domain.FinanceLedgerRepository
	calls int
}

func (r *raceLedger) CreateJournalWithEntries(ctx context.Context, journal *domain.LedgerJournal, entries []domain.LedgerEntry) error {
	r.calls++
	return &pq.Error{Code: "23505"}
}

// Penalti SOS yang kalah balapan harus sukses idempoten. Uang sudah berpindah
// tepat sekali oleh pemenang; pemanggil yang menganggapnya gagal akan mengulang
// dan melihat galat yang sama selamanya.
func TestSosPenaltyLostUniqueRaceIsIdempotent(t *testing.T) {
	referenceID := "incident-race-1"
	// Pemenang balapan menulis baris pada dompet yang sama dengan yang ditanya,
	// karena itu replay hanya sah bila lookup-nya ber-scope dompet.
	walletID := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	repo := &raceRepo{
		walletID: walletID,
		winner:   &domain.WalletTransaction{WalletID: walletID, ReferenceID: referenceID, Amount: 5000},
	}
	ledger := &raceLedger{}
	svc := &walletService{repo: repo, ledgerRepo: ledger}

	err := svc.DeductFakeSosPenalty(context.Background(), uuid.New(), 5000, referenceID)
	if err == nil {
		// Idempoten: sukses tanpa efek kedua. Ini hasil yang diinginkan.
		return
	}
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == "23505" {
		t.Fatalf("pelanggaran unique index bocor sebagai galat mentah; pemanggil akan mengulang selamanya: %v", err)
	}
	t.Fatalf("kalah balapan harus sukses idempoten, dapat galat: %v", err)
}

func TestSosRewardLostUniqueRaceIsIdempotent(t *testing.T) {
	referenceID := "incident-race-2"
	// Sama seperti test penalti: pemenang menulis pada dompet yang sama dengan
	// yang ditanya, jadi replay hanya sah bila lookup-nya ber-scope dompet.
	walletID := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	repo := &raceRepo{
		walletID: walletID,
		winner:   &domain.WalletTransaction{WalletID: walletID, ReferenceID: referenceID, Amount: 3000},
	}
	ledger := &raceLedger{}
	svc := &walletService{repo: repo, ledgerRepo: ledger}

	err := svc.CreditSosHelperReward(context.Background(), uuid.New(), 3000, referenceID)
	if err == nil {
		return
	}
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == "23505" {
		t.Fatalf("pelanggaran unique index bocor sebagai galat mentah pada reward: %v", err)
	}
	t.Fatalf("kalah balapan reward harus sukses idempoten, dapat galat: %v", err)
}
