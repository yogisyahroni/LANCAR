package provider

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"tembus/pkg/resilience"
)

var ErrCircuitOpen = errors.New("payment provider circuit is open")
var ErrProviderIdempotencyRequired = errors.New("provider mutation requires an idempotency key")
var ErrProviderReferenceRequired = errors.New("provider reference is required for result recovery")

// ResilientAdapter is the common provider boundary. It gives every adapter a
// finite timeout, bounded retry, and circuit state without pretending that a
// retry is safe after an irreversible provider mutation.
type ResilientAdapter struct {
	next        Adapter
	timeout     time.Duration
	maxAttempts int
	breaker     *resilience.CircuitBreaker
}

func NewResilientAdapter(next Adapter, timeout time.Duration, maxAttempts, failureLimit int, openFor time.Duration) *ResilientAdapter {
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	if failureLimit < 1 {
		failureLimit = 1
	}
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	if openFor <= 0 {
		openFor = 30 * time.Second
	}
	breakerName := "payment_provider"
	if next != nil && next.Name() != "" {
		breakerName = "payment_provider_" + next.Name()
	}
	return &ResilientAdapter{
		next:        next,
		timeout:     timeout,
		maxAttempts: maxAttempts,
		breaker: resilience.NewCircuitBreaker(resilience.BreakerOptions{
			Name:             breakerName,
			FailureThreshold: failureLimit,
			SuccessThreshold: 2,
			OpenTimeout:      openFor,
		}),
	}
}

func (a *ResilientAdapter) Name() string                      { return a.next.Name() }
func (a *ResilientAdapter) Capabilities() map[Capability]bool { return a.next.Capabilities() }

// record feeds the canonical circuit breaker and logs the breach once the
// provider is judged unhealthy, so operators can tell a provider outage from a
// caller error.
func (a *ResilientAdapter) record(err error) {
	if err == nil {
		a.breaker.RecordSuccess()
		return
	}
	a.breaker.RecordFailure()
	if a.breaker.State() == "open" {
		slog.Warn("provider_circuit_open", "provider", a.breaker.Name(), "state", a.breaker.State())
	}
}

func (a *ResilientAdapter) call(ctx context.Context, operation string, maxAttempts int, fn func(context.Context) error) error {
	if a == nil || a.next == nil {
		return errors.New("payment provider adapter is nil")
	}
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	if err := a.breaker.Allow(); err != nil {
		return fmt.Errorf("%w: %v", ErrCircuitOpen, err)
	}
	var last error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		callCtx, cancel := context.WithTimeout(ctx, a.timeout)
		last = fn(callCtx)
		cancel()
		if last == nil {
			a.record(nil)
			return nil
		}
		if errors.Is(last, context.Canceled) || errors.Is(last, context.DeadlineExceeded) {
			// A caller cancellation is not a provider health signal, but a
			// deadline is: the next bounded attempt may still be useful.
			if errors.Is(ctx.Err(), context.Canceled) {
				break
			}
		}
	}
	a.record(last)
	return fmt.Errorf("payment provider %s failed after %d attempt(s): %w", operation, maxAttempts, last)
}

func (a *ResilientAdapter) Create(ctx context.Context, request PaymentRequest) (PaymentResponse, error) {
	if request.IdempotencyKey == "" {
		return PaymentResponse{}, ErrProviderIdempotencyRequired
	}
	var response PaymentResponse
	// Create is intentionally single-attempt. A timeout can mean the provider
	// accepted the mutation, so a second create is never safe without lookup.
	err := a.call(ctx, "create", 1, func(callCtx context.Context) error {
		var err error
		response, err = a.next.Create(callCtx, request)
		return err
	})
	return response, err
}

// LookupAfterUnknownCreate is the only supported next step after a create
// attempt has an unknown result. It intentionally has no fallback Create call:
// a caller must resolve the provider reference before selecting another
// provider or asking the customer to pay again.
func (a *ResilientAdapter) LookupAfterUnknownCreate(ctx context.Context, providerReference string) (PaymentResponse, error) {
	if providerReference == "" {
		return PaymentResponse{}, ErrProviderReferenceRequired
	}
	return a.Lookup(ctx, providerReference)
}

func (a *ResilientAdapter) Lookup(ctx context.Context, reference string) (PaymentResponse, error) {
	var response PaymentResponse
	err := a.call(ctx, "lookup", a.maxAttempts, func(callCtx context.Context) error {
		var err error
		response, err = a.next.Lookup(callCtx, reference)
		return err
	})
	return response, err
}
func (a *ResilientAdapter) Refund(ctx context.Context, request RefundRequest) (RefundResponse, error) {
	if request.IdempotencyKey == "" {
		return RefundResponse{}, ErrProviderIdempotencyRequired
	}
	var response RefundResponse
	err := a.call(ctx, "refund", a.maxAttempts, func(callCtx context.Context) error {
		var err error
		response, err = a.next.Refund(callCtx, request)
		return err
	})
	return response, err
}

// VerifyWebhook is local cryptography, not a provider RPC. A bad signature is
// a caller error and must not be retried or counted against the provider
// circuit breaker.
func (a *ResilientAdapter) VerifyWebhook(ctx context.Context, request WebhookRequest) error {
	if a == nil || a.next == nil {
		return errors.New("payment provider adapter is nil")
	}
	callCtx, cancel := context.WithTimeout(ctx, a.timeout)
	defer cancel()
	return a.next.VerifyWebhook(callCtx, request)
}
