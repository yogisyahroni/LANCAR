package resilience

import (
	"context"
	"fmt"
	"math/rand/v2"
	"time"
)

// RetryConfig configures exponential backoff retry behavior.
type RetryConfig struct {
	MaxAttempts int           // maximum number of attempts (including first call)
	BaseDelay   time.Duration // initial delay
	MaxDelay    time.Duration // cap on delay
	Multiplier  float64       // backoff multiplier (e.g. 2.0 = double each time)
	// Jitter adalah fraksi delay yang diacak, 0..1. Nilai 0 memakai default
	// DefaultJitterFraction, bukan "tanpa jitter": pemanggil yang tidak menyetel
	// apa pun justru yang paling perlu dilindungi dari retry yang sinkron.
	Jitter float64
}

// DefaultJitterFraction adalah dispersi bawaan: delay akhir berada di antara 70%
// dan 100% nilai backoff. Cukup untuk memecah percobaan ulang yang sebelumnya
// bergerak serempak, tanpa memperpanjang waktu tunggu di atas plafon.
const DefaultJitterFraction = 0.3

// DefaultRetryConfig returns sensible defaults for outbound HTTP calls:
// 3 attempts, 300ms initial delay, doubling up to a 3s cap.
func DefaultRetryConfig() RetryConfig {
	return RetryConfig{
		MaxAttempts: 3,
		BaseDelay:   300 * time.Millisecond,
		MaxDelay:    3 * time.Second,
		Multiplier:  2.0,
		Jitter:      DefaultJitterFraction,
	}
}

// applyJitter memendekkan delay secara acak sebesar paling banyak fraction.
//
// Hanya memendekkan, tidak pernah memperpanjang: plafon MaxDelay tetap menjadi
// batas atas yang sebenarnya, dan menambah delay akan memperlambat pemulihan.
// rnd disuntikkan supaya perilakunya dapat diuji tanpa bergantung waktu.
func applyJitter(delay time.Duration, fraction float64, rnd func() float64) time.Duration {
	if delay <= 0 || fraction <= 0 {
		return delay
	}
	if fraction > 1 {
		fraction = 1
	}
	// rnd() di [0,1); delay * (1 - fraction*rnd) berada di (delay*(1-fraction), delay].
	keep := 1 - fraction*rnd()
	out := time.Duration(float64(delay) * keep)
	if out <= 0 {
		return delay
	}
	return out
}

// WithRetry executes fn with exponential backoff retry.
//
// fn returns (retryable, err): only errors with retryable == true are
// retried. ctx cancellation terminates the retry loop immediately and
// returns the context error. The final error (from the last attempt) is
// returned when all attempts fail.
func WithRetry(ctx context.Context, cfg RetryConfig, fn func() (retryable bool, err error)) error {
	if cfg.MaxAttempts < 1 {
		cfg.MaxAttempts = 1
	}
	delay := cfg.BaseDelay
	jitterFraction := cfg.Jitter
	if jitterFraction <= 0 {
		jitterFraction = DefaultJitterFraction
	}
	for attempt := 1; attempt <= cfg.MaxAttempts; attempt++ {
		retryable, err := fn()
		if err == nil {
			return nil
		}
		if !retryable || attempt == cfg.MaxAttempts {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
		wait := applyJitter(delay, jitterFraction, rand.Float64)
		// Wait or respect context cancellation.
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
		// Exponential backoff.
		delay = time.Duration(float64(delay) * cfg.Multiplier)
		if delay > cfg.MaxDelay {
			delay = cfg.MaxDelay
		}
	}
	return fmt.Errorf("all %d attempts failed", cfg.MaxAttempts)
}
