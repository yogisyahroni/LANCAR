package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"tembus/payment-service/internal/domain"
)

// HandleDisbursementCallback handles a verified Xendit disbursement callback.
// The provider event id, guarded PENDING -> terminal transition, refund and
// ledger journal share one transaction, so duplicate deliveries and concurrent
// COMPLETED/FAILED callbacks cannot move money twice.
func (s *walletService) HandleDisbursementCallback(ctx context.Context, referenceID string, status string) error {
	referenceID = strings.TrimSpace(referenceID)
	rawStatus := strings.ToUpper(strings.TrimSpace(status))
	targetStatus, err := disbursementTargetStatus(rawStatus)
	if err != nil {
		return err
	}
	if referenceID == "" {
		return errors.New("disbursement callback reference_id is required")
	}
	if s.flagReader != nil {
		flag, err := s.flagReader.GetFlag(ctx, "payment_provider_xendit")
		if err == nil && !flag.IsEnabled {
			return fmt.Errorf("payment gateway is currently disabled by feature flag")
		}
	}

	event := domain.WalletWebhookEvent{
		Provider:    "xendit",
		EventID:     "xendit:" + referenceID + ":" + rawStatus,
		ReferenceID: referenceID,
		RawStatus:   rawStatus,
		Currency:    "IDR",
	}
	tx, err := s.resolveWebhookTransaction(ctx, referenceID)
	if err != nil {
		if rejection := disbursementRejectionForLookup(err); rejection != nil {
			return s.acknowledgeDisbursementRejection(ctx, event, nil, rejection, targetStatus)
		}
		return err
	}
	if tx.Type != domain.TypeWithdrawal {
		rejection := newWalletWebhookRejection("WALLET_DISBURSEMENT_NOT_WITHDRAWAL", "transaction is not a withdrawal")
		return s.acknowledgeDisbursementRejection(ctx, event, tx, rejection, targetStatus)
	}
	return s.finalizeDisbursement(ctx, tx, event, targetStatus, "xendit_callback")
}

func disbursementTargetStatus(raw string) (domain.TransactionStatus, error) {
	switch raw {
	case "COMPLETED":
		return domain.StatusCompleted, nil
	case "FAILED":
		return domain.StatusFailed, nil
	default:
		return "", fmt.Errorf("unsupported disbursement callback status %q", raw)
	}
}

func disbursementRejectionForLookup(err error) *walletWebhookRejection {
	switch {
	case errors.Is(err, errWebhookReferenceNotFound):
		return &walletWebhookRejection{exceptionType: "WALLET_DISBURSEMENT_REFERENCE_NOT_FOUND", cause: err}
	case errors.Is(err, errWebhookReferenceAmbiguous):
		return &walletWebhookRejection{exceptionType: "WALLET_DISBURSEMENT_AMBIGUOUS_REFERENCE", cause: err}
	default:
		return nil
	}
}

func (s *walletService) acknowledgeDisbursementRejection(ctx context.Context, event domain.WalletWebhookEvent, tx *domain.WalletTransaction, rejection *walletWebhookRejection, target domain.TransactionStatus) error {
	expectedState := ""
	if tx != nil {
		expectedState = string(tx.Status)
	}
	exception := disbursementException(event, tx, rejection.exceptionType, expectedState, string(target), rejection.cause.Error())
	if err := s.repo.RecordWalletReconciliationException(ctx, exception); err != nil {
		return fmt.Errorf("record wallet disbursement exception %s: %w", rejection.exceptionType, err)
	}
	slog.WarnContext(ctx, "wallet_disbursement_callback_exception_recorded",
		"provider", event.Provider, "reference_id", event.ReferenceID, "event_id", event.EventID,
		"exception_type", rejection.exceptionType)
	return nil
}

func disbursementException(event domain.WalletWebhookEvent, tx *domain.WalletTransaction, exceptionType, expectedState, actualState, reason string) domain.WalletReconciliationException {
	exception := domain.WalletReconciliationException{
		Provider:          event.Provider,
		ProviderReference: event.ReferenceID,
		ExceptionType:     exceptionType,
		ExpectedState:     expectedState,
		ActualState:       actualState,
		Currency:          event.Currency,
		Metadata: map[string]any{
			"event_id":   event.EventID,
			"raw_status": strings.ToUpper(strings.TrimSpace(event.RawStatus)),
		},
	}
	if reason != "" {
		exception.Metadata["reason"] = reason
	}
	if event.Amount > 0 {
		amount := event.Amount
		exception.ActualAmount = &amount
		exception.Metadata["provider_amount"] = event.Amount
	}
	if tx != nil {
		expected := tx.Amount + tx.Fee
		exception.ExpectedAmount = &expected
		if expectedState != "" {
			exception.Metadata["transaction_status"] = expectedState
		}
	}
	return exception
}

