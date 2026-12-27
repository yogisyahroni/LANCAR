package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"tembus/payment-service/internal/domain"
	"tembus/payment-service/internal/featureflags"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

type walletService struct {
	repo         domain.WalletRepository
	ledgerRepo   domain.FinanceLedgerRepository
	settingsRepo domain.SettingsRepository
	disbursement *DisbursementService
	db           *sql.DB
	flagReader   featureflags.FlagReader
}

func NewWalletService(repo domain.WalletRepository, ledgerRepo domain.FinanceLedgerRepository, settingsRepo domain.SettingsRepository, db *sql.DB, flagReader featureflags.FlagReader) domain.WalletService {
	return &walletService{
		repo:         repo,
		ledgerRepo:   ledgerRepo,
		settingsRepo: settingsRepo,
		disbursement: NewDisbursementService(flagReader),
		db:           db,
		flagReader:   flagReader,
	}
}

func (s *walletService) GetBalance(ctx context.Context, userID uuid.UUID) (*domain.Wallet, error) {
	wallet, err := s.repo.GetByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	if wallet == nil {
		// Auto-create wallet if it doesn't exist
		return s.repo.Create(ctx, userID)
	}

	return wallet, nil
}

// isUniqueViolation mendeteksi pelanggaran unique index PostgreSQL (23505).
// Deposit yang berjalan paralel bisa kalah balapan di jurnal ledger walau
// pre-check replay sudah lolos.
func isUniqueViolation(err error) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && pqErr.Code == "23505"
}

// markTransactionFailedWithLog menandai transaksi sebagai FAILED dan TIDAK
// menelan kegagalannya.
//
// Sebelumnya tiga lokasi pada jalur reversal memakai `_ = UpdateTransactionStatus`.
// Jalur itu justru yang paling perlu catatan benar: disbursement gagal, saldo
// dikembalikan — tetapi bila penandaan status ikut gagal, transaksi tetap terlihat
// PENDING padahal uangnya sudah kembali. Rekonsiliasi kemudian membaca transaksi
// yang menggantung, dan tidak ada jejak bahwa penandaan itu pernah dicoba.
//
// Kegagalan di sini TIDAK mengembalikan error ke pemanggil: ia berjalan di
// goroutine setelah response dikirim, dan menggagalkannya tidak akan sampai ke
// siapa pun. Yang diperlukan adalah jejak yang dapat ditindaklanjuti, dengan
// konteks tahap agar operator tahu di titik mana reversal berhenti.
func markTransactionFailedWithLog(
	ctx context.Context,
	repo domain.WalletRepository,
	referenceID string,
	stage string,
) {
	if err := repo.UpdateTransactionStatus(ctx, referenceID, domain.StatusFailed); err != nil {
		slog.Error("[CRITICAL] transaction_status_not_marked_failed — MANUAL INTERVENTION REQUIRED",
			"ref_id", referenceID,
			"reversal_stage", stage,
			"error", err)
	}
}

func (s *walletService) ReconcileWallet(ctx context.Context, userID uuid.UUID, walletType string) (*domain.WalletReconciliationResult, error) {
	wallet, err := s.repo.GetByUserID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("wallet not found for user %s: %w", userID, err)
	}
	return s.repo.ReconcileWalletLedger(ctx, wallet.ID, walletType)
}

// ErrMoneyReferenceRequired menandai operasi uang yang dipanggil tanpa referensi
// (order id / reference id). Tanpa referensi, idempotensi tidak bisa ditegakkan:
// replay webhook atau double-submit akan menggerakkan saldo dua kali. Fungsi uang
// yang sudah benar sejak awal (Deposit, DeductFakeSosPenalty, ProcessTip) menolak
// referensi kosong; sentinel ini menyamakan Refund dan DeductFromHold ke kontrak
// yang sama.
var ErrMoneyReferenceRequired = errors.New("money operation reference is required for idempotency")
