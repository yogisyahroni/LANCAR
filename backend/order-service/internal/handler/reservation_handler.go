package handler

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
)

// PARITY-2026-009 - surface HTTP untuk reservasi meja dine-in.
//
// Route customer memakai AuthMiddleware (JWT) dan route merchant memakai
// X-Internal-Api-Key karena merchant-service yang memegang sesi portal. Semua
// aturan bisnis tetap di domain.ReservationService supaya tidak ada dua tafsir
// slot/kapasitas/pembatalan.
type ReservationHandler struct {
	svc            domain.ReservationService
	internalAPIKey string
}

func NewReservationHandler(svc domain.ReservationService) *ReservationHandler {
	return &ReservationHandler{svc: svc, internalAPIKey: os.Getenv("INTERNAL_API_KEY")}
}

func writeReservationJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if payload != nil {
		_ = json.NewEncoder(w).Encode(payload)
	}
}

func decodeReservationBody(w http.ResponseWriter, r *http.Request, target interface{}) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := decoder.Decode(target); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", "Invalid request body", middleware.GetCorrelationID(r.Context()))
		return false
	}
	return true
}

func (h *ReservationHandler) requireService(w http.ResponseWriter, r *http.Request) bool {
	if h.svc == nil {
		middleware.WriteError(w, http.StatusInternalServerError, "ERR_INTERNAL", "Terjadi kesalahan internal. Silakan coba lagi.", middleware.GetCorrelationID(r.Context()))
		return false
	}
	return true
}

// Availability: GET /api/v1/dining/availability?merchant_id=&branch_id=&date=
func (h *ReservationHandler) Availability(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		middleware.WriteError(w, http.StatusMethodNotAllowed, "ERR_METHOD_NOT_ALLOWED", "Method not allowed", middleware.GetCorrelationID(r.Context()))
		return
	}
	if !h.requireService(w, r) {
		return
	}
	query := r.URL.Query()
	availability, err := h.svc.Availability(r.Context(), query.Get("merchant_id"), query.Get("branch_id"), query.Get("date"))
	if err != nil {
		userSafeError(w, r, err, http.StatusInternalServerError)
		return
	}
	writeReservationJSON(w, http.StatusOK, availability)
}

// CreateReservation: POST /api/v1/dining/reservations
func (h *ReservationHandler) CreateReservation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		middleware.WriteError(w, http.StatusMethodNotAllowed, "ERR_METHOD_NOT_ALLOWED", "Method not allowed", middleware.GetCorrelationID(r.Context()))
		return
	}
	if !h.requireService(w, r) {
		return
	}
	customerID := middleware.GetUserIDFromContext(r.Context())
	if strings.TrimSpace(customerID) == "" {
		middleware.WriteError(w, http.StatusUnauthorized, "ERR_UNAUTHORIZED", "Sesi tidak valid", middleware.GetCorrelationID(r.Context()))
		return
	}
	var req domain.CreateReservationRequest
	if !decodeReservationBody(w, r, &req) {
		return
	}
	reservation, err := h.svc.CreateReservation(r.Context(), customerID, req)
	if err != nil {
		userSafeError(w, r, err, http.StatusInternalServerError)
		return
	}
	writeReservationJSON(w, http.StatusCreated, reservation)
}

// ListMyReservations: GET /api/v1/dining/reservations
func (h *ReservationHandler) ListMyReservations(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		middleware.WriteError(w, http.StatusMethodNotAllowed, "ERR_METHOD_NOT_ALLOWED", "Method not allowed", middleware.GetCorrelationID(r.Context()))
		return
	}
	if !h.requireService(w, r) {
		return
	}
	customerID := middleware.GetUserIDFromContext(r.Context())
	if strings.TrimSpace(customerID) == "" {
		middleware.WriteError(w, http.StatusUnauthorized, "ERR_UNAUTHORIZED", "Sesi tidak valid", middleware.GetCorrelationID(r.Context()))
		return
	}
	reservations, err := h.svc.ListCustomerReservations(r.Context(), customerID)
	if err != nil {
		userSafeError(w, r, err, http.StatusInternalServerError)
		return
	}
	writeReservationJSON(w, http.StatusOK, map[string]interface{}{"items": reservations})
}

// CancelReservation: POST /api/v1/dining/reservations/{id}/cancel
func (h *ReservationHandler) CancelReservation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		middleware.WriteError(w, http.StatusMethodNotAllowed, "ERR_METHOD_NOT_ALLOWED", "Method not allowed", middleware.GetCorrelationID(r.Context()))
		return
	}
	if !h.requireService(w, r) {
		return
	}
	customerID := middleware.GetUserIDFromContext(r.Context())
	if strings.TrimSpace(customerID) == "" {
		middleware.WriteError(w, http.StatusUnauthorized, "ERR_UNAUTHORIZED", "Sesi tidak valid", middleware.GetCorrelationID(r.Context()))
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	if !decodeReservationBody(w, r, &req) {
		return
	}
	reservation, err := h.svc.CancelReservation(r.Context(), customerID, r.PathValue("id"), req.Reason)
	if err != nil {
		userSafeError(w, r, err, http.StatusInternalServerError)
		return
	}
	writeReservationJSON(w, http.StatusOK, reservation)
}

