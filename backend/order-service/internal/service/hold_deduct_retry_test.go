package service

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
)

// Kenapa test ini ada.
//
// hold-deduct menahan saldo driver sebagai jaminan anti-ghosting. Sebelum
// 2026-12-19 fungsi ini memanggil payment-service SEKALI tanpa percobaan ulang,
// sehingga satu gangguan singkat berarti jaminan tidak pernah terpasang — dan
// karena pemanggilnya berjalan di goroutine sendiri, tidak ada yang tahu.
//
// Retry baru aman setelah penerimanya dipastikan idempoten: DeductFromHold di
// payment-service memanggil GetTransactionByReferenceID lebih dulu dan berhenti
// bila reference ini sudah diproses (hold_deduct_idempotent_skip). Tanpa jaminan
// itu, mengulang akan menahan saldo driver dua kali.
func holdDeductServer(t *testing.T, handler func(w http.ResponseWriter, r *http.Request, calls *atomic.Int32)) *atomic.Int32 {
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

func TestCallHoldDeductRetriesServerErrors(t *testing.T) {
	calls := holdDeductServer(t, func(w http.ResponseWriter, r *http.Request, calls *atomic.Int32) {
		if calls.Load() < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})

	callHoldDeduct(uuid.New(), 50000, "order-hold-1")

	if got := calls.Load(); got < 3 {
		t.Fatalf("payment-service dipanggil %d kali, want minimal 3 (retry harus terjadi)", got)
	}
}

// 4xx adalah penolakan (mis. saldo tidak cukup), bukan gangguan. Mengulangnya
// tidak akan mengubah hasil dan hanya membebani jalur yang sudah menolak.
func TestCallHoldDeductDoesNotRetryClientErrors(t *testing.T) {
	calls := holdDeductServer(t, func(w http.ResponseWriter, r *http.Request, _ *atomic.Int32) {
		w.WriteHeader(http.StatusBadRequest)
	})

	callHoldDeduct(uuid.New(), 50000, "order-hold-2")

	if got := calls.Load(); got < 1 {
		t.Fatalf("payment-service dipanggil %d kali, want minimal 1", got)
	}
	if got := calls.Load(); got > 2 {
		t.Fatalf("payment-service dipanggil %d kali untuk 4xx, want maksimal 2 (4xx tidak diulang)", got)
	}
}

// Fungsi ini tidak mengembalikan galat (dipanggil di goroutine), jadi batas
// percobaan harus berhenti sendiri. Kalau retry tanpa batas, test akan
// menggantung — karena itu test ini juga menjaga agar tidak ada loop tak
// berujung saat payment-service terus gagal.
func TestCallHoldDeductStopsAfterExhaustingAttempts(t *testing.T) {
	calls := holdDeductServer(t, func(w http.ResponseWriter, r *http.Request, _ *atomic.Int32) {
		w.WriteHeader(http.StatusBadGateway)
	})

	callHoldDeduct(uuid.New(), 50000, "order-hold-3")

	if got := calls.Load(); got < 3 {
		t.Fatalf("payment-service dipanggil %d kali, want minimal 3 (batas percobaan tetap dijalankan)", got)
	}
	if got := calls.Load(); got > 6 {
		t.Fatalf("payment-service dipanggil %d kali, want maksimal 6 (percobaan harus berhenti)", got)
	}
}
