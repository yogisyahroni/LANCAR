package service

import (
	"context"
	"errors"
	"testing"

	"tembus/payment-service/internal/domain"
	"tembus/payment-service/internal/featureflags"
)

func newDisbursementTestRepo(amount, fee, balance int64) (*webhookTestRepo, *domain.WalletTransaction) {
	repo, tx := newWebhookTestRepo(amount, fee)
	tx.Type = domain.TypeWithdrawal
	tx.ReferenceID = "WD-ref-1"
	repo.txs = map[string]*domain.WalletTransaction{tx.ReferenceID: tx}
	repo.wallets[tx.WalletID].Balance = balance
	return repo, tx
}

func TestDisbursementWebhookCompletedThenLateFailureIsException(t *testing.T) {
	repo, tx := newDisbursementTestRepo(40_000, 2_500, 100_000)
	ledger := &webhookTestLedger{}
	svc := NewWalletService(repo, ledger, nil, nil, nil)
	ctx := context.Background()

	if err := svc.HandleDisbursementCallback(ctx, tx.ReferenceID, "COMPLETED"); err != nil {
		t.Fatalf("completed callback: %v", err)
	}
	if tx.Status != domain.StatusCompleted || repo.wallets[tx.WalletID].Balance != 100_000 || len(ledger.journals) != 0 || len(repo.events) != 1 {
		t.Fatalf("after completed: status=%s balance=%d journals=%d events=%d", tx.Status, repo.wallets[tx.WalletID].Balance, len(ledger.journals), len(repo.events))
	}
	if err := svc.HandleDisbursementCallback(ctx, tx.ReferenceID, "COMPLETED"); err != nil {
		t.Fatalf("duplicate completed callback must be a no-op: %v", err)
	}
	if len(repo.events) != 1 || len(repo.exceptions) != 0 || len(ledger.journals) != 0 {
		t.Fatalf("duplicate event changed state: events=%d exceptions=%d journals=%d", len(repo.events), len(repo.exceptions), len(ledger.journals))
	}

	if err := svc.HandleDisbursementCallback(ctx, tx.ReferenceID, "FAILED"); err != nil {
		t.Fatalf("late failure must be acknowledged after durable exception: %v", err)
	}
	if tx.Status != domain.StatusCompleted || repo.wallets[tx.WalletID].Balance != 100_000 || len(ledger.journals) != 0 || len(repo.events) != 2 {
		t.Fatalf("late failure moved money: status=%s balance=%d journals=%d events=%d", tx.Status, repo.wallets[tx.WalletID].Balance, len(ledger.journals), len(repo.events))
	}
	if len(repo.exceptions) != 1 {
		t.Fatalf("late failure exceptions=%+v, want one", repo.exceptions)
	}
	ex := repo.exceptions[0]
	if ex.ExceptionType != "WALLET_DISBURSEMENT_LATE_FAILURE" || ex.ExpectedState != "COMPLETED" || ex.ActualState != "FAILED" ||
		ex.ExpectedAmount == nil || *ex.ExpectedAmount != 42_500 {
		t.Fatalf("late failure exception=%+v", ex)
	}
}

