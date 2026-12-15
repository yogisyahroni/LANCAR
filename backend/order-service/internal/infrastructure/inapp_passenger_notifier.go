package infrastructure

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"tembus/order-service/internal/domain"
)

// F6: penyalur notifikasi penumpang lewat notification-service internal.
//
// Kenapa ini ada padahal sudah ada push FCM. FCM butuh kredensial Firebase milik
// pemilik; notification-service TIDAK butuh kredensial apa pun — ia menyimpan
// notifikasi (status pending) dan klien membacanya lewat GET /v1/notifications.
// Artinya kabar "ada perjalanan atas nama Anda" bisa disampaikan hari ini, tanpa
// menunggu vendor. Sebelumnya klaim saya bahwa jalur ini butuh vendor adalah
// keliru, dan klien ini adalah koreksinya.
//
// Batas yang dijaga:
//   - tujuan hanya akun penumpang (user_id). Nomor telepon TIDAK pernah dipakai
//     sebagai tujuan: itu butuh kredensial SMS dan berarti menebak pemilik nomor.
//   - idempotency key diturunkan dari order, sehingga replay/rekonsiliasi tidak
//     mengirim kabar yang sama dua kali.
//   - isi pesan tidak memuat nama pemesan maupun nomor penumpang.
type InAppPassengerNotifier struct {
	baseURL string
	apiKey  string
	client  *http.Client
}

// NewInAppPassengerNotifier membangun penyalur notifikasi in-app.
//
// Mengembalikan nil bila URL belum dikonfigurasi: pemanggil memperlakukan itu
// sebagai "kanal tidak tersedia" dan tetap menjalankan FCM, bukan gagal.
func NewInAppPassengerNotifier(baseURL, apiKey string) *InAppPassengerNotifier {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		return nil
	}
	return &InAppPassengerNotifier{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		client:  &http.Client{Timeout: 10 * time.Second},
	}
}

// NotifyPassengerBookedForOther mengirim satu notifikasi in-app ke akun penumpang.
//
// orderID dipakai sebagai bagian idempotency key agar pengiriman ulang tidak
// menggandakan kabar. passengerUserID kosong berarti penumpang tidak punya akun:
// itu bukan kesalahan, melainkan kanal yang tidak tersedia untuk penumpang ini,
// dan hasilnya dilaporkan sebagai ErrPassengerNoAccount supaya pemanggil tidak
// menganggap pesan sudah sampai.
func (n *InAppPassengerNotifier) NotifyPassengerBookedForOther(ctx context.Context, orderID, passengerUserID string) error {
	if n == nil {
		return domain.ErrNotifierUnavailable
	}
	if strings.TrimSpace(passengerUserID) == "" {
		return domain.ErrPassengerNoAccount
	}
	if strings.TrimSpace(orderID) == "" {
		return fmt.Errorf("order id wajib diisi untuk notifikasi penumpang")
	}

	payload := map[string]any{
		"idempotency_key": "ride-booked-for-other:" + orderID,
		"user_id":         passengerUserID,
		"channel":         "in_app",
		"purpose":         "order",
		"title":           "Ada perjalanan atas nama Anda",
		"body":            "Seseorang memesan perjalanan untuk Anda. Buka aplikasi untuk melihat detailnya.",
		"correlation_id":  orderID,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("susun notifikasi penumpang: %w", err)
	}

	url := n.baseURL + "/internal/v1/notifications"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("buat permintaan notifikasi: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Api-Key", n.apiKey)

	resp, err := n.client.Do(req)
	if err != nil {
		return fmt.Errorf("kirim notifikasi penumpang: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		// Badan respons dibaca terbatas: cukup untuk diagnosa, tanpa menggemukkan log.
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		return fmt.Errorf("notification-service menolak notifikasi (status %d): %s",
			resp.StatusCode, strings.TrimSpace(string(snippet)))
	}
	return nil
}

// NotifierAPIKeyFromEnv membaca kunci internal dari lingkungan.
//
// Dipisahkan supaya test tidak perlu menyentuh os.Getenv dan supaya satu tempat
// jelas menentukan header yang dipakai.
func NotifierAPIKeyFromEnv() string { return os.Getenv("INTERNAL_API_KEY") }

// NotificationServiceURLFromEnv membaca alamat notification-service.
func NotificationServiceURLFromEnv() string { return os.Getenv("NOTIFICATION_SERVICE_URL") }
