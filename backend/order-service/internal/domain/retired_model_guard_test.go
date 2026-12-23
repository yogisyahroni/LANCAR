package domain

import (
	"errors"
	"testing"
)

// The relay delivery models (2-kaki / 3-kaki) were cancelled by the owner and
// their feature flags were disabled by migration
// 20260526000002_retire_relay_models_p2p_only. Before this guard existed,
// CanonicalServiceCategoryForModel mapped them to package_on_demand, so a stale
// client asking for a retired model got a valid quote and a created order for a
// different product than it requested. These tests pin the refusal.
func TestValidateRequestedModelsRejectsRetiredRelayModels(t *testing.T) {
	// Case and surrounding whitespace must not let a value slip past the guard:
	// the category resolver trims and lowercases, so an input it would accept
	// must also be recognised as retired here.
	retired := []string{
		"two_legs",
		"three_legs",
		"TWO_LEGS",
		"  three_legs  ",
	}

	for _, model := range retired {
		err := ValidateRequestedModels([]string{model})
		if err == nil {
			t.Fatalf("ValidateRequestedModels(%q) = nil, want a ModelUnavailableError", model)
		}

		var modelErr *ModelUnavailableError
		if !errors.As(err, &modelErr) {
			t.Fatalf("ValidateRequestedModels(%q) error type = %T, want *ModelUnavailableError", model, err)
		}
		if modelErr.MessageID != "MODEL_RETIRED" {
			t.Errorf("ValidateRequestedModels(%q) MessageID = %q, want MODEL_RETIRED", model, modelErr.MessageID)
		}
		if modelErr.UserMsg == "" {
			t.Errorf("ValidateRequestedModels(%q) UserMsg empty, want a message the client can display", model)
		}
	}
}

// hub_and_spoke is the route model of the 3PL aggregator vertical
// (tembus_aggregator, price_mode = quote), not a relay leftover. Guarding it
// would break a live paying vertical, so the allow-list is asserted explicitly.
func TestValidateRequestedModelsAllowsLiveModels(t *testing.T) {
	live := []string{
		"p2p",
		"tembus_instant",
		"tembus_priority",
		"tembus_aggregator",
		"hub_and_spoke",
		"food_delivery",
		"tambal_ban_motor",
		"towing_mobil",
		"can_ride",
		"ride_hailing",
	}

	for _, model := range live {
		if err := ValidateRequestedModels([]string{model}); err != nil {
			t.Errorf("ValidateRequestedModels(%q) = %v, want nil", model, err)
		}
	}
}

func TestValidateRequestedModelsEmptyInput(t *testing.T) {
	if err := ValidateRequestedModels(nil); err != nil {
		t.Errorf("ValidateRequestedModels(nil) = %v, want nil", err)
	}
	if err := ValidateRequestedModels([]string{}); err != nil {
		t.Errorf("ValidateRequestedModels(empty) = %v, want nil", err)
	}
}

func TestValidateRequestedModelsReportsOffendingModel(t *testing.T) {
	err := ValidateRequestedModels([]string{"p2p", "three_legs"})
	var modelErr *ModelUnavailableError
	if !errors.As(err, &modelErr) {
		t.Fatalf("error type = %T, want *ModelUnavailableError", err)
	}
	if modelErr.Model != "three_legs" {
		t.Errorf("Model = %q, want three_legs (the offending value, not the first entry)", modelErr.Model)
	}
}

// Historical rows still carry two_legs/three_legs in orders and in order_legs,
// and reports map them through the category resolver. Removing the mapping would
// make those rows report "unknown" and break reporting, so it must stay.
func TestCanonicalServiceCategoryKeepsHistoricalRetiredModels(t *testing.T) {
	historical := map[string]string{
		"two_legs":          "package_on_demand",
		"three_legs":        "package_on_demand",
		"hub_and_spoke":     "package_on_demand",
		"tembus_aggregator": "aggregator",
	}

	for model, want := range historical {
		if got := CanonicalServiceCategoryForModel(model); got != want {
			t.Errorf("CanonicalServiceCategoryForModel(%q) = %q, want %q", model, got, want)
		}
	}
}