func TestDisbursementWebhookFailedRefundsAndJournalsExactlyOnce(t *testing.T) {
	repo, tx := newDisbursementTestRepo(40_000, 2_500, 100_000)
	ledger := &webhookTestLedger{}
	svc := NewWalletService(repo, ledger, nil, nil, nil)
	ctx := context.Background()

	if err := svc.HandleDisbursementCallback(ctx, tx.ReferenceID, "FAILED"); err != nil {
		t.Fatalf("failed callback: %v", err)
	}
	balance := repo.wallets[tx.WalletID].Balance
	if tx.Status != domain.StatusFailed || balance != 142_500 || repo.credits != 1 || len(ledger.journals) != 1 || len(repo.events) != 1 {
		t.Fatalf("after failed: status=%s balance=%d credits=%d journals=%d events=%d", tx.Status, balance, repo.credits, len(ledger.journals), len(repo.events))
	}
	journal := ledger.journals[0]
	if journal.IdempotencyKey != "LEDGER-WD-FAIL-"+tx.ReferenceID || journal.JournalType != "wallet_withdrawal_failed" {
		t.Fatalf("refund journal=%+v", journal)
	}
	net := map[string]int64{}
	var debit, credit int64
	for _, entry := range ledger.entries[0] {
		debit += entry.DebitIDR
		credit += entry.CreditIDR
		net[entry.AccountName] += entry.DebitIDR - entry.CreditIDR
	}
	if debit != 42_500 || credit != 42_500 || net["cash_main"] != 40_000 || net["platform_fee_revenue"] != 2_500 || net["customer_wallet_liability"] != -42_500 {
		t.Fatalf("refund ledger unbalanced: debit=%d credit=%d net=%v", debit, credit, net)
	}

	if err := svc.HandleDisbursementCallback(ctx, tx.ReferenceID, "FAILED"); err != nil {
		t.Fatalf("duplicate failed callback: %v", err)
	}
	if repo.wallets[tx.WalletID].Balance != 142_500 || repo.credits != 1 || len(ledger.journals) != 1 || len(repo.events) != 1 {
		t.Fatalf("duplicate failed callback refunded again: balance=%d credits=%d journals=%d events=%d", repo.wallets[tx.WalletID].Balance, repo.credits, len(ledger.journals), len(repo.events))
	}

	if err := svc.HandleDisbursementCallback(ctx, tx.ReferenceID, "COMPLETED"); err != nil {
		t.Fatalf("late completed must be acknowledged after durable exception: %v", err)
	}
	if tx.Status != domain.StatusFailed || repo.wallets[tx.WalletID].Balance != 142_500 || repo.credits != 1 || len(ledger.journals) != 1 || len(repo.events) != 2 {
		t.Fatalf("late completed mutated failed transaction: status=%s balance=%d credits=%d journals=%d events=%d", tx.Status, repo.wallets[tx.WalletID].Balance, repo.credits, len(ledger.journals), len(repo.events))
	}
	if len(repo.exceptions) != 1 || repo.exceptions[0].ExceptionType != "WALLET_DISBURSEMENT_LATE_SUCCESS" ||
		repo.exceptions[0].ExpectedState != "FAILED" || repo.exceptions[0].ActualState != "COMPLETED" {
		t.Fatalf("late completed exception=%+v", repo.exceptions)
	}
}

func TestDisbursementFailedRefundCreditsCourierPayableForCourierWithdrawal(t *testing.T) {
	repo, tx := newDisbursementTestRepo(25_000, 0, 0)
	tx.Metadata = map[string]any{"user_role": "courier"}
	ledger := &webhookTestLedger{}
	svc := NewWalletService(repo, ledger, nil, nil, nil)

	if err := svc.HandleDisbursementCallback(context.Background(), tx.ReferenceID, "FAILED"); err != nil {
		t.Fatalf("failed courier callback: %v", err)
	}
	if len(ledger.entries) != 1 || len(ledger.entries[0]) != 2 {
		t.Fatalf("courier refund entries=%+v", ledger.entries)
	}
	creditAccount := ""
	for _, entry := range ledger.entries[0] {
		if entry.CreditIDR == 25_000 {
			creditAccount = entry.AccountName
		}
	}
	if creditAccount != "courier_payable" {
		t.Fatalf("courier refund credited %q, want courier_payable", creditAccount)
	}
}

