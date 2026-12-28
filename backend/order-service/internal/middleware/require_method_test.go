package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestRequireMethodRejectsWrongMethodWith405 mengunci perilaku penjaga metode:
// metode yang tidak terdaftar dijawab 405 dengan header Allow, dan handler di
// belakangnya tidak pernah dipanggil.
//
// Tanpa penjaga ini, rute order-service yang didaftarkan tanpa pola ber-metode
// menerima metode apa pun dan permintaan salah metode masuk sampai ke badan
// handler (status 400/401, bukan 405).
func TestRequireMethodRejectsWrongMethodWith405(t *testing.T) {
	cases := []struct {
		name   string
		guard  string
		method string
	}{
		{"GET ditolak POST", http.MethodGet, http.MethodPost},
		{"GET ditolak DELETE", http.MethodGet, http.MethodDelete},
		{"POST ditolak GET", http.MethodPost, http.MethodGet},
		{"PUT ditolak GET", http.MethodPut, http.MethodGet},
		{"POST ditolak PUT", http.MethodPost, http.MethodPut},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reached := false
			h := RequireMethod(tc.guard, func(w http.ResponseWriter, r *http.Request) {
				reached = true
				w.WriteHeader(http.StatusOK)
			})

			rec := httptest.NewRecorder()
			h(rec, httptest.NewRequest(tc.method, "/apa/saja", nil))

			if rec.Code != http.StatusMethodNotAllowed {
				t.Fatalf("metode %s dijawab %d, want 405 Method Not Allowed", tc.method, rec.Code)
			}
			if allow := rec.Header().Get("Allow"); allow != tc.guard {
				t.Fatalf("header Allow = %q, want %q", allow, tc.guard)
			}
			if reached {
				t.Fatal("handler di belakang penjaga tetap dipanggil untuk metode salah")
			}
		})
	}
}

// Kontrol negatif: metode yang benar tidak boleh ikut tertolak.
func TestRequireMethodPassesCorrectMethod(t *testing.T) {
	cases := []struct {
		guard  string
		method string
	}{
		{http.MethodGet, http.MethodGet},
		{http.MethodPost, http.MethodPost},
		{http.MethodPut, http.MethodPut},
	}

	for _, tc := range cases {
		reached := false
		h := RequireMethod(tc.guard, func(w http.ResponseWriter, r *http.Request) {
			reached = true
			w.WriteHeader(http.StatusTeapot)
		})

		rec := httptest.NewRecorder()
		h(rec, httptest.NewRequest(tc.method, "/apa/saja", nil))

		if rec.Code != http.StatusTeapot {
			t.Fatalf("metode benar %s dijawab %d, want 418 dari handler", tc.method, rec.Code)
		}
		if !reached {
			t.Fatalf("handler tidak dipanggil untuk metode benar %s", tc.method)
		}
		if allow := rec.Header().Get("Allow"); allow != "" {
			t.Fatalf("header Allow tidak boleh diisi untuk metode benar, dapat %q", allow)
		}
	}
}
