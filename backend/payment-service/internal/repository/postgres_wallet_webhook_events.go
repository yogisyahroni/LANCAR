package repository

import (
	"context"
	"strings"

	"tembus/payment-service/internal/domain"
)

// RecordWebhookEvent inserts the provider event id once per provider. A
// conflict returns false so the caller can acknowledge a duplicate without
// moving money again.
func (r *postgresWalletRepository) RecordWebhookEvent(ctx context.Context, event domain.WalletWebhookEvent) (bool, error) {
	currency := strings.ToUpper(strings.TrimSpace(event.Currency))
	if currency == "" {
		currency = "IDR"
	}
	res, err := r.execContext(ctx, `
		INSERT INTO wallet_webhook_events (provider, event_id, reference_id, raw_status, amount, currency)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (provider, event_id) DO NOTHING`,
		strings.ToLower(strings.TrimSpace(event.Provider)),
		strings.TrimSpace(event.EventID),
		strings.TrimSpace(event.ReferenceID),
		strings.ToUpper(strings.TrimSpace(event.RawStatus)),
		event.Amount,
		currency,
	)
	if err != nil {
		return false, err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

// TransitionTransactionStatus moves a transaction only from the expected
// status. PostgreSQL row locking makes this the credit-once gate when two
// authentic callbacks for the same reference arrive concurrently.
func (r *postgresWalletRepository) TransitionTransactionStatus(ctx context.Context, referenceID string, from, to domain.TransactionStatus) (bool, error) {
	res, err := r.execContext(ctx, `
		UPDATE customer_wallet_transactions
		SET status = $1, updated_at = NOW()
		WHERE reference_id = $2 AND status = $3`,
		string(to), referenceID, string(from),
	)
	if err != nil {
		return false, err
	}
	if rows, _ := res.RowsAffected(); rows > 0 {
		return true, nil
	}
	res, err = r.execContext(ctx, `
		UPDATE courier_wallet_transactions
		SET status = $1, updated_at = NOW()
		WHERE reference_id = $2 AND status = $3`,
		string(to), referenceID, string(from),
	)
	if err != nil {
		return false, err
	}
	if rows, _ := res.RowsAffected(); rows > 0 {
		return true, nil
	}
	return false, nil
}
