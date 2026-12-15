package handler

import (
	"context"
	"net/http"
	"time"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
)

// RH-017 (paket 10) scope item 1: the driver-facing no-show check.
//
// EvaluateRideNoShow starts its wait clock at driver arrival, never at
// acceptance, so a driver stuck in traffic does not consume the passenger's
// patience. That clock needs a persisted arrival moment, which is why
// orders.driver_arrived_at had to exist before this endpoint could be honest.
//
// The endpoint reports the decision AND, once the passenger is confirmed absent,
// closes the ride through the edge that already exists.
//
// There is no `no_show` member in the ride transition matrix and this handler
// does not invent one: a state the rest of the system does not understand would
// be worse than the gap it fills. The matrix does allow
// driver_arrived -> cancelled_by_customer, so a confirmed absence uses that edge.
//
// The actor is the platform, not the courier. The driver reports an absence; the
// ride is closed as a customer-side cancellation because that is what happened.
// Booking it as "the driver cancelled" would misattribute the reason on every
// later report and would also credit the driver flow's own compensation rules,
// which do not apply to a passenger who never appeared.
//
// Reporting before acting is deliberate: a ride still within the wait window
// writes nothing at all, so polling this endpoint from the driver app is free.

// RideNoShowOrderReader is the read this endpoint performs.
type RideNoShowOrderReader interface {
	GetOrder(ctx context.Context, orderID string) (*domain.Order, error)
}

// RideNoShowHandler serves POST /api/v1/ride/orders/{id}/no-show.
type RideNoShowHandler struct {
	orders RideNoShowOrderReader
	// now is injectable so the waiting/confirmed boundary can be pinned by a
	// test instead of slept through.
	now func() time.Time
	// change performs the state change once the passenger is confirmed absent.
	// Optional: without it the endpoint still reports, so read-only deployments
	// and existing callers keep working. Nil means "report only".
	change RideCancelTransition
}

func NewRideNoShowHandler(orders RideNoShowOrderReader, change ...RideCancelTransition) *RideNoShowHandler {
	h := &RideNoShowHandler{orders: orders, now: time.Now}
	if len(change) > 0 {
		h.change = change[0]
	}
	return h
}

// Check handles the request.
func (h *RideNoShowHandler) Check(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	correlationID := middleware.GetCorrelationID(ctx)

	if r.Method != http.MethodPost {
		middleware.WriteError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed", correlationID)
		return
	}

	orderID := r.PathValue("id")
	if orderID == "" {
		middleware.WriteError(w, http.StatusBadRequest, "INVALID_REQUEST", "Order ID is required", correlationID)
		return
	}

	userID := middleware.GetUserIDFromContext(ctx)
	if userID == "" {
		middleware.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required", correlationID)
		return
	}
	role := middleware.GetRoleFromContext(ctx)

	// Only the assigned driver asks this question. A passenger polling it would
	// be able to probe the driver's arrival timing, and an unrelated account has
	// no business reading the trip at all.
	if role != "courier" {
		middleware.WriteError(w, http.StatusForbidden, "RIDE_NO_SHOW_DRIVER_ONLY",
			"Only the assigned driver can check for a no-show", correlationID)
		return
	}

	order, err := h.orders.GetOrder(ctx, orderID)
	if err != nil || order == nil {
		middleware.WriteError(w, http.StatusNotFound, "RIDE_ORDER_NOT_FOUND", "That ride was not found", correlationID)
		return
	}

	if !domain.OwnershipOf(order).IsAssignedCourier(userID) {
		middleware.WriteError(w, http.StatusForbidden, "RIDE_NO_SHOW_FORBIDDEN",
			"This ride is not assigned to you", correlationID)
		return
	}

	// A passenger already in the car is never a no-show, whatever the clock says.
	aboard := order.Status == domain.StatusOnTrip

	decision, err := domain.EvaluateRideNoShow(
		order.DriverArrivedAt,
		h.now(),
		aboard,
		domain.DefaultRideCancellationPolicy(),
	)
	if err != nil {
		// The one honest cause is a trip that reached "on_trip" without anyone
		// marking arrival. Reporting a stable reason beats a 500 the driver app
		// cannot explain.
		middleware.WriteError(w, http.StatusConflict, "RIDE_NO_SHOW_NOT_ARMED",
			"Arrival was never recorded for this ride", correlationID)
		return
	}

	// A confirmed absence closes the ride. Only this outcome acts: NOT_YET is a
	// countdown and ABOARD means the passenger is in the car.
	if decision.Outcome == domain.RideNoShowConfirmed && h.change != nil {
		reason := "passenger no-show: did not appear within the wait window"
		// Idempotency is keyed on the ride, not on the polling attempt: the driver
		// app retries this endpoint, and a retry must not cancel twice.
		if changeErr := h.change(ctx, orderID, domain.StatusCancelledByCustomer, userID,
			domain.OrderActorPlatform, reason, "ride-no-show:"+orderID); changeErr != nil {
			// Reporting success here would leave the app showing "closed" while the
			// ride is still open. The decision is still returned in the message so
			// the app can explain what happened.
			middleware.WriteError(w, http.StatusConflict, "RIDE_NO_SHOW_STATE_CONFLICT",
				"The passenger was absent but the ride could not be closed: "+changeErr.Error(), correlationID)
			return
		}
	}

	middleware.WriteSuccess(w, http.StatusOK, map[string]any{
		"order_id":               order.ID,
		"outcome":                string(decision.Outcome),
		"remaining_wait_seconds": decision.RemainingWaitSeconds,
		"fee_idr":                decision.FeeIDR,
		"reason":                 decision.Reason,
		"ride_closed":            decision.Outcome == domain.RideNoShowConfirmed && h.change != nil,
	})
}
