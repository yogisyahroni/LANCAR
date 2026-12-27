package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"tembus/payment-service/internal/domain"

	"github.com/google/uuid"
)

// ProcessTip mentransfer tip dari wallet customer ke wallet courier secara
// atomik: debit customer_wallet_liability → credit courier_payable (100%,
// tanpa fee — tip bukan revenue platform). Idempotent via referenceID:
// kalau transaksi dengan reference yang sama sudah pernah dibuat, tidak
// double-debit. Gagal jika saldo customer < amount (FB-077).
func (s *walletService) ProcessTip(ctx context.Context, customerID uuid.UUID, courierID uuid.UUID, amount int64, referenceID string) error {
	if amount <= 0 {
		return errors.New("tip amount must be greater than zero")
	}
	if referenceID == "" {
		return errors.New("reference_id is required")
	}
	if customerID == courierID {
		return errors.New("customer and courier cannot be the same")
	}

	// Idempotency: kalau sudah pernah diproses dengan reference ini, no-op.
	// Dompet customer diresolusi lebih dulu supaya pertanyaannya ber-scope:
	// referensi yang sama sah tercatat di dompet lain (tip untuk order lain),
	// dan tanpa scope baris dompet lain itu terbaca sebagai replay tip ini.
	custWalletRef, err := s.repo.GetByUserID(ctx, customerID)
	if err != nil {
		return fmt.Errorf("check tip customer wallet: %w", err)
	}
	if custWalletRef != nil {
		existing, lookupErr := s.repo.GetTransactionByReferenceIDScoped(ctx, custWalletRef.ID, referenceID)
		if lookupErr != nil && !errors.Is(lookupErr, sql.ErrNoRows) {
			return fmt.Errorf("failed to check tip idempotency: %w", lookupErr)
		}
		if existing != nil {
			slog.InfoContext(ctx, "Tip already processed, ignoring duplicate",
				"reference_id", referenceID, "amount", existing.Amount)
			return nil
		}
	}

	err = s.repo.WithTx(ctx, func(txCtx context.Context) error {
		custWallet, err := s.GetBalance(txCtx, customerID)
		if err != nil {
			return fmt.Errorf("customer wallet: %w", err)
		}
		courWallet, err := s.GetBalance(txCtx, courierID)
		if err != nil {
			return fmt.Errorf("courier wallet: %w", err)
		}

		if custWallet.Balance < amount {
			return errors.New("insufficient customer balance for tip")
		}

		// Debit customer wallet
		if err = s.repo.UpdateBalance(txCtx, custWallet.ID, -amount, custWallet.Version); err != nil {
			return fmt.Errorf("debit customer wallet: %w", err)
		}
		// Credit courier wallet (100% tip, tanpa fee)
		if err = s.repo.UpdateBalance(txCtx, courWallet.ID, amount, courWallet.Version); err != nil {
			return fmt.Errorf("credit courier wallet: %w", err)
		}

		// Transaction logs di kedua wallet (audit trail dua arah)
		custTx := &domain.WalletTransaction{
			WalletID:    custWallet.ID,
			Type:        domain.TypeTip,
			Amount:      amount,
			Fee:         0,
			Status:      domain.StatusCompleted,
			ReferenceID: referenceID,
			Metadata:    map[string]any{"source": "driver_tip", "to": courierID.String()},
		}
		courTx := &domain.WalletTransaction{
			WalletID:    courWallet.ID,
			Type:        domain.TypeTip,
			Amount:      amount,
			Fee:         0,
			Status:      domain.StatusCompleted,
			ReferenceID: referenceID,
			Metadata:    map[string]any{"source": "driver_tip", "from": customerID.String()},
		}
		if err = s.repo.CreateTransaction(txCtx, custTx); err != nil {
			return fmt.Errorf("log customer tip transaction: %w", err)
		}
		if err = s.repo.CreateTransaction(txCtx, courTx); err != nil {
			return fmt.Errorf("log courier tip transaction: %w", err)
		}

		// Ledger: customer_wallet_liability debit → courier_payable credit
		journal := &domain.LedgerJournal{
			JournalType:    "transfer",
			ReferenceType:  "driver_tip",
			ReferenceID:    referenceID,
			IdempotencyKey: fmt.Sprintf("LEDGER-TIP-%s", referenceID),
			Reason:         "Driver tip from customer to courier",
			CreatedBy:      "system",
			ActorRole:      "system",
		}
		entries := []domain.LedgerEntry{
			{AccountName: "customer_wallet_liability", DebitIDR: amount, CreditIDR: 0},
			{AccountName: "courier_payable", DebitIDR: 0, CreditIDR: amount},
		}
		if err = s.ledgerRepo.CreateJournalWithEntries(txCtx, journal, entries); err != nil {
			return fmt.Errorf("write ledger for tip: %w", err)
		}

		return nil
	})
	return err
}

