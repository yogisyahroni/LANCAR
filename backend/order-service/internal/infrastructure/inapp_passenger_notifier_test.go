package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"tembus/order-service/internal/domain"
)

// F6: penyalur notifikasi penumpang lewat notification-service internal.
//
// Yang diuji adalah kontrak kirimnya, bukan sekadar "fungsi ada": endpoint yang
// benar, kanal in_app, header internal key, dan tujuan berupa akun. Test ini juga
// menegaskan batas privasi — tidak boleh ada nomor telepon di badan permintaan.

type capturedNotification struct {
	path    string
	apiKey  string
	payload map[string]any
}

func notifierStub(t *testing.T, status int) (*InAppPassengerNotifier, *capturedNotification) {
	t.Helper()
	captured := &capturedNotification{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured.path = r.URL.Path
		captured.apiKey = r.Header.Get("X-Internal-Api-Key")
		_ = json.NewDecoder(r.Body).Decode(&captured.payload)
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	return NewInAppPassengerNotifier(srv.URL, "test-internal-key"), captured
}

func TestInAppPassengerNotifierSendsInAppNotificationToAccount(t *testing.T) {
	notifier, captured := notifierStub(t, http.StatusCreated)

	if err := notifier.NotifyPassengerBookedForOther(context.Background(), "order-abc", "passenger-user-1"); err != nil {
		t.Fatalf("kirim notifikasi: %v", err)
	}

	if captured.path != "/internal/v1/notifications" {
		t.Fatalf("path = %q, mau /internal/v1/notifications", captured.path)
	}
	if captured.apiKey != "test-internal-key" {
		t.Fatalf("header internal key = %q", captured.apiKey)
	}
	if got := captured.payload["channel"]; got != "in_app" {
		t.Fatalf("channel = %v, mau in_app (jalur tanpa kredensial vendor)", got)
	}
	if got := captured.payload["user_id"]; got != "passenger-user-1" {
		t.Fatalf("user_id = %v, mau akun penumpang", got)
	}
	if got := captured.payload["purpose"]; got != "order" {
		t.Fatalf("purpose = %v, mau order", got)
	}
	// Idempotency key harus diturunkan dari order supaya pengiriman ulang tidak
	// menggandakan kabar.
	key, _ := captured.payload["idempotency_key"].(string)
	if key != "ride-booked-for-other:order-abc" {
		t.Fatalf("idempotency_key = %q", key)
	}
	// Batas privasi: tujuan hanya akun, tidak pernah nomor telepon.
	if _, ok := captured.payload["phone"]; ok {
		t.Fatal("payload memuat nomor telepon; tujuan notifikasi harus akun, bukan nomor")
	}
	if _, ok := captured.payload["passenger_phone"]; ok {
		t.Fatal("payload memuat passenger_phone; data itu tidak boleh keluar ke kanal ini")
	}
}

func TestInAppPassengerNotifierRejectsPassengerWithoutAccount(t *testing.T) {
	// Penumpang tanpa akun adalah keadaan yang sah, tetapi bukan "terkirim".
	notifier, captured := notifierStub(t, http.StatusCreated)
	err := notifier.NotifyPassengerBookedForOther(context.Background(), "order-abc", "   ")
	if !errors.Is(err, domain.ErrPassengerNoAccount) {
		t.Fatalf("error = %v, mau ErrPassengerNoAccount", err)
	}
	if captured.path != "" {
		t.Fatal("permintaan tetap dikirim meski tidak ada tujuan")
	}
}

func TestInAppPassengerNotifierReportsServiceRejection(t *testing.T) {
	// Penolakan layanan tidak boleh dilaporkan sebagai sukses.
	notifier, _ := notifierStub(t, http.StatusBadRequest)
	if err := notifier.NotifyPassengerBookedForOther(context.Background(), "order-abc", "passenger-user-1"); err == nil {
		t.Fatal("penolakan 400 dilaporkan sebagai sukses")
	}
}

func TestInAppPassengerNotifierUnconfiguredFailsLoudly(t *testing.T) {
	// Tanpa URL, kanal tidak tersedia. Ini harus terlihat sebagai error khusus,
	// bukan panic dan bukan sukses palsu.
	var notifier *InAppPassengerNotifier
	if err := notifier.NotifyPassengerBookedForOther(context.Background(), "order-abc", "u1"); !errors.Is(err, domain.ErrNotifierUnavailable) {
		t.Fatalf("error = %v, mau ErrNotifierUnavailable", err)
	}
	if got := NewInAppPassengerNotifier("  ", "key"); got != nil {
		t.Fatal("URL kosong seharusnya menghasilkan nil, supaya wiring bisa mendeteksinya")
	}
}
