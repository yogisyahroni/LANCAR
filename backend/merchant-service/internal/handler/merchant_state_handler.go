package handler

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"tembus/merchant-service/internal/domain"
)

// SetAutoAcceptOrders godoc
// @Summary Atur penerimaan pesanan otomatis
// @Tags merchant
// @Accept json
// @Produce json
// @Param request body domain.SetAutoAcceptOrdersRequest true "Pengaturan penerimaan order"
// @Success 200 {object} domain.Merchant
// @Router /merchant/order-settings/auto-accept [patch]
func (h *MerchantHandler) SetAutoAcceptOrders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPatch {
		h.respondError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	var req domain.SetAutoAcceptOrdersRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	m, err := h.svc.SetAutoAcceptOrders(r.Context(), userID, req.AutoAcceptOrders)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, m)
}

// Pause godoc
// @Summary Pause sementara (FB-107): merchant tidak terima order baru
// sampai waktu tertentu. Tidak mengubah is_open / jam operasional.
// @Tags merchant
// @Accept json
// @Produce json
// @Param body body object true "{\"duration_minutes\": 15}"
// @Success 200 {object} domain.Merchant
// @Router /merchant/pause [post]
func (h *MerchantHandler) Pause(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.respondError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	var body struct {
		DurationMinutes int `json:"duration_minutes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		h.respondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if body.DurationMinutes <= 0 || body.DurationMinutes > 180 {
		h.respondError(w, http.StatusBadRequest, "duration_minutes harus 1-180")
		return
	}
	until := time.Now().Add(time.Duration(body.DurationMinutes) * time.Minute)
	m, err := h.svc.Pause(r.Context(), userID, until)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, m)
}

// Resume godoc
// @Summary Resume (FB-107): batalkan pause sementara lebih awal.
// @Tags merchant
// @Produce json
// @Success 200 {object} domain.Merchant
// @Router /merchant/resume [post]
func (h *MerchantHandler) Resume(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.respondError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	m, err := h.svc.Resume(r.Context(), userID)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, m)
}

// Busy godoc
// @Summary Busy sementara (FOOD-2026-011): tetap menerima order dengan prep tambahan
// @Tags merchant
// @Accept json
// @Produce json
// @Param body body object true "until RFC3339 dan extra_prep_minutes 0-180"
// @Success 200 {object} domain.Merchant
// @Router /merchant/busy [post]
func (h *MerchantHandler) Busy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.respondError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	var body struct {
		Until            string `json:"until"`
		ExtraPrepMinutes int    `json:"extra_prep_minutes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		h.respondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	until, err := time.Parse(time.RFC3339, body.Until)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "until harus RFC3339")
		return
	}
	m, err := h.svc.Busy(r.Context(), userID, until, body.ExtraPrepMinutes)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, m)
}

// OverrideOperatingState changes a merchant's canonical operating state from
// an authenticated admin/support workflow. The service persists the audit
// record and emits the state-change outbox event atomically.
func (h *MerchantHandler) OverrideOperatingState(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	role := strings.ToLower(strings.TrimSpace(r.Header.Get("X-User-Role")))
	if !isOperatingStateOverrideRole(role) {
		h.respondError(w, http.StatusForbidden, "role tidak berwenang mengubah operating state")
		return
	}
	if !requireStepUp(r) {
		h.respondError(w, http.StatusUnauthorized, "step-up authentication (TOTP) wajib untuk operating state override")
		return
	}
	var req domain.MerchantOperatingStateOverrideRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "Invalid JSON body; until harus RFC3339")
		return
	}
	merchantID := r.PathValue("id")
	m, err := h.svc.OverrideOperatingState(r.Context(), actorID, role, merchantID, req)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, m)
}

func isOperatingStateOverrideRole(role string) bool {
	switch role {
	case "super_admin", "admin", "ops_admin", "ops_security", "cs_agent", "customer_support", "manager":
		return true
	default:
		return false
	}
}
