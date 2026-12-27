package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestSensitiveMerchantRoutesRejectWrongMethod mengunci penegakan metode pada
// tujuh handler mutasi/baca yang tidak memeriksanya sendiri, dan yang juga tidak
// dipilah metode di mux (cmd/api/main.go mendaftarkannya langsung sebagai
// withAudit(h.X) tanpa switch r.Method).
//
// Metode yang ditegakkan di sini bukan tebakan; pemanggilnya dibaca lebih dulu:
//   - POST accept/ready/reject   : merchant-web/src/pages/Orders.tsx:74,84,94
//   - GET  orders (daftar)       : merchant-web/src/pages/Orders.tsx:39
//   - POST security-approvals/{id}: merchant-web/src/pages/Settlements.tsx:53,76
//   - POST menu/publish, rollback: merchant-web/src/pages/Menu.tsx:109,122
//
// Tanpa guard, permintaan metode salah masuk ke badan handler dan berhenti di
// parseUserID (401) — bukan ditolak sebagai 405. Bagi pemanggil yang sudah
// terautentikasi, permintaan itu sampai ke logika order/menu.
func TestSensitiveMerchantRoutesRejectWrongMethod(t *testing.T) {
	h := NewMerchantHandler(nil, nil)
	access := NewMerchantAccessHandler(h, nil)

	cases := []struct {
		name    string
		handler http.HandlerFunc
		wrong   string
		right   string
		path    string
	}{
		{"AcceptOrder", h.AcceptOrder, http.MethodGet, http.MethodPost, "/api/v1/merchant/orders/abc/accept"},
		{"MarkReady", h.MarkReady, http.MethodGet, http.MethodPost, "/api/v1/merchant/orders/abc/ready"},
		{"RejectOrder", h.RejectOrder, http.MethodGet, http.MethodPost, "/api/v1/merchant/orders/abc/reject"},
		{"ListOrders", h.ListOrders, http.MethodPost, http.MethodGet, "/api/v1/merchant/orders"},
		{"ApproveSecurityApproval", access.ApproveSecurityApproval, http.MethodGet, http.MethodPost, "/api/v1/merchant/security-approvals/abc/approve"},
		{"PublishCatalog", h.PublishCatalog, http.MethodGet, http.MethodPost, "/api/v1/merchant/menu/publish"},
		{"RollbackCatalog", h.RollbackCatalog, http.MethodGet, http.MethodPost, "/api/v1/merchant/menu/rollback"},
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
