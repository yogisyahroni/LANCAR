package domain_test

import (
	"encoding/json"
	"testing"

	"tembus/order-service/internal/domain"
)

func TestPricingBreakdownGuardsSurviveSnapshotRoundTrip(t *testing.T) {
	breakdown := domain.PricingBreakdown{
		PolicyVersion: "v1",
		Currency:      "IDR",
		ServiceCode:   "ride_hailing",
		Components: []domain.PricingComponent{
			{Code: "base_fare", AmountIDR: 10000, Kind: domain.PricingComponentCustomerCharge},
			{Code: "courier_earning", AmountIDR: 8000, Kind: domain.PricingComponentCourierEarning},
		},
		Guards: &domain.PricingGuards{MaxSubsidyIDR: int64Pointer(0), MinCommissionFloorIDR: int64Pointer(0)},
	}
	reconciled, err := breakdown.Recalculate()
	if err != nil {
		t.Fatalf("recalculate: %v", err)
	}
	raw, err := json.Marshal(reconciled)
	if err != nil {
		t.Fatalf("marshal snapshot: %v", err)
	}
	var restored domain.PricingBreakdown
	if err := json.Unmarshal(raw, &restored); err != nil {
		t.Fatalf("unmarshal snapshot: %v", err)
	}
	if restored.Guards == nil || restored.Guards.MaxSubsidyIDR == nil || *restored.Guards.MaxSubsidyIDR != 0 {
		t.Fatalf("subsidy cap missing from snapshot: %s", raw)
	}
	if restored.Guards.MinCommissionFloorIDR == nil || *restored.Guards.MinCommissionFloorIDR != 0 {
		t.Fatalf("commission floor missing from snapshot: %s", raw)
	}
	if err := restored.Validate(); err != nil {
		t.Fatalf("restored snapshot must validate with its own guards: %v", err)
	}
}

func TestPricingBreakdownReconcilesExplicitStakeholderComponents(t *testing.T) {
	breakdown := domain.PricingBreakdown{
		PolicyVersion: "marketplace-pricing-2026-v1",
		Currency:      "IDR",
		Market:        "jakarta",
		ServiceCode:   "food_delivery",
		Components: []domain.PricingComponent{
			{Code: "item_subtotal", AmountIDR: 100000, Kind: domain.PricingComponentCustomerCharge},
			{Code: "delivery_fee", AmountIDR: 20000, Kind: domain.PricingComponentCustomerCharge},
			{Code: "platform_fee", AmountIDR: 10000, Kind: domain.PricingComponentCustomerCharge},
			{Code: "tax", AmountIDR: 14300, Kind: domain.PricingComponentCustomerCharge},
			{Code: "membership_subsidy", AmountIDR: 5000, Kind: domain.PricingComponentCustomerDiscount},
			{Code: "promo_discount", AmountIDR: 10000, Kind: domain.PricingComponentCustomerDiscount},
			{Code: "merchant_gross", AmountIDR: 100000, Kind: domain.PricingComponentMerchantGross},
			{Code: "merchant_commission", AmountIDR: 2500, Kind: domain.PricingComponentMerchantCommission},
			{Code: "courier_earning", AmountIDR: 17000, Kind: domain.PricingComponentCourierEarning},
		},
	}

	reconciled, err := breakdown.Recalculate()
	if err != nil {
		t.Fatalf("recalculate: %v", err)
	}
	if reconciled.CustomerTotalIDR != 129300 || reconciled.MerchantPayableIDR != 97500 || reconciled.PlatformAmountIDR != 14800 {
		t.Fatalf("unexpected reconciliation: %+v", reconciled)
	}
	if err := reconciled.Validate(); err != nil {
		t.Fatalf("validated breakdown rejected: %v", err)
	}

	reconciled.PlatformAmountIDR++
	if err := reconciled.Validate(); err == nil {
		t.Fatal("tampered platform amount must fail validation")
	}
}

