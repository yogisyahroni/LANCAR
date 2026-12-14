package service

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"tembus/order-service/internal/domain"

	"github.com/google/uuid"
)

// ============================================================
// FOOD-BIKE-064 — Push Service
// Kirim notifikasi FCM ke owner merchant saat order food baru masuk
// (status pending_merchant). SLA merchant 3 menit (FOOD-BIKE-022)
// — merchant harus tahu order masuk secepat mungkin, walau app di background.
// Non-fatal: gagal kirim hanya dilog, tidak menggagalkan order.
// ============================================================

type pushService struct {
	deviceTokenRepo domain.DeviceTokenRepository
	orderRepo       domain.OrderRepository
	prefsRepo       domain.NotificationRepository
}

// enrichPushData keeps every order notification self-describing. The event
// version is derived from the persisted order update timestamp so clients can
// reject an older notification without trusting mutable push text.
func enrichPushData(order *domain.Order, data map[string]string, target string) map[string]string {
	enriched := make(map[string]string, len(data)+6)
	for key, value := range data {
		enriched[key] = value
	}
	if order.ServiceCode != "" {
		enriched["service_code"] = order.ServiceCode
	}
	if order.ServiceSubType != "" {
		enriched["service_sub_type"] = order.ServiceSubType
	}
	if !order.UpdatedAt.IsZero() {
		enriched["event_version"] = fmt.Sprintf("%d", order.UpdatedAt.UnixNano())
	}
	if target != "" {
		enriched["target"] = target
	}
	if order.ID != "" {
		enriched["deep_link"] = fmt.Sprintf("tembus://orders/%s", order.ID)
	}
	return enriched
}

func NewPushService(dtr domain.DeviceTokenRepository, or domain.OrderRepository, prefsRepo ...domain.NotificationRepository) domain.PushService {
	s := &pushService{deviceTokenRepo: dtr, orderRepo: or}
	if len(prefsRepo) > 0 {
		s.prefsRepo = prefsRepo[0]
	}
	return s
}

func (s *pushService) NotifyMerchantNewOrder(ctx context.Context, orderID string) error {
	order, err := s.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return fmt.Errorf("get order %s: %w", orderID, err)
	}
	if order.MerchantID == nil || *order.MerchantID == "" {
		return nil // bukan order food — skip
	}

	ownerID, err := s.deviceTokenRepo.GetMerchantOwnerUserID(ctx, *order.MerchantID)
	if err != nil {
		return fmt.Errorf("resolve merchant owner: %w", err)
	}
	if s.prefsRepo != nil {
		prefs, prefErr := s.prefsRepo.GetMerchantNotificationPreferences(ctx, ownerID)
		if prefErr != nil {
			// Preferensi tidak boleh membuat order/payment gagal. Migration
			// membuat row default; fail-open menjaga push tetap terkirim bila
			// ada deployment lama yang belum menjalankan migration.
			slog.Warn("merchant_notification_preferences_unavailable", "merchant_id", *order.MerchantID, "error", prefErr)
		} else if !prefs.NewOrderAlerts {
			slog.Info("push_merchant_skipped_by_preference", "merchant_id", *order.MerchantID, "order_id", orderID)
			return nil
		}
	}

	tokens, err := s.deviceTokenRepo.GetDeviceTokensByUserIDs(ctx, []uuid.UUID{ownerID})
	if err != nil {
		return fmt.Errorf("get device tokens: %w", err)
	}
	devices := tokens[ownerID]
	if len(devices) == 0 {
		slog.Info("push_merchant_no_device", "merchant_id", *order.MerchantID, "order_id", orderID)
		return nil
	}

	data := enrichPushData(order, map[string]string{
		"type":        "new_food_order",
		"order_id":    orderID,
		"order_no":    order.OrderNumber,
		"merchant_id": *order.MerchantID,
	}, "merchant_order")

	sent := 0
	for _, token := range devices {
		if err := sendFCMPushNotification(token, data); err != nil {
			slog.Warn("push_merchant_failed", "order_id", orderID, "error", err)
			continue
		}
		sent++
	}
	slog.Info("push_merchant_sent", "order_id", orderID, "devices", sent)
	return nil
}

