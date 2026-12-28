package handler

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"

	"tembus/merchant-service/internal/domain"
)

func (h *MerchantHandler) GetOperatingHours(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	response, err := h.svc.GetOperatingHours(r.Context(), userID)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, response)
}

func (h *MerchantHandler) ReplaceOperatingHours(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	var input domain.ReplaceMerchantOperatingHoursInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		h.respondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	response, err := h.svc.ReplaceOperatingHours(r.Context(), userID, input.Hours)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, response)
}

func (h *MerchantHandler) CreateSpecialClosure(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	var input domain.CreateMerchantSpecialClosureInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		h.respondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	closure, err := h.svc.CreateSpecialClosure(r.Context(), userID, input)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusCreated, closure)
}

func (h *MerchantHandler) DeleteSpecialClosure(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	if err := h.svc.DeleteSpecialClosure(r.Context(), userID, r.PathValue("id")); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			h.respondError(w, http.StatusNotFound, "Penutupan tidak ditemukan")
			return
		}
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// ToggleOpen godoc
// @Summary Buka/tutup toko
// @Tags merchant
// @Accept json
// @Produce json
// @Param request body object true "{\"is_open\": true}"
// @Success 200 {object} domain.Merchant
// @Router /merchant/toggle-open [post]
func (h *MerchantHandler) ToggleOpen(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.respondError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	var body struct {
		IsOpen bool `json:"is_open"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		h.respondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	m, err := h.svc.ToggleOpen(r.Context(), userID, body.IsOpen)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, m)
}
