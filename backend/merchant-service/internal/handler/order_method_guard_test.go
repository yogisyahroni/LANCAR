package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestOrderHandlersRejectWrongMethod mengunci penegakan metode pada dua handler
// order yang selama ini tidak memeriksanya.
//
// Alasannya bukan gaya: merchant-service tidak punya lapisan yang menolak metode
// salah. Seluruh rute lewat withAudit di cmd/api/main.go:82-84, yang hanya
// memanggil middleware.BaseChainWithAudit, dan base_middleware.go:163 memakai
// r.Method semata untuk memutuskan penulisan audit — bukan untuk menolak.
// Jadi bila handler tidak memeriksanya sendiri, GET ke rute mutasi akan masuk ke
// badan handler: CancelOrder mencoba men-decode body kosong lalu menjawab 400,
// bukan 405.
func TestOrderHandlersRejectWrongMethod(t *testing.T) {
	h := NewMerchantHandler(nil, nil)

	cases := []struct {
		name    string
		handler http.HandlerFunc
		method  string
		path    string
	}{
		{"CancelOrder menolak GET", h.CancelOrder, http.MethodGet, "/api/v1/merchant/orders/abc/cancel"},
		{"CancelOrder menolak PUT", h.CancelOrder, http.MethodPut, "/api/v1/merchant/orders/abc/cancel"},
		{"GetOrderCounts menolak POST", h.GetOrderCounts, http.MethodPost, "/api/v1/merchant/orders/counts"},
		{"GetOrderCounts menolak DELETE", h.GetOrderCounts, http.MethodDelete, "/api/v1/merchant/orders/counts"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, nil)
			rec := httptest.NewRecorder()

			tc.handler(rec, req)

			if rec.Code != http.StatusMethodNotAllowed {
				t.Errorf("metode %s dijawab %d, padahal harus 405 Method Not Allowed "+
					"(kalau 400/401, permintaan metode salah sudah masuk ke badan handler)",
					tc.method, rec.Code)
			}
		})
	}
}
