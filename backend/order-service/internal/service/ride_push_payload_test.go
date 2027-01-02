package service_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/service"

	"github.com/google/uuid"
)

// RH-021 butir 3 (paket 04): bentuk payload push FCM event ride.
//
// Yang dijaga:
//   - tipe event benar dan membawa order_id/status,
//   - tawaran driver membawa sisa waktu + jarak, TANPA alamat lengkap tujuan,
//   - notifikasi "driver tiba" hanya menandai perlunya PIN, tidak pernah
//     mengirim nilai PIN,
//   - tidak ada nomor telepon pihak mana pun di payload.
//
// FCM dipalsukan dengan httptest server lewat NOTIFICATION_PUSH_PROVIDER_URL.

type capturedPush struct {
	DeviceToken string            `json:"device_token"`
	Data        map[string]string `json:"data"`
}

func withFakePushProvider(t *testing.T) *[]capturedPush {
	t.Helper()
	captured := make([]capturedPush, 0, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read push body: %v", err)
		}
		var payload capturedPush
		if err := json.Unmarshal(body, &payload); err != nil {
			t.Errorf("decode push body: %v", err)
		}
		captured = append(captured, payload)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)
	t.Setenv("NOTIFICATION_PUSH_PROVIDER_URL", server.URL)
	return &captured
}

func ridePushFixture() (*domain.Order, *mockDeviceTokenRepo, uuid.UUID, uuid.UUID) {
	customerID := uuid.New()
	courierID := uuid.New()
	order := &domain.Order{
		// ID tetap agar UUID acak tidak kebetulan memuat substring nomor telepon 0812.
		ID:              "11111111-1111-4111-8111-111111111111",
		OrderNumber:     "RH-20261208-001",
		CustomerID:      customerID.String(),
		Status:          domain.StatusAccepted,
		ServiceCategory: domain.CanonicalRideHailing,
		DistanceKM:      7.5,
		// Nomor telepon pihak lain sengaja diisi: tidak boleh ikut ke payload.
		ReceiverPhone: "081234567890",
	}
	repo := &mockDeviceTokenRepo{tokensByUser: map[uuid.UUID][]string{
		customerID: {"customer-token"},
		courierID:  {"courier-token"},
	}}
	return order, repo, customerID, courierID
}

func assertNoSensitivePayload(t *testing.T, pushes []capturedPush, forbidden ...string) {
	t.Helper()
	for _, push := range pushes {
		raw, err := json.Marshal(push.Data)
		if err != nil {
			t.Fatalf("marshal data: %v", err)
		}
		serialized := string(raw)
		for _, needle := range forbidden {
			if needle == "" {
				continue
			}
			if strings.Contains(serialized, needle) {
				t.Fatalf("payload push memuat data terlarang %q: %s", needle, serialized)
			}
		}
		if _, ok := push.Data["phone"]; ok {
			t.Fatalf("payload push memuat field phone: %s", serialized)
		}
	}
}

func TestRideDriverOfferPushCarriesMinimumDataOnly(t *testing.T) {
	captured := withFakePushProvider(t)
	order, repo, _, courierID := ridePushFixture()
	notifier := service.NewPushService(repo, &mockOrderRepo{order: order}).(domain.RidePushNotifier)

	if err := notifier.NotifyDriverRideOffer(context.Background(), order, courierID.String(), map[string]string{
		"offer_seq":          "1",
		"pickup_eta_minutes": "4",
		"dropoff_address":    "", // kosong → tidak dikirim
		"service_class":      "RH_MOTOR_NYAMAN",
	}); err != nil {
		t.Fatalf("notify driver offer: %v", err)
	}

	if len(*captured) != 1 {
		t.Fatalf("harus satu push ke driver, dapat %d", len(*captured))
	}
	data := (*captured)[0].Data
	if data["type"] != "ride_offer" {
		t.Fatalf("type harus ride_offer, dapat %q", data["type"])
	}
	if data["order_id"] != order.ID || data["order_no"] != order.OrderNumber {
		t.Fatalf("order_id/order_no hilang: %v", data)
	}
	if data["distance_km"] != "7.50" {
		t.Fatalf("jarak harus dikirim dua desimal, dapat %q", data["distance_km"])
	}
	if data["offer_seq"] != "1" || data["pickup_eta_minutes"] != "4" {
		t.Fatalf("data dispatch tidak ikut: %v", data)
	}
	// Keputusan 2.22: alamat lengkap tujuan tidak boleh tampil sebelum accept.
	if _, ok := data["dropoff_address"]; ok {
		t.Fatal("alamat tujuan tidak boleh masuk payload tawaran")
	}
	assertNoSensitivePayload(t, *captured, "0812", "dropoff_address")
}

