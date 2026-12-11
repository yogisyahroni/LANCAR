package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
)

type CourierScoreHandler struct {
	courierScoreSvc domain.CourierScoreService
}

func NewCourierScoreHandler(courierScoreSvc domain.CourierScoreService) *CourierScoreHandler {
	return &CourierScoreHandler{courierScoreSvc: courierScoreSvc}
}

type AdminOverrideScoreRequest struct {
	CourierID uuid.UUID `json:"courier_id"`
	NewScore  float64   `json:"new_score"`
	Note      string    `json:"note"`
}

// AdminOverrideScoreDeprecatedPath serves the old /admin/relay-score/override
// path for one release window (LEG-2026-001 decision 5). Every hit is logged
// so remaining callers are visible before the alias is removed.
func (h *CourierScoreHandler) AdminOverrideScoreDeprecatedPath(w http.ResponseWriter, r *http.Request) {
	slog.WarnContext(r.Context(), "deprecated admin score override path hit; migrate callers to PUT /api/v1/admin/courier-score/override")
	h.AdminOverrideScore(w, r)
}

func (h *CourierScoreHandler) AdminOverrideScore(w http.ResponseWriter, r *http.Request) {
	// Assume admin ID is from auth header for this mock
	adminIDStr := r.Header.Get("X-User-ID")
	if adminIDStr == "" {
		middleware.WriteError(w, http.StatusUnauthorized, "ERR_UNAUTHORIZED", "Unauthorized", middleware.GetCorrelationID(r.Context()))
		return
	}

	adminID, err := uuid.Parse(adminIDStr)
	if err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", "Invalid admin ID", middleware.GetCorrelationID(r.Context()))
		return
	}

	var req AdminOverrideScoreRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", "Invalid request", middleware.GetCorrelationID(r.Context()))
		return
	}

	err = h.courierScoreSvc.AdminOverrideScore(r.Context(), req.CourierID, req.NewScore, adminID, req.Note)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "ERR_INTERNAL", "Internal server error", middleware.GetCorrelationID(r.Context()))
		return
	}

	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"message": "Courier score successfully overridden by admin",
	})
}

type AdminOverrideTierRequest struct {
	NewTier string `json:"new_tier"`
	Note    string `json:"note"`
}

func (h *CourierScoreHandler) AdminOverrideTier(w http.ResponseWriter, r *http.Request) {
	adminIDStr := r.Header.Get("X-User-ID")
	if adminIDStr == "" {
		middleware.WriteError(w, http.StatusUnauthorized, "ERR_UNAUTHORIZED", "Unauthorized", middleware.GetCorrelationID(r.Context()))
		return
	}

	adminID, err := uuid.Parse(adminIDStr)
	if err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", "Invalid admin ID", middleware.GetCorrelationID(r.Context()))
		return
	}

	courierIDStr := r.PathValue("id")
	courierID, err := uuid.Parse(courierIDStr)
	if err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", "Invalid courier ID", middleware.GetCorrelationID(r.Context()))
		return
	}

	var req AdminOverrideTierRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", "Invalid request body", middleware.GetCorrelationID(r.Context()))
		return
	}

	err = h.courierScoreSvc.AdminOverrideTier(r.Context(), courierID, req.NewTier, adminID, req.Note)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "ERR_INTERNAL", err.Error(), middleware.GetCorrelationID(r.Context()))
		return
	}

	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"message": "Courier tier successfully overridden by admin",
	})
}

func (h *CourierScoreHandler) ListCourierPerformance(w http.ResponseWriter, r *http.Request) {
	adminIDStr := r.Header.Get("X-User-ID")
	if adminIDStr == "" {
		middleware.WriteError(w, http.StatusUnauthorized, "ERR_UNAUTHORIZED", "Unauthorized", middleware.GetCorrelationID(r.Context()))
		return
	}

	limit := 10
	offset := 0
	search := r.URL.Query().Get("search")

	stats, err := h.courierScoreSvc.ListCourierPerformanceStats(r.Context(), limit, offset, search)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "ERR_INTERNAL", err.Error(), middleware.GetCorrelationID(r.Context()))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"data":    stats,
	})
}
