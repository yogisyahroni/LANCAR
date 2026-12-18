package mlclient

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"tembus/order-service/internal/domain"
)

// AUD-009 butir 2: hanya payment gateway yang memakai resilience.WithRetry;
// klien lain memanggil client.Do langsung, sehingga satu gangguan singkat di
// ml-service berarti dispatch kehilangan prediksi ETA padahal aturan deterministik
// bisa terus memakai nilai yang sama.
//
// Prediksi ETA adalah komputasi murni jarak -> menit, jadi percobaan ulang tidak
// bisa menggandakan efek apa pun. Ini berbeda tegas dari klien yang memindahkan
// uang (disburse, hold-deduct, sos-penalty), yang sengaja TIDAK diberi retry
// sebelum idempotensinya terbukti.
func TestETADispatchModelRetriesServerErrors(t *testing.T) {
	t.Setenv("INTERNAL_API_KEY", "test-key")
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_ = json.NewEncoder(w).Encode(etaResponse{ETASeconds: 600, ETAMinutes: 10, ModelVersion: "eta-2026-v1"})
	}))
	defer server.Close()

	output, err := NewETADispatchModel(server.URL).Predict(
		context.Background(), domain.DispatchCandidateInput{CandidateID: "c-retry", DistanceKM: 1.2})
	if err != nil {
		t.Fatalf("percobaan ulang seharusnya menyelamatkan prediksi: %v", err)
	}
	if calls.Load() != 3 {
		t.Fatalf("ml-service dipanggil %d kali, want 3 (dua gagal, satu berhasil)", calls.Load())
	}
	if output.ETAMinutes != 10 {
		t.Fatalf("ETAMinutes = %v, want 10", output.ETAMinutes)
	}
}

// Kalau semua percobaan gagal, pemanggil harus menerima galat supaya dispatch
// kembali ke skor aturan. Mengembalikan ETA nol tanpa galat akan membuat
// pengemudi tampak tiba seketika.
func TestETADispatchModelFailsAfterExhaustingAttempts(t *testing.T) {
	t.Setenv("INTERNAL_API_KEY", "test-key")
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer server.Close()

	if _, err := NewETADispatchModel(server.URL).Predict(
		context.Background(), domain.DispatchCandidateInput{DistanceKM: 1}); err == nil {
		t.Fatal("semua percobaan gagal tetapi tidak ada galat")
	}
	// DefaultRetryConfig = 3 percobaan. Angka ini menjaga agar retry tidak
	// diam-diam menjadi puluhan percobaan saat konfigurasi berubah.
	if calls.Load() != 3 {
		t.Fatalf("ml-service dipanggil %d kali, want 3", calls.Load())
	}
}

// 4xx adalah penolakan permintaan, bukan gangguan. Mengulangnya tidak mengubah
// hasil dan membuat penolakan tampak seperti masalah jaringan saat membaca log.
func TestETADispatchModelDoesNotRetryClientErrors(t *testing.T) {
	t.Setenv("INTERNAL_API_KEY", "test-key")
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()

	if _, err := NewETADispatchModel(server.URL).Predict(
		context.Background(), domain.DispatchCandidateInput{DistanceKM: 1}); err == nil {
		t.Fatal("400 harus menghasilkan galat")
	}
	if calls.Load() != 1 {
		t.Fatalf("ml-service dipanggil %d kali, want 1 (4xx tidak diulang)", calls.Load())
	}
}
