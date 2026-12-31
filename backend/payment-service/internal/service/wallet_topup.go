package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"tembus/payment-service/internal/domain"

	"github.com/google/uuid"
)

func (s *walletService) CreateTopUp(ctx context.Context, userID uuid.UUID, amount int64, idempotencyKey string) (domain.TopUpSession, error) {
	idempotencyKey = strings.TrimSpace(idempotencyKey)
	if idempotencyKey == "" {
		return domain.TopUpSession{}, errors.New("top up idempotency key is required")
	}

	// 1. Get Wallet
	wallet, err := s.GetBalance(ctx, userID)
	if err != nil {
		return domain.TopUpSession{}, err
	}

	// 2. Calculate Fees
	feeFixedStr, err := s.settingsRepo.GetSetting(ctx, "topup_fee_fixed")
	if err != nil {
		return domain.TopUpSession{}, fmt.Errorf("topup_fee_fixed is not configured: %w", err)
	}
	feePercentStr, err := s.settingsRepo.GetSetting(ctx, "topup_fee_percent")
	if err != nil {
		return domain.TopUpSession{}, fmt.Errorf("topup_fee_percent is not configured: %w", err)
	}

	feeFixed, err := strconv.ParseFloat(feeFixedStr, 64)
	if err != nil {
		return domain.TopUpSession{}, fmt.Errorf("topup_fee_fixed is invalid: %w", err)
	}
	feePercent, err := strconv.ParseFloat(feePercentStr, 64)
	if err != nil {
		return domain.TopUpSession{}, fmt.Errorf("topup_fee_percent is invalid: %w", err)
	}

	adminFee := int64(feeFixed + (float64(amount) * feePercent / 100))
	totalAmount := amount + adminFee

	if amount <= 0 {
		return domain.TopUpSession{}, errors.New("top up amount must be greater than zero")
	}

	// Reuse the same provider session when the mobile client retries after a
	// timeout. The deterministic reference also gives provider adapters a
	// stable external/order ID instead of creating a second invoice.
	referenceID := fmt.Sprintf("TOPUP-%s", idempotencyKey)
	// Lookup ber-scope: wallet sudah diketahui di langkah 1, jadi pertanyaan
	// "sudah pernah dibuat?" dijawab query dengan wallet_id dan tidak bisa
	// mengembalikan baris dompet lain yang kebetulan memakai referensi sama.
	if existing, lookupErr := s.repo.GetTransactionByReferenceIDScoped(ctx, wallet.ID, referenceID); lookupErr == nil && existing != nil {
		if existing.Type != domain.TypeDeposit || existing.Amount != amount {
			return domain.TopUpSession{}, errors.New("top up idempotency key was reused with a different request")
		}
		return topUpSessionFromTransaction(existing)
	} else if lookupErr != nil && !errors.Is(lookupErr, sql.ErrNoRows) {
		return domain.TopUpSession{}, fmt.Errorf("check existing top up: %w", lookupErr)
	}

	// 3. Create Provider Transaction
	orderID := referenceID
	totalAmountIDR := totalAmount
	if totalAmountIDR <= 0 {
		return domain.TopUpSession{}, errors.New("top up amount is invalid")
	}
	invoice, err := createInvoiceViaGateway(ctx, orderID, totalAmountIDR, userID, s.flagReader)
	if err != nil {
		return domain.TopUpSession{}, err
	}

	// 4. Create Transaction (Status: PENDING)
	walletTx := &domain.WalletTransaction{
		WalletID:    wallet.ID,
		Type:        domain.TypeDeposit,
		Amount:      amount, // The net amount to be added to wallet
		Fee:         adminFee,
		Status:      domain.StatusPending,
		ReferenceID: orderID,
		Metadata: map[string]any{
			"source":          "wallet_topup",
			"total_paid_idr":  totalAmountIDR,
			"provider":        invoice.Provider,
			"idempotency_key": idempotencyKey,
			"snap_token":      invoice.Token,
			"invoice_url":     invoice.InvoiceURL,
		},
	}
	err = s.repo.CreateTransaction(ctx, walletTx)
	if err != nil {
		return domain.TopUpSession{}, err
	}

	return domain.TopUpSession{
		SnapToken:   invoice.Token,
		InvoiceURL:  invoice.InvoiceURL,
		ReferenceID: orderID,
		Amount:      amount,
		Fee:         adminFee,
		Total:       totalAmountIDR,
	}, nil
}

func topUpSessionFromTransaction(tx *domain.WalletTransaction) (domain.TopUpSession, error) {
	if tx == nil {
		return domain.TopUpSession{}, errors.New("top up transaction is empty")
	}
	snapToken, _ := tx.Metadata["snap_token"].(string)
	invoiceURL, _ := tx.Metadata["invoice_url"].(string)
	if snapToken == "" && invoiceURL == "" {
		return domain.TopUpSession{}, errors.New("existing top up session is missing provider invoice data")
	}
	total, _ := tx.Metadata["total_paid_idr"].(float64)
	if total == 0 {
		if totalInt, ok := tx.Metadata["total_paid_idr"].(int64); ok {
			total = float64(totalInt)
		}
	}
	return domain.TopUpSession{
		SnapToken:   snapToken,
		InvoiceURL:  invoiceURL,
		ReferenceID: tx.ReferenceID,
		Amount:      tx.Amount,
		Fee:         tx.Fee,
		Total:       int64(total),
	}, nil
}

