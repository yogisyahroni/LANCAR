package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestDashboardAndMenuRoutesRejectWrongMethod mengunci penegakan metode pada
// sepuluh rute yang didaftarkan langsung sebagai withAudit(h.X) di
// cmd/api/main.go tanpa switch r.Method, dan yang handler-nya juga tidak
// memeriksanya.
//
// Metode diambil dari pemanggil nyata, bukan tebakan:
//   - toggle-open, pause, resume, busy       POST  merchant-web/src/pages/Dashboard.tsx:80,137,156
//   - order-settings/auto-accept             PATCH merchant-web/src/pages/Dashboard.tsx:117
//   - context                                GET   merchant-web/src/lib/portal-context.ts:41,48
//   - search                                 GET   merchant-web/src/components/Layout.tsx:115
//   - menu/readiness, menu/publications      GET   merchant-web/src/pages/Menu.tsx:83,84
//   - audit-logs                             GET   merchant-web/src/pages/Audit.tsx:13,24
//
// Rute yang pemanggilnya belum ditemukan (staff/accept, operating-hours,
// operating-state, food-docs, merchant/upload) sengaja TIDAK ditegakkan di sini:
// metodenya belum terverifikasi, dan menebaknya bisa memutus klien.
func TestDashboardAndMenuRoutesRejectWrongMethod(t *testing.T) {
	h := NewMerchantHandler(nil, nil)
	access := NewMerchantAccessHandler(h, nil)
	search := NewMerchantSearchHandler(h, nil)
	audit := NewMerchantAuditHandler(h, nil, nil)

	cases := []struct {
		name    string
		handler http.HandlerFunc
		wrong   string
		path    string
	}{
		{"GetPortalContext", access.GetPortalContext, http.MethodPost, "/api/v1/merchant/context"},
		{"Search", search.Search, http.MethodPost, "/api/v1/merchant/search"},
		{"ToggleOpen", h.ToggleOpen, http.MethodGet, "/api/v1/merchant/toggle-open"},
		{"Pause", h.Pause, http.MethodGet, "/api/v1/merchant/pause"},
		{"Resume", h.Resume, http.MethodGet, "/api/v1/merchant/resume"},
		{"Busy", h.Busy, http.MethodGet, "/api/v1/merchant/busy"},
		{"SetAutoAcceptOrders", h.SetAutoAcceptOrders, http.MethodGet, "/api/v1/merchant/order-settings/auto-accept"},
		{"GetCatalogReadiness", h.GetCatalogReadiness, http.MethodPost, "/api/v1/merchant/menu/readiness"},
		{"ListCatalogPublications", h.ListCatalogPublications, http.MethodPost, "/api/v1/merchant/menu/publications"},
		{"AuditList", audit.List, http.MethodPost, "/api/v1/merchant/audit-logs"},
	}

	for _, tc := range cases {
		t.Run(tc.name+" menolak "+tc.wrong, func(t *testing.T) {
			req := httptest.NewRequest(tc.wrong, tc.path, nil)
			rec := httptest.NewRecorder()

			tc.handler(rec, req)

			if rec.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s dengan %s dijawab %d, padahal harus 405 Method Not Allowed "+
					"(kalau 401, permintaan metode salah sudah masuk ke badan handler)",
					tc.name, tc.wrong, rec.Code)
			}
		})
	}
}