// NotifyCustomerOrderCancelled — FB-084: kirim push ke customer saat order
// dibatalkan karena KESALAHAN MERCHANT (reject / timeout respon 3 menit).
// Data-only push: type "order_cancelled" + order_no + reason; app customer
// render notifikasi sendiri. Non-fatal: tidak ada device / gagal kirim
// hanya di-log.
func (s *pushService) NotifyCustomerOrderCancelled(ctx context.Context, orderID string, message string) error {
	order, err := s.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return fmt.Errorf("get order %s: %w", orderID, err)
	}
	if order == nil {
		return fmt.Errorf("order %s tidak ditemukan", orderID)
	}

	customerUUID, err := uuid.Parse(order.CustomerID)
	if err != nil {
		return fmt.Errorf("order %s customer_id invalid: %w", orderID, err)
	}

	tokens, err := s.deviceTokenRepo.GetDeviceTokensByUserIDs(ctx, []uuid.UUID{customerUUID})
	if err != nil {
		return fmt.Errorf("get device tokens: %w", err)
	}
	devices := tokens[customerUUID]
	if len(devices) == 0 {
		slog.Info("push_customer_no_device", "order_id", orderID, "customer_id", order.CustomerID)
		return nil
	}

	data := enrichPushData(order, map[string]string{
		"type":     "order_cancelled",
		"order_id": orderID,
		"order_no": order.OrderNumber,
		"reason":   message,
	}, "customer_order_detail")

	sent := 0
	for _, token := range devices {
		if err := sendFCMPushNotification(token, data); err != nil {
			slog.Warn("push_customer_order_cancelled_failed", "order_id", orderID, "error", err)
			continue
		}
		sent++
	}
	slog.Info("push_customer_order_cancelled_sent", "order_id", orderID, "devices", sent)
	return nil
}

// NotifyCustomerOrderUpdated — FB-087: kirim push ke customer saat merchant
// mengubah item order sebelum konfirmasi (pending_merchant). Data-only push:
// type "order_updated" + order_no + reason. Non-fatal: tidak ada device /
// gagal kirim hanya di-log (pola NotifyCustomerOrderCancelled).
func (s *pushService) NotifyCustomerOrderUpdated(ctx context.Context, orderID string, message string) error {
	order, err := s.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return fmt.Errorf("get order %s: %w", orderID, err)
	}
	if order == nil {
		return fmt.Errorf("order %s tidak ditemukan", orderID)
	}

	customerUUID, err := uuid.Parse(order.CustomerID)
	if err != nil {
		return fmt.Errorf("order %s customer_id invalid: %w", orderID, err)
	}

	tokens, err := s.deviceTokenRepo.GetDeviceTokensByUserIDs(ctx, []uuid.UUID{customerUUID})
	if err != nil {
		return fmt.Errorf("get device tokens: %w", err)
	}
	devices := tokens[customerUUID]
	if len(devices) == 0 {
		slog.Info("push_customer_no_device", "order_id", orderID, "customer_id", order.CustomerID)
		return nil
	}

	data := enrichPushData(order, map[string]string{
		"type":     "order_updated",
		"order_id": orderID,
		"order_no": order.OrderNumber,
		"reason":   message,
	}, "customer_order_detail")

	sent := 0
	for _, token := range devices {
		if err := sendFCMPushNotification(token, data); err != nil {
			slog.Warn("push_customer_order_updated_failed", "order_id", orderID, "error", err)
			continue
		}
		sent++
	}
	slog.Info("push_customer_order_updated_sent", "order_id", orderID, "devices", sent)
	return nil
}

// ============================================================
// FB-124 — Perluasan cakupan push notification
// Sebelumnya hanya 3 event (order baru ke merchant, cancel & update ke
// customer). Tambah 6 event transisi status: customer tahu progress
// (merchant accept, driver assigned, pickup, delivered) dan merchant tahu
// serah terima (pickup, delivered). Data-only push; app render sendiri.
// Semua non-fatal: tanpa device / gagal kirim hanya di-log.
// ============================================================

// resolveOrder — helper: fetch order by ID (nil-safe).
func (s *pushService) resolveOrder(ctx context.Context, orderID string) (*domain.Order, error) {
	order, err := s.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return nil, fmt.Errorf("get order %s: %w", orderID, err)
	}
	if order == nil {
		return nil, fmt.Errorf("order %s tidak ditemukan", orderID)
	}
	return order, nil
}

