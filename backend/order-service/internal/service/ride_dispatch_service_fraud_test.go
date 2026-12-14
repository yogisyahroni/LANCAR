package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

// RH-016 AC1: a synthetic farming pattern holds the subsidy, and — the half that
// matters most — the ride itself still gets priced and persisted. A fraud hold is
// a money decision, never a reason to strand a passenger.
func TestBuildOfferSnapshot_RepeatedShortTripsHoldIncentiveWithoutBlockingOrder(t *testing.T) {
	bandID := uuid.New()
	order := rideDispatchOrder(t, bandID)
	driverID := uuid.New()
	now := time.Now()

	// Three prior sub-500 m trips that each collected a subsidy: that is the
	// pattern the rule exists to catch, and it also trips the harvest signal
	// because every one of them was paid.
	trips := make([]domain.CourierTripSummary, 0, 3)
	for i := 0; i < 3; i++ {
		trips = append(trips, domain.CourierTripSummary{
			OrderID:            uuid.New().String(),
			CustomerID:         uuid.New().String(),
			CourierID:          driverID.String(),
			DistanceMetres:     300,
			HadPickupIncentive: true,
			OccurredAt:         now.Add(-time.Duration(i+1) * time.Hour),
		})
	}

	pricing := &rideDispatchPricingStub{
		policy: rideDispatchPolicy(),
		promo:  &domain.RidePromoBudget{BudgetIDR: 10000},
	}
	availability := &rideDispatchAvailabilityStub{
		state:      &domain.CourierAvailabilityState{Latitude: -6.21, Longitude: 106.81},
		distanceKM: 3.0,
	}
	orderRepo := &rideDispatchOrderStub{trips: trips}
	svc, repo := newRideDispatchService(t, pricing, availability, orderRepo)

	snapshot, err := svc.BuildOfferSnapshot(context.Background(), order, driverID, 1)
	if err != nil {
		t.Fatalf("a fraud hold must not fail the offer: %v", err)
	}
	if len(repo.created) != 1 {
		t.Fatalf("persisted snapshots = %d, want 1: the order must still be offered", len(repo.created))
	}

	if snapshot.PickupIncentiveIDR != 0 {
		t.Fatalf("pickup incentive = %d, want 0 when the pattern is held", snapshot.PickupIncentiveIDR)
	}
	if snapshot.IncentiveFromCommissionIDR != 0 || snapshot.IncentiveFromPromoIDR != 0 {
		t.Fatalf("incentive split = %d/%d, want 0/0 when held",
			snapshot.IncentiveFromCommissionIDR, snapshot.IncentiveFromPromoIDR)
	}

	// The fare is untouched: only the subsidy is withheld.
	if snapshot.FareIDR != 30000 {
		t.Fatalf("fare = %d, want 30000: a hold must not change the fare", snapshot.FareIDR)
	}

	// The held snapshot must still be a valid, balanced offer: the driver is
	// paid fare minus commission, with no subsidy added on top.
	wantPayout := snapshot.FareIDR - snapshot.PlatformCommissionIDR
	if snapshot.DriverNetPayoutIDR != wantPayout {
		t.Fatalf("driver net = %d, want %d (fare minus commission, no subsidy)",
			snapshot.DriverNetPayoutIDR, wantPayout)
	}
	if err := snapshot.Validate(); err != nil {
		t.Fatalf("held snapshot must remain valid: %v", err)
	}
}

// RH-016 AC2: ordinary history must not withhold anything. Without this, a
// mistuned threshold would be invisible until drivers started complaining.
func TestBuildOfferSnapshot_NormalTripsKeepIncentive(t *testing.T) {
	bandID := uuid.New()
	order := rideDispatchOrder(t, bandID)
	driverID := uuid.New()
	now := time.Now()

	// Normal-length trips to different customers: no short-trip pattern and no
	// repeating pair.
	trips := []domain.CourierTripSummary{
		{OrderID: uuid.New().String(), CustomerID: uuid.New().String(), CourierID: driverID.String(),
			DistanceMetres: 8200, HadPickupIncentive: true, OccurredAt: now.Add(-2 * time.Hour)},
		{OrderID: uuid.New().String(), CustomerID: uuid.New().String(), CourierID: driverID.String(),
			DistanceMetres: 11400, HadPickupIncentive: true, OccurredAt: now.Add(-5 * time.Hour)},
	}

	pricing := &rideDispatchPricingStub{
		policy: rideDispatchPolicy(),
		promo:  &domain.RidePromoBudget{BudgetIDR: 10000},
	}
	availability := &rideDispatchAvailabilityStub{
		state:      &domain.CourierAvailabilityState{Latitude: -6.21, Longitude: 106.81},
		distanceKM: 3.0,
	}
	orderRepo := &rideDispatchOrderStub{trips: trips}
	svc, _ := newRideDispatchService(t, pricing, availability, orderRepo)

	snapshot, err := svc.BuildOfferSnapshot(context.Background(), order, driverID, 1)
	if err != nil {
		t.Fatalf("BuildOfferSnapshot() error = %v", err)
	}
	if snapshot.PickupIncentiveIDR != 1500 {
		t.Fatalf("pickup incentive = %d, want 1500: normal history must not withhold the subsidy",
			snapshot.PickupIncentiveIDR)
	}
}

// A failing history read must not withhold the subsidy. An outage is not
// evidence of fraud, and the next offer re-reads the history anyway.
func TestBuildOfferSnapshot_FraudHistoryReadFailureAllowsIncentive(t *testing.T) {
	order := rideDispatchOrder(t, uuid.New())
	pricing := &rideDispatchPricingStub{
		policy: rideDispatchPolicy(),
		promo:  &domain.RidePromoBudget{BudgetIDR: 10000},
	}
	availability := &rideDispatchAvailabilityStub{
		state:      &domain.CourierAvailabilityState{Latitude: -6.21, Longitude: 106.81},
		distanceKM: 3.0,
	}
	orderRepo := &rideDispatchOrderStub{tripsErr: errors.New("history table unavailable")}
	svc, _ := newRideDispatchService(t, pricing, availability, orderRepo)

	snapshot, err := svc.BuildOfferSnapshot(context.Background(), order, uuid.New(), 1)
	if err != nil {
		t.Fatalf("BuildOfferSnapshot() error = %v", err)
	}
	if snapshot.PickupIncentiveIDR != 1500 {
		t.Fatalf("pickup incentive = %d, want 1500 when the history read fails",
			snapshot.PickupIncentiveIDR)
	}
}
