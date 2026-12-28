package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestAllowMethodEnforcesSingleMethod mengunci perilaku penjaga metode:
// metode salah → 405 + header Allow, metode benar → diteruskan ke handler.
// Tanpa header Allow, klien tidak tahu metode apa yang sah (RFC 9110 §15.5.6).
func TestAllowMethodEnforcesSingleMethod(t *testing.T) {
	next := func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}

	t.Run("metode salah ditolak 405 dengan Allow", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/merchant/food-docs", nil)
		rec := httptest.NewRecorder()

		AllowMethod(http.MethodPut, next)(rec, req)

		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("GET dijawab %d, padahal harus 405 Method Not Allowed", rec.Code)
		}
		if got := rec.Header().Get("Allow"); got != http.MethodPut {
			t.Errorf("header Allow = %q, padahal harus %q", got, http.MethodPut)
		}
		if rec.Body.String() == "ok" {
			t.Error("badan handler tetap dijalankan walau metode salah")
		}
	})

	t.Run("metode benar diteruskan", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPut, "/api/v1/merchant/food-docs", nil)
		rec := httptest.NewRecorder()

		AllowMethod(http.MethodPut, next)(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("PUT dijawab %d, padahal harus 200", rec.Code)
		}
		if rec.Body.String() != "ok" {
			t.Errorf("badan = %q, padahal handler harus dijalankan", rec.Body.String())
		}
	})
}
