package infrastructure

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// AUD-009 butir 2: klien internal order-service memanggil client.Do langsung,
// sehingga satu gangguan singkat di notification-service berarti kabar ke
// penumpang hilang tanpa satu pun percobaan ulang.
//
// Notifier ini aman diberi retry karena idempotensinya ditegakkan di sisi
// penerima, bukan diasumsikan: `idempotency_key` diturunkan dari orderID dan
// notification-service menyimpannya dengan UNIQUE constraint, sehingga kunci
// yang sama mengembalikan id notifikasi pertama (duplicate=true) alih-alih
// membuat baris kedua. Test di sini mengunci sisi pengirimnya: percobaan ulang
// terjadi pada 5xx, dan body yang dikirim ulang tetap UTUH — bukan kosong.
func TestInAppPassengerNotifierRetriesServerErrors(t *testing.T) {
	var calls atomic.Int32
	var capturedBodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var payload map[string]any
		_ = json.Unmarshal(raw, &payload)
		capturedBodies = append(capturedBodies, payload)

		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	notifier := NewInAppPassengerNotifier(srv.URL, "test-internal-key")
	if err := notifier.NotifyPassengerBookedForOther(context.Background(), "order-retry-1", "passenger-1"); err != nil {
		t.Fatalf("percobaan ulang seharusnya menyelamatkan notifikasi: %v", err)
	}
	if calls.Load() != 3 {
		t.Fatalf("notification-service dipanggil %d kali, want 3 (dua gagal, satu berhasil)", calls.Load())
	}

	// Body yang dikirim ulang harus utuh. Request yang diulang tanpa membangun
	// ulang akan mengirim body kosong pada percobaan kedua, dan server tujuan
	// akan menolaknya sebagai permintaan cacat — kegagalan yang terbaca seperti
	// masalah validasi padahal itu kesalahan pengirim.
	if len(capturedBodies) != 3 {
		t.Fatalf("body tertangkap %d kali, want 3", len(capturedBodies))
	}
	for i, payload := range capturedBodies {
		if payload["idempotency_key"] != "ride-booked-for-other:order-retry-1" {
			t.Fatalf("percobaan %d: idempotency_key = %v, want ride-booked-for-other:order-retry-1",
				i+1, payload["idempotency_key"])
		}
		if payload["user_id"] != "passenger-1" {
			t.Fatalf("percobaan %d: user_id hilang/kosong: %v", i+1, payload["user_id"])
		}
	}
}

// Kalau semua percobaan gagal, pemanggil harus menerima galat. Notifier yang
// diam-diam melaporkan sukses akan membuat pemanggil mengira penumpang sudah
// diberi tahu padahal tidak.
func TestInAppPassengerNotifierFailsAfterExhaustingAttempts(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()

	notifier := NewInAppPassengerNotifier(srv.URL, "test-internal-key")
	if err := notifier.NotifyPassengerBookedForOther(context.Background(), "order-abc", "u1"); err == nil {
		t.Fatal("semua percobaan gagal tetapi tidak ada galat")
	}
	if calls.Load() != 3 {
		t.Fatalf("notification-service dipanggil %d kali, want 3", calls.Load())
	}
}

// 4xx adalah penolakan permintaan, bukan gangguan. Mengulangnya tidak mengubah
// hasil dan menyembunyikan kesalahan pengirim sebagai masalah jaringan.
func TestInAppPassengerNotifierDoesNotRetryClientErrors(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusUnprocessableEntity)
	}))
	defer srv.Close()

	notifier := NewInAppPassengerNotifier(srv.URL, "test-internal-key")
	if err := notifier.NotifyPassengerBookedForOther(context.Background(), "order-abc", "u1"); err == nil {
		t.Fatal("422 harus menghasilkan galat")
	}
	if calls.Load() != 1 {
		t.Fatalf("notification-service dipanggil %d kali, want 1 (4xx tidak diulang)", calls.Load())
	}
}
