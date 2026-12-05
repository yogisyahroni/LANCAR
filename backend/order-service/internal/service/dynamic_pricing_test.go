package service

import (
	"context"
	"encoding/json"
	"errors"
	"tembus/order-service/internal/domain"
	"testing"
	"time"
)

func TestDynamicPricingPolicyClampsOrdinaryMultiplierToProtectedCap(t *testing.T) {
	policy := dynamicPricingPolicy{
		PolicyVersion:          "test-v2",
		Market:                 "default",
		ServiceCode:            "food_delivery",
		ZoneScope:              "active_zone",
		Timezone:               "Asia/Jakarta",
		FloorMultiplier:        1,
		CeilingMultiplier:      2,
		ProtectedCapMultiplier: 1.4,
		PeakMultiplier:         1.1,
		PeakWindows:            []pricingPeakWindow{{StartHour: 11, EndHour: 14}},
		FairnessReviewed:       true,
	}
	local, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatal(err)
	}
	decision, err := policy.Evaluate(2, "JKT-PST", time.Date(2026, 9, 7, 12, 0, 0, 0, local))
	if err != nil {
		t.Fatal(err)
	}
	if decision.Multiplier != 1.4 || !decision.PeakApplied {
		t.Fatalf("decision = %+v, want capped peak decision", decision)
	}
	if decision.TriggerContext["zone"] != "JKT-PST" || decision.TriggerContext["protected_cap"] != "1.4000" {
		t.Fatalf("trigger context missing scope/cap: %+v", decision.TriggerContext)
	}
}

type dynamicPricingConfigStub struct {
	value      []byte
	killSwitch bool
}

func (s dynamicPricingConfigStub) GetConfig(context.Context, string) (*domain.SystemConfig, error) {
	return &domain.SystemConfig{Value: s.value}, nil
}
func (dynamicPricingConfigStub) GetFloatConfig(context.Context, string, float64) float64 { return 0 }
func (dynamicPricingConfigStub) GetIntConfig(context.Context, string, int) int           { return 0 }
func (s dynamicPricingConfigStub) GetStringConfig(_ context.Context, key string, fallback string) string {
	if key == "marketplace_pricing_kill_switch" && s.killSwitch {
		return "true"
	}
	return fallback
}

type dynamicPricingRedisStub struct{ multiplier float64 }

func (dynamicPricingRedisStub) SaveEstimate(context.Context, *domain.PricingEstimateResponse) error {
	return nil
}
func (dynamicPricingRedisStub) GetEstimate(context.Context, string) (*domain.PricingEstimateResponse, error) {
	return nil, nil
}
func (dynamicPricingRedisStub) GetConfig(context.Context) (*domain.PricingConfig, error) {
	return nil, nil
}
func (dynamicPricingRedisStub) UpdateConfig(context.Context, *domain.PricingConfig) error { return nil }
func (s dynamicPricingRedisStub) GetMultiplier(context.Context, string) (float64, error) {
	return s.multiplier, nil
}
func (dynamicPricingRedisStub) UpdateCourierLocation(context.Context, string, float64, float64) error {
	return nil
}
func (dynamicPricingRedisStub) FindNearbyCouriers(context.Context, float64, float64, float64) ([]string, error) {
	return nil, nil
}
func (dynamicPricingRedisStub) AcquireLock(context.Context, string, time.Duration) (bool, error) {
	return true, nil
}
func (dynamicPricingRedisStub) ReleaseLock(context.Context, string) error { return nil }

func (dynamicPricingRedisStub) GetCachedQuote(context.Context, string) (*domain.PricingEstimateResponse, error) {
	return nil, nil
}
func (dynamicPricingRedisStub) SaveCachedQuote(context.Context, string, *domain.PricingEstimateResponse, time.Duration) error {
	return nil
}
func (dynamicPricingRedisStub) InvalidateQuoteCache(context.Context) error { return nil }

type dynamicPricingPricingStub struct{ domain.PricingRepository }

func (dynamicPricingPricingStub) ResolveZoneCode(context.Context, float64, float64) (string, error) {
	return "JKT-PST", nil
}

func TestEvaluateDynamicPricingKillSwitchReturnsBaseMultiplier(t *testing.T) {
	configured := dynamicPricingPolicy{
		PolicyVersion: "market-v3", Market: "default", ServiceCode: "food_delivery", ZoneScope: "active_zone",
		Timezone: "Asia/Jakarta", FloorMultiplier: 1, CeilingMultiplier: 1.4, ProtectedCapMultiplier: 1.4,
		PeakMultiplier: 1.1, FairnessReviewed: true,
	}
	payload, err := json.Marshal(configured)
	if err != nil {
		t.Fatal(err)
	}
	policy, decision, err := evaluateDynamicPricing(
		context.Background(),
		dynamicPricingRedisStub{multiplier: 1.35},
		dynamicPricingPricingStub{},
		dynamicPricingConfigStub{value: payload, killSwitch: true},
		"food_delivery", "default", -6.2, 106.8,
	)
	if err != nil {
		t.Fatal(err)
	}
	if policy.PolicyVersion != "market-v3" || decision.Multiplier != 1 || decision.PeakApplied || decision.TriggerContext["rollback_kill_switch"] != "true" {
		t.Fatalf("kill switch decision = %+v", decision)
	}
}

