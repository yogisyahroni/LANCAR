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
}

func (r *raceRepo) GetTransactionByReferenceID(ctx context.Context, referenceID string) (*domain.WalletTransaction, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lookups++
	if r.lookups == 1 {
		// Pre-check: pemenang belum menulis.
		return nil, nil
	}
	return r.winner, nil
}

func (r *raceRepo) GetByUserID(ctx context.Context, userID uuid.UUID) (*domain.Wallet, error) {
	return &domain.Wallet{ID: uuid.New(), UserID: userID, Balance: 100000, Version: 1}, nil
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
	repo := &raceRepo{winner: &domain.WalletTransaction{ReferenceID: referenceID, Amount: 5000}}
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
	repo := &raceRepo{winner: &domain.WalletTransaction{ReferenceID: referenceID, Amount: 3000}}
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