// sendToCustomer — helper: kirim push data-only ke semua device customer.
func (s *pushService) sendToCustomer(ctx context.Context, order *domain.Order, data map[string]string) error {
	data = enrichPushData(order, data, "customer_order_detail")
	customerUUID, err := uuid.Parse(order.CustomerID)
	if err != nil {
		return fmt.Errorf("order %s customer_id invalid: %w", order.ID, err)
	}

	tokens, err := s.deviceTokenRepo.GetDeviceTokensByUserIDs(ctx, []uuid.UUID{customerUUID})
	if err != nil {
		return fmt.Errorf("get device tokens: %w", err)
	}
	devices := tokens[customerUUID]
	if len(devices) == 0 {
		slog.Info("push_customer_no_device", "order_id", order.ID, "customer_id", order.CustomerID)
		return nil
	}

	sent := 0
	for _, token := range devices {
		if err := sendFCMPushNotification(token, data); err != nil {
			slog.Warn("push_customer_failed", "order_id", order.ID, "error", err)
			continue
		}
		sent++
	}
	slog.Info("push_customer_sent", "order_id", order.ID, "type", data["type"], "devices", sent)
	return nil
}

// sendToMerchant — helper: kirim push data-only ke semua device owner merchant.
// Order tanpa merchant_id (parcel biasa) di-skip diam-diam.
func (s *pushService) sendToMerchant(ctx context.Context, order *domain.Order, data map[string]string) error {
	data = enrichPushData(order, data, "merchant_order")
	if order.MerchantID == nil || *order.MerchantID == "" {
		return nil // bukan order food — skip
	}

	ownerID, err := s.deviceTokenRepo.GetMerchantOwnerUserID(ctx, *order.MerchantID)
	if err != nil {
		return fmt.Errorf("resolve merchant owner: %w", err)
	}

	tokens, err := s.deviceTokenRepo.GetDeviceTokensByUserIDs(ctx, []uuid.UUID{ownerID})
	if err != nil {
		return fmt.Errorf("get device tokens: %w", err)
	}
	devices := tokens[ownerID]
	if len(devices) == 0 {
		slog.Info("push_merchant_no_device", "merchant_id", *order.MerchantID, "order_id", order.ID)
		return nil
	}

	sent := 0
	for _, token := range devices {
		if err := sendFCMPushNotification(token, data); err != nil {
			slog.Warn("push_merchant_failed", "order_id", order.ID, "error", err)
			continue
		}
		sent++
	}
	slog.Info("push_merchant_sent", "order_id", order.ID, "type", data["type"], "devices", sent)
	return nil
}

// NotifyCustomerMerchantAccepted — FB-124: merchant menerima pesanan food
// (pending_merchant → preparing). Type "merchant_accepted".
func (s *pushService) NotifyCustomerMerchantAccepted(ctx context.Context, orderID string, message string) error {
	order, err := s.resolveOrder(ctx, orderID)
	if err != nil {
		return err
	}
	return s.sendToCustomer(ctx, order, map[string]string{
		"type":     "merchant_accepted",
		"order_id": orderID,
		"order_no": order.OrderNumber,
		"reason":   message,
	})
}

// NotifyCustomerDriverAssigned — FB-124: driver sudah di-assign
// (searching → accepted). Type "driver_assigned".
func (s *pushService) NotifyCustomerDriverAssigned(ctx context.Context, orderID string, message string) error {
	order, err := s.resolveOrder(ctx, orderID)
	if err != nil {
		return err
	}
	return s.sendToCustomer(ctx, order, map[string]string{
		"type":     "driver_assigned",
		"order_id": orderID,
		"order_no": order.OrderNumber,
		"reason":   message,
	})
}

// NotifyCustomerPickedUp — FB-124: pesanan diambil driver dari merchant
// (accepted → picked_up). Type "picked_up".
func (s *pushService) NotifyCustomerPickedUp(ctx context.Context, orderID string, message string) error {
	order, err := s.resolveOrder(ctx, orderID)
	if err != nil {
		return err
	}
	return s.sendToCustomer(ctx, order, map[string]string{
		"type":     "picked_up",
		"order_id": orderID,
		"order_no": order.OrderNumber,
		"reason":   message,
	})
}

// NotifyCustomerDelivered — FB-124: pesanan sudah diantar
// (delivering → delivered). Type "delivered".
func (s *pushService) NotifyCustomerDelivered(ctx context.Context, orderID string, message string) error {
	order, err := s.resolveOrder(ctx, orderID)
	if err != nil {
		return err
	}
	return s.sendToCustomer(ctx, order, map[string]string{
		"type":     "delivered",
		"order_id": orderID,
		"order_no": order.OrderNumber,
		"reason":   message,
	})
}

