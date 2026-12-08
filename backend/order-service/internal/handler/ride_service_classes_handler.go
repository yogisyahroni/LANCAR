package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
	"tembus/order-service/internal/service"
)

// RideServiceClassesHandler serves the customer ride class selector
// (RH-022/023, paket 06): active service classes with per-zone availability.
// All decisions live in the service layer so the zone resolution and the
// environment fixture gate stay single-sourced with /pricing/estimate.
type RideServiceClassesHandler struct {
	classesSvc *service.RideClassesService
}

func NewRideServiceClassesHandler(classesSvc *service.RideClassesService) *RideServiceClassesHandler {
	return &RideServiceClassesHandler{classesSvc: classesSvc}
}

// ListAvailable godoc
// @Summary List active ride service classes for the pickup zone
// @Description Public, rate-limited. Returns the active service classes with
// @Description per-zone availability so the customer app can render class
// @Description cards without hard-coding class codes.
// @Tags ride
// @Produce json
// @Param pickup_lat query number false "Pickup latitude (zone resolution)"
// @Param pickup_lng query number false "Pickup longitude (zone resolution)"
// @Success 200 {object} object
// @Failure 404 {object} object
// @Failure 503 {object} object
// @Router /ride/service-classes [get]
func (h *RideServiceClassesHandler) ListAvailable(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		middleware.WriteError(w, http.StatusMethodNotAllowed, "ERR_METHOD_NOT_ALLOWED", "Method not allowed", middleware.GetCorrelationID(r.Context()))
		return
	}
	pickupLat, latErr := strconv.ParseFloat(strings.TrimSpace(r.URL.Query().Get("pickup_lat")), 64)
	pickupLng, lngErr := strconv.ParseFloat(strings.TrimSpace(r.URL.Query().Get("pickup_lng")), 64)
	var lat, lng *float64
	if latErr == nil && lngErr == nil {
		lat, lng = &pickupLat, &pickupLng
	}

	result, err := h.classesSvc.ListForPickup(r.Context(), lat, lng)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrRideZoneUnresolved):
			middleware.WriteError(w, http.StatusNotFound, "ERR_RIDE_ZONE_UNRESOLVED", "Pickup location is outside any ride zone", middleware.GetCorrelationID(r.Context()))
		case errors.Is(err, domain.ErrRideClassesUnavailable):
			middleware.WriteError(w, http.StatusServiceUnavailable, "ERR_RIDE_CLASSES_UNAVAILABLE", "Ride classes are not configured", middleware.GetCorrelationID(r.Context()))
		default:
			middleware.WriteError(w, http.StatusInternalServerError, "ERR_RIDE_CLASSES_INVALID", "Ride service class rules are inconsistent", middleware.GetCorrelationID(r.Context()))
		}
		return
	}
	middleware.WriteSuccess(w, http.StatusOK, result)
}
