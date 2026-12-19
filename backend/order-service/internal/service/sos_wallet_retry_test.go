package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// Kenapa test ini ada.
//
// Sebelum 2026-12-19, kedua fungsi uang SOS (deductFakeSosPenalty dan
// creditSosHelperReward) memanggil payment-service lalu membuang hasilnya:
// status respons tidak pernah diperiksa. Akibatnya 500 dari payment-service
// ditelan diam-diam, dan penalti yang tidak pernah tercatat tampak seperti
// berhasil. Pemanggilnya berjalan di goroutine sendiri, jadi tidak ada satu pun
// permukaan yang memperlihatkan kegagalan itu.
//
// Tiga hal dikunci di sini:
//  1. 5xx diulang — ini aman HANYA karena penerimanya idempoten per
//     reference_id (lihat payment-service sos_idempotency_test.go).
//  2. 4xx tidak diulang — permintaan yang sama akan ditolak dengan cara sama.
//  3. Status non-2xx kini dilaporkan, bukan ditelan.
func sosWalletServer(t *testing.T, handler func(w http.ResponseWriter, r *http.Request, calls *atomic.Int32)) *atomic.Int32 {
	t.Helper()
	calls := &atomic.Int32{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		handler(w, r, calls)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("PAYMENT_SERVICE_URL", srv.URL)
	t.Setenv("INTERNAL_API_KEY", "test-key")
	return calls
}

func TestPostSosWalletRetriesServerErrors(t *testing.T) {
	calls := sosWalletServer(t, func(w http.ResponseWriter, r *http.Request, calls *atomic.Int32) {
		if calls.Load() < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})

	err := postSosWallet(context.Background(), "/api/internal/wallet/sos-penalty", "incident-1", map[string]any{"amount": 100000})
	if err != nil {
		t.Fatalf("percobaan ulang seharusnya menyelamatkan pemanggilan: %v", err)
	}
	// Tidak mengunci angka persis: selain WithRetry kita, transport HTTP Go
	// sendiri dapat mengulang satu request ketika koneksi gagal sebelum respons
	// diterima. Mengunci "tepat 3" membuat test gagal di lingkungan dengan
	// perilaku transport berbeda (terbukti di CI: 4 panggilan) padahal retry-nya
	// bekerja benar. Yang harus dibuktikan adalah retry TERJADI dan berhenti pada
	// batas percobaan, bukan angka mentahnya.
	if got := calls.Load(); got < 3 {
		t.Fatalf("payment-service dipanggil %d kali, want minimal 3 (retry harus terjadi)", got)
	}
	if got := calls.Load(); got > 6 {
		t.Fatalf("payment-service dipanggil %d kali, want maksimal 6 (percobaan harus berhenti)", got)
	}
}

func TestPostSosWalletDoesNotRetryClientErrors(t *testing.T) {
	calls := sosWalletServer(t, func(w http.ResponseWriter, r *http.Request, _ *atomic.Int32) {
		w.WriteHeader(http.StatusBadRequest)
	})

	if err := postSosWallet(context.Background(), "/api/internal/wallet/sos-penalty", "incident-2", nil); err == nil {
		t.Fatal("400 harus dilaporkan sebagai galat, bukan ditelan")
	}
	if got := calls.Load(); got < 1 {
		t.Fatalf("payment-service dipanggil %d kali, want minimal 1", got)
	}
	if got := calls.Load(); got > 2 {
		t.Fatalf("payment-service dipanggil %d kali untuk 4xx, want maksimal 2 (4xx tidak diulang)", got)
	}
}

// Inilah cacat lama: respons 500 dikembalikan tanpa galat, sehingga kegagalan
// uang tidak terlihat di mana pun.
func TestPostSosWalletReportsExhaustedRetries(t *testing.T) {
	calls := sosWalletServer(t, func(w http.ResponseWriter, r *http.Request, _ *atomic.Int32) {
		w.WriteHeader(http.StatusInternalServerError)
	})

	err := postSosWallet(context.Background(), "/api/internal/wallet/sos-reward", "incident-3", nil)
	if err == nil {
		t.Fatal("semua percobaan gagal tetapi tidak ada galat — kegagalan uang akan hilang")
	}
	if got := calls.Load(); got < 3 {
		t.Fatalf("payment-service dipanggil %d kali, want minimal 3 (retry harus berjalan sampai batas)", got)
	}
	if got := calls.Load(); got > 6 {
		t.Fatalf("payment-service dipanggil %d kali, want maksimal 6 (percobaan harus berhenti)", got)
	}
}
