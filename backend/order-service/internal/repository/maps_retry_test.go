package repository

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// AUD-009 menemukan bahwa hanya payment gateway yang memakai `resilience.WithRetry`;
// klien HTTP lain memanggil `client.Do` langsung, sehingga satu gangguan singkat di
// gateway berarti kegagalan yang tidak pernah dicoba ulang. Maps adalah kandidat
// paling aman karena operasinya komputasi baca-saja.
//
// Test ini mengunci dua sisi yang mudah salah:
//  1. kegagalan 5xx memang diulang (kalau tidak, sambungannya tidak berbuat apa pun);
//  2. penolakan 4xx TIDAK diulang (mengulangnya hanya membebani jalur yang sudah
//     menolak, dan menyembunyikan kesalahan permintaan sebagai masalah jaringan).
func newMapsTestRepo(t *testing.T, handler http.HandlerFunc) (*mapsRepo, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return &mapsRepo{gatewayURL: srv.URL, internalAPIKey: "test-key", httpClient: srv.Client()}, srv
}

func TestDoMapsRequestRetriesServerErrors(t *testing.T) {
	var calls atomic.Int32
	repo, _ := newMapsTestRepo(t, func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"distance_km": 3.5, "duration_min": 12.0})
	})

	dist, dur, _, _, err := repo.GetDistanceMatrix(context.Background(), -6.2, 106.8, -6.3, 106.9, false)
	if err != nil {
		t.Fatalf("percobaan ulang seharusnya menyelamatkan permintaan: %v", err)
	}
	if calls.Load() != 3 {
		t.Fatalf("gateway dipanggil %d kali, want 3 (dua gagal, satu berhasil)", calls.Load())
	}
	if dist != 3.5 || dur != 12.0 {
		t.Fatalf("hasil = %v/%v, want 3.5/12.0", dist, dur)
	}
}

// Kalau semua percobaan gagal, pemanggil harus menerima galat — bukan hasil kosong
// yang tampak sukses. Diam-diam mengembalikan nol akan mengubah gangguan gateway
// menjadi tarif nol.
func TestDoMapsRequestFailsAfterExhaustingAttempts(t *testing.T) {
	var calls atomic.Int32
	repo, _ := newMapsTestRepo(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	})

	if _, _, _, _, err := repo.GetDistanceMatrix(context.Background(), -6.2, 106.8, -6.3, 106.9, false); err == nil {
		t.Fatalf("semua percobaan gagal tetapi tidak ada galat yang dikembalikan")
	}
	// DefaultRetryConfig: 3 percobaan, tidak lebih. Angka ini menjaga agar
	// penambahan retry tidak diam-diam menjadi puluhan percobaan.
	if calls.Load() != 3 {
		t.Fatalf("gateway dipanggil %d kali, want 3", calls.Load())
	}
}

// 4xx adalah keputusan gateway, bukan gangguan. Mengulangnya tidak akan mengubah
// hasil, dan menandainya retryable membuat kesalahan permintaan tampak seperti
// masalah jaringan saat membaca log.
func TestDoMapsRequestDoesNotRetryClientErrors(t *testing.T) {
	var calls atomic.Int32
	repo, _ := newMapsTestRepo(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	})

	if _, _, _, _, err := repo.GetDistanceMatrix(context.Background(), -6.2, 106.8, -6.3, 106.9, false); err == nil {
		t.Fatalf("400 harus menghasilkan galat")
	}
	if calls.Load() != 1 {
		t.Fatalf("gateway dipanggil %d kali, want 1 (4xx tidak diulang)", calls.Load())
	}
}
