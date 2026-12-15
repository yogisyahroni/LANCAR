package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
)

// passengerRatingSubmitter is the slice of the order service this handler
// needs, so the handler can be tested with a one-method double.
type passengerRatingSubmitter interface {
	SubmitPassengerRating(ctx context.Context, driverUserID string, orderID string, req domain.SubmitPassengerRatingRequest) error
}

// RidePassengerRatingHandler serves the driver-to-passenger rating endpoint (F1).
type RidePassengerRatingHandler struct {
	svc passengerRatingSubmitter
}

func NewRidePassengerRatingHandler(svc passengerRatingSubmitter) *RidePassengerRatingHandler {
	return &RidePassengerRatingHandler{svc: svc}
}

// Submit handles POST /api/v1/courier/orders/{id}/passenger-rating.
//
// The driver comes from the session, never from the body, and the order from
// the path, so a driver cannot rate a passenger on someone else's trip by
// editing JSON.
func (h *RidePassengerRatingHandler) Submit(w http.ResponseWriter, r *http.Request) {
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

	driverUserID := middleware.GetUserIDFromContext(ctx)
	if driverUserID == "" {
		middleware.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required", correlationID)
		return
	}

	var req domain.SubmitPassengerRatingRequest
	// 8 KiB covers five stars, five tags and a 500-rune comment with room to
	// spare; anything larger is not a rating.
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8*1024)).Decode(&req) != nil {
		middleware.WriteError(w, http.StatusBadRequest, "INVALID_REQUEST", "Invalid passenger rating body", correlationID)
		return
	}

	if err := h.svc.SubmitPassengerRating(ctx, driverUserID, orderID, req); err != nil {
		writePassengerRatingError(w, err, correlationID)
		return
	}

	middleware.WriteSuccess(w, http.StatusCreated, map[string]string{"status": "recorded"})
}

// writePassengerRatingError maps service sentinels onto stable codes. 403 and
// 409 are separate on purpose: "not your trip" is permanent, "already rated"
// tells the client to stop offering the form.
func writePassengerRatingError(w http.ResponseWriter, err error, correlationID string) {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		middleware.WriteError(w, http.StatusNotFound, "RIDE_ORDER_NOT_FOUND", "That ride was not found", correlationID)
	case errors.Is(err, domain.ErrForbidden):
		middleware.WriteError(w, http.StatusForbidden, "PASSENGER_RATING_FORBIDDEN", "This ride was not assigned to you", correlationID)
	case errors.Is(err, domain.ErrConflict):
		middleware.WriteError(w, http.StatusConflict, "PASSENGER_RATING_ALREADY_SUBMITTED", "You already rated the passenger on this ride", correlationID)
	case errors.Is(err, domain.ErrRideRatingInvalidInput):
		middleware.WriteError(w, http.StatusBadRequest, "PASSENGER_RATING_INVALID", "That rating could not be accepted", correlationID)
	default:
		middleware.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to record the passenger rating", correlationID)
	}
}
