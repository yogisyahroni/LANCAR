package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"tembus/ads-service/internal/domain"
)

// RISK-REM-R3: unit tests for budget + eligibility pure logic (ads-service
// coverage floor ratchet, docs/RISK_REMEDIATION_PLAN_2026-12-07.md).

func newEligibleInput(now time.Time) EligibilityInput {
	return EligibilityInput{
		Now:              now,
		MerchantActive:   true,
		MerchantOpen:     true,
		Serviceable:      true,
		Relevant:         true,
		CatalogAvailable: true,
		RiskApproved:     true,
	}
}

func TestEligibilityAllPassReturnsEligible(t *testing.T) {
	c := testCampaign()
	checker := EligibilityService{}
	eligible, reason := checker.Check(c, newEligibleInput(time.Now().UTC()))
	if !eligible || reason != "eligible" {
		t.Fatalf("expected eligible, got %v %s", eligible, reason)
	}
}

func TestEligibilityRejectReasonsInPriorityOrder(t *testing.T) {
	c := testCampaign()
	now := time.Now().UTC()
	cases := []struct {
		name   string
		mutate func(i *EligibilityInput)
		want   string
	}{
		{"merchant_inactive", func(i *EligibilityInput) { i.MerchantActive = false }, "merchant_inactive"},
		{"merchant_closed", func(i *EligibilityInput) { i.MerchantOpen = false }, "merchant_closed"},
		{"out_of_service_area", func(i *EligibilityInput) { i.Serviceable = false }, "out_of_service_area"},
		{"irrelevant_context", func(i *EligibilityInput) { i.Relevant = false }, "irrelevant_context"},
		{"catalog_unavailable", func(i *EligibilityInput) { i.CatalogAvailable = false }, "catalog_unavailable"},
		{"risk_suspended", func(i *EligibilityInput) { i.RiskApproved = false }, "risk_suspended"},
		{"audience_mismatch", func(i *EligibilityInput) {
			c.Audience = domain.Audience{MarketCodes: []string{"id-bt"}}
			i.Audience = domain.AudienceContext{MarketCode: "id-jk"}
		}, "audience_mismatch"},
	}
	checker := EligibilityService{}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			candidate := c
			input := newEligibleInput(now)
			tc.mutate(&input)
			if tc.name == "audience_mismatch" {
				candidate.Audience = domain.Audience{MarketCodes: []string{"id-bt"}}
			}
			eligible, reason := checker.Check(candidate, input)
			if eligible || reason != tc.want {
				t.Fatalf("expected reject %q, got %v %s", tc.want, eligible, reason)
			}
		})
	}
}

func TestEligibilityRejectsExpiredCampaign(t *testing.T) {
	c := testCampaign()
	c.StartsAt = time.Now().UTC().Add(-2 * time.Hour)
	c.EndsAt = time.Now().UTC().Add(-1 * time.Hour)
	checker := EligibilityService{}
	eligible, reason := checker.Check(c, newEligibleInput(time.Now().UTC()))
	if eligible || reason != "campaign_not_active_or_expired" {
		t.Fatalf("expired campaign must be rejected: %v %s", eligible, reason)
	}
}

func TestNormalizeIntent(t *testing.T) {
	cases := map[string]string{
		"  Food_Delivery ": "food_delivery",
		"":                "",
		"RIDE":            "ride",
	}
	for in, want := range cases {
		if got := NormalizeIntent(in); got != want {
			t.Fatalf("NormalizeIntent(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBudgetChargeRejectsNegativeCost(t *testing.T) {
	b := NewBudgetService(NewMemoryBudget(1000))
	_, err := b.Charge(context.Background(), domain.AdEvent{CostMinor: -1, IdempotencyKey: "k1"})
	if err == nil || err.Error() != "negative ad cost" {
		t.Fatalf("expected negative cost error, got %v", err)
	}
}

func TestMemoryBudgetIdempotencyKeyChargesOnce(t *testing.T) {
	m := NewMemoryBudget(1000)
	b := NewBudgetService(m)
	ctx := context.Background()
	event := domain.AdEvent{CostMinor: 300, IdempotencyKey: "evt-1"}

	charged, err := b.Charge(ctx, event)
	if err != nil || !charged {
		t.Fatalf("first charge must succeed: charged=%v err=%v", charged, err)
	}
	charged, err = b.Charge(ctx, event)
	if err != nil || charged {
		t.Fatalf("duplicate idempotency key must not double-charge: charged=%v err=%v", charged, err)
	}
	if m.Spent != 300 {
		t.Fatalf("spent must stay 300, got %d", m.Spent)
	}
}

func TestMemoryBudgetExhaustion(t *testing.T) {
	b := NewBudgetService(NewMemoryBudget(500))
	ctx := context.Background()
	if charged, err := b.Charge(ctx, domain.AdEvent{CostMinor: 400, IdempotencyKey: "a"}); err != nil || !charged {
		t.Fatalf("first charge must succeed: %v %v", charged, err)
	}
	_, err := b.Charge(ctx, domain.AdEvent{CostMinor: 200, IdempotencyKey: "b"})
	if !errors.Is(err, ErrBudgetExhausted) {
		t.Fatalf("over-budget charge must return ErrBudgetExhausted, got %v", err)
	}
}

func TestMemoryBudgetRelease(t *testing.T) {
	m := NewMemoryBudget(1000)
	b := NewBudgetService(m)
	ctx := context.Background()
	if charged, err := b.Charge(ctx, domain.AdEvent{CostMinor: 400, IdempotencyKey: "a"}); err != nil || !charged {
		t.Fatalf("charge must succeed: %v %v", charged, err)
	}
	if err := m.ReleaseSpend(ctx, "a", "click_not_billed"); err != nil {
		t.Fatal(err)
	}
	if m.Spent != 0 {
		t.Fatalf("spent must return to 0 after release, got %d", m.Spent)
	}
	// Re-charge with same key must be allowed after release.
	if charged, err := b.Charge(ctx, domain.AdEvent{CostMinor: 400, IdempotencyKey: "a"}); err != nil || !charged {
		t.Fatalf("re-charge after release must succeed: %v %v", charged, err)
	}
}
