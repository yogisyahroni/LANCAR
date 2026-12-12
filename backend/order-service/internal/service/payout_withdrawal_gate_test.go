package service

import (
	"context"
	"testing"
	"time"

	"tembus/order-service/internal/domain"

	"github.com/google/uuid"
)

// L6 / Perpres 27/2026 Pasal 26 huruf c: the minimum withdrawal is administrator
// configurable, and payouts go through a licensed provider.
//
// The domain rule is unit tested on its own, but that only proves the arithmetic.
// This file proves the rule is wired into the batch payout path, because a rule
// that exists and is never called changes nothing about whether money moves. The
// assertions are therefore about side effects: how many times the gateway was
// asked to disburse, and whether a journal was written.

// recordingGateway counts disbursements so a suppressed payout is observable.
type recordingGateway struct {
	calls    int
	amounts  []int
	failWith error
}

func (g *recordingGateway) Disburse(_ context.Context, amount int, _, _, _ string) (string, error) {
	g.calls++
	g.amounts = append(g.amounts, amount)
	if g.failWith != nil {
		return "", g.failWith
	}
	return "ref-" + uuid.NewString(), nil
}

// stubPayoutRepo serves a fixed pending set and records status updates.
type stubPayoutRepo struct {
	pending  []domain.PayoutRecord
	updated  []domain.PayoutStatus
	updateID []uuid.UUID
}

func (r *stubPayoutRepo) CreatePayout(context.Context, *domain.PayoutRecord) error { return nil }
func (r *stubPayoutRepo) GetByOrderLegID(context.Context, uuid.UUID) (*domain.PayoutRecord, error) {
	return nil, nil
}
func (r *stubPayoutRepo) UpdatePayoutStatus(_ context.Context, id uuid.UUID, status domain.PayoutStatus, _ *string, _ *string) error {
	r.updated = append(r.updated, status)
	r.updateID = append(r.updateID, id)
	return nil
}
func (r *stubPayoutRepo) GetPendingPayoutsByCourier(context.Context, uuid.UUID) ([]domain.PayoutRecord, error) {
	return nil, nil
}
func (r *stubPayoutRepo) GetEarningsSummary(context.Context, uuid.UUID, time.Time, time.Time) (*domain.CourierEarningsSummary, error) {
	return nil, nil
}
func (r *stubPayoutRepo) GetAllPendingPayouts(context.Context) ([]domain.PayoutRecord, error) {
	return r.pending, nil
}

// stubConfig serves integer config values by key.
type stubConfig struct {
	ints map[string]int
}

func (c *stubConfig) GetConfig(context.Context, string) (*domain.SystemConfig, error) {
	return nil, nil
}
func (c *stubConfig) GetFloatConfig(_ context.Context, _ string, fallback float64) float64 {
	return fallback
}
func (c *stubConfig) GetIntConfig(_ context.Context, key string, fallback int) int {
	if value, ok := c.ints[key]; ok {
		return value
	}
	return fallback
}
func (c *stubConfig) GetStringConfig(_ context.Context, _ string, fallback string) string {
	return fallback
}

// stubBankRelay returns a complete bank profile so the batch is not skipped for the
// unrelated reason of missing bank details.
type stubBankRelay struct {
	domain.CourierPerformanceRepository
}

func (s *stubBankRelay) GetCourierBankInfo(_ context.Context, courierID uuid.UUID) (*domain.CourierBankInfo, error) {
	code := "BCA"
	account := "1234567890"
	name := "Test Courier"
	return &domain.CourierBankInfo{
		CourierID:         courierID,
		BankCode:          &code,
		BankAccountNumber: &account,
		BankAccountName:   &name,
	}, nil
}

func pendingPayout(courierID uuid.UUID, netIDR int) domain.PayoutRecord {
	return domain.PayoutRecord{
		ID:                 uuid.New(),
		CourierID:          courierID,
		Type:               domain.PayoutTypeLegFee,
		Currency:           "IDR",
		CurrencyMinorUnit:  0,
		NetMinor:           int64(netIDR),
		NetIDR:             netIDR,
		DisbursementStatus: domain.PayoutStatusPending,
	}
}

