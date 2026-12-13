package handler

import (
	"encoding/json"
	"net/http"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
)

type TrackingHandler struct {
	trackingSvc domain.TrackingService
}

func NewTrackingHandler(svc domain.TrackingService) *TrackingHandler {
	return &TrackingHandler{trackingSvc: svc}
}

func (h *TrackingHandler) UpdateLocation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		middleware.WriteError(w, http.StatusMethodNotAllowed, "ERR_METHOD_NOT_ALLOWED", "Method not allowed", middleware.GetCorrelationID(r.Context()))
		return
	}

	var req domain.CourierLocationUpdate
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_INVALID_BODY", "Invalid JSON payload", middleware.GetCorrelationID(r.Context()))
		return
	}

	// In a real scenario, the courier ID could come from the JWT token.
	// We'll trust the payload for now.
	userID, ok := r.Context().Value(middleware.UserIDKey).(string)
	if ok && userID != "" {
		if u, err := uuid.Parse(userID); err == nil {
			// If it's a real user token, enforce courierID match.
			req.CourierID = u
		}
	}

	if err := h.trackingSvc.UpdateLocation(r.Context(), req); err != nil {
		if domain.IsInvalidGPSFix(err) {
			// Retrying identical payload cannot fix this, so it is a client error.
			middleware.WriteError(w, http.StatusBadRequest, "ERR_GPS_INVALID_FIX", err.Error(), middleware.GetCorrelationID(r.Context()))
			return
		}
		middleware.WriteError(w, http.StatusInternalServerError, "ERR_INTERNAL", err.Error(), middleware.GetCorrelationID(r.Context()))
		return
	}

	middleware.WriteSuccess(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *TrackingHandler) SyncLocations(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		middleware.WriteError(w, http.StatusMethodNotAllowed, "ERR_METHOD_NOT_ALLOWED", "Method not allowed", middleware.GetCorrelationID(r.Context()))
		return
	}

	var req domain.CourierLocationSyncRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_INVALID_BODY", "Invalid JSON payload", middleware.GetCorrelationID(r.Context()))
		return
	}

	// Authenticated session mapping for automatic CourierID locking
	userID, ok := r.Context().Value(middleware.UserIDKey).(string)
	if ok && userID != "" {
		if u, err := uuid.Parse(userID); err == nil {
			req.CourierID = u
		}
	}

	result, err := h.trackingSvc.SyncLocations(r.Context(), req)
	if err != nil {
		if domain.IsInvalidGPSFix(err) {
			middleware.WriteError(w, http.StatusBadRequest, "ERR_GPS_INVALID_FIX", err.Error(), middleware.GetCorrelationID(r.Context()))
			return
		}
		middleware.WriteError(w, http.StatusInternalServerError, "ERR_INTERNAL", err.Error(), middleware.GetCorrelationID(r.Context()))
		return
	}

	// Report what was actually stored. synced_count is kept for existing clients
	// and now means "accepted", with rejected_fixes naming the remainder so a
	// phone can alert on fixes that will never land.
	middleware.WriteSuccess(w, http.StatusOK, map[string]interface{}{
		"success":        true,
		"synced_count":   result.Accepted,
		"accepted_count": result.Accepted,
		"rejected_count": result.Rejected,
	})
}

func (h *TrackingHandler) GetTracking(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		middleware.WriteError(w, http.StatusMethodNotAllowed, "ERR_METHOD_NOT_ALLOWED", "Method not allowed", middleware.GetCorrelationID(r.Context()))
		return
	}

	orderIDStr := r.URL.Query().Get("order_id")
	if orderIDStr == "" {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_MISSING_ORDER_ID", "order_id query parameter is required", middleware.GetCorrelationID(r.Context()))
		return
	}

	orderID, err := uuid.Parse(orderIDStr)
	if err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_INVALID_ORDER_ID", "order_id is not a valid UUID", middleware.GetCorrelationID(r.Context()))
		return
	}

	resp, err := h.trackingSvc.GetTrackingByOrder(r.Context(), orderID)
	if err != nil {
		middleware.WriteError(w, http.StatusNotFound, "ERR_NOT_FOUND", err.Error(), middleware.GetCorrelationID(r.Context()))
		return
	}

	middleware.WriteSuccess(w, http.StatusOK, resp)
}

func (h *TrackingHandler) GetPublicTracking(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		middleware.WriteError(w, http.StatusMethodNotAllowed, "ERR_METHOD_NOT_ALLOWED", "Method not allowed", middleware.GetCorrelationID(r.Context()))
		return
	}

	resi := r.URL.Query().Get("resi")
	if resi == "" {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_MISSING_RESI", "resi query parameter is required", middleware.GetCorrelationID(r.Context()))
		return
	}

	resp, err := h.trackingSvc.GetPublicTracking(r.Context(), resi)
	if err != nil {
		// Log error, but return generic not found for security
		middleware.WriteError(w, http.StatusNotFound, "ERR_NOT_FOUND", "Tracking not found", middleware.GetCorrelationID(r.Context()))
		return
	}

	middleware.WriteSuccess(w, http.StatusOK, resp)
}
