package service_test

import (
	"context"
	"errors"
	"testing"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/featureflags"
)

// RH-032 AC3: an operator's rollback switch has to stop the orders it is scoped
// to. Ride estimates arrive with the dispatch catalog code `can_ride`, while the
// ride kill switch is registered under `ride_hailing` — the same mismatch
// `domain.FeatureFlagKeyForModel` already resolves for the vertical flag.
//
// Before this guard existed, the kill-switch lookup passed the raw model, so a
// switch scoped to `ride_hailing` never matched a `can_ride` order: the operator
// flipped the switch, the console said it was on, and rides kept being created.
// That is the worst shape of this bug, because the failure is silent.

// recordingKillSwitchFlags answers the kill switch with a fixed value and keeps
// every probe so a test can assert the exact scope the caller asked about.
type recordingKillSwitchFlags struct {
	stubFlags
	active bool
	err    error
	calls  []KillSwitchCall
}

func (f *recordingKillSwitchFlags) GetFlag(context.Context, string) (*featureflags.FeatureFlag, error) {
	return &featureflags.FeatureFlag{IsEnabled: true}, nil
}

func (f *recordingKillSwitchFlags) IsKillSwitchActive(_ context.Context, switchType, serviceCode, marketCode, cityCode, zoneCode string) (bool, error) {
	f.calls = append(f.calls, KillSwitchCall{
		SwitchType:  switchType,
		ServiceCode: serviceCode,
		MarketCode:  marketCode,
		CityCode:    cityCode,
		ZoneCode:    zoneCode,
	})
	if f.err != nil {
		return false, f.err
	}
	return f.active, nil
}

// rideEstimate builds a ride quote whose fingerprint matches its own input, so it
// clears the requote validation and actually reaches the kill-switch lookup.
func rideEstimate(model string) *domain.PricingEstimateResponse {
	estimate := quoteValidationEstimate()
	estimate.Model = model
	estimate.ServiceCategory = string(domain.CanonicalRideHailing)

	input := quoteValidationPricingInput()
	input.Models = []string{model}
	estimate.InputFingerprint = domain.QuoteInputFingerprint(input)
	return estimate
}

func TestCreateOrderQueriesRideKillSwitchUnderItsCanonicalKey(t *testing.T) {
	// Every model code a real ride order can carry. The mapping in
	// domain.FeatureFlagKeyForModel is what makes one switch cover all of them.
	for _, model := range []string{"can_ride", "ride_hailing", "ride"} {
		t.Run(model, func(t *testing.T) {
			estimate := rideEstimate(model)
			flags := &recordingKillSwitchFlags{}
			svc := newQuoteValidationService(
				&quoteValidationRedisRepo{MockRedisRepo: &MockRedisRepo{}, estimate: estimate},
				&clOrderRepo{},
				flags,
			)

			if _, err := svc.CreateOrder(context.Background(), "customer-1", quoteValidationRequest(estimate)); err != nil {
				t.Fatalf("CreateOrder error with switch off: %v", err)
			}

			if len(flags.calls) == 0 {
				t.Fatal("the kill switch was never consulted; an operator could not stop ride orders")
			}
			call := flags.calls[0]
			if call.SwitchType != "new_order_gate" {
				t.Fatalf("switch type = %q, want new_order_gate", call.SwitchType)
			}
			// The load-bearing assertion: not the raw model, but the vertical key.
			if call.ServiceCode != string(domain.CanonicalRideHailing) {
				t.Fatalf("kill switch probed service_code %q for model %q, want %q",
					call.ServiceCode, model, domain.CanonicalRideHailing)
			}
		})
	}
}

func TestCreateOrderStopsWhenRideKillSwitchIsOn(t *testing.T) {
	estimate := rideEstimate("can_ride")
	flags := &recordingKillSwitchFlags{active: true}
	orderRepo := &clOrderRepo{}
	svc := newQuoteValidationService(
		&quoteValidationRedisRepo{MockRedisRepo: &MockRedisRepo{}, estimate: estimate},
		orderRepo,
		flags,
	)

	order, err := svc.CreateOrder(context.Background(), "customer-1", quoteValidationRequest(estimate))
	if order != nil {
		t.Fatalf("CreateOrder returned an order while the ride kill switch was on: %+v", order)
	}

	var unavailable *domain.ModelUnavailableError
	if !errors.As(err, &unavailable) {
		t.Fatalf("error = %v, want ModelUnavailableError", err)
	}
	if unavailable.MessageID != "MODEL_UNAVAILABLE" {
		t.Fatalf("message id = %q, want MODEL_UNAVAILABLE", unavailable.MessageID)
	}
	// The refusal must happen before persistence: a blocked order that still wrote
	// a row would leave a ride the dispatch queue could pick up.
	if orderRepo.captured != nil {
		t.Fatalf("a blocked order was persisted: %+v", orderRepo.captured)
	}
}

// A switch scoped to another vertical must not stop rides. The scope matching is
// the reader's job, but a caller that sent the wrong key would make every switch
// look global, and this pins the caller's half of that contract.
func TestCreateOrderDoesNotConsultAnotherServicesKillSwitch(t *testing.T) {
	estimate := rideEstimate("can_ride")
	flags := &recordingKillSwitchFlags{active: false}
	svc := newQuoteValidationService(
		&quoteValidationRedisRepo{MockRedisRepo: &MockRedisRepo{}, estimate: estimate},
		&clOrderRepo{},
		flags,
	)

	if _, err := svc.CreateOrder(context.Background(), "customer-1", quoteValidationRequest(estimate)); err != nil {
		t.Fatalf("CreateOrder error: %v", err)
	}
	for _, call := range flags.calls {
		if call.ServiceCode == "food" || call.ServiceCode == "p2p" {
			t.Fatalf("a ride order probed the %q switch", call.ServiceCode)
		}
	}
}

// A control-plane outage must fail closed. Allowing orders because the switch
// could not be read turns a database blip into "rollback silently disabled".
func TestCreateOrderFailsClosedWhenKillSwitchCannotBeRead(t *testing.T) {
	estimate := rideEstimate("can_ride")
	flags := &recordingKillSwitchFlags{err: errors.New("feature_flags unavailable")}
	svc := newQuoteValidationService(
		&quoteValidationRedisRepo{MockRedisRepo: &MockRedisRepo{}, estimate: estimate},
		&clOrderRepo{},
		flags,
	)

	order, err := svc.CreateOrder(context.Background(), "customer-1", quoteValidationRequest(estimate))
	if err == nil {
		t.Fatal("CreateOrder succeeded while the control plane was unreadable")
	}
	if order != nil {
		t.Fatal("CreateOrder returned an order while the control plane was unreadable")
	}
}
