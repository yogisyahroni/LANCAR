package service

import (
	"context"
	"errors"
	"testing"
	"time"
)

type expiryRepoStub struct {
	calls     int
	limits    []int
	clock     time.Time
	errOnCall int
	second    chan struct{}
}

func (s *expiryRepoStub) ExpireDue(_ context.Context, now time.Time, limit int) (int, error) {
	s.calls++
	s.limits = append(s.limits, limit)
	s.clock = now
	if s.errOnCall > 0 && s.calls == s.errOnCall {
		return 0, errors.New("database unavailable")
	}
	if s.calls == 2 && s.second != nil {
		close(s.second)
	}
	return 1, nil
}

func TestNewPaymentIntentExpiryWorkerReadsBoundedEnvConfig(t *testing.T) {
	t.Setenv("PAYMENT_INTENT_EXPIRY_INTERVAL_SECONDS", "15")
	t.Setenv("PAYMENT_INTENT_EXPIRY_BATCH", "25")
	worker := NewPaymentIntentExpiryWorker(&expiryRepoStub{})
	if worker.interval != 15*time.Second || worker.batchSize != 25 {
		t.Fatalf("configured worker = interval %s batch %d", worker.interval, worker.batchSize)
	}

	t.Setenv("PAYMENT_INTENT_EXPIRY_INTERVAL_SECONDS", "0")
	t.Setenv("PAYMENT_INTENT_EXPIRY_BATCH", "99999")
	worker = NewPaymentIntentExpiryWorker(&expiryRepoStub{})
	if worker.interval != time.Duration(defaultPaymentIntentExpiryIntervalSeconds)*time.Second || worker.batchSize != defaultPaymentIntentExpiryBatch {
		t.Fatalf("invalid env must fall back: interval %s batch %d", worker.interval, worker.batchSize)
	}

	t.Setenv("PAYMENT_INTENT_EXPIRY_INTERVAL_SECONDS", "not-a-number")
	t.Setenv("PAYMENT_INTENT_EXPIRY_BATCH", "3")
	worker = NewPaymentIntentExpiryWorker(&expiryRepoStub{})
	if worker.interval != time.Duration(defaultPaymentIntentExpiryIntervalSeconds)*time.Second || worker.batchSize != 3 {
		t.Fatalf("mixed env = interval %s batch %d", worker.interval, worker.batchSize)
	}
}

func TestPaymentIntentExpiryWorkerSweepsContinuesAfterErrorAndStops(t *testing.T) {
	stub := &expiryRepoStub{errOnCall: 1, second: make(chan struct{})}
	worker := &PaymentIntentExpiryWorker{repo: stub, interval: 5 * time.Millisecond, batchSize: 7}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		worker.Run(ctx)
		close(done)
	}()
	select {
	case <-stub.second:
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("worker did not continue sweeping after an error")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not stop after context cancellation")
	}
	if stub.calls < 2 || len(stub.limits) == 0 || stub.limits[0] != 7 {
		t.Fatalf("worker calls=%d limits=%v, want at least 2 calls with batch 7", stub.calls, stub.limits)
	}
	if stub.clock.IsZero() || time.Since(stub.clock) > time.Minute {
		t.Fatalf("worker sweep clock = %s, want current UTC time", stub.clock)
	}
}

func TestPaymentIntentExpiryWorkerRejectsMissingRepository(t *testing.T) {
	worker := &PaymentIntentExpiryWorker{}
	if _, err := worker.Sweep(context.Background()); err == nil {
		t.Fatal("missing repository must return an error")
	}
	worker.Run(context.Background())
}
