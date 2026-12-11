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
// The endpoint evaluates and reports; it does not change status and it does not
// charge. There is no `no_show` member in the ride transition matrix, so
// cancelling here would mean inventing a state the rest of the system does not
// understand. The driver app uses this to show a countdown and to learn the
// moment the passenger can be marked absent; the resulting cancellation goes
// through the path that already exists.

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
}

func NewRideNoShowHandler(orders RideNoShowOrderReader) *RideNoShowHandler {
	return &RideNoShowHandler{orders: orders, now: time.Now}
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

	middleware.WriteSuccess(w, http.StatusOK, map[string]any{
		"order_id":               order.ID,
		"outcome":                string(decision.Outcome),
		"remaining_wait_seconds": decision.RemainingWaitSeconds,
		"fee_idr":                decision.FeeIDR,
		"reason":                 decision.Reason,
	})
}
