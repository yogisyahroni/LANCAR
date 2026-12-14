package handler

import (
	"net/http"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
)

// rideOnlyStatuses are targets only the ride lifecycle produces. When one of them
// arrives for an order that could not be loaded, the answer is 404 instead of
// falling through the parcel branches, which never inspect them.
var rideOnlyStatuses = map[domain.OrderStatus]bool{
	domain.StatusDriverArrived:       true,
	domain.StatusOnTrip:              true,
	domain.StatusCancelledByCustomer: true,
	domain.StatusCancelledByDriver:   true,
	domain.StatusCancelledNoDriver:   true,
}

// enforceRideStatusOwnership is the RH-024 gate for the generic /orders/status
// endpoint. The parcel branches below only inspect courierOnlyStatuses and
// cancellableStatuses, and no ride status is listed in either map, so without
// this gate any authenticated caller could drive a trip to completed (which
// releases money) or cancel someone else's ride.
//
// It writes the response and returns false when the request must stop.
func enforceRideStatusOwnership(w http.ResponseWriter, order *domain.Order, status domain.OrderStatus, userID, role, correlationID string) bool {
	if order == nil {
		if rideOnlyStatuses[status] {
			middleware.WriteError(w, http.StatusNotFound, "ERR_NOT_FOUND", "Order tidak ditemukan", correlationID)
			return false
		}
		return true
	}
	if !domain.IsRideOrder(order) {
		return true
	}
	if domain.IsAdminRole(role) {
		return true
	}

	ownership := domain.OwnershipOf(order)
	switch status {
	case domain.StatusAccepted:
		// The driver app claims a ride through this endpoint, so no courier is
		// assigned yet when the claim arrives. A trip already claimed by another
		// driver stays unreachable.
		if role == "courier" && (ownership.CourierID == nil || ownership.IsAssignedCourier(userID)) {
			return true
		}
	case domain.StatusDriverArrived, domain.StatusOnTrip, domain.StatusCompleted, domain.StatusCancelledByDriver:
		if ownership.MaySetCourierLifecycleStatus(userID, role) {
			return true
		}
	case domain.StatusCancelledByCustomer:
		if role == "customer" && ownership.IsCustomerOwner(userID) {
			return true
		}
	case domain.StatusCancelledNoDriver:
		// Admin only; the admin bypass above already returned.
	}
	middleware.WriteError(w, http.StatusForbidden, "ERR_FORBIDDEN", "Status ini bukan untuk order tersebut", correlationID)
	return false
}
