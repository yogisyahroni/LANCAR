package domain

// rideTransitions is the ride-hailing lifecycle table. It is kept separate from
// allowedOrderTransitions so a ride order can never accept a package edge and a
// package order can never accept a ride edge.
var rideTransitions = map[OrderStatus]map[OrderStatus]bool{
	StatusSearching: {
		StatusAccepted:            true,
		StatusCancelledByCustomer: true,
		StatusCancelledNoDriver:   true,
	},
	StatusAccepted: {
		StatusDriverArrived:       true,
		StatusCancelledByCustomer: true,
		StatusCancelledByDriver:   true,
	},
	StatusDriverArrived: {
		StatusOnTrip:              true,
		StatusCancelledByCustomer: true,
		StatusCancelledByDriver:   true,
	},
	StatusOnTrip: {
		StatusCompleted: true,
	},
}

// rideCourierTransitions are the targets a ride driver may drive. Acceptance is
// included because the driver, not the platform, claims the trip.
var rideCourierTransitions = map[OrderStatus]bool{
	StatusAccepted:          true,
	StatusDriverArrived:     true,
	StatusOnTrip:            true,
	StatusCompleted:         true,
	StatusCancelledByDriver: true,
}

// rideCustomerTransitions deliberately excludes every in-trip target. A
// customer may only cancel, and only the edge table decides from which states.
var rideCustomerTransitions = map[OrderStatus]bool{StatusCancelledByCustomer: true}

func rideActorMayTransition(actor OrderActor, target OrderStatus) bool {
	switch actor {
	case OrderActorPlatform, OrderActorAdmin:
		return true
	case OrderActorCourier:
		return rideCourierTransitions[target]
	case OrderActorCustomer:
		return rideCustomerTransitions[target]
	default:
		return false
	}
}

func orderTransitionEdgeAllowed(current, target OrderStatus, category CanonicalServiceCategory) bool {
	if category == CanonicalRideHailing {
		return rideTransitions[current][target]
	}
	return allowedOrderTransitions[current][target]
}