// CreateDineInOrder: POST /api/v1/dining/reservations/{id}/order
func (h *ReservationHandler) CreateDineInOrder(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		middleware.WriteError(w, http.StatusMethodNotAllowed, "ERR_METHOD_NOT_ALLOWED", "Method not allowed", middleware.GetCorrelationID(r.Context()))
		return
	}
	if !h.requireService(w, r) {
		return
	}
	customerID := middleware.GetUserIDFromContext(r.Context())
	if strings.TrimSpace(customerID) == "" {
		middleware.WriteError(w, http.StatusUnauthorized, "ERR_UNAUTHORIZED", "Sesi tidak valid", middleware.GetCorrelationID(r.Context()))
		return
	}
	order, err := h.svc.CreateDineInOrder(r.Context(), customerID, r.PathValue("id"))
	if err != nil {
		userSafeError(w, r, err, http.StatusInternalServerError)
		return
	}
	writeReservationJSON(w, http.StatusCreated, order)
}

// --- internal merchant routes ---------------------------------------------

func (h *ReservationHandler) requireInternal(w http.ResponseWriter, r *http.Request, action string) bool {
	if !middleware.RequireInternalAPIKey(r, h.internalAPIKey, r.Header.Get("X-Internal-Api-Key"), action) {
		middleware.WriteError(w, http.StatusUnauthorized, "ERR_UNAUTHORIZED", "internal access required", middleware.GetCorrelationID(r.Context()))
		return false
	}
	return h.requireService(w, r)
}

// InternalListTables: GET /api/v1/internal/dining/tables?merchant_id=&branch_id=
func (h *ReservationHandler) InternalListTables(w http.ResponseWriter, r *http.Request) {
	if !h.requireInternal(w, r, "dining.tables.list") {
		return
	}
	query := r.URL.Query()
	tables, err := h.svc.ListDiningTables(r.Context(), query.Get("merchant_id"), query.Get("branch_id"))
	if err != nil {
		userSafeError(w, r, err, http.StatusInternalServerError)
		return
	}
	writeReservationJSON(w, http.StatusOK, map[string]interface{}{"items": tables})
}

// InternalCreateTable: POST /api/v1/internal/dining/tables
func (h *ReservationHandler) InternalCreateTable(w http.ResponseWriter, r *http.Request) {
	if !h.requireInternal(w, r, "dining.tables.create") {
		return
	}
	var req domain.CreateDiningTableRequest
	if !decodeReservationBody(w, r, &req) {
		return
	}
	table, err := h.svc.CreateDiningTable(r.Context(), req)
	if err != nil {
		userSafeError(w, r, err, http.StatusInternalServerError)
		return
	}
	writeReservationJSON(w, http.StatusCreated, table)
}

// InternalUpdateTable: PATCH /api/v1/internal/dining/tables/{id}
func (h *ReservationHandler) InternalUpdateTable(w http.ResponseWriter, r *http.Request) {
	if !h.requireInternal(w, r, "dining.tables.update") {
		return
	}
	var req domain.UpdateDiningTableRequest
	if !decodeReservationBody(w, r, &req) {
		return
	}
	table, err := h.svc.UpdateDiningTable(r.Context(), r.URL.Query().Get("merchant_id"), r.PathValue("id"), req)
	if err != nil {
		userSafeError(w, r, err, http.StatusInternalServerError)
		return
	}
	writeReservationJSON(w, http.StatusOK, table)
}

// InternalAvailability: GET /api/v1/internal/dining/availability?merchant_id=&branch_id=&date=
func (h *ReservationHandler) InternalAvailability(w http.ResponseWriter, r *http.Request) {
	if !h.requireInternal(w, r, "dining.availability.read") {
		return
	}
	query := r.URL.Query()
	availability, err := h.svc.Availability(r.Context(), query.Get("merchant_id"), query.Get("branch_id"), query.Get("date"))
	if err != nil {
		userSafeError(w, r, err, http.StatusInternalServerError)
		return
	}
	writeReservationJSON(w, http.StatusOK, availability)
}

// InternalListReservations: GET /api/v1/internal/dining/reservations?merchant_id=&branch_id=&date=
func (h *ReservationHandler) InternalListReservations(w http.ResponseWriter, r *http.Request) {
	if !h.requireInternal(w, r, "dining.reservations.list") {
		return
	}
	query := r.URL.Query()
	reservations, err := h.svc.ListBranchReservations(r.Context(), query.Get("merchant_id"), query.Get("branch_id"), query.Get("date"))
	if err != nil {
		userSafeError(w, r, err, http.StatusInternalServerError)
		return
	}
	writeReservationJSON(w, http.StatusOK, map[string]interface{}{"items": reservations})
}

// InternalMarkNoShow: POST /api/v1/internal/dining/reservations/{id}/no-show
func (h *ReservationHandler) InternalMarkNoShow(w http.ResponseWriter, r *http.Request) {
	if !h.requireInternal(w, r, "dining.reservations.no_show") {
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	if !decodeReservationBody(w, r, &req) {
		return
	}
	reservation, err := h.svc.MarkNoShow(r.Context(), r.URL.Query().Get("merchant_id"), r.PathValue("id"), req.Reason)
	if err != nil {
		userSafeError(w, r, err, http.StatusInternalServerError)
		return
	}
	writeReservationJSON(w, http.StatusOK, reservation)
}
