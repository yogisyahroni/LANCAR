package domain

import (
	"context"

	"github.com/google/uuid"
)

// ============================================================
// FOOD-BIKE-064 — Push Notification (device token + FCM wiring)
// Tabel user_device_tokens (migration 20260806000011):
// merchant/courier/customer register token FCM via POST /api/v1/device-tokens.
// PushService mengirim notifikasi ke merchant saat order food masuk
// (pending_merchant) — SLA 3 menit respon merchant (FOOD-BIKE-022).
// ============================================================

// DeviceTokenRepository — akses user_device_tokens.
type DeviceTokenRepository interface {
	// UpsertDeviceToken menyimpan/memperbarui token per user (UNIQUE user_id, token).
	UpsertDeviceToken(ctx context.Context, userID uuid.UUID, token, platform, appName string) error
	// GetDeviceTokensByUserIDs mengembalikan map[userID][]token aktif.
	GetDeviceTokensByUserIDs(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID][]string, error)
	// GetMerchantOwnerUserID me-resolve merchants.user_id dari merchant ID.
	GetMerchantOwnerUserID(ctx context.Context, merchantID string) (uuid.UUID, error)
}

// PushService — abstraksi kirim push notification FCM.
type PushService interface {
	// NotifyMerchantNewOrder memberi tahu owner merchant ada order food baru
	// menunggu respon (status pending_merchant). Idempotent per order.
	NotifyMerchantNewOrder(ctx context.Context, orderID string) error
	// NotifyCustomerOrderCancelled (FB-084) memberi tahu customer bahwa
	// ordernya dibatalkan karena KESALAHAN MERCHANT (reject / timeout respon).
	// Message berisi alasan pembatalan. Non-fatal: gagal kirim hanya di-log.
	NotifyCustomerOrderCancelled(ctx context.Context, orderID string, message string) error
	// NotifyCustomerOrderUpdated (FB-087) memberi tahu customer bahwa item
	// ordernya diubah merchant sebelum konfirmasi (nilai tidak boleh naik).
	// Non-fatal: gagal kirim hanya di-log.
	NotifyCustomerOrderUpdated(ctx context.Context, orderID string, message string) error
	// NotifyCustomerOrderScheduled (FB-123) memberi tahu customer bahwa order
	// food mereka dijadwalkan — type "order_scheduled" + scheduled time.
	// Non-fatal: gagal kirim hanya di-log (pola NotifyCustomerOrderCancelled).
	NotifyCustomerOrderScheduled(ctx context.Context, orderID string, message string) error
	// NotifyCustomerMerchantAccepted (FB-124) memberi tahu customer bahwa
	// merchant menerima pesanan food (status preparing).
	NotifyCustomerMerchantAccepted(ctx context.Context, orderID string, message string) error
	// NotifyCustomerDriverAssigned (FB-124) memberi tahu customer bahwa
	// driver sudah di-assign ke order food (status accepted).
	NotifyCustomerDriverAssigned(ctx context.Context, orderID string, message string) error
	// NotifyCustomerPickedUp (FB-124) memberi tahu customer bahwa pesanan
	// food sudah diambil driver dari merchant (status picked_up).
	NotifyCustomerPickedUp(ctx context.Context, orderID string, message string) error
	// NotifyCustomerDelivered (FB-124) memberi tahu customer bahwa pesanan
	// food sudah diantar (status delivered).
	NotifyCustomerDelivered(ctx context.Context, orderID string, message string) error
	// NotifyMerchantPickedUp (FB-124) memberi tahu merchant bahwa driver
	// sudah mengambil pesanan (konfirmasi serah terima, status picked_up).
	NotifyMerchantPickedUp(ctx context.Context, orderID string, message string) error
	// NotifyMerchantDelivered (FB-124) memberi tahu merchant bahwa pesanan
	// sudah diantar ke customer (status delivered).
	NotifyMerchantDelivered(ctx context.Context, orderID string, message string) error
}

// ============================================================
// RH-021 butir 3 (paket 04) — push FCM khusus event ride-hailing.
//
// Kenapa interface terpisah: PushService adalah kontrak vertikal lain yang
// sudah dipakai food/parcel. Menambah metode ke sana memaksa setiap fake dan
// implementasi lama berubah tanpa manfaat. RidePushNotifier di-assert di
// runtime, jadi implementasi push yang belum mendukung ride tetap kompatibel
// dan hanya kehilangan push (bukan gagal).
//
// Aturan privasi yang dijaga di sini:
//   - payload hanya data minimum (order id, nomor, status, jarak/ETA);
//   - tidak ada nomor telepon pihak mana pun;
//   - PIN naik TIDAK pernah ikut ke payload; yang dikirim hanya penanda
//     "lihat PIN" (keputusan 2.22 + RH-011).
// ============================================================

// RidePushNotifier — notifikasi push untuk siklus ride-hailing.
type RidePushNotifier interface {
	// NotifyDriverRideOffer memberi tahu satu driver bahwa ada tawaran ride
	// yang menunggu. `data` boleh berisi sisa waktu/ETA/jarak dari dispatch;
	// alamat lengkap tujuan tidak termasuk (keputusan 2.22).
	NotifyDriverRideOffer(ctx context.Context, order *Order, courierID string, data map[string]string) error
	// NotifyCustomerRideDriverFound dipanggil setelah driver menerima order.
	NotifyCustomerRideDriverFound(ctx context.Context, orderID string) error
	// NotifyCustomerRideDriverArrived dipanggil saat status driver_arrived.
	// Payload hanya mengingatkan untuk membuka PIN, tidak memuat PIN.
	NotifyCustomerRideDriverArrived(ctx context.Context, orderID string) error
	// NotifyCustomerRideTripStarted dipanggil saat status on_trip.
	NotifyCustomerRideTripStarted(ctx context.Context, orderID string) error
	// NotifyCustomerRideCompleted dipanggil saat status completed (struk final
	// berasal dari settlement server, bukan dari payload push).
	NotifyCustomerRideCompleted(ctx context.Context, orderID string) error
	// NotifyCustomerRideCancelled dipanggil untuk semua status batal ride.
	NotifyCustomerRideCancelled(ctx context.Context, orderID string, reason string) error
	// NotifyCustomerRideBookedForPassenger (F6) memberi tahu penumpang bahwa ada
	// perjalanan atas namanya, dipesan orang lain.
	//
	// Ini berbeda dari notifikasi customer biasa: penerimanya bukan pemesan
	// order. Karena itu payload-nya hanya penanda (`ride_booked_for_you`) —
	// tanpa nama pemesan, tanpa nomor telepon siapa pun, tanpa alamat. Klien yang
	// menentukan bagaimana menyampaikannya, dan hanya menampilkannya bila akun
	// penumpang memang tertaut ke order ini.
	//
	// Tanpa pemberitahuan ini, "persetujuan" hanyalah pernyataan pemesan tentang
	// orang yang tidak hadir dalam transaksi — dan itu bukan persetujuan.
	NotifyCustomerRideBookedForPassenger(ctx context.Context, orderID string, data map[string]string) error
}