// RefundTip membalik ProcessTip saat order dibatalkan: debit wallet courier
// → credit wallet customer (100%, tanpa fee). Idempotent via referenceID:
// pakai reference BEDA dari tip original (mis. "wallet-tip-refund-{order_id}")
// supaya tidak ketuker dengan idempotency tip. Gagal jika saldo courier
// < amount (kurir sudah menarik dana) — error di-propagate, status tip di
// order-service tetap 'paid' sehingga bisa diretry (FB-083).
func (s *walletService) RefundTip(ctx context.Context, customerID uuid.UUID, courierID uuid.UUID, amount int64, referenceID string) error {
	if amount <= 0 {
		return errors.New("tip refund amount must be greater than zero")
	}
	if referenceID == "" {
		return errors.New("reference_id is required")
	}
	if customerID == courierID {
		return errors.New("customer and courier cannot be the same")
	}

	// Idempotency: kalau refund dengan reference ini sudah pernah diproses, no-op.
	// Scoped ke dompet customer, dompet yang menerima kembali dana tip ini.
	custWalletRef, err := s.repo.GetByUserID(ctx, customerID)
	if err != nil {
		return fmt.Errorf("check tip refund customer wallet: %w", err)
	}
	if custWalletRef != nil {
		existing, lookupErr := s.repo.GetTransactionByReferenceIDScoped(ctx, custWalletRef.ID, referenceID)
		if lookupErr != nil && !errors.Is(lookupErr, sql.ErrNoRows) {
			return fmt.Errorf("failed to check tip refund idempotency: %w", lookupErr)
		}
		if existing != nil {
			slog.InfoContext(ctx, "Tip refund already processed, ignoring duplicate",
				"reference_id", referenceID, "amount", existing.Amount)
			return nil
		}
	}

	err = s.repo.WithTx(ctx, func(txCtx context.Context) error {
		custWallet, err := s.GetBalance(txCtx, customerID)
		if err != nil {
			return fmt.Errorf("customer wallet: %w", err)
		}
		courWallet, err := s.GetBalance(txCtx, courierID)
		if err != nil {
			return fmt.Errorf("courier wallet: %w", err)
		}

		if courWallet.Balance < amount {
			return errors.New("insufficient courier balance for tip refund (courier sudah menarik dana tip?)")
		}

		// Debit courier wallet (balik dari tip)
		if err = s.repo.UpdateBalance(txCtx, courWallet.ID, -amount, courWallet.Version); err != nil {
			return fmt.Errorf("debit courier wallet: %w", err)
		}
		// Credit customer wallet (100% tip dikembalikan, tanpa fee)
		if err = s.repo.UpdateBalance(txCtx, custWallet.ID, amount, custWallet.Version); err != nil {
			return fmt.Errorf("credit customer wallet: %w", err)
		}

		// Transaction logs di kedua wallet (audit trail dua arah)
		courTx := &domain.WalletTransaction{
			WalletID:    courWallet.ID,
			Type:        domain.TypeTipRefund,
			Amount:      amount,
			Fee:         0,
			Status:      domain.StatusCompleted,
			ReferenceID: referenceID,
			Metadata:    map[string]any{"source": "driver_tip_refund", "to": customerID.String()},
		}
		custTx := &domain.WalletTransaction{
			WalletID:    custWallet.ID,
			Type:        domain.TypeTipRefund,
			Amount:      amount,
			Fee:         0,
			Status:      domain.StatusCompleted,
			ReferenceID: referenceID,
			Metadata:    map[string]any{"source": "driver_tip_refund", "from": courierID.String()},
		}
		if err = s.repo.CreateTransaction(txCtx, courTx); err != nil {
			return fmt.Errorf("log courier tip refund transaction: %w", err)
		}
		if err = s.repo.CreateTransaction(txCtx, custTx); err != nil {
			return fmt.Errorf("log customer tip refund transaction: %w", err)
		}

		// Ledger: courier_payable debit → customer_wallet_liability credit
		journal := &domain.LedgerJournal{
			JournalType:    "transfer",
			ReferenceType:  "driver_tip_refund",
			ReferenceID:    referenceID,
			IdempotencyKey: fmt.Sprintf("LEDGER-TIP-REFUND-%s", referenceID),
			Reason:         "Driver tip refund from courier to customer (order cancelled)",
			CreatedBy:      "system",
			ActorRole:      "system",
		}
		entries := []domain.LedgerEntry{
			{AccountName: "courier_payable", DebitIDR: amount, CreditIDR: 0},
			{AccountName: "customer_wallet_liability", DebitIDR: 0, CreditIDR: amount},
		}
		if err = s.ledgerRepo.CreateJournalWithEntries(txCtx, journal, entries); err != nil {
			return fmt.Errorf("write ledger for tip refund: %w", err)
		}

		return nil
	})
	return err
}
