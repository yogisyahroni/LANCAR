package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"tembus/payment-service/internal/domain"

	"github.com/google/uuid"
)

// isUATTestAccount keeps seeded test credit spendable for orders while making
// the same credit explicitly non-withdrawable. The allowlist is persisted in
// the database, not inferred from an email prefix, so ordinary accounts cannot
// accidentally enter this path.
func (s *walletService) isUATTestAccount(ctx context.Context, userID uuid.UUID) bool {
	if s.db == nil {
		return false
	}
	var blocked bool
	err := s.db.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM uat_test_accounts
			WHERE user_id = $1
			  AND account_type = 'customer'
			  AND wallet_credit_idr > 0
			  AND allow_withdrawal = FALSE
			  AND (wallet_credit_expires_at IS NULL OR wallet_credit_expires_at > NOW())
		)`, userID).Scan(&blocked)
	return err == nil && blocked
}

func (s *walletService) ProcessPayment(ctx context.Context, userID uuid.UUID, amount int64, orderID string) error {
	// SECURITY 2026 — Amount Guard
	if amount <= 0 {
		return errors.New("payment amount must be greater than zero")
	}

	// Idempotency is not optional on a money path. The previous guard only ran
	// when orderID was non-empty AND asked IsRefundProcessed, which searches for
	// REFUND rows — a second ProcessPayment for the same order found no refund
	// and debited the wallet again. An empty orderID skipped the check entirely.
	// The replay question must be scoped to the payer's wallet and look for this
	// transaction, following DeductFromHold/Deposit.
	orderID = strings.TrimSpace(orderID)
	if orderID == "" {
		return ErrMoneyReferenceRequired
	}

	walletRef, err := s.repo.GetByUserID(ctx, userID)
	if err != nil {
		return fmt.Errorf("check payment wallet: %w", err)
	}
	if walletRef != nil {
		existing, lookupErr := s.repo.GetTransactionByReferenceIDScoped(ctx, walletRef.ID, orderID)
		if lookupErr != nil && !errors.Is(lookupErr, sql.ErrNoRows) {
			return fmt.Errorf("check payment idempotency: %w", lookupErr)
		}
		if existing != nil {
			slog.Warn("process_payment_idempotent_skip — already processed", "order_id", orderID)
			return nil
		}
	}

	err = s.repo.WithTx(ctx, func(txCtx context.Context) error {
		wallet, err := s.GetBalance(txCtx, userID)
		if err != nil {
			return err
		}

		if wallet.Balance < amount {
			return errors.New("insufficient wallet balance")
		}

		// Update Balance
		err = s.repo.UpdateBalance(txCtx, wallet.ID, -amount, wallet.Version)
		if err != nil {
			return err
		}

		// Create Transaction Log
		walletTx := &domain.WalletTransaction{
			WalletID:    wallet.ID,
			Type:        domain.TypePayment,
			Amount:      amount,
			Fee:         0,
			Status:      domain.StatusCompleted,
			ReferenceID: orderID,
		}
		if err = s.repo.CreateTransaction(txCtx, walletTx); err != nil {
			return err
		}

		// FIN-003 & FIN-005: Create Ledger Journal for Wallet Payment
		journal := &domain.LedgerJournal{
			JournalType:    "payment",
			ReferenceType:  "order",
			ReferenceID:    orderID,
			IdempotencyKey: fmt.Sprintf("LEDGER-PAY-%s-%s", orderID, wallet.ID.String()),
			Reason:         "Order payment via wallet",
			Metadata:       map[string]any{"user_id": userID.String(), "wallet_id": wallet.ID.String()},
			CreatedBy:      userID.String(),
			ActorRole:      "customer",
		}
		entries := []domain.LedgerEntry{
			{AccountName: "customer_wallet_liability", DebitIDR: amount, CreditIDR: 0},
			{AccountName: "unearned_revenue", DebitIDR: 0, CreditIDR: amount},
		}
		if err = s.ledgerRepo.CreateJournalWithEntries(txCtx, journal, entries); err != nil {
			return fmt.Errorf("failed to write ledger for wallet payment: %w", err)
		}

		return nil
	})

	// Losing a concurrent race on the ledger idempotency key means the winner
	// already debited this order. Report idempotent success instead of a raw
	// unique violation, matching Deposit and the SOS paths.
	if err != nil && isUniqueViolation(err) && walletRef != nil {
		existing, lookupErr := s.repo.GetTransactionByReferenceIDScoped(ctx, walletRef.ID, orderID)
		if lookupErr == nil && existing != nil {
			slog.Info("process_payment_replay_after_conflict", "order_id", orderID)
			return nil
		}
	}

	return err
}

func (s *walletService) Refund(ctx context.Context, userID uuid.UUID, amount int64, orderID string) error {
	// Idempotency is not optional on a money path. Before this guard, an empty
	// orderID skipped the replay check entirely and the refund still credited the
	// wallet, so a retried webhook or a double submit moved money twice.
	orderID = strings.TrimSpace(orderID)
	if orderID == "" {
		return ErrMoneyReferenceRequired
	}

	// Amount guard. Deposit (:289) and DeductFromHold (:1072) already refuse a
	// non-positive amount; Refund did not, so a zero or negative refund reached
	// the balance update. A negative amount on a credit path silently debits.
	if amount <= 0 {
		return errors.New("refund amount must be greater than zero")
	}

	// Scope the replay check to the recipient wallet. The old IsRefundProcessed
	// looked at both wallet tables via the replica, so a row owned by another
	// wallet (or a stale replica) could answer for this user.
	walletRef, err := s.repo.GetByUserID(ctx, userID)
	if err != nil {
		return fmt.Errorf("check refund wallet: %w", err)
	}
	if walletRef != nil {
		existing, lookupErr := s.repo.GetTransactionByReferenceIDScoped(ctx, walletRef.ID, orderID)
		if lookupErr != nil && !errors.Is(lookupErr, sql.ErrNoRows) {
			return fmt.Errorf("failed to check refund idempotency: %w", lookupErr)
		}
		if existing != nil {
			return nil // Idempotent success: refund already credited
		}
	}

	err = s.repo.WithTx(ctx, func(txCtx context.Context) error {
		wallet, err := s.GetBalance(txCtx, userID)
		if err != nil {
			return err
		}

		// Update Balance
		err = s.repo.UpdateBalance(txCtx, wallet.ID, amount, wallet.Version)
		if err != nil {
			return err
		}

		// Create Transaction Log
		walletTx := &domain.WalletTransaction{
			WalletID:    wallet.ID,
			Type:        domain.TypeRefund,
			Amount:      amount,
			Fee:         0,
			Status:      domain.StatusCompleted,
			ReferenceID: orderID,
			Metadata:    map[string]any{"source": "order_cancellation", "order_id": orderID},
		}
		if err = s.repo.CreateTransaction(txCtx, walletTx); err != nil {
			return err
		}

		// FIN-003 & FIN-005: Create Ledger Journal for Refund to Wallet
		journal := &domain.LedgerJournal{
			JournalType:    "refund",
			ReferenceType:  "order",
			ReferenceID:    orderID,
			IdempotencyKey: fmt.Sprintf("LEDGER-REFUND-%s", orderID),
			Reason:         "Order cancellation refund to wallet",
			Metadata:       map[string]any{"user_id": userID.String(), "wallet_id": wallet.ID.String()},
			CreatedBy:      "system",
			ActorRole:      "system",
		}
		// Assuming refund from unearned_revenue for now
		entries := []domain.LedgerEntry{
			{AccountName: "unearned_revenue", DebitIDR: amount, CreditIDR: 0},
			{AccountName: "customer_wallet_liability", DebitIDR: 0, CreditIDR: amount},
		}
		if err = s.ledgerRepo.CreateJournalWithEntries(txCtx, journal, entries); err != nil {
			return fmt.Errorf("failed to write ledger for refund: %w", err)
		}

		return nil
	})

	// Concurrent refund with the same order reference: the loser hit the unique
	// ledger key after the winner credited. Treat an identical replay as success.
	if err != nil && isUniqueViolation(err) && walletRef != nil {
		existing, lookupErr := s.repo.GetTransactionByReferenceIDScoped(ctx, walletRef.ID, orderID)
		if lookupErr == nil && existing != nil {
			slog.Info("refund_replay_after_conflict", "order_id", orderID)
			return nil
		}
	}

	return err
}
