package service

import (
	"context"
	"fmt"
	"log/slog"

	"tembus/order-service/internal/domain"
)

// F6: pemberitahuan ke penumpang bahwa ada perjalanan atas namanya.
//
// Kenapa push, bukan SMS. notification-service menolak channel "sms" pada
// kontraknya (internal/domain/notification.go: channel yang sah hanya push,
// in_app, whatsapp). Klien penumpang yang tidak membuka aplikasi tetap bisa
// menerima push data-only selama device-nya terdaftar untuk akun penumpang.
// SMS hanya bisa dikirim dengan kredensial milik pemilik, dan itu dicatat
// sebagai runtime eksternal yang belum diverifikasi — bukan dipalsukan di sini.
//
// Kenapa pemberitahuan ini bukan pelengkap. Penumpang tidak hadir dalam
// transaksi. Tanpa pesan ini, "persetujuan" hanyalah pernyataan pemesan tentang
// orang yang tidak ikut bicara. Pesan ini yang membuat penumpang tahu namanya
// dibagikan ke driver, dan memberinya kesempatan menolak sebelum trip.
//
// Aturan private yang dijaga di sini:
//   - pesan TIDAK memuat nama atau nomor PEMESAN. Penumpang belum tentu mengenal
//     pemesan, dan pesan ke orang yang salah adalah kebocoran data pemesan.
//   - pesan TIDAK memuat nomor telepon penumpang itu sendiri; tidak ada gunanya
//     mengirim nomor kembali ke pemiliknya, dan itu menambah satu salinan lagi di
//     kanal yang tidak perlu.
//   - log tidak pernah memuat nama/nomor, hanya order id dan tipe pesan.

// rideBookedPassengerPushNotifier mengirim pemberitahuan lewat PushService yang
// sudah ada. Ia memakai RidePushNotifier karena antarmuka itulah yang sudah
// menghormati batas payload ride (tanpa nomor telepon, tanpa alamat lengkap).
type rideBookedPassengerPushNotifier struct {
	push    domain.PushService
	repo    domain.RideBookedPassengerRepository
	orderOf func(ctx context.Context, orderID string) (*domain.Order, error)
}

// NewRideBookedPassengerNotifier merangkai jalur pemberitahuan penumpang (F6).
//
// `lookupOrder` dipakai untuk mendapatkan nomor order yang ditampilkan di pesan.
// Kalau push service tidak mendukung notifikasi ride, konstruktor ini tetap
// mengembalikan notifier — tetapi setiap pengiriman akan melaporkan "tidak
// didukung" alih-alih diam-diam sukses. Diam lebih buruk: operator akan mengira
// penumpang sudah diberi tahu.
func NewRideBookedPassengerNotifier(
	push domain.PushService,
	repo domain.RideBookedPassengerRepository,
	lookupOrder func(ctx context.Context, orderID string) (*domain.Order, error),
) domain.RideBookedPassengerNotifier {
	return &rideBookedPassengerPushNotifier{push: push, repo: repo, orderOf: lookupOrder}
}

// NotifyRideBookedForPassenger mengirim satu pemberitahuan untuk satu order.
//
// Sifatnya idempoten dilihat dari efeknya: `MarkRideBookedPassengerNotified`
// dipanggil pemanggil setelah ini sukses, dan notifier sendiri tidak mengubah
// keadaan apa pun. Mengirim ulang hanya menghasilkan pesan ganda, bukan baris
// ganda — itu konsekuensi yang bisa diterima untuk notifikasi.
func (n *rideBookedPassengerPushNotifier) NotifyRideBookedForPassenger(
	ctx context.Context,
	orderID string,
	details domain.RidePassengerDetails,
) error {
	if n.push == nil {
		return fmt.Errorf("push service belum tersedia")
	}

	// RidePushNotifier adalah antarmuka terpisah supaya implementasi push yang
	// belum mendukung ride tetap kompatibel. Kalau tidak ada, kita laporkan
	// dengan jelas — bukan menganggap pemberitahuan terkirim.
	ridePush, ok := n.push.(domain.RidePushNotifier)
	if !ok {
		return fmt.Errorf("push service tidak mendukung notifikasi ride")
	}

	orderNo := ""
	if n.orderOf != nil {
		if order, err := n.orderOf(ctx, orderID); err == nil && order != nil {
			orderNo = order.OrderNumber
		}
	}

	// Payload hanya penanda: tidak ada nama, tidak ada nomor, tidak ada alamat.
	// Aplikasi penumpang yang menyusun kalimatnya, karena hanya aplikasi yang tahu
	// bahasa dan konteks penggunanya.
	payload := map[string]string{
		"type":         "ride_booked_for_you",
		"order_id":     orderID,
		"relationship": string(details.Relationship),
	}
	if orderNo != "" {
		payload["order_no"] = orderNo
	}

	// NotifyDriverRideOffer adalah satu-satunya jalur yang mengirim ke user lain
	// berdasarkan id; untuk penumpang kita pakai jalur customer yang sudah ada.
	// RidePushNotifier tidak punya metode "kirim ke user sembarang" — dan itu
	// benar: membuka jalur itu akan membuat service bisa mengirim apa pun ke siapa
	// pun. Karena itu pemberitahuan penumpang dikirim lewat penanda order, dan
	// klien yang menampilkannya hanya bila akun penumpang tertaut ke order ini.
	if err := ridePush.NotifyCustomerRideBookedForPassenger(ctx, orderID, payload); err != nil {
		slog.Warn("ride_booked_passenger_push_failed", "order_id", orderID, "error", err)
		return err
	}
	slog.Info("ride_booked_passenger_push_sent", "order_id", orderID, "type", payload["type"])
	return nil
}
