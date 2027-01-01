package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"tembus/payment-service/internal/domain"
	"time"

	"github.com/google/uuid"
)

// withdrawMatchesRequest membandingkan transaksi WITHDRAWAL tersimpan dengan
// permintaan baru yang memakai idempotency key sama. Replay identik = sukses
// idempoten, payload berbeda = konflik.
func withdrawMatchesRequest(tx *domain.WalletTransaction, userID uuid.UUID, req domain.WithdrawRequest) bool {
	if tx.Amount != req.Amount {
		return false
	}
	return withdrawMetadataString(tx.Metadata, "requested_by") == userID.String() &&
		withdrawMetadataString(tx.Metadata, "account_number") == req.AccountNumber &&
		withdrawMetadataString(tx.Metadata, "account_holder") == req.AccountHolder &&
		withdrawMetadataString(tx.Metadata, "bank_code") == req.BankCode
}

func withdrawMetadataString(metadata map[string]any, key string) string {
	value, _ := metadata[key].(string)
	return value
}

// withdrawRefPrefix memotong idempotency key secara rune-safe. Pemotongan byte
// bisa memecah karakter multi-byte dan membuat reference_id tidak valid UTF-8.
func withdrawRefPrefix(key string) string {
	runes := []rune(key)
	if len(runes) > 8 {
		runes = runes[:8]
	}
	return string(runes)
}

