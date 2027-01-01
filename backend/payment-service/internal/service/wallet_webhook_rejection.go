package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"tembus/payment-service/internal/domain"
)

// walletWebhookRejection marks an authentic callback that can never succeed on
// retry (bad amount/currency, unknown or ambiguous reference, wrong type). It
// is recorded durably and acknowledged instead of returning 500 forever.
type walletWebhookRejection struct {
	exceptionType string
	cause         error
}

func (e *walletWebhookRejection) Error() string { return e.cause.Error() }
func (e *walletWebhookRejection) Unwrap() error { return e.cause }

func newWalletWebhookRejection(exceptionType, message string) *walletWebhookRejection {
	return &walletWebhookRejection{exceptionType: exceptionType, cause: errors.New(message)}
}

func walletRejectionForLookup(err error) *walletWebhookRejection {
	switch {
	case errors.Is(err, errWebhookReferenceNotFound):
		return &walletWebhookRejection{exceptionType: "WALLET_TOPUP_REFERENCE_NOT_FOUND", cause: err}
	case errors.Is(err, errWebhookReferenceAmbiguous):
		return &walletWebhookRejection{exceptionType: "WALLET_TOPUP_AMBIGUOUS_REFERENCE", cause: err}
	default:
		return nil
	}
}

func (s *walletService) acknowledgeWalletRejection(ctx context.Context, event domain.WalletWebhookEvent, tx *domain.WalletTransaction, rejection *walletWebhookRejection, target domain.TransactionStatus) error {
	exception := walletRejectionException(event, tx, rejection, target)
	if err := s.repo.RecordWalletReconciliationException(ctx, exception); err != nil {
		return fmt.Errorf("record wallet webhook exception %s: %w", rejection.exceptionType, err)
	}
	slog.WarnContext(ctx, "wallet_topup_callback_exception_recorded",
		"provider", event.Provider, "reference_id", event.ReferenceID, "event_id", event.EventID,
		"exception_type", rejection.exceptionType)
	return nil
}

func walletRejectionException(event domain.WalletWebhookEvent, tx *domain.WalletTransaction, rejection *walletWebhookRejection, target domain.TransactionStatus) domain.WalletReconciliationException {
	exception := domain.WalletReconciliationException{
		Provider:          event.Provider,
		ProviderReference: event.ReferenceID,
		ExceptionType:     rejection.exceptionType,
		ActualState:       string(target),
		Currency:          event.Currency,
		Metadata: map[string]any{
			"event_id":   event.EventID,
			"raw_status": strings.ToUpper(strings.TrimSpace(event.RawStatus)),
			"reason":     rejection.cause.Error(),
		},
	}
	if event.Amount > 0 {
		amount := event.Amount
		exception.ActualAmount = &amount
		exception.Metadata["provider_amount"] = event.Amount
	}
	if event.Currency != "" {
		exception.Metadata["provider_currency"] = event.Currency
	}
	if tx != nil {
		exception.ExpectedState = string(tx.Status)
		expected := tx.Amount + tx.Fee
		exception.ExpectedAmount = &expected
		exception.Metadata["transaction_status"] = string(tx.Status)
	}
	return exception
}

func (s *walletService) recordWalletLateConflict(ctx context.Context, event domain.WalletWebhookEvent, tx *domain.WalletTransaction, currentStatus string, target domain.TransactionStatus) error {
	exceptionType := "WALLET_TOPUP_STATUS_CONFLICT"
	if target == domain.StatusCompleted {
		exceptionType = "WALLET_TOPUP_LATE_SUCCESS"
	}
	exception := domain.WalletReconciliationException{
		Provider:          event.Provider,
		ProviderReference: event.ReferenceID,
		ExceptionType:     exceptionType,
		ExpectedState:     currentStatus,
		ActualState:       string(target),
		Currency:          event.Currency,
		Metadata: map[string]any{
			"event_id":        event.EventID,
			"raw_status":      strings.ToUpper(strings.TrimSpace(event.RawStatus)),
			"previous_status": currentStatus,
		},
	}
	expected := tx.Amount + tx.Fee
	exception.ExpectedAmount = &expected
	if event.Amount > 0 {
		amount := event.Amount
		exception.ActualAmount = &amount
		exception.Metadata["provider_amount"] = event.Amount
	}
	return s.repo.RecordWalletReconciliationException(ctx, exception)
}

func validateTopUpWebhookPayload(providerName string, tx *domain.WalletTransaction, event domain.WalletWebhookEvent) *walletWebhookRejection {
	if providerName == "doku" {
		if event.Amount <= 0 {
			return newWalletWebhookRejection("WALLET_TOPUP_MISSING_AMOUNT", "doku wallet webhook amount is required")
		}
		if event.Currency == "" {
			return newWalletWebhookRejection("WALLET_TOPUP_MISSING_CURRENCY", "doku wallet webhook currency is required")
		}
	}
	if event.Currency != "" && event.Currency != "IDR" {
		return newWalletWebhookRejection("WALLET_TOPUP_CURRENCY_MISMATCH", fmt.Sprintf("unsupported wallet webhook currency %s", event.Currency))
	}
	if event.Amount > 0 {
		expected := tx.Amount + tx.Fee
		if event.Amount != expected {
			return newWalletWebhookRejection("WALLET_TOPUP_AMOUNT_MISMATCH", fmt.Sprintf("wallet webhook amount %d does not match transaction total %d", event.Amount, expected))
		}
	}
	return nil
}