// A balance under the configured minimum must not reach the payment provider and
// must not be marked completed. It stays pending for a later batch.
func TestBatchPayoutLeavesSubMinimumBalancePending(t *testing.T) {
	courierID := uuid.New()
	repo := &stubPayoutRepo{pending: []domain.PayoutRecord{pendingPayout(courierID, 5_000)}}
	gateway := &recordingGateway{}
	config := &stubConfig{ints: map[string]int{"ride_payout_min_withdrawal_idr": 50_000}}

	svc := NewPayoutService(repo, gateway, &stubBankRelay{}, nil, config, nil)
	if err := svc.TriggerBatchPayout(context.Background()); err != nil {
		t.Fatalf("a sub-minimum balance must not error the batch: %v", err)
	}

	if gateway.calls != 0 {
		t.Fatalf("gateway was called %d times for a sub-minimum balance; the money moved", gateway.calls)
	}
	if len(repo.updated) != 0 {
		t.Fatalf("a sub-minimum balance was marked %v; it must stay pending", repo.updated)
	}
}

// A balance at or above the minimum must disburse exactly once, for the full
// balance. The gate must not reduce the amount to the minimum.
func TestBatchPayoutDisbursesAtOrAboveMinimum(t *testing.T) {
	courierID := uuid.New()
	repo := &stubPayoutRepo{pending: []domain.PayoutRecord{pendingPayout(courierID, 75_000)}}
	gateway := &recordingGateway{}
	config := &stubConfig{ints: map[string]int{"ride_payout_min_withdrawal_idr": 50_000}}

	svc := NewPayoutService(repo, gateway, &stubBankRelay{}, nil, config, nil)
	if err := svc.TriggerBatchPayout(context.Background()); err != nil {
		t.Fatalf("an above-minimum balance must disburse: %v", err)
	}

	if gateway.calls != 1 {
		t.Fatalf("gateway called %d times, want exactly 1", gateway.calls)
	}
	if len(gateway.amounts) != 1 || gateway.amounts[0] != 75_000 {
		t.Fatalf("disbursed %v, want the full balance 75000", gateway.amounts)
	}
	if len(repo.updated) != 1 || repo.updated[0] != domain.PayoutStatusCompleted {
		t.Fatalf("status updates = %v, want one completed", repo.updated)
	}
}

// Exactly the minimum is withdrawable. This is the boundary that a naive `<` vs
// `<=` mistake would get wrong, and it is the case a driver will hit first.
func TestBatchPayoutDisbursesExactlyAtMinimum(t *testing.T) {
	courierID := uuid.New()
	repo := &stubPayoutRepo{pending: []domain.PayoutRecord{pendingPayout(courierID, 50_000)}}
	gateway := &recordingGateway{}
	config := &stubConfig{ints: map[string]int{"ride_payout_min_withdrawal_idr": 50_000}}

	svc := NewPayoutService(repo, gateway, &stubBankRelay{}, nil, config, nil)
	if err := svc.TriggerBatchPayout(context.Background()); err != nil {
		t.Fatalf("a balance exactly at the minimum must disburse: %v", err)
	}
	if gateway.calls != 1 {
		t.Fatalf("gateway called %d times, want 1", gateway.calls)
	}
	if len(gateway.amounts) != 1 || gateway.amounts[0] != 50_000 {
		t.Fatalf("disbursed %v, want 50000", gateway.amounts)
	}
}

// A configured value of zero must not authorise a sub-floor disbursement: the clamp
// has to apply inside the wired path, not only in the domain unit test.
func TestBatchPayoutClampsZeroMinimumToFloor(t *testing.T) {
	courierID := uuid.New()
	repo := &stubPayoutRepo{pending: []domain.PayoutRecord{pendingPayout(courierID, 5_000)}}
	gateway := &recordingGateway{}
	config := &stubConfig{ints: map[string]int{"ride_payout_min_withdrawal_idr": 0}}

	svc := NewPayoutService(repo, gateway, &stubBankRelay{}, nil, config, nil)
	if err := svc.TriggerBatchPayout(context.Background()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gateway.calls != 0 {
		t.Fatalf("a zero minimum authorised a %d disbursement; the floor clamp is not applied", 5_000)
	}
}

// With no configuration at all the default applies, so a fresh environment is not
// accidentally permissive.
func TestBatchPayoutUsesDefaultMinimumWhenUnconfigured(t *testing.T) {
	courierID := uuid.New()
	// Below the default (50.000) but above the floor (10.000), so this isolates the
	// default rather than the clamp.
	repo := &stubPayoutRepo{pending: []domain.PayoutRecord{pendingPayout(courierID, 20_000)}}
	gateway := &recordingGateway{}
	config := &stubConfig{ints: map[string]int{}}

	svc := NewPayoutService(repo, gateway, &stubBankRelay{}, nil, config, nil)
	if err := svc.TriggerBatchPayout(context.Background()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gateway.calls != 0 {
		t.Fatalf("the default minimum did not apply: %d was disbursed", 20_000)
	}
}
