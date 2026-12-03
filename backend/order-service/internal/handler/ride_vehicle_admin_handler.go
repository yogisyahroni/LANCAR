package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/lib/pq"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
)

// RideVehicleAdminHandler — RH-002: admin menambah model katalog, menetapkan
// kelas layanan, dan memverifikasi kendaraan tanpa deploy. Setiap perubahan
// kelas/verifikasi menulis audit_logs lewat repository.
type RideVehicleAdminHandler struct {
	repo domain.RideVehicleRepository
}

func NewRideVehicleAdminHandler(repo domain.RideVehicleRepository) *RideVehicleAdminHandler {
	return &RideVehicleAdminHandler{repo: repo}
}

func (h *RideVehicleAdminHandler) ListCatalogModels(w http.ResponseWriter, r *http.Request) {
	models, err := h.repo.CatalogModels(r.Context(),
		strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("vehicle_type"))),
		r.URL.Query().Get("include_inactive") != "true")
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "ERR_INTERNAL", "Internal server error", middleware.GetCorrelationID(r.Context()))
		return
	}
	middleware.WriteSuccess(w, http.StatusOK, models)
}

func (h *RideVehicleAdminHandler) CreateCatalogModel(w http.ResponseWriter, r *http.Request) {
	actor, ok := rideAdminActor(w, r)
	if !ok {
		return
	}
	// Active defaults to true so a plain create is usable; an explicit false is
	// still honoured for staging a model before it is offered.
	var body struct {
		domain.RideCatalogModel
		Active *bool `json:"active"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024)).Decode(&body) != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", "Invalid request", middleware.GetCorrelationID(r.Context()))
		return
	}
	model := body.RideCatalogModel
	model.Active = body.Active == nil || *body.Active
	if err := model.Validate(); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", err.Error(), middleware.GetCorrelationID(r.Context()))
		return
	}
	saved, err := h.repo.AddCatalogModel(r.Context(), model, &actor)
	if err != nil {
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && pqErr.Code == "23505" {
			middleware.WriteError(w, http.StatusConflict, "ERR_CONFLICT", "Model already exists", middleware.GetCorrelationID(r.Context()))
			return
		}
		middleware.WriteError(w, http.StatusInternalServerError, "ERR_INTERNAL", "Internal server error", middleware.GetCorrelationID(r.Context()))
		return
	}
	middleware.WriteSuccess(w, http.StatusCreated, saved)
}

func (h *RideVehicleAdminHandler) OverrideServiceClass(w http.ResponseWriter, r *http.Request) {
	actor, ok := rideAdminActor(w, r)
	if !ok {
		return
	}
	vehicleID, ok := rideVehicleID(w, r)
	if !ok {
		return
	}
	var body struct {
		ServiceClass string `json:"service_class"`
		Reason       string `json:"reason"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8*1024)).Decode(&body) != nil ||
		strings.TrimSpace(body.ServiceClass) == "" || strings.TrimSpace(body.Reason) == "" {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", "service_class and reason are required", middleware.GetCorrelationID(r.Context()))
		return
	}
	result, err := h.repo.OverrideServiceClass(r.Context(), vehicleID, actor, body.ServiceClass, body.Reason)
	if err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", err.Error(), middleware.GetCorrelationID(r.Context()))
		return
	}
	if result == nil {
		middleware.WriteError(w, http.StatusNotFound, "ERR_NOT_FOUND", "Vehicle not found", middleware.GetCorrelationID(r.Context()))
		return
	}
	middleware.WriteSuccess(w, http.StatusOK, result)
}

func (h *RideVehicleAdminHandler) SetVerificationStatus(w http.ResponseWriter, r *http.Request) {
	actor, ok := rideAdminActor(w, r)
	if !ok {
		return
	}
	vehicleID, ok := rideVehicleID(w, r)
	if !ok {
		return
	}
	var body struct {
		Status string `json:"status"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4*1024)).Decode(&body) != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", "Invalid request", middleware.GetCorrelationID(r.Context()))
		return
	}
	result, err := h.repo.SetVerificationStatus(r.Context(), vehicleID, actor, body.Status)
	if err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", err.Error(), middleware.GetCorrelationID(r.Context()))
		return
	}
	if result == nil {
		middleware.WriteError(w, http.StatusNotFound, "ERR_NOT_FOUND", "Vehicle not found", middleware.GetCorrelationID(r.Context()))
		return
	}
	middleware.WriteSuccess(w, http.StatusOK, result)
}

func rideAdminActor(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	actor, err := uuid.Parse(middleware.GetUserIDFromContext(r.Context()))
	if err != nil {
		middleware.WriteError(w, http.StatusUnauthorized, "ERR_UNAUTHORIZED", "invalid actor", middleware.GetCorrelationID(r.Context()))
		return uuid.Nil, false
	}
	return actor, true
}

func rideVehicleID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", "invalid vehicle id", middleware.GetCorrelationID(r.Context()))
		return uuid.Nil, false
	}
	return id, true
}