// finalizeDisbursement is shared by provider callbacks and the auto-disbursement
// goroutine. Only the callback or worker that wins PENDING -> target may refund.
func (s *walletService) finalizeDisbursement(ctx context.Context, tx *domain.WalletTransaction, event domain.WalletWebhookEvent, target domain.TransactionStatus, origin string) error {
	var (
		ignoredConflict  bool
		conflictRecorded bool
		currentStatus    string
		refunded         bool
	)
	err := s.repo.WithTx(ctx, func(txCtx context.Context) error {
		inserted, err := s.repo.RecordWebhookEvent(txCtx, event)
		if err != nil {
			return fmt.Errorf("record wallet webhook event: %w", err)
		}
		if !inserted {
			return errDuplicateWalletWebhook
		}

		moved, err := s.repo.TransitionTransactionStatus(txCtx, event.ReferenceID, domain.StatusPending, target)
		if err != nil {
			return fmt.Errorf("transition wallet disbursement: %w", err)
		}
		if !moved {
			ignoredConflict = true
			rows, err := s.repo.GetTransactionsByReferenceID(txCtx, event.ReferenceID)
			if err != nil {
				return fmt.Errorf("load wallet disbursement status: %w", err)
			}
			if len(rows) != 1 {
				return fmt.Errorf("load wallet disbursement status: expected 1 transaction, got %d", len(rows))
			}
			currentStatus = string(rows[0].Status)
			if currentStatus == string(target) {
				return nil
			}
			exceptionType := "WALLET_DISBURSEMENT_LATE_FAILURE"
			if target == domain.StatusCompleted {
				exceptionType = "WALLET_DISBURSEMENT_LATE_SUCCESS"
			}
			exception := disbursementException(event, tx, exceptionType, currentStatus, string(target), "")
			if err := s.repo.RecordWalletReconciliationException(txCtx, exception); err != nil {
				return fmt.Errorf("record wallet disbursement conflict: %w", err)
			}
			conflictRecorded = true
			return nil
		}
		if target != domain.StatusFailed {
			return nil
		}

		wallet, err := s.repo.GetByID(txCtx, tx.WalletID)
		if err != nil {
			return err
		}
		refundAmount := tx.Amount + tx.Fee
		if err := s.repo.UpdateBalance(txCtx, wallet.ID, refundAmount, wallet.Version); err != nil {
			return err
		}
		journal := &domain.LedgerJournal{
			JournalType:    "wallet_withdrawal_failed",
			ReferenceType:  "wallet_transaction",
			ReferenceID:    event.ReferenceID,
			IdempotencyKey: fmt.Sprintf("LEDGER-WD-FAIL-%s", event.ReferenceID),
			Reason:         "Refund wallet due to failed disbursement",
			Metadata:       map[string]any{"user_id": wallet.UserID.String(), "wallet_id": wallet.ID.String()},
			CreatedBy:      "system",
			ActorRole:      "system",
		}
		liabilityAccount := "customer_wallet_liability"
		if withdrawMetadataString(tx.Metadata, "user_role") == "courier" {
			liabilityAccount = "courier_payable"
		}
		entries := []domain.LedgerEntry{
			{AccountName: "cash_main", DebitIDR: tx.Amount, CreditIDR: 0},
			{AccountName: liabilityAccount, DebitIDR: 0, CreditIDR: tx.Amount},
		}
		if tx.Fee > 0 {
			entries = append(entries,
				domain.LedgerEntry{AccountName: "platform_fee_revenue", DebitIDR: tx.Fee, CreditIDR: 0},
				domain.LedgerEntry{AccountName: liabilityAccount, DebitIDR: 0, CreditIDR: tx.Fee},
			)
		}
		if err := s.ledgerRepo.CreateJournalWithEntries(txCtx, journal, entries); err != nil {
			return fmt.Errorf("failed to write ledger for failed disbursement: %w", err)
		}
		refunded = true
		return nil
	})

	if errors.Is(err, errDuplicateWalletWebhook) {
		slog.InfoContext(ctx, "wallet_disbursement_duplicate", "provider", event.Provider, "reference_id", event.ReferenceID, "event_id", event.EventID, "origin", origin)
		return nil
	}
	if err != nil {
		return err
	}
	if ignoredConflict {
		if conflictRecorded {
			slog.WarnContext(ctx, "wallet_disbursement_callback_conflict", "provider", event.Provider, "reference_id", event.ReferenceID, "event_id", event.EventID, "current_status", currentStatus, "target_status", target, "exception_recorded", true, "origin", origin)
		} else {
			slog.InfoContext(ctx, "wallet_disbursement_already_terminal", "provider", event.Provider, "reference_id", event.ReferenceID, "event_id", event.EventID, "current_status", currentStatus, "origin", origin)
		}
		return nil
	}
	if refunded {
		slog.InfoContext(ctx, "wallet_disbursement_failed_refunded", "wallet_id", tx.WalletID, "reference_id", event.ReferenceID, "refund_amount", tx.Amount+tx.Fee, "origin", origin)
		return nil
	}
	slog.InfoContext(ctx, "wallet_disbursement_completed", "reference_id", event.ReferenceID, "event_id", event.EventID, "origin", origin)
	return nil
}
