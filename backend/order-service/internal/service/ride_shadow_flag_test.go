package service_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/featureflags"
	"tembus/order-service/internal/service"
)

// RH-008 AC1: with the ride flag off, ride-hailing cannot be priced, and no
// other vertical changes behaviour. The second half is the load-bearing one:
// a kill switch that also breaks parcels is not a kill switch, it is an outage.

// ridePricingServiceWithFlag builds a pricing service whose ride flag is set to
// the given value, keeping every other dependency identical to the ride tests.
func ridePricingServiceWithFlag(flagEnabled bool) domain.PricingService {
	flags := &MockFlagReader{Flags: map[string]*featureflags.FeatureFlag{
		"ride_hailing": {Key: "ride_hailing", IsEnabled: flagEnabled},
	}}
	return service.NewPricingService(
		&MockPricingRepo{Config: &domain.PricingConfig{
			BaseFare: 10000, PricePerKM: 2000, PricePerMin: 100, VolumetricDiv: 6000,
		}},
		&MockMapsRepo{DistKM: 10, DurMin: 25, OriginAddr: "Jl. A", DestAddr: "Jl. B"},
		&MockRedisRepo{Multiplier: 1},
		flags,
		&rideConfigRepo{policy: rideNeutralSurgePolicy},
		&ridePricingStub{
			policy: ridePolicy(3, true),
			bands:  map[string]*domain.RideTariffBand{domain.RideVehicleMotor: zonaIIBand(domain.RideVehicleMotor)},
		},
		&rideVehicleStub{rules: rideRules()},
	)
}

func TestRideFlagOff_RejectsRideQuote(t *testing.T) {
	t.Setenv("ENVIRONMENT", "test")

	_, err := ridePricingServiceWithFlag(false).EstimatePrice(context.Background(), rideRequest("RH_MOTOR_HEMAT"))
	if err == nil {
		t.Fatal("with the ride flag off, a ride quote must be refused")
	}
	// The message is asserted because it is what an operator sees in the log
	// when a customer reports a failed booking: it must name the flag, not
	// surface as a generic 500.
	if !strings.Contains(err.Error(), "ride_hailing is disabled") {
		t.Fatalf("err = %v, want it to name the disabled flag", err)
	}
}

func TestRideFlagOn_StillPricesRide(t *testing.T) {
	t.Setenv("ENVIRONMENT", "test")

	// The counterpart guard: the same builder with the flag on must succeed, so
	// the test above cannot pass merely because the fixture is broken.
	resp, err := ridePricingServiceWithFlag(true).EstimatePrice(context.Background(), rideRequest("RH_MOTOR_HEMAT"))
	if err != nil {
		t.Fatalf("with the ride flag on the quote must succeed, got %v", err)
	}
	if resp == nil || resp.TotalPriceIDR <= 0 {
		t.Fatalf("expected a priced ride, got %+v", resp)
	}
}

func TestRideFlagOff_DoesNotAffectOtherVerticals(t *testing.T) {
	t.Setenv("ENVIRONMENT", "test")

	parcel := &domain.PricingEstimateRequest{
		PickupLat: -6.2, PickupLng: 106.8,
		DropoffLat: -6.3, DropoffLng: 106.9,
		Length: 30, Width: 30, Height: 30, Weight: 1,
		Models: []string{"p2p"},
	}

	offResponse, offErr := ridePricingServiceWithFlag(false).EstimatePrice(context.Background(), parcel)
	onResponse, onErr := ridePricingServiceWithFlag(true).EstimatePrice(context.Background(), parcel)

	if offErr != nil {
		t.Fatalf("ride flag off must not break a parcel quote, got %v", offErr)
	}
	if onErr != nil {
		t.Fatalf("ride flag on must not break a parcel quote, got %v", onErr)
	}
	if offResponse.TotalPriceIDR != onResponse.TotalPriceIDR {
		t.Fatalf("parcel price changed with the ride flag: off=%d on=%d",
			offResponse.TotalPriceIDR, onResponse.TotalPriceIDR)
	}
}

// RH-008 AC2, unit-level counterpart to the integration test: a nil recorder
// means shadow mode is off, and dispatch must behave exactly as before.
func TestRideDispatchShadowOffByDefault(t *testing.T) {
	svc := service.NewRideDispatchService(
		nil, nil, nil, nil, nil, nil, nil,
	)
	if svc == nil {
		t.Fatal("constructor must return a service even with nil dependencies")
	}

	// With no repository wired, a call must fail on the dependency guard rather
	// than panic, and it must not silently succeed with a shadow row.
	_, err := svc.BuildOfferSnapshot(context.Background(), &domain.Order{
		ID:              "00000000-0000-0000-0000-000000000001",
		ServiceCategory: domain.CanonicalRideHailing,
	}, [16]byte{}, 1)
	if err == nil {
		t.Fatal("a service with no dependencies must refuse to build a snapshot")
	}
	if !strings.Contains(err.Error(), "not wired") {
		t.Fatalf("err = %v, want the dependency guard", err)
	}
}

// A nil recorder passed to the explicit shadow constructor is valid and means
// "shadow disabled", which is the shipped default.
func TestRideDispatchServiceWithShadowAcceptsNilRecorder(t *testing.T) {
	var svc domain.RideDispatchService = service.NewRideDispatchServiceWithShadow(
		nil, nil, nil, nil, nil, nil, nil, nil,
	)
	if svc == nil {
		t.Fatal("shadow constructor must accept a nil recorder")
	}
	if _, err := svc.BuildOfferSnapshot(context.Background(), nil, [16]byte{}, 1); err == nil {
		t.Fatal("a nil order must be rejected")
	} else if !errors.Is(err, domain.ErrRideDispatchInvalidInput) && !strings.Contains(err.Error(), "not wired") {
		t.Fatalf("unexpected error for a nil order: %v", err)
	}
}
