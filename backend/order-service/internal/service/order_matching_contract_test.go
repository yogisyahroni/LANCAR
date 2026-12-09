package service

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

type matchingAvailabilityStub struct {
	domain.AvailabilityRepository
	state          *domain.CourierAvailabilityState
	stateByCourier map[string]*domain.CourierAvailabilityState
	capable        []*domain.NearbyCourier
	distanceKM     float64
	remainingMins  int
	stateLookupErr error
}

func (s *matchingAvailabilityStub) FindCouriersByCapability(context.Context, string, float64, float64, float64) ([]*domain.NearbyCourier, error) {
	return s.capable, nil
}

func (s *matchingAvailabilityStub) GetAvailabilityState(_ context.Context, courierID string) (*domain.CourierAvailabilityState, error) {
	// This stub intentionally supports both a default row and per-courier rows.
	// The production repository returns one authoritative row per courier.
	return s.getState(courierID)
}

func (s *matchingAvailabilityStub) getState(courierID string) (*domain.CourierAvailabilityState, error) {
	if state, ok := s.stateByCourier[courierID]; ok {
		return state, nil
	}
	return s.state, s.stateLookupErr
}

func (s *matchingAvailabilityStub) EstimateDistanceKM(context.Context, float64, float64, float64, float64) (float64, error) {
	return s.distanceKM, nil
}

func (s *matchingAvailabilityStub) GetActiveOrderRemainingMinutes(context.Context, string) (int, error) {
	return s.remainingMins, nil
}

