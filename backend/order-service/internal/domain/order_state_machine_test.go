package domain

import "testing"

func TestValidateOrderTransitionAllowsServiceLifecycle(t *testing.T) {
	tests := []struct {
		name     string
		current  OrderStatus
		target   OrderStatus
		actor    OrderActor
		category CanonicalServiceCategory
	}{
		{"parcel worker starts matching", StatusPendingAssignment, StatusSearching, OrderActorPlatform, CanonicalPackageOnDemand},
		{"food merchant starts preparation", StatusPendingMerchant, StatusPreparing, OrderActorMerchant, CanonicalFood},
		{"courier completes delivery", StatusDelivering, StatusDelivered, OrderActorCourier, CanonicalPackageOnDemand},
		{"carrier advances aggregator", StatusPickedUp, StatusDelivering, OrderActorCarrier, CanonicalAggregator},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidateOrderTransition(tt.current, tt.target, tt.actor, tt.category); err != nil {
				t.Fatalf("expected transition to be allowed: %v", err)
			}
		})
	}
}

func TestValidateOrderTransitionRejectsUnauthorizedAndInvalidEdges(t *testing.T) {
	if err := ValidateOrderTransition(StatusDelivering, StatusDelivered, OrderActorCustomer, CanonicalPackageOnDemand); err == nil {
		t.Fatal("customer must not complete delivery")
	}
	if err := ValidateOrderTransition(StatusPendingPayment, StatusDelivered, OrderActorPlatform, CanonicalPackageOnDemand); err == nil {
		t.Fatal("pending payment must not jump directly to delivered")
	}
	if err := ValidateOrderTransition(StatusDelivered, StatusDelivering, OrderActorPlatform, CanonicalPackageOnDemand); err == nil {
		t.Fatal("delivered must remain terminal")
	}
	if err := ValidateOrderTransition(StatusPendingMerchant, StatusPreparing, OrderActorMerchant, CanonicalPackageOnDemand); err == nil {
		t.Fatal("merchant preparation is only valid for food")
	}
}

func TestValidateOrderTransitionSameStateIsIdempotent(t *testing.T) {
	if err := ValidateOrderTransition(StatusDelivered, StatusDelivered, OrderActorCustomer, CanonicalPackageOnDemand); err != nil {
		t.Fatalf("same-state replay should be idempotent: %v", err)
	}
}

func TestValidateRideTransitionAllowsRideLifecycle(t *testing.T) {
	tests := []struct {
		name    string
		current OrderStatus
		target  OrderStatus
		actor   OrderActor
	}{
		{"driver accepts trip", StatusSearching, StatusAccepted, OrderActorCourier},
		{"driver arrives at pickup", StatusAccepted, StatusDriverArrived, OrderActorCourier},
		{"driver starts trip", StatusDriverArrived, StatusOnTrip, OrderActorCourier},
		{"driver completes trip", StatusOnTrip, StatusCompleted, OrderActorCourier},
		{"customer cancels while searching", StatusSearching, StatusCancelledByCustomer, OrderActorCustomer},
		{"driver cancels after acceptance", StatusAccepted, StatusCancelledByDriver, OrderActorCourier},
		{"platform expires without a driver", StatusSearching, StatusCancelledNoDriver, OrderActorPlatform},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidateOrderTransition(tt.current, tt.target, tt.actor, CanonicalRideHailing); err != nil {
				t.Fatalf("expected ride transition to be allowed: %v", err)
			}
		})
	}
}

func TestValidateRideTransitionRejectsPackageEdgesAndWrongActors(t *testing.T) {
	tests := []struct {
		name    string
		current OrderStatus
		target  OrderStatus
		actor   OrderActor
	}{
		{"package delivered edge is not a ride edge", StatusOnTrip, StatusDelivered, OrderActorCourier},
		{"ride skips driver arrival", StatusAccepted, StatusOnTrip, OrderActorCourier},
		{"ride skips acceptance", StatusSearching, StatusDriverArrived, OrderActorCourier},
		{"customer may not start trip", StatusDriverArrived, StatusOnTrip, OrderActorCustomer},
		{"customer may not complete trip", StatusOnTrip, StatusCompleted, OrderActorCustomer},
		{"driver may not cancel after trip started", StatusOnTrip, StatusCancelledByDriver, OrderActorCourier},
		{"customer may not cancel after trip started", StatusOnTrip, StatusCancelledByCustomer, OrderActorCustomer},
		{"no driver cancellation after acceptance", StatusAccepted, StatusCancelledNoDriver, OrderActorPlatform},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidateOrderTransition(tt.current, tt.target, tt.actor, CanonicalRideHailing); err == nil {
				t.Fatalf("expected ride transition to be rejected")
			}
		})
	}
}

func TestRideTerminalStatusesCannotMoveBackward(t *testing.T) {
	for _, terminal := range []OrderStatus{
		StatusCompleted, StatusCancelledByCustomer, StatusCancelledByDriver, StatusCancelledNoDriver,
	} {
		if !IsTerminalOrderStatus(terminal) {
			t.Fatalf("%s must be terminal", terminal)
		}
		if err := ValidateOrderTransition(terminal, StatusSearching, OrderActorPlatform, CanonicalRideHailing); err == nil {
			t.Fatalf("%s must not move back to searching", terminal)
		}
	}
}

func TestRideStateMachineDoesNotLeakIntoPackageVertical(t *testing.T) {
	if err := ValidateOrderTransition(StatusSearching, StatusDriverArrived, OrderActorCourier, CanonicalPackageOnDemand); err == nil {
		t.Fatal("package vertical must not accept the ride driver_arrived edge")
	}
	if err := ValidateOrderTransition(StatusOnTrip, StatusCompleted, OrderActorCourier, CanonicalPackageOnDemand); err == nil {
		t.Fatal("package vertical must not accept the ride completed edge")
	}
	if err := ValidateOrderTransition(StatusDelivering, StatusDelivered, OrderActorCourier, CanonicalRideHailing); err == nil {
		t.Fatal("ride vertical must not accept the package delivered edge")
	}
}

func TestOrderTransitionRequestNormalizesCancellationPolicy(t *testing.T) {
	request := (OrderTransitionRequest{
		ChargeCancellationFeeTo: " Merchant ",
		RejectReason:            "  stok_habis  ",
	}).Normalized()
	if request.ChargeCancellationFeeTo != "merchant" {
		t.Fatalf("charge cancellation policy was not normalized: %q", request.ChargeCancellationFeeTo)
	}
	if request.RejectReason != "stok_habis" {
		t.Fatalf("reject reason was not trimmed: %q", request.RejectReason)
	}
}
