package notification

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

// Pengiriman ke vendor eksternal tidak punya jaminan dedup dari sisi kita:
// worker sudah melakukan retry (sampai 7 percobaan), dan bila vendor SUDAH
// memproses pesan tetapi koneksi putus sebelum respons diterima, worker
// menganggapnya gagal lalu mengirim ulang. Tanpa kunci idempotensi, pengguna
// menerima pesan yang sama dua kali — dan untuk SMS/WhatsApp biayanya juga dua
// kali.
//
// Satu-satunya penangkal yang bisa dikirim dari sisi kita adalah header
// Idempotency-Key yang stabil per notifikasi. Test ini mengunci dua hal yang
// mudah salah: header itu harus ADA, dan nilainya harus berasal dari ID
// notifikasi (bukan dari waktu, bukan dari nomor percobaan) sehingga kiriman
// ulang memakai kunci yang sama.
type capturedDelivery struct {
	headers map[string]string
	payload deliveryPayload
}

type stubNotificationRepo struct {
	domain.NotificationRepository
	notification domain.Notification
}

func (s *stubNotificationRepo) GetNotificationByID(context.Context, uuid.UUID) (*domain.Notification, error) {
	notif := s.notification
	return &notif, nil
}

func newProviderWithServer(t *testing.T, handler http.HandlerFunc) (*HTTPDeliveryProvider, *httptest.Server, *[]capturedDelivery) {
	t.Helper()
	captured := &[]capturedDelivery{}
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload deliveryPayload
		_ = json.NewDecoder(r.Body).Decode(&payload)
		mu.Lock()
		*captured = append(*captured, capturedDelivery{
			headers: map[string]string{
				"idempotency-key": r.Header.Get("Idempotency-Key"),
				"channel":         r.Header.Get("X-Tembus-Notification-Channel"),
				"authorization":   r.Header.Get("Authorization"),
			},
			payload: payload,
		})
		mu.Unlock()
		handler(w, r)
	}))
	t.Cleanup(srv.Close)

	provider := NewHTTPDeliveryProvider(nil)
	provider.endpoints[domain.ChannelSMS] = srv.URL
	provider.tokens[domain.ChannelSMS] = "test-token"
	return provider, srv, captured
}

func TestDeliverSendsStableIdempotencyKey(t *testing.T) {
	provider, _, captured := newProviderWithServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	notifID := uuid.New()
	provider.repo = &stubNotificationRepo{notification: domain.Notification{
		ID:      notifID,
		UserID:  uuid.New(),
		Title:   "Order diterima",
		Body:    "Kurir menuju pickup",
		Type:    "order",
		Channel: domain.ChannelSMS,
	}}

	for attempt := 1; attempt <= 2; attempt++ {
		if err := provider.Deliver(context.Background(), notifID, domain.ChannelSMS); err != nil {
			t.Fatalf("percobaan %d: kirim gagal: %v", attempt, err)
		}
	}

	if len(*captured) != 2 {
		t.Fatalf("vendor dipanggil %d kali, want 2", len(*captured))
	}
	for i, delivery := range *captured {
		if delivery.headers["idempotency-key"] == "" {
			t.Fatalf("percobaan %d: Idempotency-Key tidak dikirim; kiriman ulang akan menggandakan pesan dan biaya", i+1)
		}
		if delivery.headers["idempotency-key"] != notifID.String() {
			t.Fatalf("percobaan %d: Idempotency-Key = %q, want %q (kunci harus berasal dari ID notifikasi)",
				i+1, delivery.headers["idempotency-key"], notifID)
		}
		// Nomor percobaan tidak boleh bocor ke kunci: kalau berubah tiap kiriman,
		// vendor melihatnya sebagai pesan baru dan dedup tidak terjadi.
		if delivery.payload.NotificationID != notifID.String() {
			t.Fatalf("percobaan %d: payload notification_id = %q, want %q",
				i+1, delivery.payload.NotificationID, notifID)
		}
	}
	if (*captured)[0].headers["idempotency-key"] != (*captured)[1].headers["idempotency-key"] {
		t.Fatalf("kunci berubah antar-kiriman: %q lalu %q", (*captured)[0].headers["idempotency-key"], (*captured)[1].headers["idempotency-key"])
	}
}

// Kanal in-app tidak melewati vendor sama sekali; memaksa ia mengirim ke provider
// akan menggandakan notifikasi yang sudah ditangani notification-service.
func TestDeliverSkipsInAppChannel(t *testing.T) {
	provider, _, captured := newProviderWithServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	provider.endpoints[domain.ChannelInApp] = "http://should-not-be-called.invalid"

	if err := provider.Deliver(context.Background(), uuid.New(), domain.ChannelInApp); err != nil {
		t.Fatalf("kanal in-app seharusnya tidak menghasilkan galat: %v", err)
	}
	if len(*captured) != 0 {
		t.Fatalf("kanal in-app memanggil vendor %d kali, want 0", len(*captured))
	}
}

// Kanal yang endpoint-nya belum dikonfigurasi harus melaporkannya dengan jelas,
// bukan diam-diam sukses maupun panic.
func TestDeliverUnconfiguredChannelFailsLoudly(t *testing.T) {
	provider := NewHTTPDeliveryProvider(nil)
	provider.repo = &stubNotificationRepo{notification: domain.Notification{ID: uuid.New(), UserID: uuid.New()}}

	err := provider.Deliver(context.Background(), uuid.New(), domain.ChannelEmail)
	if err == nil {
		t.Fatal("kanal tanpa endpoint harus menghasilkan galat")
	}
	if !strings.Contains(err.Error(), "not_configured") {
		t.Fatalf("galat = %q, want menyebut not_configured", err.Error())
	}
}
