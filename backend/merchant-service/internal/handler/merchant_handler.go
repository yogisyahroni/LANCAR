package handler

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"tembus/merchant-service/internal/domain"
	"tembus/merchant-service/internal/service"

	"github.com/google/uuid"
)

// MerchantHandler — HTTP handler untuk endpoint merchant (FOOD-BIKE-018/045).
// Identity user diambil dari header X-User-ID (di-set API Gateway setelah
// verifikasi JWT) — pola sama persis dengan payment-service.
type MerchantHandler struct {
	svc               domain.MerchantService
	uploadSvc         *service.MenuPhotoStorage
	integrationRepo   domain.MerchantIntegrationRepository
	outletOverrideSvc domain.MenuOutletOverrideService
}

func NewMerchantHandler(svc domain.MerchantService, uploadSvc *service.MenuPhotoStorage, integrationRepos ...domain.MerchantIntegrationRepository) *MerchantHandler {
	var integrationRepo domain.MerchantIntegrationRepository
	if len(integrationRepos) > 0 {
		integrationRepo = integrationRepos[0]
	}
	var outletOverrideSvc domain.MenuOutletOverrideService
	if candidate, ok := svc.(domain.MenuOutletOverrideService); ok {
		outletOverrideSvc = candidate
	}
	return &MerchantHandler{svc: svc, uploadSvc: uploadSvc, integrationRepo: integrationRepo, outletOverrideSvc: outletOverrideSvc}
}

// parseUserID fail-closed: header wajib ada & UUID valid.
func (h *MerchantHandler) parseUserID(w http.ResponseWriter, r *http.Request) (string, bool) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		h.respondError(w, http.StatusUnauthorized, "Unauthorized")
		return "", false
	}
	if _, err := uuid.Parse(userID); err != nil {
		h.respondError(w, http.StatusBadRequest, "Invalid User ID")
		return "", false
	}
	// Staff access is bound to an opaque server-issued session, branch and
	// device. The service revalidates these values against PostgreSQL on every
	// request; headers are only transport for the gateway-authenticated context.
	access := domain.MerchantAccessContext{
		SessionToken:       strings.TrimSpace(r.Header.Get("X-Merchant-Session-Token")),
		BranchID:           strings.TrimSpace(r.Header.Get("X-Merchant-Branch-ID")),
		DeviceID:           strings.TrimSpace(r.Header.Get("X-Device-ID")),
		RequiredPermission: merchantPermissionForRequest(r),
	}
	*r = *r.WithContext(domain.WithMerchantAccess(r.Context(), access))
	return userID, true
}

func merchantPermissionForRequest(r *http.Request) int {
	path := strings.ToLower(r.URL.Path)
	if strings.Contains(path, "/staff") && !strings.HasSuffix(path, "/staff/accept") {
		return domain.PermManageStaff
	}
	if strings.HasSuffix(path, "/dashboard") {
		return domain.PermViewStore
	}
	if strings.Contains(path, "/promo") || strings.Contains(path, "/ads") {
		if r.Method == http.MethodGet {
			return domain.PermViewStore
		}
		return domain.PermManagePromo
	}
	if strings.Contains(path, "/menu") {
		if r.Method == http.MethodGet {
			return domain.PermViewStore
		}
		return domain.PermManageMenu
	}
	if strings.Contains(path, "/orders") {
		if strings.HasSuffix(path, "/accept") || strings.HasSuffix(path, "/reject") || strings.HasSuffix(path, "/cancel") || strings.HasSuffix(path, "/items/unavailable") || strings.HasSuffix(path, "/substitution") || strings.HasSuffix(path, "/items") {
			return domain.PermAcceptOrder
		}
		if strings.HasSuffix(path, "/ready") {
			return domain.PermUpdatePrep
		}
		return domain.PermViewStore
	}
	if strings.Contains(path, "/report") || strings.Contains(path, "/settlement") || strings.Contains(path, "/review") || strings.Contains(path, "/withdrawal") || strings.Contains(path, "/finance-statement") || strings.Contains(path, "/commission-terms") || strings.Contains(path, "/quality-score") {
		return domain.PermViewReports
	}
	if strings.Contains(path, "/enforcement") {
		if r.Method == http.MethodGet {
			return domain.PermViewReports
		}
		return domain.PermViewStore
	}
	if strings.Contains(path, "/integrations") {
		return domain.PermViewStore
	}
	if strings.Contains(path, "/audit-logs") {
		return domain.PermManageStaff
	}
	return 0
}

// respondError mengirim JSON error {error: message}.
func (h *MerchantHandler) respondError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func (h *MerchantHandler) respondJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func enforceMobileIndividualRegistration(r *http.Request, req *domain.RegisterMerchantRequest) error {
	if !strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Merchant-Registration-Channel")), "android") {
		return nil
	}
	if strings.TrimSpace(req.BusinessType) != "" && !strings.EqualFold(req.BusinessType, "perorangan") {
		return errors.New("Aplikasi Merchant hanya menerima pendaftaran perorangan")
	}
	req.BusinessType = "perorangan"
	return nil
}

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

// UpdateFoodDocs godoc
// @Summary Update dokumen pangan (FB-092): sertifikat halal BPJPH, SPP-IRT,
// izin edar BPOM + masa berlaku. Patch: hanya field yang diisi yang diperbarui.
// @Tags merchant
// @Accept json
// @Produce json
// @Param request body domain.UpdateFoodDocsRequest true "Dokumen pangan"
// @Success 200 {object} domain.Merchant
// @Router /merchant/food-docs [put]
func (h *MerchantHandler) UpdateFoodDocs(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	var req domain.UpdateFoodDocsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	m, err := h.svc.UpdateFoodDocs(r.Context(), userID, req)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, m)
}