func TestResolveDynamicPricingPolicyUsesConfiguredServiceAndMarketScope(t *testing.T) {
	configured := dynamicPricingPolicy{
		PolicyVersion:          "market-v3",
		Market:                 "id-jakarta",
		ServiceCode:            "tambal_ban_motor",
		ZoneScope:              "active_zone",
		Timezone:               "Asia/Jakarta",
		FloorMultiplier:        1,
		CeilingMultiplier:      1.2,
		ProtectedCapMultiplier: 1.2,
		PeakMultiplier:         1,
		FairnessReviewed:       true,
	}
	payload, err := json.Marshal(configured)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := resolveDynamicPricingPolicy(context.Background(), dynamicPricingConfigStub{value: payload}, "tambal_ban_motor", "id-jakarta")
	if err != nil {
		t.Fatal(err)
	}
	if policy.PolicyVersion != "market-v3" || policy.ServiceCode != "tambal_ban_motor" || policy.Market != "id-jakarta" || policy.CeilingMultiplier != 1.2 {
		t.Fatalf("configured policy was not preserved: %+v", policy)
	}
}

func TestDefaultDynamicPricingPolicyRideSurgeCeiling(t *testing.T) {
	ride := defaultDynamicPricingPolicy(string(domain.CanonicalRideHailing), "default")
	if ride.CeilingMultiplier != 1.5 || ride.ProtectedCapMultiplier != 1.5 || ride.PeakMultiplier != 1.10 {
		t.Fatalf("ride default policy = ceiling %.2f cap %.2f peak %.2f, want 1.5/1.5/1.10",
			ride.CeilingMultiplier, ride.ProtectedCapMultiplier, ride.PeakMultiplier)
	}
	if err := ride.Validate(); err != nil {
		t.Fatalf("ride default policy is invalid: %v", err)
	}
	// Neighbouring verticals must keep their own, stricter bounds.
	if food := defaultDynamicPricingPolicy("food_delivery", "default"); food.CeilingMultiplier != 1.40 {
		t.Errorf("food ceiling = %.2f, want 1.40", food.CeilingMultiplier)
	}
	if roadside := defaultDynamicPricingPolicy("towing_motor", "default"); roadside.CeilingMultiplier != 1.20 {
		t.Errorf("towing ceiling = %.2f, want 1.20", roadside.CeilingMultiplier)
	}
}

func TestValidateDynamicPricingQuoteRideUsesTriggerContextVersion(t *testing.T) {
	configured := dynamicPricingPolicy{
		PolicyVersion:          "ride-surge-v1",
		Market:                 "default",
		ServiceCode:            string(domain.CanonicalRideHailing),
		ZoneScope:              "active_zone",
		Timezone:               "Asia/Jakarta",
		FloorMultiplier:        1,
		CeilingMultiplier:      1.5,
		ProtectedCapMultiplier: 1.5,
		PeakMultiplier:         1,
		FairnessReviewed:       true,
	}
	payload, err := json.Marshal(configured)
	if err != nil {
		t.Fatal(err)
	}
	redis := dynamicPricingRedisStub{multiplier: 1.2}
	config := dynamicPricingConfigStub{value: payload}
	pricing := dynamicPricingPricingStub{}

	// A ride quote records the vehicle class in Model and the tariff version in
	// PricingRuleVersion, so only the dynamic policy version from the trigger
	// context may be compared.
	quote := &domain.PricingEstimateResponse{
		QuoteID:            "quote-ride-1",
		Model:              "RH_MOTOR_HEMAT",
		ServiceCategory:    string(domain.CanonicalRideHailing),
		Market:             "default",
		PickupLat:          -6.2,
		PickupLng:          106.8,
		SurgeMultiplier:    1.2,
		PricingRuleVersion: "ride-pricing-v3",
		PricingBreakdown:   &domain.PricingBreakdown{TriggerContext: map[string]string{"policy_version": "ride-surge-v1"}},
	}

	if err := validateDynamicPricingQuote(context.Background(), redis, pricing, config, quote); err != nil {
		t.Fatalf("ride quote should validate: %v", err)
	}

	changedMultiplier := *quote
	changedMultiplier.SurgeMultiplier = 1.3
	var requote *domain.RequoteRequiredError
	if err := validateDynamicPricingQuote(context.Background(), redis, pricing, config, &changedMultiplier); !errors.As(err, &requote) {
		t.Fatalf("changed surge should require a requote, got %v", err)
	}

	stalePolicy := *quote
	stalePolicy.PricingBreakdown = &domain.PricingBreakdown{TriggerContext: map[string]string{"policy_version": "ride-surge-v0"}}
	if err := validateDynamicPricingQuote(context.Background(), redis, pricing, config, &stalePolicy); !errors.As(err, &requote) {
		t.Fatalf("stale policy should require a requote, got %v", err)
	}
}