// NotifyMerchantPickedUp — FB-124: konfirmasi serah terima ke merchant
// bahwa driver sudah mengambil pesanan. Type "merchant_picked_up".
func (s *pushService) NotifyMerchantPickedUp(ctx context.Context, orderID string, message string) error {
	order, err := s.resolveOrder(ctx, orderID)
	if err != nil {
		return err
	}
	return s.sendToMerchant(ctx, order, map[string]string{
		"type":     "merchant_picked_up",
		"order_id": orderID,
		"order_no": order.OrderNumber,
		"reason":   message,
	})
}

// NotifyMerchantDelivered — FB-124: pesanan sudah diantar ke customer.
// Type "merchant_delivered".
func (s *pushService) NotifyMerchantDelivered(ctx context.Context, orderID string, message string) error {
	order, err := s.resolveOrder(ctx, orderID)
	if err != nil {
		return err
	}
	return s.sendToMerchant(ctx, order, map[string]string{
		"type":     "merchant_delivered",
		"order_id": orderID,
		"order_no": order.OrderNumber,
		"reason":   message,
	})
}

// NotifyCustomerOrderScheduled — FB-123: order food dijadwalkan (dibayar,
// status 'scheduled'). Type "order_scheduled" + scheduled_at supaya app
// customer bisa render label "Terjadwal — [waktu]". Non-fatal.
func (s *pushService) NotifyCustomerOrderScheduled(ctx context.Context, orderID string, message string) error {
	order, err := s.resolveOrder(ctx, orderID)
	if err != nil {
		return err
	}
	scheduledAt := ""
	if order.ScheduledAt != nil {
		scheduledAt = order.ScheduledAt.Format(time.RFC3339)
	}
	return s.sendToCustomer(ctx, order, map[string]string{
		"type":         "order_scheduled",
		"order_id":     orderID,
		"order_no":     order.OrderNumber,
		"reason":       message,
		"scheduled_at": scheduledAt,
	})
}

// ============================================================
// RH-021 butir 3 (paket 04) — push FCM event ride-hailing.
//
// Semua metode non-fatal di pemanggil: kegagalan push tidak boleh membatalkan
// transisi status yang sudah commit.
// ============================================================

// sendToCourier — helper: kirim push data-only ke semua device driver.
// couriers.id adalah identitas user di tabel user_device_tokens, jadi tidak
// perlu lookup tambahan.
func (s *pushService) sendToCourier(ctx context.Context, order *domain.Order, courierID string, data map[string]string) error {
	courierUUID, err := uuid.Parse(courierID)
	if err != nil {
		return fmt.Errorf("order %s courier_id invalid: %w", order.ID, err)
	}
	data = enrichPushData(order, data, "courier_ride_offer")
	tokens, err := s.deviceTokenRepo.GetDeviceTokensByUserIDs(ctx, []uuid.UUID{courierUUID})
	if err != nil {
		return fmt.Errorf("get device tokens: %w", err)
	}
	devices := tokens[courierUUID]
	if len(devices) == 0 {
		slog.Info("push_courier_no_device", "order_id", order.ID, "courier_id", courierID)
		return nil
	}
	sent := 0
	for _, token := range devices {
		if err := sendFCMPushNotification(token, data); err != nil {
			slog.Warn("push_courier_failed", "order_id", order.ID, "error", err)
			continue
		}
		sent++
	}
	slog.Info("push_courier_sent", "order_id", order.ID, "type", data["type"], "devices", sent)
	return nil
}

// NotifyDriverRideOffer — tawaran ride untuk satu driver. Payload hanya data
// minimum: id/nomor order, jarak, dan sisa waktu tawaran bila ada.
func (s *pushService) NotifyDriverRideOffer(ctx context.Context, order *domain.Order, courierID string, data map[string]string) error {
	if order == nil {
		return fmt.Errorf("ride offer push: order kosong")
	}
	payload := map[string]string{
		"type":     "ride_offer",
		"order_id": order.ID,
		"order_no": order.OrderNumber,
	}
	if order.DispatchExpiry != nil {
		payload["expires_at"] = order.DispatchExpiry.Format(time.RFC3339)
	}
	if order.DistanceKM > 0 {
		payload["distance_km"] = fmt.Sprintf("%.2f", order.DistanceKM)
	}
	for key, value := range data {
		if value == "" {
			continue
		}
		payload[key] = value
	}
	return s.sendToCourier(ctx, order, courierID, payload)
}

