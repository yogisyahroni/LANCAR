package resilience

import (
	"testing"
	"time"
)

// Jitter: tanpa jitter, dua klien yang gagal pada saat yang sama menunggu dengan
// durasi SAMA PERSIS lalu mencoba lagi bersamaan. Backoff deterministik mengubah
// lonjakan sesaat menjadi badai percobaan ulang yang sinkron.
//
// Diuji langsung pada fungsi jitter dengan sumber acak yang disuntikkan, bukan
// dengan mengukur waktu: pengukuran waktu flaky pada mesin sibuk dan hanya
// membuktikan kebetulan penjadwalan, bukan perilakunya.
func TestApplyJitterSpreadsDelays(t *testing.T) {
	const delay = 100 * time.Millisecond
	const fraction = 0.3

	cases := []struct {
		random float64
		want   time.Duration
	}{
		{0.0, 100 * time.Millisecond},
		{0.5, 85 * time.Millisecond},
		{1.0, 70 * time.Millisecond},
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

// Jitter hanya boleh memendekkan: plafon MaxDelay tetap batas atas yang nyata.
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

// Config tanpa Jitter eksplisit harus tetap mendapat jitter bawaan.
func TestDefaultRetryConfigEnablesJitter(t *testing.T) {
	cfg := DefaultRetryConfig()
	if cfg.Jitter <= 0 {
		t.Fatalf("DefaultRetryConfig().Jitter = %v, want > 0", cfg.Jitter)
	}
}