func TestRideCustomerPushEventsNeverLeakPhoneOrPIN(t *testing.T) {
	captured := withFakePushProvider(t)
	order, repo, _, _ := ridePushFixture()
	notifier := service.NewPushService(repo, &mockOrderRepo{order: order}).(domain.RidePushNotifier)
	ctx := context.Background()

	if err := notifier.NotifyCustomerRideDriverFound(ctx, order.ID); err != nil {
		t.Fatalf("driver found: %v", err)
	}
	if err := notifier.NotifyCustomerRideDriverArrived(ctx, order.ID); err != nil {
		t.Fatalf("driver arrived: %v", err)
	}
	if err := notifier.NotifyCustomerRideTripStarted(ctx, order.ID); err != nil {
		t.Fatalf("trip started: %v", err)
	}
	if err := notifier.NotifyCustomerRideCompleted(ctx, order.ID); err != nil {
		t.Fatalf("completed: %v", err)
	}
	if err := notifier.NotifyCustomerRideCancelled(ctx, order.ID, "customer_changed_mind"); err != nil {
		t.Fatalf("cancelled: %v", err)
	}

	if len(*captured) != 5 {
		t.Fatalf("harus lima push customer, dapat %d", len(*captured))
	}
	wantTypes := []string{
		"ride_driver_found",
		"ride_driver_arrived",
		"ride_trip_started",
		"ride_trip_completed",
		"ride_cancelled",
	}
	for index, want := range wantTypes {
		data := (*captured)[index].Data
		if data["type"] != want {
			t.Fatalf("push ke-%d harus %q, dapat %q", index, want, data["type"])
		}
		if data["order_id"] != order.ID {
			t.Fatalf("push %s tidak membawa order_id", want)
		}
		if data["target"] != "customer_order_detail" {
			t.Fatalf("push %s target salah: %q", want, data["target"])
		}
	}

	arrived := (*captured)[1].Data
	if arrived["boarding_pin_required"] != "true" {
		t.Fatalf("driver_arrived harus mengingatkan PIN, dapat %v", arrived)
	}
	// PIN 4 digit apa pun tidak boleh muncul; yang diuji adalah tidak adanya
	// nilai PIN di payload (kunci berisi "pin" hanya sebagai penanda).
	for key, value := range arrived {
		if strings.Contains(key, "pin") && key != "boarding_pin_required" {
			t.Fatalf("payload memuat field PIN: %s=%s", key, value)
		}
	}
	if (*captured)[4].Data["reason"] != "customer_changed_mind" {
		t.Fatalf("alasan batal harus diteruskan: %v", (*captured)[4].Data)
	}
	// Nominal struk sengaja tidak dikirim; angka final dibaca dari settlement.
	if _, ok := (*captured)[3].Data["total_price_idr"]; ok {
		t.Fatal("struk ride tidak boleh memakai nominal dari push")
	}
	assertNoSensitivePayload(t, *captured, "0812", "****")
}

func TestRidePushSkipsWhenCustomerHasNoDevice(t *testing.T) {
	captured := withFakePushProvider(t)
	order, _, customerID, _ := ridePushFixture()
	repo := &mockDeviceTokenRepo{tokensByUser: map[uuid.UUID][]string{}} // semua tanpa token
	notifier := service.NewPushService(repo, &mockOrderRepo{order: order}).(domain.RidePushNotifier)

	if err := notifier.NotifyCustomerRideTripStarted(context.Background(), order.ID); err != nil {
		t.Fatalf("tanpa device token harus no-op sukses, dapat %v", err)
	}
	if len(*captured) != 0 {
		t.Fatalf("tidak ada FCM yang boleh dikirim, dapat %d", len(*captured))
	}
	_ = customerID
}