// NotifyDriverLostItemCase (RH-017 scope item 4) memberi tahu driver bahwa
// penumpang melaporkan barang tertinggal pada trip yang sudah selesai.
//
// Payload hanya penanda kasus: tidak ada nomor telepon, tidak ada deskripsi
// bebas dari penumpang. Driver menghubungi penumpang lewat kanal chat/panggilan
// bertopeng, bukan lewat kontak mentah — itu bagian "menghubungkan kedua pihak
// tanpa membuka nomor telepon" pada AC yang sama.
func (s *pushService) NotifyDriverLostItemCase(ctx context.Context, order *domain.Order, courierID, disputeID string) error {
	if order == nil {
		return fmt.Errorf("lost item push: order kosong")
	}
	payload := map[string]string{
		"type":       "ride_lost_item",
		"order_id":   order.ID,
		"order_no":   order.OrderNumber,
		"dispute_id": disputeID,
	}
	return s.sendToCourier(ctx, order, courierID, payload)
}

// NotifyCustomerRideDriverFound — driver menerima order (searching → accepted).
func (s *pushService) NotifyCustomerRideDriverFound(ctx context.Context, orderID string) error {
	return s.rideCustomerPush(ctx, orderID, map[string]string{
		"type": "ride_driver_found",
	})
}

// NotifyCustomerRideDriverArrived — driver tiba. Pengingat PIN naik, tanpa
// pernah menyertakan nilai PIN di payload.
func (s *pushService) NotifyCustomerRideDriverArrived(ctx context.Context, orderID string) error {
	return s.rideCustomerPush(ctx, orderID, map[string]string{
		"type":                  "ride_driver_arrived",
		"boarding_pin_required": "true",
	})
}

// NotifyCustomerRideTripStarted — perjalanan dimulai (driver_arrived → on_trip).
func (s *pushService) NotifyCustomerRideTripStarted(ctx context.Context, orderID string) error {
	return s.rideCustomerPush(ctx, orderID, map[string]string{
		"type": "ride_trip_started",
	})
}

// NotifyCustomerRideCompleted — perjalanan selesai. Nominal struk sengaja tidak
// dikirim: angka final harus dibaca klien dari settlement server.
func (s *pushService) NotifyCustomerRideCompleted(ctx context.Context, orderID string) error {
	// Nama tipe mengikuti kontrak klien customer yang sudah ada
	// (`RideNotificationPolicy.TRIP_COMPLETED`), bukan nama bebas server.
	return s.rideCustomerPush(ctx, orderID, map[string]string{
		"type": "ride_trip_completed",
	})
}

// NotifyCustomerRideCancelled — semua status batal ride.
func (s *pushService) NotifyCustomerRideCancelled(ctx context.Context, orderID string, reason string) error {
	payload := map[string]string{
		"type": "ride_cancelled",
	}
	if reason != "" {
		payload["reason"] = reason
	}
	return s.rideCustomerPush(ctx, orderID, payload)
}

// rideCustomerPush — resolusi order lalu kirim ke device customer.
func (s *pushService) rideCustomerPush(ctx context.Context, orderID string, data map[string]string) error {
	order, err := s.resolveOrder(ctx, orderID)
	if err != nil {
		return err
	}
	data["order_id"] = orderID
	data["order_no"] = order.OrderNumber
	data["status"] = string(order.Status)
	return s.sendToCustomer(ctx, order, data)
}

// NotifyCustomerRideBookedForPassenger (F6) memberi tahu penumpang bahwa ada
// perjalanan atas namanya, dipesan orang lain.
//
// Mengapa lewat sendToCustomer dan bukan jalur baru: penerima yang bisa dijangkau
// tanpa kredensial SMS milik pemilik adalah device yang terdaftar pada akun
// penumpang. Kalau pemesan memesan untuk akun penumpang yang dikenal
// (PassengerID), perjalanan tercatat atas akun itu dan push sampai ke device-nya.
// Kalau penumpang tidak punya akun, tidak ada device — dan itu dilaporkan sebagai
// "tidak ada device" oleh sendToCustomer, bukan dipalsukan sebagai terkirim.
//
// Payload dijaga seminimal mungkin: hanya penanda tipe dan konteks order. Nama
// pemesan tidak pernah ikut, karena penumpang belum tentu mengenalnya dan pesan
// ke orang yang salah adalah kebocoran data pemesan.
func (s *pushService) NotifyCustomerRideBookedForPassenger(ctx context.Context, orderID string, data map[string]string) error {
	payload := map[string]string{
		"type": "ride_booked_for_you",
	}
	for key, value := range data {
		if value == "" {
			continue
		}
		payload[key] = value
	}
	return s.rideCustomerPush(ctx, orderID, payload)
}
