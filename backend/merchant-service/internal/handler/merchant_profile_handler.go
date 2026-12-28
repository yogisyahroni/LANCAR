package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"tembus/merchant-service/internal/domain"
)

// RegisterMerchant godoc
// @Summary Daftarkan merchant baru
// @Description Mendaftarkan merchant (status SUBMITTED) + dokumen KYB. Wajib ACTIVE melalui review admin sebelum operasi.
// @Tags merchant
// @Accept json
// @Produce json
// @Param request body domain.RegisterMerchantRequest true "Pendaftaran Merchant"
// @Success 201 {object} domain.Merchant
// @Router /merchant/register [post]
func (h *MerchantHandler) RegisterMerchant(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	var req domain.RegisterMerchantRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	// The Android app is intentionally the individual-only lane. The web
	// Portal Mitra keeps the company/PT lane, so enforce the boundary by
	// channel instead of trusting a mutable UI selector.
	if err := enforceMobileIndividualRegistration(r, &req); err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	m, err := h.svc.Register(r.Context(), userID, req)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusCreated, m)
}

// GetProfile godoc
// @Summary Profil merchant (milik user)
// @Tags merchant
// @Produce json
// @Success 200 {object} domain.Merchant
// @Router /merchant/profile [get]
func (h *MerchantHandler) GetProfile(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	m, err := h.svc.GetProfile(r.Context(), userID)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "Terjadi kesalahan")
		return
	}
	if m == nil {
		h.respondError(w, http.StatusNotFound, "Merchant belum terdaftar")
		return
	}
	h.respondJSON(w, http.StatusOK, m)
}

// GetDashboard returns one server-authoritative read model for the merchant
// home screen. Nullable report/finance sections are intentionally omitted when
// their source is unavailable; the handler never manufactures zero values.
// @Summary Dashboard operasional merchant
// @Tags merchant
// @Produce json
// @Success 200 {object} domain.MerchantDashboard
// @Router /merchant/dashboard [get]
func (h *MerchantHandler) GetDashboard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.respondError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	dashboard, err := h.svc.GetDashboard(r.Context(), userID)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, dashboard)
}

// UpdateProfile godoc
// @Summary Update profil merchant
// @Tags merchant
// @Accept json
// @Produce json
// @Param request body domain.UpdateMerchantRequest true "Update Profil"
// @Success 200 {object} domain.Merchant
// @Router /merchant/profile [patch]
func (h *MerchantHandler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	var req domain.UpdateMerchantRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if req.PayoutSchedule != nil || req.NPWP != nil {
		if !requireStepUp(r) {
			h.respondError(w, http.StatusUnauthorized, "step-up authentication (TOTP) wajib untuk konfigurasi payout")
			return
		}
		if len(strings.TrimSpace(req.IdempotencyKey)) < 12 {
			h.respondError(w, http.StatusBadRequest, "idempotency_key minimal 12 karakter untuk konfigurasi payout")
			return
		}
	}
	m, err := h.svc.UpdateProfile(r.Context(), userID, req)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, m)
}
