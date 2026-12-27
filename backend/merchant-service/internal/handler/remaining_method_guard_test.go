package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestRemainingVerifiedRoutesRejectWrongMethod mengunci penegakan metode pada dua
// rute terakhir di merchant-service yang pemanggilnya terverifikasi.
//
// Metode diambil dari pemanggil nyata:
//   - dining/reservations/{id}/no-show  POST  merchant-web/src/pages/Dining.tsx:161
//   - menu/{id}/availability            POST  merchant-web/src/pages/Menu.tsx:138
//
// Dua belas rute langsung-wired lain TIDAK ditegakkan di sini karena pemanggilnya
// tidak ditemukan di merchant-web maupun admin-dashboard, sehingga metodenya
// UNKNOWN. Menebaknya bisa memutus klien.
func TestRemainingVerifiedRoutesRejectWrongMethod(t *testing.T) {
	h := NewMerchantHandler(nil, nil)
	dining := NewDiningHandler(h, nil)

	cases := []struct {
		name    string
		handler http.HandlerFunc
		wrong   string
		path    string
	}{
		{"MarkNoShow", dining.MarkNoShow, http.MethodGet, "/api/v1/merchant/dining/reservations/r1/no-show"},
		{"SetMenuItemAvailability", h.SetMenuItemAvailability, http.MethodGet, "/api/v1/merchant/menu/i1/availability"},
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
