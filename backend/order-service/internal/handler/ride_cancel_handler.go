package handler

import (
	"context"
	"net/http"
	"time"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
)

// RH-017 (paket 10) scope item 1: the passenger-facing ride cancellation
// endpoint.
//
// Until now the rule in domain/ride_cancellation.go had no caller on a real
// request. The generic /api/v1/orders/status path only cancels statuses listed
// in cancellableStatuses, and that map has no `accepted` entry, so the
// after-free-window branch could never be reached from HTTP.
//
// The evaluation happens before the state change, and that order is deliberate:
// a refused cancellation (trip already started, driver already at the pickup
// point) must write nothing at all, not write and then compensate.

// RideCancelOrderReader is the read this endpoint performs.
type RideCancelOrderReader interface {
	GetOrder(ctx context.Context, orderID string) (*domain.Order, error)
}

// RideCancelTransition performs the state change once the rule has allowed it.
//
// It is a function rather than an interface because the concrete order service
// exposes UpdateStatusWithActor only through a runtime assertion (the same
// pattern parcel_handler.go uses). Keeping that assertion at wiring time lets
// this handler be tested without standing up the whole OrderService surface.
type RideCancelTransition func(ctx context.Context, orderID string, status domain.OrderStatus, actorID string, actor domain.OrderActor, reason, idempotencyKey string) error

// RideCancelHandler serves POST /api/v1/ride/orders/{id}/cancel.
type RideCancelHandler struct {
	orders RideCancelOrderReader
	change RideCancelTransition
}

func NewRideCancelHandler(orders RideCancelOrderReader, change RideCancelTransition) *RideCancelHandler {
	return &RideCancelHandler{orders: orders, change: change}
}

// Cancel handles the request.
func (h *RideCancelHandler) Cancel(w http.ResponseWriter, r *http.Request) {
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

	// A driver cancelling their own trip belongs to the driver flow, which
	// records cancelled_by_driver and its own compensation rules. Letting that
	// request land here would book it as a customer cancellation.
	if role == "courier" {
		middleware.WriteError(w, http.StatusForbidden, "RIDE_CANCEL_DRIVER_FLOW",
			"Driver cancellations use the driver flow", correlationID)
		return
	}

	order, err := h.orders.GetOrder(ctx, orderID)
	if err != nil || order == nil {
		middleware.WriteError(w, http.StatusNotFound, "RIDE_ORDER_NOT_FOUND", "That ride was not found", correlationID)
		return
	}

	// Ownership is decided by the shared RH-009 rule rather than a local copy.
	if !domain.OwnershipOf(order).MayCancel(userID, role) {
		middleware.WriteError(w, http.StatusForbidden, "RIDE_CANCEL_FORBIDDEN", "This ride does not belong to you", correlationID)
		return
	}

	decision, applicable, decisionErr := rideCancellationDecision(order, time.Now())
	if !applicable {
		middleware.WriteError(w, http.StatusBadRequest, "RIDE_CANCEL_NOT_RIDE", "That order is not a ride", correlationID)
		return
	}

	reason := decision.Reason
	if decisionErr != nil {
		// A missing acceptance timestamp is our data defect, not the passenger's
		// fault. Fail open: allow the cancellation and charge nothing rather than
		// trapping someone in a ride because a column was empty.
		if !rideCancellationMustFailOpen(decisionErr) {
			middleware.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR",
				"Failed to evaluate the cancellation", correlationID)
			return
		}
		decision = domain.RideCancellationDecision{
			Outcome: domain.RideCancelFree,
			Reason:  "acceptance timestamp unavailable; cancellation allowed without a fee",
		}
		reason = decision.Reason
	}

	// Refusal is the case the ordering above protects: no status write happens.
	if decision.Outcome == domain.RideCancelRefused {
		middleware.WriteError(w, http.StatusConflict, "RIDE_CANCEL_REFUSED", decision.Reason, correlationID)
		return
	}

	actor := domain.OrderActorCustomer
	if domain.IsAdminRole(role) {
		actor = domain.OrderActorAdmin
	}

	if err := h.change(ctx, orderID, domain.StatusCancelledByCustomer, userID, actor, reason, middleware.GetIdempotencyKey(ctx)); err != nil {
		middleware.WriteError(w, http.StatusConflict, "RIDE_CANCEL_STATE_CONFLICT",
			"That ride cannot be cancelled in its current state", correlationID)
		return
	}

	middleware.WriteSuccess(w, http.StatusOK, map[string]any{
		"status":                       string(domain.StatusCancelledByCustomer),
		"outcome":                      string(decision.Outcome),
		"fee_idr":                      decision.FeeIDR,
		"requires_driver_compensation": decision.RequiresDriverCompensation,
		"policy_version":               decision.PolicyVersion,
		"reason":                       decision.Reason,
	})
}
