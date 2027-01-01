package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"tembus/payment-service/internal/domain"
)

var errDuplicateWalletWebhook = errors.New("duplicate wallet webhook event")

// HandleTopUpWebhook processes a top-up callback from a provider after its
// signature was verified. The provider event id, status transition, balance
// credit and ledger journal share one transaction: a repeated event id is a
// no-op, and only the PENDING -> COMPLETED transition can credit the wallet.
func (s *walletService) HandleTopUpWebhook(ctx context.Context, event domain.WalletWebhookEvent) error {
	providerName := strings.ToLower(strings.TrimSpace(event.Provider))
	if providerName == "" {
		return errors.New("wallet webhook provider is required")
	}
	referenceID := strings.TrimSpace(event.ReferenceID)
	if referenceID == "" {
		return errors.New("wallet webhook reference_id is required")
	}
	if s.flagReader != nil {
		flag, err := s.flagReader.GetFlag(ctx, "payment_provider_"+providerName)
		if err == nil && !flag.IsEnabled {
			return fmt.Errorf("payment gateway is currently disabled by feature flag")
		}
	}
	targetStatus, err := walletWebhookTargetStatus(event.RawStatus)
	if err != nil {
		return err
	}
	event.Provider = providerName
	event.ReferenceID = referenceID
	event.Currency = strings.ToUpper(strings.TrimSpace(event.Currency))
	event.EventID = strings.TrimSpace(event.EventID)
	if event.EventID == "" {
		event.EventID = fmt.Sprintf("%s:%s:%s", providerName, referenceID, strings.ToUpper(strings.TrimSpace(event.RawStatus)))
	}

	tx, err := s.resolveWebhookTransaction(ctx, referenceID)
	if err != nil {
		if rejection := walletRejectionForLookup(err); rejection != nil {
			return s.acknowledgeWalletRejection(ctx, event, nil, rejection, targetStatus)
		}
		return err
	}
	if tx.Type != domain.TypeDeposit {
		rejection := newWalletWebhookRejection("WALLET_TOPUP_NOT_DEPOSIT", "transaction is not a deposit")
		return s.acknowledgeWalletRejection(ctx, event, tx, rejection, targetStatus)
	}
	if rejection := validateTopUpWebhookPayload(providerName, tx, event); rejection != nil {
		return s.acknowledgeWalletRejection(ctx, event, tx, rejection, targetStatus)
	}

	var (
		completed        bool
		movedTerminal    bool
		ignoredConflict  bool
		conflictRecorded bool
		currentStatus    string
	)
	err = s.repo.WithTx(ctx, func(txCtx context.Context) error {
		inserted, err := s.repo.RecordWebhookEvent(txCtx, event)
		if err != nil {
			return fmt.Errorf("record wallet webhook event: %w", err)
		}
		if !inserted {
			return errDuplicateWalletWebhook
		}

		moved, err := s.repo.TransitionTransactionStatus(txCtx, referenceID, domain.StatusPending, targetStatus)
		if err != nil {
			return fmt.Errorf("transition wallet transaction: %w", err)
		}
		if !moved {
			ignoredConflict = true
			currentStatus = walletTransactionStatus(txCtx, s.repo, referenceID)
			if currentStatus != "unknown" && currentStatus != string(targetStatus) &&
				(targetStatus == domain.StatusCompleted || currentStatus == string(domain.StatusCompleted)) {
				if err := s.recordWalletLateConflict(txCtx, event, tx, currentStatus, targetStatus); err != nil {
					return fmt.Errorf("record wallet webhook status conflict: %w", err)
				}
				conflictRecorded = true
			}
			return nil
		}
		if targetStatus != domain.StatusCompleted {
			movedTerminal = true
			return nil
		}

		wallet, err := s.repo.GetByID(txCtx, tx.WalletID)
		if err != nil {
			return err
		}
		if event.Currency != "" && wallet.Currency != "" && !strings.EqualFold(event.Currency, wallet.Currency) {
			return fmt.Errorf("wallet webhook currency %s does not match wallet currency %s", event.Currency, wallet.Currency)
		}
		if err := s.repo.UpdateBalance(txCtx, wallet.ID, tx.Amount, wallet.Version); err != nil {
			return err
		}
		journal := &domain.LedgerJournal{
			JournalType:    "wallet_topup",
			ReferenceType:  "wallet_transaction",
			ReferenceID:    referenceID,
			IdempotencyKey: fmt.Sprintf("LEDGER-DEP-%s", referenceID),
			Reason:         "Customer wallet topup via payment gateway",
			Metadata:       map[string]any{"user_id": wallet.UserID.String(), "wallet_id": wallet.ID.String()},
			CreatedBy:      "system",
			ActorRole:      "system",
		}
		totalPaid := tx.Amount + tx.Fee
		entries := []domain.LedgerEntry{
			{AccountName: "cash_main", DebitIDR: totalPaid, CreditIDR: 0},
			{AccountName: "customer_wallet_liability", DebitIDR: 0, CreditIDR: tx.Amount},
		}
		if tx.Fee > 0 {
			entries = append(entries, domain.LedgerEntry{AccountName: "platform_fee_revenue", DebitIDR: 0, CreditIDR: tx.Fee})
		}
		if err := s.ledgerRepo.CreateJournalWithEntries(txCtx, journal, entries); err != nil {
			return fmt.Errorf("failed to write ledger for topup webhook: %w", err)
		}
		completed = true
		return nil
	})

	if errors.Is(err, errDuplicateWalletWebhook) {
		slog.InfoContext(ctx, "wallet_webhook_duplicate", "provider", providerName, "reference_id", referenceID, "event_id", event.EventID)
		return nil
	}
	if err != nil {
		return err
	}
	if ignoredConflict {
		if targetStatus == domain.StatusCompleted && currentStatus != string(domain.StatusCompleted) {
			slog.WarnContext(ctx, "wallet_topup_late_webhook_ignored", "provider", providerName, "reference_id", referenceID, "event_id", event.EventID, "current_status", currentStatus, "exception_recorded", conflictRecorded)
		} else {
			slog.InfoContext(ctx, "wallet_webhook_already_terminal", "provider", providerName, "reference_id", referenceID, "event_id", event.EventID, "current_status", currentStatus, "exception_recorded", conflictRecorded)
		}
		return nil
	}
	if completed {
		slog.InfoContext(ctx, "wallet_topup_completed", "provider", providerName, "wallet_id", tx.WalletID, "reference_id", referenceID, "event_id", event.EventID, "amount", tx.Amount)
		return nil
	}
	if movedTerminal {
		slog.InfoContext(ctx, "wallet_topup_status_updated", "provider", providerName, "reference_id", referenceID, "event_id", event.EventID, "status", targetStatus)
	}
	return nil
}

func walletWebhookTargetStatus(raw string) (domain.TransactionStatus, error) {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "PAID", "SUCCESS", "SETTLEMENT":
		return domain.StatusCompleted, nil
	case "FAILED", "FAILURE":
		return domain.StatusFailed, nil
	case "EXPIRED":
		return domain.StatusExpired, nil
	default:
		return "", fmt.Errorf("unsupported wallet webhook status %q", raw)
	}
}

func walletTransactionStatus(ctx context.Context, repo domain.WalletRepository, referenceID string) string {
	rows, err := repo.GetTransactionsByReferenceID(ctx, referenceID)
	if err != nil || len(rows) != 1 {
		return "unknown"
	}
	return string(rows[0].Status)
}
