package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"tembus/merchant-service/internal/domain"
)

const diningMaxBodyBytes = 1 << 20

// DiningHandler proxies merchant dining operations to order-service. Slot,
// capacity, cancel-window and no-show rules live in order-service only; this
// handler contributes the authenticated merchant/branch scope so the portal
// cannot read or write another merchant's tables.
type DiningHandler struct {
	*MerchantHandler
	accessSvc domain.MerchantAccessService
	baseURL   string
	apiKey    string
	client    *http.Client
}

func NewDiningHandler(mh *MerchantHandler, accessSvc domain.MerchantAccessService) *DiningHandler {
	baseURL := strings.TrimSpace(os.Getenv("ORDER_SERVICE_URL"))
	if baseURL == "" || strings.Contains(baseURL, "localhost") || strings.Contains(baseURL, "127.0.0.1") {
		baseURL = "http://order-service:8083"
	}
	return &DiningHandler{
		MerchantHandler: mh,
		accessSvc:       accessSvc,
		baseURL:         strings.TrimRight(baseURL, "/"),
		apiKey:          os.Getenv("INTERNAL_API_KEY"),
		client:          &http.Client{Timeout: 15 * time.Second},
	}
}

type diningTableRequest struct {
	TableCode string `json:"table_code"`
	Capacity  int    `json:"capacity"`
	IsActive  *bool  `json:"is_active,omitempty"`
}

type diningNoShowRequest struct {
	Reason string `json:"reason"`
}

func (h *DiningHandler) portal(w http.ResponseWriter, r *http.Request) (*domain.MerchantPortalContext, bool) {
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return nil, false
	}
	portal, err := h.accessSvc.GetPortalContext(r.Context(), userID, r.Header.Get("X-Merchant-Branch-ID"))
	if err != nil {
		h.respondError(w, http.StatusForbidden, err.Error())
		return nil, false
	}
	if portal == nil || portal.Merchant == nil || strings.TrimSpace(portal.Merchant.ID) == "" {
		h.respondError(w, http.StatusForbidden, "merchant context tidak ditemukan")
		return nil, false
	}
	if strings.TrimSpace(portal.CurrentBranchID) == "" {
		h.respondError(w, http.StatusBadRequest, "branch aktif wajib dipilih")
		return nil, false
	}
	return portal, true
}

// forward relays the request to order-service with the server-resolved
// merchant/branch scope and returns the upstream status and body verbatim.
func (h *DiningHandler) forward(w http.ResponseWriter, r *http.Request, method, path string, query url.Values, body []byte) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(r.Context(), method, h.baseURL+path+"?"+query.Encode(), reader)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "gagal menyiapkan permintaan dining")
		return
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("X-Internal-Api-Key", h.apiKey)

	resp, err := h.client.Do(req)
	if err != nil {
		h.respondError(w, http.StatusBadGateway, "order-service tidak dapat dihubungi")
		return
	}
	defer func() { _ = resp.Body.Close() }()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, io.LimitReader(resp.Body, 4<<20))
}

func (h *DiningHandler) scopeQuery(portal *domain.MerchantPortalContext, r *http.Request) url.Values {
	query := url.Values{}
	query.Set("merchant_id", portal.Merchant.ID)
	query.Set("branch_id", portal.CurrentBranchID)
	if date := strings.TrimSpace(r.URL.Query().Get("date")); date != "" {
		query.Set("date", date)
	}
	return query
}

func decodeDiningBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	decoder := json.NewDecoder(io.LimitReader(r.Body, diningMaxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "body JSON tidak valid"})
		return false
	}
	return true
}

// ListTables: GET /api/v1/merchant/dining/tables
func (h *DiningHandler) ListTables(w http.ResponseWriter, r *http.Request) {
	portal, ok := h.portal(w, r)
	if !ok {
		return
	}
	h.forward(w, r, http.MethodGet, "/api/v1/internal/dining/tables", h.scopeQuery(portal, r), nil)
}

// CreateTable: POST /api/v1/merchant/dining/tables
func (h *DiningHandler) CreateTable(w http.ResponseWriter, r *http.Request) {
	portal, ok := h.portal(w, r)
	if !ok {
		return
	}
	var req diningTableRequest
	if !decodeDiningBody(w, r, &req) {
		return
	}
	payload, err := json.Marshal(map[string]any{
		"merchant_id": portal.Merchant.ID,
		"branch_id":   portal.CurrentBranchID,
		"table_code":  req.TableCode,
		"capacity":    req.Capacity,
		"is_active":   req.IsActive,
	})
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "gagal menyiapkan payload meja")
		return
	}
	h.forward(w, r, http.MethodPost, "/api/v1/internal/dining/tables", h.scopeQuery(portal, r), payload)
}

// UpdateTable: PATCH /api/v1/merchant/dining/tables/{id}
func (h *DiningHandler) UpdateTable(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPatch {
		h.respondError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	portal, ok := h.portal(w, r)
	if !ok {
		return
	}
	tableID := strings.TrimSpace(r.PathValue("id"))
	if tableID == "" {
		h.respondError(w, http.StatusBadRequest, "id meja wajib diisi")
		return
	}
	var req diningTableRequest
	if !decodeDiningBody(w, r, &req) {
		return
	}
	payload, err := json.Marshal(map[string]any{
		"table_code": req.TableCode,
		"capacity":   req.Capacity,
		"is_active":  req.IsActive,
	})
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "gagal menyiapkan payload meja")
		return
	}
	path := fmt.Sprintf("/api/v1/internal/dining/tables/%s", url.PathEscape(tableID))
	h.forward(w, r, http.MethodPatch, path, h.scopeQuery(portal, r), payload)
}

// Availability: GET /api/v1/merchant/dining/availability?date=YYYY-MM-DD
func (h *DiningHandler) Availability(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.respondError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	portal, ok := h.portal(w, r)
	if !ok {
		return
	}
	h.forward(w, r, http.MethodGet, "/api/v1/internal/dining/availability", h.scopeQuery(portal, r), nil)
}

// ListReservations: GET /api/v1/merchant/dining/reservations?date=YYYY-MM-DD
func (h *DiningHandler) ListReservations(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.respondError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	portal, ok := h.portal(w, r)
	if !ok {
		return
	}
	h.forward(w, r, http.MethodGet, "/api/v1/internal/dining/reservations", h.scopeQuery(portal, r), nil)
}

// MarkNoShow: POST /api/v1/merchant/dining/reservations/{id}/no-show
func (h *DiningHandler) MarkNoShow(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.respondError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	portal, ok := h.portal(w, r)
	if !ok {
		return
	}
	reservationID := strings.TrimSpace(r.PathValue("id"))
	if reservationID == "" {
		h.respondError(w, http.StatusBadRequest, "id reservasi wajib diisi")
		return
	}
	var req diningNoShowRequest
	if !decodeDiningBody(w, r, &req) {
		return
	}
	payload, err := json.Marshal(map[string]string{"reason": req.Reason})
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "gagal menyiapkan payload no-show")
		return
	}
	path := fmt.Sprintf("/api/v1/internal/dining/reservations/%s/no-show", url.PathEscape(reservationID))
	h.forward(w, r, http.MethodPost, path, h.scopeQuery(portal, r), payload)
}