func TestMatchingCapabilityCode_UsesPersistedOrderContract(t *testing.T) {
	tests := []struct {
		name  string
		order *domain.Order
		want  string
	}{
		{name: "food subtype", order: &domain.Order{ServiceSubType: "food_delivery"}, want: "food_delivery"},
		{name: "legacy package category", order: &domain.Order{ServiceCategory: domain.CanonicalPackageOnDemand}, want: "on_demand"},
		{name: "unknown record", order: &domain.Order{Model: "legacy_unknown"}, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := matchingCapabilityCode(tt.order); got != tt.want {
				t.Fatalf("matchingCapabilityCode() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestProviderSearchCatalogCode_MapsRideToAdminCatalogRow(t *testing.T) {
	tests := []struct {
		name  string
		order *domain.Order
		want  string
	}{
		{name: "ride model maps to can_ride", order: &domain.Order{Model: "ride_hailing"}, want: "can_ride"},
		{name: "ride service code maps to can_ride", order: &domain.Order{ServiceCode: "ride_hailing"}, want: "can_ride"},
		{name: "food keeps its own catalog code", order: &domain.Order{ServiceSubType: "food_delivery"}, want: "food_delivery"},
		{name: "explicit code wins", order: &domain.Order{ServiceCode: "can_ride", Model: "ride_hailing"}, want: "can_ride"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := providerSearchCatalogCode(tt.order); got != tt.want {
				t.Fatalf("providerSearchCatalogCode() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFilterEligibleDispatchCouriers_RejectsBusyAndKeepsConditional(t *testing.T) {
	order := &domain.Order{
		ID:             "order-1",
		ServiceSubType: "food_delivery",
		PickupLat:      -6.2,
		PickupLng:      106.8,
	}
	stub := &matchingAvailabilityStub{
		capable: []*domain.NearbyCourier{
			{CourierID: "busy"},
			{CourierID: "conditional"},
		},
		distanceKM:    1.2,
		remainingMins: 20,
		stateByCourier: map[string]*domain.CourierAvailabilityState{
			"busy":        {CurrentState: domain.AvailabilityStateInTransit},
			"conditional": {CurrentState: domain.AvailabilityStateNavigatingToPickup},
		},
	}
	service := &orderServiceImpl{orderServiceRepoDeps: orderServiceRepoDeps{availabilityRepo: stub}}
	got := service.filterEligibleDispatchCouriers(context.Background(), order, []string{"busy", "conditional"}, 3)
	if len(got) != 1 || got[0] != "conditional" {
		t.Fatalf("eligible couriers = %v, want [conditional]", got)
	}
}

func TestCourierAvailableForMatching_AllowsOnlyIdleOrSafeConditional(t *testing.T) {
	ctx := context.Background()
	service := &orderServiceImpl{orderServiceRepoDeps: orderServiceRepoDeps{availabilityRepo: &matchingAvailabilityStub{
		state:         &domain.CourierAvailabilityState{CurrentState: domain.AvailabilityStateNavigatingToPickup},
		distanceKM:    1.2,
		remainingMins: 20,
	}}}
	if !service.courierAvailableForMatching(ctx, &domain.Order{ID: "order-1"}, "courier-1", -6.2, 106.8) {
		t.Fatal("safe conditional courier should be eligible")
	}

	service.availabilityRepo = &matchingAvailabilityStub{
		state: &domain.CourierAvailabilityState{CurrentState: domain.AvailabilityStateInTransit},
	}
	if service.courierAvailableForMatching(ctx, &domain.Order{ID: "order-1"}, "courier-2", -6.2, 106.8) {
		t.Fatal("in-transit courier must not be eligible")
	}
}

func TestCourierAvailableForMatching_FailsClosedOnRepositoryError(t *testing.T) {
	service := &orderServiceImpl{orderServiceRepoDeps: orderServiceRepoDeps{availabilityRepo: &matchingAvailabilityStub{
		stateLookupErr: errors.New("connection reset by peer"),
	}}}
	if service.courierAvailableForMatching(context.Background(), &domain.Order{ID: "order-1"}, "courier-1", -6.2, 106.8) {
		t.Fatal("courier must be excluded when the availability state cannot be read")
	}
}

func TestCourierAvailableForMatching_FailsClosedOnMissingStateRow(t *testing.T) {
	service := &orderServiceImpl{orderServiceRepoDeps: orderServiceRepoDeps{availabilityRepo: &matchingAvailabilityStub{
		stateLookupErr: sql.ErrNoRows,
	}}}
	if service.courierAvailableForMatching(context.Background(), &domain.Order{ID: "order-1"}, "courier-1", -6.2, 106.8) {
		t.Fatal("courier without an availability state row must be excluded from dispatch")
	}
}

func TestFilterEligibleDispatchCouriers_ExcludesCourierWithStateError(t *testing.T) {
	order := &domain.Order{
		ID:             "order-1",
		ServiceSubType: "food_delivery",
		PickupLat:      -6.2,
		PickupLng:      106.8,
	}
	stub := &matchingAvailabilityStub{
		capable:        []*domain.NearbyCourier{{CourierID: "healthy"}, {CourierID: "broken"}},
		state:          &domain.CourierAvailabilityState{CurrentState: domain.AvailabilityStateIdle},
		stateLookupErr: errors.New("database unavailable"),
		stateByCourier: map[string]*domain.CourierAvailabilityState{
			"healthy": {CurrentState: domain.AvailabilityStateIdle},
		},
	}
	service := &orderServiceImpl{orderServiceRepoDeps: orderServiceRepoDeps{availabilityRepo: stub}}
	got := service.filterEligibleDispatchCouriers(context.Background(), order, []string{"healthy", "broken"}, 3)
	if len(got) != 1 || got[0] != "healthy" {
		t.Fatalf("eligible couriers = %v, want [healthy]", got)
	}
}

type rideDispatchGateStub struct {
	domain.RideDispatchService
	eligible bool
	err      error
	calls    int
}

func (s *rideDispatchGateStub) ChainedOfferEligible(context.Context, *domain.Order, uuid.UUID) (bool, error) {
	s.calls++
	return s.eligible, s.err
}

// AC RH-005: the ride gate is fail-closed. A driver whose chained eligibility
// cannot be proven never becomes a candidate.
func TestCourierAvailableForMatching_RideChainedGateFailsClosed(t *testing.T) {
	ctx := context.Background()
	order := &domain.Order{ID: "order-ride", ServiceCategory: domain.CanonicalRideHailing}
	busy := &domain.CourierAvailabilityState{CurrentState: domain.AvailabilityStateNavigatingToPickup}

	newService := func(gate domain.RideDispatchService) *orderServiceImpl {
		return &orderServiceImpl{
			orderServiceRepoDeps:   orderServiceRepoDeps{availabilityRepo: &matchingAvailabilityStub{state: busy}},
			orderServiceDomainDeps: orderServiceDomainDeps{rideDispatchSvc: gate},
		}
	}

	t.Run("eligible chained driver passes", func(t *testing.T) {
		if !newService(&rideDispatchGateStub{eligible: true}).courierAvailableForMatching(ctx, order, uuid.New().String(), -6.2, 106.8) {
			t.Fatal("an eligible chained driver must be dispatchable")
		}
	})

	t.Run("ineligible chained driver excluded", func(t *testing.T) {
		if newService(&rideDispatchGateStub{eligible: false}).courierAvailableForMatching(ctx, order, uuid.New().String(), -6.2, 106.8) {
			t.Fatal("an ineligible chained driver must be excluded")
		}
	})

	t.Run("eligibility error excluded", func(t *testing.T) {
		gate := &rideDispatchGateStub{eligible: true, err: errors.New("active trip unreadable")}
		if newService(gate).courierAvailableForMatching(ctx, order, uuid.New().String(), -6.2, 106.8) {
			t.Fatal("a driver must be excluded when chained eligibility cannot be read")
		}
	})

	t.Run("unwired ride service excluded", func(t *testing.T) {
		if newService(nil).courierAvailableForMatching(ctx, order, uuid.New().String(), -6.2, 106.8) {
			t.Fatal("without the ride service there is no proof, so the driver must be excluded")
		}
	})

	t.Run("non uuid driver excluded without lookup", func(t *testing.T) {
		gate := &rideDispatchGateStub{eligible: true}
		if newService(gate).courierAvailableForMatching(ctx, order, "courier-1", -6.2, 106.8) {
			t.Fatal("a non-uuid driver id cannot be a ride driver")
		}
		if gate.calls != 0 {
			t.Fatalf("eligibility lookup calls = %d, want 0", gate.calls)
		}
	})
}
