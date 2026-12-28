package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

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
