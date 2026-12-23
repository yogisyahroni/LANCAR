package middleware

// Test ini membuktikan klaim yang menjadi inti perpindahan batas OTP ke
// `system_configs`: mengubah nilai konfigurasi mengubah batas efektif TANPA
// membangun ulang layanan.
//
// Tanpa test ini, "configurable" hanya berarti kuncinya ada di database.
// Konfigurasi yang dibaca sekali saat inisialisasi tetap menuntut deploy, jadi
// yang diuji di sini adalah pembacaan ulangnya - bukan keberadaan barisnya.

import (
	"context"
	"sync"
	"testing"
	"time"
)

// countingConfigSource mencatat berapa kali dibaca, sehingga test bisa
// membuktikan cache benar-benar bekerja dan tidak menembak database pada
// setiap request OTP.
type countingConfigSource struct {
	mu     sync.Mutex
	values map[string]int
	reads  int
}

func (c *countingConfigSource) GetIntConfig(_ context.Context, key string, defaultValue int) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.reads++
	if v, ok := c.values[key]; ok {
		return v
	}
	return defaultValue
}

func (c *countingConfigSource) readCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.reads
}

func (c *countingConfigSource) set(key string, value int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.values[key] = value
}

func withConfigSource(t *testing.T, src configSource) {
	t.Helper()
	previousTTL := policyCacheTTL
	SetConfigSource(src)
	t.Cleanup(func() {
		policyCacheTTL = previousTTL
		SetConfigSource(nil)
	})
}

// Nilai yang diubah operator harus berlaku pada pembacaan berikutnya.
func TestRateLimitPolicyPicksUpConfigChange(t *testing.T) {
	src := &countingConfigSource{values: map[string]int{
		"rate_limit.otp_send_phone.max":            3,
		"rate_limit.otp_send_phone.window_seconds": 300,
	}}
	withConfigSource(t, src)
	policyCacheTTL = 0 // cache dimatikan supaya test tidak bergantung pada waktu
	ctx := context.Background()

	before := policyOTPSendPhone.resolve(ctx)
	if before.maxRequests != 3 || before.window != 5*time.Minute {
		t.Fatalf("kebijakan awal = %d/%v, ingin 3/5m", before.maxRequests, before.window)
	}

	// Operator mengetatkan batas saat serangan berlangsung.
	src.set("rate_limit.otp_send_phone.max", 1)
	src.set("rate_limit.otp_send_phone.window_seconds", 900)

	after := policyOTPSendPhone.resolve(ctx)
	if after.maxRequests != 1 {
		t.Errorf("setelah config diubah, max = %d, ingin 1", after.maxRequests)
	}
	if after.window != 15*time.Minute {
		t.Errorf("setelah config diubah, window = %v, ingin 15m", after.window)
	}
}

// Kebijakan tidak boleh berubah hanya karena dibaca berulang kali: cache ada
// supaya jalur OTP tidak menambah satu query per request.
func TestRateLimitPolicyUsesCache(t *testing.T) {
	src := &countingConfigSource{values: map[string]int{
		"rate_limit.otp_send_phone.max":            3,
		"rate_limit.otp_send_phone.window_seconds": 300,
	}}
	withConfigSource(t, src)
	policyCacheTTL = time.Minute
	ctx := context.Background()

	for i := 0; i < 20; i++ {
		policyOTPSendPhone.resolve(ctx)
	}

	// Dua kunci dibaca pada pengisian pertama, sisanya dilayani cache.
	if reads := src.readCount(); reads > 2 {
		t.Errorf("config dibaca %d kali untuk 20 resolve, ingin <= 2 (cache tidak bekerja)", reads)
	}
}

// Nilai tak masuk akal tidak boleh berubah menjadi "tanpa batas" atau
// "blokir semua". Nol akan memblokir seluruh permintaan OTP; tanpa penjagaan,
// salah ketik admin menjadi pemadaman layanan.
func TestRateLimitPolicyFallsBackOnInvalidConfig(t *testing.T) {
	cases := []struct {
		name   string
		values map[string]int
		want   int
		window time.Duration
	}{
		{
			name:   "nol jatuh ke default",
			values: map[string]int{"rate_limit.otp_send_phone.max": 0, "rate_limit.otp_send_phone.window_seconds": 300},
			want:   3,
			window: 5 * time.Minute,
		},
		{
			name:   "negatif jatuh ke default",
			values: map[string]int{"rate_limit.otp_send_phone.max": -7, "rate_limit.otp_send_phone.window_seconds": -1},
			want:   3,
			window: 5 * time.Minute,
		},
		{
			name:   "kunci tidak ada jatuh ke default",
			values: map[string]int{},
			want:   3,
			window: 5 * time.Minute,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			withConfigSource(t, &countingConfigSource{values: tc.values})
			policyCacheTTL = 0

			got := policyOTPSendPhone.resolve(context.Background())
			if got.maxRequests != tc.want {
				t.Errorf("max = %d, ingin %d", got.maxRequests, tc.want)
			}
			if got.window != tc.window {
				t.Errorf("window = %v, ingin %v", got.window, tc.window)
			}
		})
	}
}

// Tanpa sumber konfigurasi sama sekali (misalnya test service lain atau
// pemanggilan sebelum wiring), limiter harus tetap memakai default lama -
// bukan nol dan bukan tanpa batas.
func TestRateLimitPolicyWithoutConfigSourceKeepsDefaults(t *testing.T) {
	SetConfigSource(nil)
	policyCacheTTL = 0

	got := policyOTPSendPhone.resolve(context.Background())
	if got.maxRequests != 3 {
		t.Errorf("max = %d, ingin 3", got.maxRequests)
	}
	if got.window != 5*time.Minute {
		t.Errorf("window = %v, ingin 5m", got.window)
	}
}
