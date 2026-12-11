package domain

import "testing"

func TestCanonicalServiceCategoryForDoesNotInventUnknownCategories(t *testing.T) {
	tests := []struct {
		name     string
		order    Order
		expected *CanonicalServiceCategory
	}{
		{
			name:     "legacy food subtype",
			order:    Order{ServiceSubType: "food_delivery"},
			expected: canonicalCategoryPtr(CanonicalFood),
		},
		{
			name:     "aggregator provider",
			order:    Order{LogisticsProvider: "jne"},
			expected: canonicalCategoryPtr(CanonicalAggregator),
		},
		{
			name:     "unknown model",
			order:    Order{Model: "future_service"},
			expected: nil,
		},
		{
			name:     "regular is retired and is not on demand",
			order:    Order{ServiceCategory: "regular", Model: "regular"},
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			actual := CanonicalServiceCategoryFor(&tt.order)
			if (actual == nil) != (tt.expected == nil) {
				t.Fatalf("category = %v, expected %v", actual, tt.expected)
			}
			if actual != nil && *actual != *tt.expected {
				t.Fatalf("category = %q, expected %q", *actual, *tt.expected)
			}
		})
	}
}

func TestApplyCanonicalOrderContractPreservesTypedFacts(t *testing.T) {
	order := &Order{
		ID:                   "order-1",
		CustomerID:           "customer-1",
		Model:                "aggregator",
		LogisticsProvider:    "jne",
		LogisticsServiceType: "REG",
		LogisticsTariffIDR:   12000,
		LogisticsNetCostIDR:  10000,
		StateVersion:         0,
	}

	order.ApplyCanonicalOrderContract()

	if order.ServiceCategory != CanonicalAggregator {
		t.Fatalf("service category = %q", order.ServiceCategory)
	}
	if order.ContractVersion != CurrentOrderContractVersion {
		t.Fatalf("contract version = %q", order.ContractVersion)
	}
	if order.StateVersion != 1 {
		t.Fatalf("state version = %d", order.StateVersion)
	}
	if order.ServiceMetadata.Aggregator == nil || order.ServiceMetadata.Aggregator.Provider != "jne" {
		t.Fatalf("aggregator metadata was not preserved: %+v", order.ServiceMetadata.Aggregator)
	}
}

func TestBuildOrderServiceMetadataKeepsRoadsideFactsStructured(t *testing.T) {
	condition := "flat"
	order := &Order{
		ServiceSubType: "tambal_ban_tubeless",
		TambalBanReport: &TambalBanReport{
			TireConditionBefore: &condition,
		},
	}

	metadata := BuildOrderServiceMetadata(order)
	if metadata.Roadside == nil {
		t.Fatal("roadside metadata is nil")
	}
	if metadata.Roadside.VehicleFacts["tire_condition_before"] != "flat" {
		t.Fatalf("roadside vehicle facts = %+v", metadata.Roadside.VehicleFacts)
	}
}

func canonicalCategoryPtr(category CanonicalServiceCategory) *CanonicalServiceCategory {
	return &category
}

// The live delivery_service_products codes must map to a category the orders
// table check constraint accepts; an unmapped code used to reach the database
// as an empty string and failed the insert.
func TestCanonicalServiceCategoryForModelCoversLiveProductCodes(t *testing.T) {
	allowed := map[string]bool{
		"package_on_demand": true, "food": true, "tambal_ban": true,
		"aggregator": true, "towing": true, "ride_hailing": true,
	}
	liveCodes := []string{
		"food_delivery", "tambal_ban_mobil", "tambal_ban_motor", "tembus_aggregator",
		"tembus_hemat", "tembus_instant", "tembus_mobil", "tembus_priority",
		"tembus_reg", "tembus_same_day", "tembus_yes", "towing_mobil", "towing_motor",
		"can_ride",
	}
	for _, code := range liveCodes {
		if got := CanonicalServiceCategoryForModel(code); !allowed[got] {
			t.Errorf("CanonicalServiceCategoryForModel(%q) = %q, want a canonical category", code, got)
		}
	}

	tests := map[string]string{
		"tembus_instant":    "package_on_demand",
		"tambal_ban_motor":  "tambal_ban",
		"towing_mobil":      "towing",
		"tembus_aggregator": "aggregator",
		"can_ride":          "ride_hailing",
		"future_service":    "unknown",
	}
	for model, want := range tests {
		if got := CanonicalServiceCategoryForModel(model); got != want {
			t.Errorf("CanonicalServiceCategoryForModel(%q) = %q, want %q", model, got, want)
		}
	}
}

func TestFeatureFlagKeyForModelUsesVerticalGateForRide(t *testing.T) {
	tests := map[string]string{
		"can_ride":         "ride_hailing",
		"ride_hailing":     "ride_hailing",
		"ride":             "ride_hailing",
		"ride-hailing":     "ride_hailing",
		"on_demand":        "on_demand",
		"tambal_ban_motor": "tambal_ban_motor",
		"food_delivery":    "food_delivery",
	}
	for model, want := range tests {
		if got := FeatureFlagKeyForModel(model); got != want {
			t.Errorf("FeatureFlagKeyForModel(%q) = %q, want %q", model, got, want)
		}
	}
}

func TestResolveCanonicalServiceCategoryPrefersCanonicalThenModel(t *testing.T) {
	tests := []struct {
		category string
		model    string
		want     CanonicalServiceCategory
	}{
		{"food", "tembus_instant", CanonicalFood},
		{"unknown", "tembus_instant", CanonicalPackageOnDemand},
		{"", "tambal_ban_motor", CanonicalTambalBan},
		{"", "towing_mobil", CanonicalTowing},
		{"", "can_ride", CanonicalRideHailing},
		{"ride_hailing", "can_ride", CanonicalRideHailing},
		{"", "future_service", ""},
		{"regular", "regular", ""},
	}
	for _, tt := range tests {
		if got := ResolveCanonicalServiceCategory(tt.category, tt.model); got != tt.want {
			t.Errorf("ResolveCanonicalServiceCategory(%q, %q) = %q, want %q", tt.category, tt.model, got, tt.want)
		}
	}
}
