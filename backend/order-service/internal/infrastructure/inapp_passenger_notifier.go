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
	"tembus/order-service/internal/pkg/resilience"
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

	return n.postNotification(ctx, body)
}

// postNotification mengirim satu notifikasi dengan percobaan ulang.
//
// Kenapa retry aman di sini padahal ini menulis: `idempotency_key` diturunkan
// dari orderID ("ride-booked-for-other:"+orderID), dan notification-service
// menegakkannya di database — kunci yang sama mengembalikan id notifikasi
// pertama dengan duplicate=true, bukan membuat baris kedua
// (lihat notification-service/internal/repository/postgres.go). Jadi percobaan
// ulang tidak bisa menggandakan kabar ke penumpang.
//
// Ini pembeda yang penting dari klien pemindah uang (disburse, hold-deduct,
// sos-penalty): di sana retry tanpa idempotensi justru menciptakan pembayaran
// ganda, dan itu lebih buruk daripada gangguan jaringan yang hendak diperbaiki.
//
// Request dibangun ulang tiap percobaan karena body adalah io.Reader sekali
// pakai; mengulang request yang sama akan mengirim body kosong pada percobaan
// kedua. 5xx dan kegagalan transport diulang; 4xx tidak, karena permintaan yang
// sama akan ditolak dengan cara yang sama.
func (n *InAppPassengerNotifier) postNotification(ctx context.Context, body []byte) error {
	url := n.baseURL + "/internal/v1/notifications"
	var (
		lastErr  error
		lastResp *http.Response
	)
	retryErr := resilience.WithRetry(ctx, resilience.DefaultRetryConfig(), func() (bool, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
		if err != nil {
			lastErr = fmt.Errorf("buat permintaan notifikasi: %w", err)
			return false, lastErr
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Internal-Api-Key", n.apiKey)

		resp, err := n.client.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("kirim notifikasi penumpang: %w", err)
			return true, lastErr
		}
		if resp.StatusCode >= 500 {
			_ = resp.Body.Close()
			lastErr = fmt.Errorf("notification-service gagal sementara (status %d)", resp.StatusCode)
			return true, lastErr
		}
		lastErr = nil
		lastResp = resp
		return false, nil
	})
	if retryErr != nil {
		return lastErr
	}

	resp := lastResp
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
