package service

import (
	"context"
	"errors"
	"testing"

	"tembus/payment-service/internal/domain"
)

func TestTopUpWebhookRejectionIsRetryableWhenExceptionWriteFails(t *testing.T) {
	repo, tx := newWebhookTestRepo(50_000, 1_000)
	repo.exceptionErr = errors.New("exception storage unavailable")
	ledger := &webhookTestLedger{}
	svc := NewWalletService(repo, ledger, nil, nil, nil)

	event := dokuSuccessEvent(tx.ReferenceID)
	event.Amount = 50_000 // excludes fee; DB total is 51_000
	if err := svc.HandleTopUpWebhook(context.Background(), event); err == nil {
		t.Fatal("rejected callback must not be acknowledged when exception storage fails")
	}
	if tx.Status != domain.StatusPending || repo.credits != 0 || len(repo.events) != 0 || len(ledger.journals) != 0 {
		t.Fatalf("failed exception write mutated state: status=%s credits=%d events=%d journals=%d",
			tx.Status, repo.credits, len(repo.events), len(ledger.journals))
	}
}