func TestPricingBreakdownRejectsNegativeEarningComponents(t *testing.T) {
	for _, kind := range []domain.PricingComponentKind{domain.PricingComponentMerchantCommission, domain.PricingComponentCourierEarning} {
		breakdown := domain.PricingBreakdown{
			PolicyVersion: "v1",
			Currency:      "IDR",
			ServiceCode:   "ride_motor",
			Components: []domain.PricingComponent{
				{Code: "base_fare", AmountIDR: 10000, Kind: domain.PricingComponentCustomerCharge},
				{Code: "negative", AmountIDR: -1, Kind: kind},
			},
		}
		if _, err := breakdown.Recalculate(); err == nil {
			t.Fatalf("%s must not accept a negative amount", kind)
		}
	}
}

func int64Pointer(value int64) *int64 { return &value }

func TestPricingBreakdownEnforcesSubsidyCapAndCommissionFloor(t *testing.T) {
	// Customer 100000 - 15000 discount; merchant 80000 - 17000 commission -
	// 3000 subsidy; courier 60000. Total subsidy is 18000, residual -35000.
	base := func() domain.PricingBreakdown {
		return domain.PricingBreakdown{
			PolicyVersion: "marketplace-pricing-2026-v1",
			Currency:      "IDR",
			Market:        "jakarta",
			ServiceCode:   "ride_motor",
			Components: []domain.PricingComponent{
				{Code: "item_subtotal", AmountIDR: 100000, Kind: domain.PricingComponentCustomerCharge},
				{Code: "promo_discount", AmountIDR: 10000, Kind: domain.PricingComponentCustomerDiscount},
				{Code: "membership_subsidy", AmountIDR: 5000, Kind: domain.PricingComponentCustomerDiscount},
				{Code: "merchant_gross", AmountIDR: 80000, Kind: domain.PricingComponentMerchantGross},
				{Code: "merchant_commission", AmountIDR: 17000, Kind: domain.PricingComponentMerchantCommission},
				{Code: "merchant_promo_subsidy", AmountIDR: 3000, Kind: domain.PricingComponentMerchantSubsidy},
				{Code: "courier_earning", AmountIDR: 60000, Kind: domain.PricingComponentCourierEarning},
			},
		}
	}

	cases := []struct {
		name    string
		guards  *domain.PricingGuards
		wantErr bool
	}{
		{name: "no guards keep legacy negative residual"},
		{name: "subsidy above cap is rejected", guards: &domain.PricingGuards{MaxSubsidyIDR: int64Pointer(17999)}, wantErr: true},
		{name: "subsidy at cap passes", guards: &domain.PricingGuards{MaxSubsidyIDR: int64Pointer(18000)}},
		{name: "residual below floor is rejected", guards: &domain.PricingGuards{MinCommissionFloorIDR: int64Pointer(0)}, wantErr: true},
		{name: "residual at floor passes", guards: &domain.PricingGuards{MinCommissionFloorIDR: int64Pointer(-35000)}},
		{name: "both guards within bounds pass", guards: &domain.PricingGuards{MaxSubsidyIDR: int64Pointer(20000), MinCommissionFloorIDR: int64Pointer(-40000)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			breakdown := base()
			breakdown.Guards = tc.guards
			reconciled, err := breakdown.Recalculate()
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected rejection, got %+v", reconciled)
				}
				return
			}
			if err != nil {
				t.Fatalf("recalculate: %v", err)
			}
			if reconciled.MerchantCommissionIDR < 0 || reconciled.CourierEarningIDR < 0 {
				t.Fatalf("earning must never be negative: %+v", reconciled)
			}
		})
	}
}

func TestPricingBreakdownRejectsDuplicateOrNegativeComponents(t *testing.T) {
	base := domain.PricingBreakdown{PolicyVersion: "v1", Currency: "IDR", ServiceCode: "p2p"}
	base.Components = []domain.PricingComponent{
		{Code: "base_fare", AmountIDR: 1000, Kind: domain.PricingComponentCustomerCharge},
		{Code: "base_fare", AmountIDR: 1000, Kind: domain.PricingComponentCustomerCharge},
	}
	if _, err := base.Recalculate(); err == nil {
		t.Fatal("duplicate component must fail")
	}
	base.Components = []domain.PricingComponent{{Code: "rounding_adjustment", AmountIDR: -1, Kind: domain.PricingComponentCustomerAdjustment}}
	if _, err := base.Recalculate(); err == nil {
		t.Fatal("negative adjustment without a positive customer total must fail reconciliation")
	}
}
