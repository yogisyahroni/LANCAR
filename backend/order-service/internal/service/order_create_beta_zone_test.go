package service_test

import (
	"context"
	"errors"
	"testing"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/service"
)

// RH-008: the beta-zone gate has to be enforced at order time, not merely
// available as a rule. A gate that is only unit-tested is a library, and the
// order path would keep accepting rides outside the staffed area.
//
// The two failure modes worth pinning are opposites: refusing a parcel order
// because ride is confined (breaking another vertical), and accepting a ride
// outside the area because the check sat in the wrong branch.

const jakartaBetaZone = "-6.4000,106.7000,-6.1000,106.9500"

func newBetaZoneService(estimate *domain.PricingEstimateResponse, zoneSpec string) domain.OrderService {
	configs := map[string]interface{}{}
	if zoneSpec != "" {
		configs[domain.RideBetaZoneConfigKey] = zoneSpec
	}
	return service.NewOrderService(
		&clOrderRepo{},
		&stubEventRepo{},
		&quoteValidationRedisRepo{MockRedisRepo: &MockRedisRepo{}, estimate: estimate},
		&MockPricingRepo{Config: &domain.PricingConfig{}},
		&stubRelay{},
		&stubEventBus{},
		&stubQueue{},
		&quoteValidationFlags{},
		&stubNotification{},
		&MockConfigRepo{Configs: configs},
		&stubLedger{},
		&stubTax{},
	)
}

func TestCreateRideOrderRefusedOutsideBetaZone(t *testing.T) {
	estimate := rideEstimate("can_ride")
	svc := newBetaZoneService(estimate, jakartaBetaZone)

	req := quoteValidationRequest(estimate)
	// Bandung: valid coordinates, outside the Jakarta beta box.
	req.PickupLat, req.PickupLng = -6.9175, 107.6191

	order, err := svc.CreateOrder(context.Background(), "customer-1", req)
	if order != nil {
		t.Fatalf("an order outside the beta area was created: %+v", order)
	}
	if !errors.Is(err, domain.ErrRideBetaZoneOutside) {
		t.Fatalf("error = %v, want ErrRideBetaZoneOutside", err)
	}

	// The refusal must carry the reason and a message the passenger can act on;
	// a bare sentinel would surface as a generic failure.
	var zoneErr *domain.RideBetaZoneError
	if !errors.As(err, &zoneErr) {
		t.Fatalf("error = %v, want *RideBetaZoneError", err)
	}
	if zoneErr.Reason != domain.BetaZoneReasonOutside {
		t.Fatalf("reason = %q, want %q", zoneErr.Reason, domain.BetaZoneReasonOutside)
	}
	if zoneErr.Message == "" {
		t.Fatal("the refusal must carry a user-facing message")
	}
}

func TestCreateRideOrderAllowedInsideBetaZone(t *testing.T) {
	estimate := rideEstimate("can_ride")
	svc := newBetaZoneService(estimate, jakartaBetaZone)

	req := quoteValidationRequest(estimate)
	// Monas, Jakarta.
	req.PickupLat, req.PickupLng = -6.1754, 106.8272

	if _, err := svc.CreateOrder(context.Background(), "customer-1", req); err != nil {
		t.Fatalf("an order inside the beta area was refused: %v", err)
	}
}

// A ride with no usable coordinate cannot be shown to be inside the staffed
// area, so it is refused rather than accepted and left unassigned.
func TestCreateRideOrderRefusedWithoutUsableCoordinate(t *testing.T) {
	estimate := rideEstimate("can_ride")
	svc := newBetaZoneService(estimate, jakartaBetaZone)

	req := quoteValidationRequest(estimate)
	req.PickupLat, req.PickupLng = 0, 0

	order, err := svc.CreateOrder(context.Background(), "customer-1", req)
	if order != nil {
		t.Fatalf("an order without a location was created: %+v", order)
	}
	if !errors.Is(err, domain.ErrRideBetaZoneOutside) {
		t.Fatalf("error = %v, want the beta-zone refusal", err)
	}
}

// No configured zones means the gate is off. This is the shipped default and the
// reason a market that has not started its rollout is unaffected.
func TestCreateRideOrderUnaffectedWhenNoBetaZoneConfigured(t *testing.T) {
	estimate := rideEstimate("can_ride")
	svc := newBetaZoneService(estimate, "")

	req := quoteValidationRequest(estimate)
	req.PickupLat, req.PickupLng = -6.9175, 107.6191 // outside the Jakarta box

	if _, err := svc.CreateOrder(context.Background(), "customer-1", req); err != nil {
		t.Fatalf("an unconfigured gate must not refuse orders: %v", err)
	}
}

// A parcel order is not a ride, so the ride beta area must not confine it.
// Restricting one vertical by breaking another is the regression this pins.
func TestCreateParcelOrderUnaffectedByRideBetaZone(t *testing.T) {
	estimate := quoteValidationEstimate() // model p2p, package_on_demand
	svc := newBetaZoneService(estimate, jakartaBetaZone)

	req := quoteValidationRequest(estimate)
	req.PickupLat, req.PickupLng = -6.9175, 107.6191 // outside the ride beta box

	if _, err := svc.CreateOrder(context.Background(), "customer-1", req); err != nil {
		t.Fatalf("a parcel order was refused by the ride beta gate: %v", err)
	}
}

// A malformed zone spec must not silently widen the area. The operator intended
// to restrict it; serving the whole city because a comma was misplaced is the
// exact failure the gate exists to prevent.
func TestCreateRideOrderFailsWhenBetaZoneConfigIsMalformed(t *testing.T) {
	estimate := rideEstimate("can_ride")
	svc := newBetaZoneService(estimate, "-6.4,106.7,-6.1")

	req := quoteValidationRequest(estimate)
	req.PickupLat, req.PickupLng = -6.1754, 106.8272 // would be inside a valid box

	order, err := svc.CreateOrder(context.Background(), "customer-1", req)
	if err == nil {
		t.Fatal("a malformed zone spec was ignored; the area would silently widen")
	}
	if order != nil {
		t.Fatalf("an order was created despite an unreadable zone spec: %+v", order)
	}
}
