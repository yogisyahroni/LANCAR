package service

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultPaymentIntentExpiryIntervalSeconds = 60
	maxPaymentIntentExpiryIntervalSeconds     = 3600
	defaultPaymentIntentExpiryBatch           = 100
	maxPaymentIntentExpiryBatch               = 1000
)

// PaymentIntentExpirer expires payment intents whose expires_at has passed.
// The production adapter is PostgresPaymentIntentRepository.
type PaymentIntentExpirer interface {
	ExpireDue(ctx context.Context, now time.Time, limit int) (int, error)
}

// PaymentIntentExpiryWorker sweeps due payment intents so a customer cannot pay
// an expired intent or leave it CREATED forever. Late provider success after
// expiry is retained as a reconciliation exception by ApplyEvent.
type PaymentIntentExpiryWorker struct {
	repo      PaymentIntentExpirer
	interval  time.Duration
	batchSize int
}

func NewPaymentIntentExpiryWorker(repo PaymentIntentExpirer) *PaymentIntentExpiryWorker {
	return &PaymentIntentExpiryWorker{
		repo: repo,
		interval: time.Duration(paymentIntentExpiryEnvInt(
			"PAYMENT_INTENT_EXPIRY_INTERVAL_SECONDS", defaultPaymentIntentExpiryIntervalSeconds, maxPaymentIntentExpiryIntervalSeconds,
		)) * time.Second,
		batchSize: paymentIntentExpiryEnvInt("PAYMENT_INTENT_EXPIRY_BATCH", defaultPaymentIntentExpiryBatch, maxPaymentIntentExpiryBatch),
	}
}

func paymentIntentExpiryEnvInt(key string, fallback, maxValue int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 1 || value > maxValue {
		return fallback
	}
	return value
}

func (w *PaymentIntentExpiryWorker) Sweep(ctx context.Context) (int, error) {
	if w == nil || w.repo == nil {
		return 0, errors.New("payment intent expiry repository is required")
	}
	batch := w.batchSize
	if batch <= 0 {
		batch = defaultPaymentIntentExpiryBatch
	}
	return w.repo.ExpireDue(ctx, time.Now().UTC(), batch)
}

func (w *PaymentIntentExpiryWorker) Run(ctx context.Context) {
	if w == nil || w.repo == nil {
		return
	}
	interval := w.interval
	if interval <= 0 {
		interval = time.Duration(defaultPaymentIntentExpiryIntervalSeconds) * time.Second
	}
	w.sweepOnce(ctx)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.sweepOnce(ctx)
		}
	}
}

func (w *PaymentIntentExpiryWorker) sweepOnce(ctx context.Context) {
	expired, err := w.Sweep(ctx)
	if err != nil {
		if ctx.Err() == nil {
			slog.ErrorContext(ctx, "payment_intent_expiry_sweep_failed", "error", err)
		}
		return
	}
	if expired > 0 {
		slog.InfoContext(ctx, "payment_intent_expiry_swept", "expired", expired)
	}
}
