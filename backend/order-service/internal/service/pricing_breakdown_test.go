package service

import (
	"context"
	"encoding/json"
	"testing"

	"tembus/order-service/internal/domain"
)

type pricingBreakdownConfigStub struct {
	labels json.RawMessage
}

func (s pricingBreakdownConfigStub) GetConfig(context.Context, string) (*domain.SystemConfig, error) {
	return &domain.SystemConfig{Value: s.labels}, nil
}
func (pricingBreakdownConfigStub) GetFloatConfig(context.Context, string, float64) float64 { return 0 }
func (pricingBreakdownConfigStub) GetIntConfig(context.Context, string, int) int           { return 0 }
func (pricingBreakdownConfigStub) GetStringConfig(_ context.Context, _, fallback string) string {
	return fallback
}

// pricingGuardConfigStub answers only the keys it knows, mirroring
// PostgresConfigRepo returning nil for a missing key.
type pricingGuardConfigStub map[string]string

func (s pricingGuardConfigStub) GetConfig(_ context.Context, key string) (*domain.SystemConfig, error) {
	if raw, ok := s[key]; ok {
		return &domain.SystemConfig{Value: json.RawMessage(raw)}, nil
	}
	return nil, nil
}
func (pricingGuardConfigStub) GetFloatConfig(context.Context, string, float64) float64 { return 0 }
func (pricingGuardConfigStub) GetIntConfig(context.Context, string, int) int           { return 0 }
func (pricingGuardConfigStub) GetStringConfig(_ context.Context, _, fallback string) string {
	return fallback
}

func TestBuildPricingBreakdownLoadsGuardsPerServiceCode(t *testing.T) {
	config := pricingGuardConfigStub{
		"pricing_max_subsidy_per_order_idr_ride_motor": "5000",
		"pricing_min_commission_floor_idr":             "1000",
	}
	components := []domain.PricingComponent{
		pricingComponent("base_fare", domain.PricingComponentCustomerCharge, 20000, true),
		pricingComponent("promo_discount", domain.PricingComponentCustomerDiscount, 4000, true),
		pricingComponent("courier_earning", domain.PricingComponentCourierEarning, 15000, false),
	}
	breakdown, err := buildPricingBreakdown(context.Background(), config, "ride_motor", "jakarta", "v1", components)
	if err != nil {
		t.Fatalf("build breakdown: %v", err)
	}
	if breakdown.Guards == nil || breakdown.Guards.MaxSubsidyIDR == nil || *breakdown.Guards.MaxSubsidyIDR != 5000 {
		t.Fatalf("per-service subsidy cap was not loaded: %+v", breakdown.Guards)
	}
	if breakdown.Guards.MinCommissionFloorIDR == nil || *breakdown.Guards.MinCommissionFloorIDR != 1000 {
		t.Fatalf("global commission floor was not loaded: %+v", breakdown.Guards)
	}
	if breakdown.PlatformAmountIDR != 1000 {
		t.Fatalf("unexpected platform amount: %d", breakdown.PlatformAmountIDR)
	}

	components[1].AmountIDR = 6000
	if _, err := buildPricingBreakdown(context.Background(), config, "ride_motor", "jakarta", "v1", components); err == nil {
		t.Fatal("subsidy above the configured cap must be rejected")
	}

	if guards := loadPricingGuards(context.Background(), config, "food_delivery"); guards == nil || guards.MaxSubsidyIDR != nil {
		t.Fatalf("other service must not inherit the ride cap: %+v", guards)
	}
	if guards := loadPricingGuards(context.Background(), nil, "ride_motor"); guards != nil {
		t.Fatalf("nil config repo must not produce guards: %+v", guards)
	}
}

func TestBuildPricingBreakdownUsesMarketLabelsWithoutChangingSemantics(t *testing.T) {
	config := pricingBreakdownConfigStub{labels: json.RawMessage(`{"delivery_fee":"Ongkos antar Jakarta"}`)}
	breakdown, err := buildPricingBreakdown(context.Background(), config, "food_delivery", "jakarta", "marketplace-pricing-2026-v1", []domain.PricingComponent{
		pricingComponent("item_subtotal", domain.PricingComponentCustomerCharge, 100000, true),
		pricingComponent("delivery_fee", domain.PricingComponentCustomerCharge, 20000, true),
		pricingComponent("merchant_gross", domain.PricingComponentMerchantGross, 100000, false),
		pricingComponent("merchant_commission", domain.PricingComponentMerchantCommission, 15000, false),
		pricingComponent("courier_earning", domain.PricingComponentCourierEarning, 17000, false),
	})
	if err != nil {
		t.Fatalf("build breakdown: %v", err)
	}
	if breakdown.ComponentLabels["delivery_fee"] != "Ongkos antar Jakarta" {
		t.Fatalf("market label was not loaded: %+v", breakdown.ComponentLabels)
	}
	if breakdown.CustomerTotalIDR != 120000 || breakdown.MerchantPayableIDR != 85000 || breakdown.PlatformAmountIDR != 18000 {
		t.Fatalf("financial semantics changed with label override: %+v", breakdown)
	}
	if err := breakdown.Validate(); err != nil {
		t.Fatalf("breakdown should remain valid: %v", err)
	}
}
