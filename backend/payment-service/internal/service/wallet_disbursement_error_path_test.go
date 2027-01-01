package service

import (
	"context"
	"errors"
	"testing"

	"tembus/payment-service/internal/domain"
)

func TestDisbursementRejectsEmptyReference(t *testing.T) {
	repo, _ := newDisbursementTestRepo(10_000, 0, 0)
	ledger := &webhookTestLedger{}
	svc := NewWalletService(repo, ledger, nil, nil, nil)

	if err := svc.HandleDisbursementCallback(context.Background(), "   ", "FAILED"); err == nil {
		t.Fatal("empty reference must be rejected")
	}
	if len(repo.events) != 0 || len(repo.exceptions) != 0 || len(ledger.journals) != 0 {
		t.Fatalf("empty reference mutated state: events=%d exceptions=%d journals=%d", len(repo.events), len(repo.exceptions), len(ledger.journals))
	}
}

func TestDisbursementLookupFailureReturnsErrorWithoutException(t *testing.T) {
	base, tx := newDisbursementTestRepo(10_000, 0, 0)
	lookupErr := errors.New("lookup unavailable")
	repo := &lookupFailAfterRepo{webhookTestRepo: base, limit: 0, err: lookupErr}
	ledger := &webhookTestLedger{}
	svc := NewWalletService(repo, ledger, nil, nil, nil)

	err := svc.HandleDisbursementCallback(context.Background(), tx.ReferenceID, "FAILED")
	if !errors.Is(err, lookupErr) {
		t.Fatalf("lookup failure error=%v, want wrapped lookup error", err)
	}
	if tx.Status != domain.StatusPending || len(repo.events) != 0 || len(repo.exceptions) != 0 || len(ledger.journals) != 0 {
		t.Fatalf("lookup failure mutated state: status=%s events=%d exceptions=%d journals=%d", tx.Status, len(repo.events), len(repo.exceptions), len(ledger.journals))
	}
}

func TestDisbursementSameTargetDifferentEventIsNoop(t *testing.T) {
	repo, tx := newDisbursementTestRepo(40_000, 2_500, 100_000)
	ledger := &webhookTestLedger{}
	svc := NewWalletService(repo, ledger, nil, nil, nil).(*walletService)
	ctx := context.Background()

	if err := svc.HandleDisbursementCallback(ctx, tx.ReferenceID, "COMPLETED"); err != nil {
		t.Fatalf("completed callback: %v", err)
	}
	second := domain.WalletWebhookEvent{
		Provider:    "internal",
		EventID:     "internal:" + tx.ReferenceID + ":COMPLETED",
		ReferenceID: tx.ReferenceID,
		RawStatus:   "COMPLETED",
		Currency:    "IDR",
	}
	if err := svc.finalizeDisbursement(ctx, tx, second, domain.StatusCompleted, "test"); err != nil {
		t.Fatalf("same-target finalize: %v", err)
	}
	if tx.Status != domain.StatusCompleted || len(repo.events) != 2 || len(repo.exceptions) != 0 || len(ledger.journals) != 0 {
		t.Fatalf("same-target finalize changed money or recorded conflict: status=%s events=%d exceptions=%d journals=%d", tx.Status, len(repo.events), len(repo.exceptions), len(ledger.journals))
	}
}

func TestDisbursementLateConflictCapturesProviderAmount(t *testing.T) {
	repo, tx := newDisbursementTestRepo(40_000, 2_500, 100_000)
	ledger := &webhookTestLedger{}
	svc := NewWalletService(repo, ledger, nil, nil, nil).(*walletService)
	ctx := context.Background()

	if err := svc.HandleDisbursementCallback(ctx, tx.ReferenceID, "COMPLETED"); err != nil {
		t.Fatalf("completed callback: %v", err)
	}
	event := domain.WalletWebhookEvent{
		Provider:    "xendit",
		EventID:     "xendit:" + tx.ReferenceID + ":FAILED:amount",
		ReferenceID: tx.ReferenceID,
		RawStatus:   "FAILED",
		Amount:      42_500,
		Currency:    "IDR",
	}
	if err := svc.finalizeDisbursement(ctx, tx, event, domain.StatusFailed, "test"); err != nil {
		t.Fatalf("late conflict finalize: %v", err)
	}
	if len(repo.exceptions) != 1 {
		t.Fatalf("late conflict exceptions=%+v, want one", repo.exceptions)
	}
	exception := repo.exceptions[0]
	if exception.ExceptionType != "WALLET_DISBURSEMENT_LATE_FAILURE" || exception.ActualAmount == nil || *exception.ActualAmount != 42_500 ||
		exception.Metadata["provider_amount"] != int64(42_500) {
		t.Fatalf("late conflict exception did not capture provider amount: %+v", exception)
	}
	if tx.Status != domain.StatusCompleted || len(ledger.journals) != 0 {
		t.Fatalf("late conflict moved money: status=%s journals=%d", tx.Status, len(ledger.journals))
	}
}