func (s *walletService) Withdraw(ctx context.Context, userID uuid.UUID, userRole string, req domain.WithdrawRequest) error {
	// ─── SECURITY LAYER 1: Idempotency Check (Anti Replay / Double-Submit) ────────
	// Key yang sama boleh diputar ulang hanya bila payload-nya identik. Payload
	// berbeda ditolak sebagai konflik, bukan diam-diam dianggap sukses, supaya
	// client tidak mengira penarikan keduanya sudah diproses.
	req.IdempotencyKey = strings.TrimSpace(req.IdempotencyKey)
	if req.IdempotencyKey == "" {
		return errors.New("withdraw idempotency key is required")
	}
	existing, err := s.repo.GetWithdrawByIdempotencyKey(ctx, req.IdempotencyKey)
	if err != nil {
		return fmt.Errorf("gagal memverifikasi idempotency: %w", err)
	}
	if existing != nil {
		if !withdrawMatchesRequest(existing, userID, req) {
			return domain.ErrWithdrawIdempotencyConflict
		}
		return nil
	}

	// ─── SECURITY LAYER 2: Amount Validation (Integer Arithmetic, No Float Exploit) ─
	// Konversi ke integer rupiah untuk menghindari floating-point precision exploit.
	// float64 exploit: attacker bisa mengirim 1.9999999999 yang dibulatkan jadi 2
	// namun dicek sebagai 1. Dengan integer, tidak ada ambiguitas.
	amountIDR := req.Amount // sudah divalidasi int64 > 0 di handler layer

	// CEL-NEW #5: SOS Emergency Fund Ghosting
	// Freeze wallet balance when SOS is triggered (prevent withdrawal)
	hasActiveSOS, err := s.repo.HasActiveSOS(ctx, userID)
	if err != nil {
		return fmt.Errorf("gagal memverifikasi status SOS: %w", err)
	}
	if hasActiveSOS {
		return errors.New("wallet dibekukan karena insiden SOS sedang aktif")
	}

	// ─── SECURITY LAYER 3: Dynamic Fee dari Admin Settings ───────────────────────
	withdrawalFeeFloat, err := s.settingsRepo.GetFee(ctx, userRole)
	if err != nil {
		return fmt.Errorf("konfigurasi biaya penarikan tidak tersedia: %w", err)
	}
	withdrawalFeeIDR := withdrawalFeeFloat
	if withdrawalFeeIDR < 0 {
		// Biaya tidak boleh negatif (integer underflow protection)
		return errors.New("konfigurasi biaya penarikan tidak valid")
	}

	// Total yang akan dipotong dari saldo
	totalDeductionIDR := amountIDR + withdrawalFeeIDR
	if totalDeductionIDR < amountIDR {
		return errors.New("total deduction overflow terdeteksi — hubungi admin")
	}

	// ─── SECURITY LAYER 4: Atomic Check-and-Deduct (Optimistic Locking) ─────────
	// UpdateBalance menggunakan optimistic locking via version column.
	// Kita wrap dalam WithTx untuk atomicity.
	var refID string
	var createdTx domain.WalletTransaction
	err = s.repo.WithTx(ctx, func(txCtx context.Context) error {
		wallet, err := s.GetBalance(txCtx, userID)
		if err != nil {
			return err
		}
		if s.isUATTestAccount(txCtx, userID) {
			return domain.ErrUATCreditNotWithdrawable
		}

		walletBalanceIDR := wallet.Balance
		if walletBalanceIDR < totalDeductionIDR {
			return errors.New("saldo tidak cukup untuk penarikan (termasuk biaya admin)")
		}

		deductAmount := -totalDeductionIDR // negatif = debit
		err = s.repo.UpdateBalance(txCtx, wallet.ID, deductAmount, wallet.Version)
		if err != nil {
			return fmt.Errorf("gagal memotong saldo (kemungkinan concurrent request): %w", err)
		}

		// ─── SECURITY LAYER 7: Buat Catatan Transaksi dengan Metadata Lengkap ────────
		refID = fmt.Sprintf("WD-%s-%d", withdrawRefPrefix(req.IdempotencyKey), time.Now().UnixMilli())
		walletTx := &domain.WalletTransaction{
			WalletID:    wallet.ID,
			Type:        domain.TypeWithdrawal,
			Amount:      amountIDR,
			Fee:         withdrawalFeeIDR,
			Status:      domain.StatusPending,
			ReferenceID: refID,
			Metadata: map[string]any{
				"idempotency_key": req.IdempotencyKey,
				"account_number":  req.AccountNumber,
				"account_holder":  req.AccountHolder,
				"bank_code":       req.BankCode,
				"user_role":       userRole,
				"requested_by":    userID.String(),
			},
		}
		if err := s.repo.CreateTransaction(txCtx, walletTx); err != nil {
			return fmt.Errorf("gagal mencatat transaksi penarikan: %w", err)
		}
		createdTx = *walletTx

		// FIN-003 & FIN-005: Create Ledger Journal for Withdrawal
		liabilityAccount := "customer_wallet_liability"
		if userRole == "courier" {
			liabilityAccount = "courier_payable"
		}

		journal := &domain.LedgerJournal{
			JournalType:    "wallet_withdraw",
			ReferenceType:  "wallet_transaction",
			ReferenceID:    refID,
			IdempotencyKey: fmt.Sprintf("LEDGER-WD-%s", refID),
			Reason:         fmt.Sprintf("%s wallet withdrawal", userRole),
			Metadata:       map[string]any{"user_id": userID.String(), "wallet_id": wallet.ID.String()},
			CreatedBy:      userID.String(),
			ActorRole:      userRole,
		}
		entries := []domain.LedgerEntry{
			{AccountName: liabilityAccount, DebitIDR: amountIDR, CreditIDR: 0},
			{AccountName: "cash_main", DebitIDR: 0, CreditIDR: amountIDR},
		}
		// Admin fee deduction
		if withdrawalFeeIDR > 0 {
			entries = append(entries, domain.LedgerEntry{AccountName: liabilityAccount, DebitIDR: withdrawalFeeIDR, CreditIDR: 0})
			entries = append(entries, domain.LedgerEntry{AccountName: "platform_fee_revenue", DebitIDR: 0, CreditIDR: withdrawalFeeIDR})
		}
		if err = s.ledgerRepo.CreateJournalWithEntries(txCtx, journal, entries); err != nil {
			return fmt.Errorf("failed to write ledger for withdrawal: %w", err)
		}

		return nil
	})

	if err != nil {
		return fmt.Errorf("gagal menyimpan transaksi penarikan: %w", err)
	}

	// ─── AUTO DISBURSEMENT: Hanya untuk nominal di bawah threshold ───────────────
	thresholdStr, err := s.settingsRepo.GetSetting(ctx, "auto_disbursement_threshold")
	if err != nil {
		// Jika threshold tidak dikonfigurasi, kita JANGAN gagalkan request.
		// Saldo sudah terpotong dan transaksi tercatat sebagai PENDING.
		// Admin bisa approve secara manual via Finance dashboard.
		return nil
	}
	thresholdIDR, parseErr := strconv.ParseInt(thresholdStr, 10, 64)
	if parseErr != nil || thresholdIDR <= 0 {
		return nil // Sama: biarkan manual approval
	}

	if amountIDR <= thresholdIDR {
		// Disbursement otomatis dalam goroutine terpisah dengan context baru
		// (context request sudah timeout setelah response dikirim ke client).
		bankDetails := map[string]any{
			"account_number": req.AccountNumber,
			"account_holder": req.AccountHolder,
			"bank_name":      req.BankCode,
		}
		go func(refIDCapture string, amountCapture int64, bankCapture map[string]any, txSnapshot domain.WalletTransaction) {
			disbCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()

			disbStatus, disbErr := s.disbursement.CreatePayout(disbCtx, refIDCapture, amountCapture, bankCapture)
			switch resolvePayoutOutcome(disbStatus, disbErr) {
			case payoutOutcomeReversed:
				// SECURITY 2026: gunakan slog agar masuk ke log aggregator & alerting pipeline.
				// fmt.Printf tidak tampil di Loki/Datadog/CloudWatch - silent failure kritis.
				slog.Error("[CRITICAL] disbursement_failed - initiating reversal",
					"ref_id", refIDCapture, "error", disbErr)

				reversalCtx, reversalCancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer reversalCancel()
				event := domain.WalletWebhookEvent{
					Provider:    "internal",
					EventID:     "internal:" + refIDCapture + ":FAILED",
					ReferenceID: refIDCapture,
					RawStatus:   "FAILED",
					Currency:    "IDR",
				}
				if err := s.finalizeDisbursement(reversalCtx, &txSnapshot, event, domain.StatusFailed, "auto_disbursement"); err != nil {
					slog.Error("[CRITICAL] reversal_failed - MANUAL INTERVENTION REQUIRED",
						"ref_id", refIDCapture, "error", err)
					return
				}
				slog.Info("reversal_completed - balance restored", "ref_id", refIDCapture)
			case payoutOutcomePending:
				// Accepted by provider but not settled. Leave the withdrawal
				// PENDING: neither mark paid nor reverse until reconciliation.
				slog.Info("disbursement_pending - awaiting provider reconciliation", "ref_id", refIDCapture)
			default:
				updateCtx, updateCancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer updateCancel()
				event := domain.WalletWebhookEvent{
					Provider:    "internal",
					EventID:     "internal:" + refIDCapture + ":COMPLETED",
					ReferenceID: refIDCapture,
					RawStatus:   "COMPLETED",
					Currency:    "IDR",
				}
				if updateErr := s.finalizeDisbursement(updateCtx, &txSnapshot, event, domain.StatusCompleted, "auto_disbursement"); updateErr != nil {
					slog.Warn("disbursement_completed_but_status_update_failed - will reconcile",
						"ref_id", refIDCapture, "error", updateErr)
				}
				slog.Info("disbursement_completed", "ref_id", refIDCapture)
			}
		}(refID, amountIDR, bankDetails, createdTx)
	}
	// Jika amount > threshold, transaksi tetap PENDING untuk manual approval admin

	return nil
}

type payoutOutcome int

const (
	payoutOutcomeCompleted payoutOutcome = iota
	payoutOutcomePending
	payoutOutcomeReversed
)

// resolvePayoutOutcome decides the wallet effect of an auto-disbursement:
// error reverses, pending waits for reconciliation, anything else completes.
func resolvePayoutOutcome(status string, err error) payoutOutcome {
	if err != nil {
		return payoutOutcomeReversed
	}
	if status == PayoutStatusPending {
		return payoutOutcomePending
	}
	return payoutOutcomeCompleted
}