// depositReplayMatches membandingkan transaksi DEPOSIT tersimpan dengan
// permintaan baru yang memakai reference_id sama. Replay identik = sukses
// idempoten tanpa kredit ulang; payload berbeda = konflik.
func depositReplayMatches(tx *domain.WalletTransaction, wallet *domain.Wallet, amount int64) bool {
	return tx.Type == domain.TypeDeposit && tx.Amount == amount && wallet != nil && tx.WalletID == wallet.ID
}

// depositReplay memeriksa apakah reference_id sudah pernah dicatat. Hasil
// (true, nil) berarti replay identik, (false, nil) belum pernah, dan error
// konflik atau database dikembalikan apa adanya.
func (s *walletService) depositReplay(ctx context.Context, userID uuid.UUID, amount int64, referenceID string) (bool, error) {
	// Dompet diresolusi lebih dulu supaya pertanyaan "referensi ini sudah
	// dicatat?" bisa dijawab dengan scope dompet. Tanpa itu, baris milik dompet
	// lain pada referensi yang sama dibaca seolah-olah riwayat pengguna ini.
	wallet, err := s.repo.GetByUserID(ctx, userID)
	if err != nil {
		return false, fmt.Errorf("check deposit wallet: %w", err)
	}
	if wallet == nil {
		// Dompet belum ada: belum ada pula deposit tercatat untuknya.
		return false, nil
	}

	existing, err := s.repo.GetTransactionByReferenceIDScoped(ctx, wallet.ID, referenceID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && existing == nil) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check existing deposit: %w", err)
	}

	if !depositReplayMatches(existing, wallet, amount) {
		return false, domain.ErrDepositReferenceConflict
	}
	return true, nil
}
func (s *walletService) Deposit(ctx context.Context, userID uuid.UUID, amount int64, referenceID string) error {
	referenceID = strings.TrimSpace(referenceID)
	if referenceID == "" {
		return errors.New("deposit reference_id is required")
	}

	// SECURITY 2026 — Amount Guard: Tolak deposit nol/negatif
	if amount <= 0 {
		return errors.New("deposit amount must be greater than zero")
	}

	// SECURITY 2026 — Idempotency Guard: webhook gateway yang retry tidak boleh
	// mengkredit saldo dua kali. Replay identik sukses tanpa efek samping.
	replay, err := s.depositReplay(ctx, userID, amount, referenceID)
	if err != nil {
		return err
	}
	if replay {
		slog.Info("deposit_replayed", "user_id", userID, "reference_id", referenceID, "amount", amount)
		return nil
	}

	netAmount := amount
	adminFee := int64(0)

	// SECURITY 2026: Atomic Check-and-Deduct (Optimistic Locking) via WithTx
	err = s.repo.WithTx(ctx, func(txCtx context.Context) error {
		wallet, err := s.GetBalance(txCtx, userID)
		if err != nil {
			return err
		}

		// Update Balance
		err = s.repo.UpdateBalance(txCtx, wallet.ID, netAmount, wallet.Version)
		if err != nil {
			return err
		}

		// Create Transaction Log
		walletTx := &domain.WalletTransaction{
			WalletID:    wallet.ID,
			Type:        domain.TypeDeposit,
			Amount:      netAmount,
			Fee:         adminFee,
			Status:      domain.StatusCompleted,
			ReferenceID: referenceID,
			Metadata:    map[string]any{"source": "direct_deposit", "original_amount": amount},
		}
		if err = s.repo.CreateTransaction(txCtx, walletTx); err != nil {
			slog.ErrorContext(txCtx, "deposit_log_failed_after_balance_update — reconciliation required",
				"user_id", userID, "reference_id", referenceID, "amount", netAmount, "error", err)
			return err
		}

		// FIN-003 & FIN-005: Create Ledger Journal
		journal := &domain.LedgerJournal{
			JournalType:    "wallet_topup",
			ReferenceType:  "wallet_transaction",
			ReferenceID:    referenceID,
			IdempotencyKey: fmt.Sprintf("LEDGER-DEP-%s", referenceID),
			Reason:         "Customer wallet topup via payment gateway",
			Metadata:       map[string]any{"user_id": userID.String(), "wallet_id": wallet.ID.String()},
			CreatedBy:      "system",
			ActorRole:      "system",
		}
		entries := []domain.LedgerEntry{
			{AccountName: "cash_main", DebitIDR: netAmount, CreditIDR: 0},
			{AccountName: "customer_wallet_liability", DebitIDR: 0, CreditIDR: netAmount},
		}
		if err = s.ledgerRepo.CreateJournalWithEntries(txCtx, journal, entries); err != nil {
			return fmt.Errorf("failed to write ledger for deposit: %w", err)
		}

		return nil
	})

	if err != nil {
		// Balapan paralel: request lain sudah mencatat reference_id yang sama dan
		// tx ini kalah di unique index. Replay identik tetap sukses; payload beda
		// menjadi konflik, bukan error 500.
		if isUniqueViolation(err) {
			replay, checkErr := s.depositReplay(ctx, userID, amount, referenceID)
			if checkErr != nil {
				return checkErr
			}
			if replay {
				slog.Info("deposit_replay_after_conflict", "user_id", userID, "reference_id", referenceID)
				return nil
			}
		}
		return err
	}

	slog.Info("deposit_completed", "user_id", userID, "reference_id", referenceID, "amount", netAmount)
	return nil
}