func TestDisbursementWebhookRejectionsAndUnsupportedStatus(t *testing.T) {
	ctx := context.Background()
	t.Run("unknown reference", func(t *testing.T) {
		repo, _ := newDisbursementTestRepo(10_000, 0, 0)
		svc := NewWalletService(repo, &webhookTestLedger{}, nil, nil, nil)
		if err := svc.HandleDisbursementCallback(ctx, "WD-missing", "FAILED"); err != nil {
			t.Fatalf("unknown reference must be acknowledged after durable exception: %v", err)
		}
		if len(repo.exceptions) != 1 || repo.exceptions[0].ExceptionType != "WALLET_DISBURSEMENT_REFERENCE_NOT_FOUND" || len(repo.events) != 0 {
			t.Fatalf("unknown reference exceptions=%+v events=%d", repo.exceptions, len(repo.events))
		}
	})
	t.Run("wrong transaction type", func(t *testing.T) {
		repo, tx := newWebhookTestRepo(10_000, 0)
		svc := NewWalletService(repo, &webhookTestLedger{}, nil, nil, nil)
		if err := svc.HandleDisbursementCallback(ctx, tx.ReferenceID, "COMPLETED"); err != nil {
			t.Fatalf("wrong type must be acknowledged after durable exception: %v", err)
		}
		if len(repo.exceptions) != 1 || repo.exceptions[0].ExceptionType != "WALLET_DISBURSEMENT_NOT_WITHDRAWAL" ||
			tx.Status != domain.StatusPending || repo.credits != 0 || len(repo.events) != 0 {
			t.Fatalf("wrong type exceptions=%+v status=%s credits=%d events=%d", repo.exceptions, tx.Status, repo.credits, len(repo.events))
		}
	})
	t.Run("unsupported status", func(t *testing.T) {
		repo, tx := newDisbursementTestRepo(10_000, 0, 0)
		svc := NewWalletService(repo, &webhookTestLedger{}, nil, nil, nil)
		if err := svc.HandleDisbursementCallback(ctx, tx.ReferenceID, "CANCELLED"); err == nil {
			t.Fatal("unsupported disbursement status must return error")
		}
		if tx.Status != domain.StatusPending || len(repo.events) != 0 || len(repo.exceptions) != 0 {
			t.Fatalf("unsupported status mutated state: status=%s events=%d exceptions=%d", tx.Status, len(repo.events), len(repo.exceptions))
		}
	})
	t.Run("disabled provider flag", func(t *testing.T) {
		repo, tx := newDisbursementTestRepo(10_000, 0, 0)
		svc := NewWalletService(repo, &webhookTestLedger{}, nil, nil, &stubFlagReader{flag: &featureflags.FeatureFlag{IsEnabled: false}})
		if err := svc.HandleDisbursementCallback(ctx, tx.ReferenceID, "COMPLETED"); err == nil {
			t.Fatal("disabled provider flag must reject callback")
		}
		if tx.Status != domain.StatusPending || len(repo.events) != 0 {
			t.Fatal("disabled provider flag must not mutate state")
		}
	})
	t.Run("rejection write failure", func(t *testing.T) {
		repo, _ := newDisbursementTestRepo(10_000, 0, 0)
		repo.exceptionErr = errors.New("exception storage unavailable")
		svc := NewWalletService(repo, &webhookTestLedger{}, nil, nil, nil)
		if err := svc.HandleDisbursementCallback(ctx, "WD-missing", "FAILED"); err == nil {
			t.Fatal("rejection must fail when exception storage fails")
		}
	})
}

type lookupFailAfterRepo struct {
	*webhookTestRepo
	calls int
	limit int
	err   error
}

func (r *lookupFailAfterRepo) GetTransactionsByReferenceID(ctx context.Context, referenceID string) ([]*domain.WalletTransaction, error) {
	r.calls++
	if r.calls > r.limit {
		return nil, r.err
	}
	return r.webhookTestRepo.GetTransactionsByReferenceID(ctx, referenceID)
}

