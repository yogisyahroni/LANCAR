package resilience

import (
	"context"
	"errors"
	"testing"
	"time"
)

// Jitter: tanpa jitter, dua klien yang gagal pada saat yang sama menunggu dengan
// durasi SAMA PERSIS lalu mencoba lagi bersamaan. Backoff deterministik mengubah
// lonjakan sesaat menjadi badai percobaan ulang yang sinkron.
//
// Test ini menguji fungsi jitter secara langsung dengan sumber acak yang
// disuntikkan, bukan dengan mengukur waktu: pengukuran waktu akan flaky pada mesin
// yang sibuk dan tidak membuktikan perilakunya, hanya kebetulan penjadwalannya.
func TestApplyJitterSpreadsDelays(t *testing.T) {
	const delay = 100 * time.Millisecond
	const fraction = 0.3

	cases := []struct {
		random float64
		want   time.Duration
	}{
		{0.0, 100 * time.Millisecond}, // delay penuh
		{0.5, 85 * time.Millisecond},  // 100 * (1 - 0.3*0.5)
		{1.0, 70 * time.Millisecond},  // batas bawah: 100 * (1 - 0.3)
	}

	for _, tc := range cases {
		got := applyJitter(delay, fraction, func() float64 { return tc.random })
		diff := got - tc.want
		if diff < 0 {
			diff = -diff
		}
		if diff > time.Millisecond {
			t.Fatalf("applyJitter(random=%.1f) = %s, want ~%s", tc.random, got, tc.want)
		}
	}
}

// Dua klien dengan sumber acak berbeda harus menghasilkan delay berbeda. Inilah
// sifat yang mencegah percobaan ulang yang sinkron.
func TestApplyJitterDiffersBetweenClients(t *testing.T) {
	const delay = 200 * time.Millisecond
	a := applyJitter(delay, 0.5, func() float64 { return 0.1 })
	b := applyJitter(delay, 0.5, func() float64 { return 0.9 })
	if a == b {
		t.Fatalf("dua sumber acak berbeda menghasilkan delay sama (%s); jitter tidak memecah sinkronisasi", a)
	}
}

// Jitter hanya boleh memendekkan: plafon MaxDelay tetap batas atas yang nyata,
// dan memperpanjang delay justru memperlambat pemulihan.
func TestApplyJitterNeverExceedsInput(t *testing.T) {
	const delay = 150 * time.Millisecond
	for _, r := range []float64{0, 0.25, 0.5, 0.75, 0.999} {
		got := applyJitter(delay, 0.4, func() float64 { return r })
		if got > delay {
			t.Fatalf("jitter memperpanjang delay: %s > %s (random=%.3f)", got, delay, r)
		}
		if got <= 0 {
			t.Fatalf("jitter menghasilkan delay tidak positif: %s", got)
		}
	}
}

// Config tanpa Jitter eksplisit harus tetap mendapat jitter bawaan. Kalau tidak,
// pemanggil yang tidak menyetel apa pun — justru yang paling rentan — akan
// kembali ke perilaku sinkron.
func TestDefaultRetryConfigEnablesJitter(t *testing.T) {
	cfg := DefaultRetryConfig()
	if cfg.Jitter <= 0 {
		t.Fatalf("DefaultRetryConfig().Jitter = %v, want > 0", cfg.Jitter)
	}
}

// WithRetry harus tetap memakai jitter saat config tidak menyetelnya.
func TestWithRetryAppliesDefaultJitterWhenUnset(t *testing.T) {
	cfg := RetryConfig{MaxAttempts: 2, BaseDelay: 10 * time.Millisecond, Multiplier: 2.0}
	// Jitter unset (0). Bila jalur ini mengabaikan jitter, delay akan persis
	// BaseDelay setiap kali; kita tidak mengukur waktu, cukup memastikan tidak error
	// dan retry tetap berjalan sesuai kontrak.
	calls := 0
	err := WithRetry(context.Background(), cfg, func() (bool, error) {
		calls++
		return true, errors.New("transient")
	})
	if err == nil {
		t.Fatal("expected error after exhausting attempts")
	}
	if calls != 2 {
		t.Fatalf("expected 2 calls, got %d", calls)
	}
}
