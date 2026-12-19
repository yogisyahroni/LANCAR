package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
)

// Kenapa test ini ada.
//
// Jalur pencairan merchant punya dua lapis percobaan ulang, dan keduanya bekerja
// pada skala waktu yang sangat berbeda:
//
//   - penjadwal lambat: markFailed menjadwalkan ulang dalam satuan JAM
//     (merchant_settlement_retry_delay_hours, default 1);
//   - percobaan cepat yang ditambahkan 2026-12-19: tiga percobaan dengan jeda
//     ratusan milidetik di dalam satu pemanggilan.
//
// Tanpa lapis kedua, satu gangguan jaringan beberapa detik membuat merchant
// menunggu satu jam. Retry itu aman karena disbRef = "SETTLE-"+settlement.ID
// adalah identitas kewajiban dan diteruskan provider sebagai
// X-Idempotency-Key — diuji terpisah oleh TestDisbursementReferenceIsStableAcrossRetries.
func disburseRetryServer(t *testing.T, handler func(w http.ResponseWriter, r *http.Request, calls *atomic.Int32)) (*merchantSettlementService, *atomic.Int32) {
	t.Helper()
	calls := &atomic.Int32{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		handler(w, r, calls)
	}))
	t.Cleanup(server.Close)

	svc := &merchantSettlementService{
		repo:            &stubSettlementRepo{bankInfo: verifiedBankInfo()},
		configRepo:      &stubSettlementConfig{},
		notificationSvc: &stubSettlementNotif{},
		gatewayURL:      server.URL,
		httpClient:      server.Client(),
	}
	return svc, calls
}

func TestDisburseRetriesServerErrors(t *testing.T) {
	svc, calls := disburseRetryServer(t, func(w http.ResponseWriter, r *http.Request, calls *atomic.Int32) {
		if calls.Load() < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true})
	})

	settlement := settlementFor(uuid.New())
	if err := svc.disburseToMerchant(context.Background(), settlement, 3, 1); err != nil {
		t.Fatalf("percobaan ulang seharusnya menyelamatkan pencairan: %v", err)
	}
	if got := calls.Load(); got < 3 {
		t.Fatalf("gateway dipanggil %d kali, want minimal 3 (retry harus terjadi)", got)
	}
}

// 4xx adalah penolakan (mis. rekening tidak valid), bukan gangguan. Mengulangnya
// tidak mengubah hasil dan menunda kegagalan yang seharusnya segera terlihat.
func TestDisburseDoesNotRetryClientErrors(t *testing.T) {
	svc, calls := disburseRetryServer(t, func(w http.ResponseWriter, r *http.Request, _ *atomic.Int32) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid account"}`))
	})

	if err := svc.disburseToMerchant(context.Background(), settlementFor(uuid.New()), 3, 1); err == nil {
		t.Fatal("400 harus dilaporkan sebagai kegagalan")
	}
	if calls.Load() > 1 {
		t.Fatalf("gateway dipanggil %d kali untuk 4xx, want 1 (tidak diulang cepat)", calls.Load())
	}
}