func TestDisbursementStatusLookupFailureRollsBack(t *testing.T) {
	base, tx := newDisbursementTestRepo(10_000, 0, 0)
	tx.Status = domain.StatusCompleted
	repo := &lookupFailAfterRepo{webhookTestRepo: base, limit: 1, err: errors.New("status read failed")}
	svc := NewWalletService(repo, &webhookTestLedger{}, nil, nil, nil)

	if err := svc.HandleDisbursementCallback(context.Background(), tx.ReferenceID, "FAILED"); err == nil {
		t.Fatal("status lookup failure must not be acknowledged as success")
	}
	if !repo.rollback || len(repo.exceptions) != 0 {
		t.Fatalf("status lookup failure must roll back: rollback=%v exceptions=%+v", repo.rollback, repo.exceptions)
	}
}

func TestDisbursementLateConflictRollsBackWhenExceptionWriteFails(t *testing.T) {
	repo, tx := newDisbursementTestRepo(10_000, 500, 0)
	tx.Status = domain.StatusCompleted
	repo.exceptionErr = errors.New("exception storage unavailable")
	svc := NewWalletService(repo, &webhookTestLedger{}, nil, nil, nil)

	if err := svc.HandleDisbursementCallback(context.Background(), tx.ReferenceID, "FAILED"); err == nil {
		t.Fatal("late conflict must fail when exception write fails")
	}
	if !repo.rollback || len(repo.exceptions) != 0 || repo.credits != 0 {
		t.Fatalf("late conflict with failed exception must roll back: rollback=%v exceptions=%d credits=%d", repo.rollback, len(repo.exceptions), repo.credits)
	}
}

func TestInternalAutoDisbursementSharesCallbackGate(t *testing.T) {
	repo, tx := newDisbursementTestRepo(40_000, 2_500, 0)
	ledger := &webhookTestLedger{}
	svc := NewWalletService(repo, ledger, nil, nil, nil).(*walletService)
	ctx := context.Background()
	failedEvent := domain.WalletWebhookEvent{
		Provider: "internal", EventID: "internal:" + tx.ReferenceID + ":FAILED",
		ReferenceID: tx.ReferenceID, RawStatus: "FAILED", Currency: "IDR",
	}

	if err := svc.finalizeDisbursement(ctx, tx, failedEvent, domain.StatusFailed, "auto_disbursement"); err != nil {
		t.Fatalf("internal auto-disbursement failure: %v", err)
	}
	if tx.Status != domain.StatusFailed || repo.wallets[tx.WalletID].Balance != 42_500 || len(ledger.journals) != 1 || len(repo.events) != 1 {
		t.Fatalf("after internal failure: status=%s balance=%d journals=%d events=%d", tx.Status, repo.wallets[tx.WalletID].Balance, len(ledger.journals), len(repo.events))
	}
	if err := svc.finalizeDisbursement(ctx, tx, failedEvent, domain.StatusFailed, "auto_disbursement"); err != nil {
		t.Fatalf("duplicate internal failure: %v", err)
	}
	if repo.wallets[tx.WalletID].Balance != 42_500 || len(ledger.journals) != 1 || len(repo.events) != 1 {
		t.Fatalf("duplicate internal failure refunded twice: balance=%d journals=%d events=%d", repo.wallets[tx.WalletID].Balance, len(ledger.journals), len(repo.events))
	}
	if err := svc.HandleDisbursementCallback(ctx, tx.ReferenceID, "COMPLETED"); err != nil {
		t.Fatalf("late provider success: %v", err)
	}
	if tx.Status != domain.StatusFailed || repo.wallets[tx.WalletID].Balance != 42_500 || len(ledger.journals) != 1 || len(repo.exceptions) != 1 ||
		repo.exceptions[0].ExceptionType != "WALLET_DISBURSEMENT_LATE_SUCCESS" {
		t.Fatalf("late provider success bypassed internal gate: status=%s balance=%d journals=%d exceptions=%+v", tx.Status, repo.wallets[tx.WalletID].Balance, len(ledger.journals), repo.exceptions)
	}
}
