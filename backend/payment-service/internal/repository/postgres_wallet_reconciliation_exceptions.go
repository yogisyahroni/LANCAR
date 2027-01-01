package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"tembus/payment-service/internal/domain"
)

// RecordWalletReconciliationException persists a wallet callback anomaly in
// the shared payment reconciliation queue. When called with a transaction-bound
// context it participates in that transaction, so a late-success exception and
// the webhook event commit or roll back together.
func (r *postgresWalletRepository) RecordWalletReconciliationException(ctx context.Context, exception domain.WalletReconciliationException) error {
	metadata := []byte(`{}`)
	if len(exception.Metadata) > 0 {
		encoded, err := json.Marshal(exception.Metadata)
		if err != nil {
			return fmt.Errorf("encode wallet exception metadata: %w", err)
		}
		metadata = encoded
	}
	input := reconciliationExceptionInput{
		provider:          exception.Provider,
		providerReference: exception.ProviderReference,
		exceptionType:     exception.ExceptionType,
		expectedState:     exception.ExpectedState,
		actualState:       exception.ActualState,
		expectedAmount:    exception.ExpectedAmount,
		actualAmount:      exception.ActualAmount,
		currency:          exception.Currency,
		metadata:          metadata,
	}
	if tx, ok := ctx.Value(txKey{}).(*sql.Tx); ok {
		return recordReconciliationException(ctx, tx, input)
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin wallet exception: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := recordReconciliationException(ctx, tx, input); err != nil {
		return err
	}
	return tx.Commit()
}
