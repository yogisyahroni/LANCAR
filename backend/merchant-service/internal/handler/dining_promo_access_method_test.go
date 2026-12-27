package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestDiningPromoAccessRoutesRejectWrongMethod mengunci penegakan metode pada
// delapan rute yang didaftarkan langsung sebagai withAudit(h.X) di
// cmd/api/main.go tanpa switch r.Method, dan yang handler-nya tidak memeriksanya.
//
// Metode diambil dari pemanggil nyata (path dan metode persisnya sudah dicek satu
// per satu, bukan dicocokkan per potongan path):
//   - menu/import            POST   merchant-web/src/pages/Menu.tsx:195,211
//   - dining/tables/{id}     PATCH  merchant-web/src/pages/Dining.tsx:129,145
//   - dining/availability    GET    Dining.tsx:88
//   - dining/reservations    GET    Dining.tsx:89
//   - branches/{id}/{bid}    PATCH  merchant-web/src/pages/Outlets.tsx:53,69
//   - device-sessions/{id}   POST   merchant-web/src/lib/portal-context.ts:64
//   - security-approvals/{id} POST  merchant-web/src/pages/Settlements.tsx:53,76
//   - promos/{id}/active     POST   merchant-web/src/pages/Promo.tsx:55
func TestDiningPromoAccessRoutesRejectWrongMethod(t *testing.T) {
	h := NewMerchantHandler(nil, nil)
	access := NewMerchantAccessHandler(h, nil)
	dining := NewDiningHandler(h, nil)
	promo := NewPromoHandler(nil)

	cases := []struct {
		name    string
		handler http.HandlerFunc
		wrong   string
		path    string
	}{
		{"ImportMenuCSV", h.ImportMenuCSV, http.MethodGet, "/api/v1/merchant/menu/import"},
		{"UpdateTable", dining.UpdateTable, http.MethodGet, "/api/v1/merchant/dining/tables/t1"},
		{"Availability", dining.Availability, http.MethodPost, "/api/v1/merchant/dining/availability"},
		{"ListReservations", dining.ListReservations, http.MethodPost, "/api/v1/merchant/dining/reservations"},
		{"UpdateBranch", access.UpdateBranch, http.MethodGet, "/api/v1/merchant/branches/m1/b1"},
		{"CreateDeviceSession", access.CreateDeviceSession, http.MethodGet, "/api/v1/merchant/device-sessions/m1"},
		{"CreateSecurityApproval", access.CreateSecurityApproval, http.MethodGet, "/api/v1/merchant/security-approvals/m1"},
		{"PromoSetActive", promo.SetActive, http.MethodGet, "/api/v1/merchant/promos/p1/active"},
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
