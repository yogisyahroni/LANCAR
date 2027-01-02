package middleware

import (
	"context"
	"testing"
	"time"
)

func withBoundsConfig(t *testing.T, src configSource) {
	t.Helper()
	previousTTL := policyCacheTTL
	SetConfigSource(src)
	policyCacheTTL = 0
	t.Cleanup(func() {
		SetConfigSource(nil)
		policyCacheTTL = previousTTL
	})
}

func TestRateLimitBoundsCoverEveryAuthPolicyKey(t *testing.T) {
	required := []string{
		"rate_limit.global_ip.max",
		"rate_limit.global_ip.window_seconds",
		"rate_limit.auth_ip.max",
		"rate_limit.auth_ip.window_seconds",
		"rate_limit.otp_send_ip.max",
		"rate_limit.otp_send_ip.window_seconds",
		"rate_limit.otp_send_phone.max",
		"rate_limit.otp_send_phone.window_seconds",
		"rate_limit.otp_verify_ip.max",
		"rate_limit.otp_verify_ip.window_seconds",
		"rate_limit.ktp_upload.max",
		"rate_limit.ktp_upload.window_seconds",
	}
	for _, key := range required {
		bounds, ok := rateLimitBoundsByKey[key]
		if !ok {
			t.Fatalf("missing bounds for %s", key)
		}
		if bounds.min < 1 || bounds.max <= bounds.min {
			t.Fatalf("invalid bounds for %s: %+v", key, bounds)
		}
	}
}

func TestResolveClampsConfiguredValuesToBounds(t *testing.T) {
	src := &countingConfigSource{values: map[string]int{
		"rate_limit.global_ip.max":                 999999,
		"rate_limit.global_ip.window_seconds":      1,
		"rate_limit.otp_send_phone.max":            0,
		"rate_limit.otp_send_phone.window_seconds": 0,
	}}
	withBoundsConfig(t, src)
	ctx := context.Background()

	global := policyGlobalIP.resolve(ctx)
	if global.maxRequests != rateLimitBoundsByKey["rate_limit.global_ip.max"].max {
		t.Errorf("global max = %d, want clamped max %d", global.maxRequests, rateLimitBoundsByKey["rate_limit.global_ip.max"].max)
	}
	if global.window != time.Duration(rateLimitBoundsByKey["rate_limit.global_ip.window_seconds"].min)*time.Second {
		t.Errorf("global window = %v, want clamped min", global.window)
	}

	phone := policyOTPSendPhone.resolve(ctx)
	if phone.maxRequests != 3 || phone.window != 5*time.Minute {
		t.Errorf("zero config must not disable limits: got %d/%v, want 3/5m", phone.maxRequests, phone.window)
	}
}

func TestResolveClampsValuesBeforeCaching(t *testing.T) {
	previousTTL := policyCacheTTL
	SetConfigSource(&countingConfigSource{values: map[string]int{
		"rate_limit.global_ip.max":            999999,
		"rate_limit.global_ip.window_seconds": 1,
	}})
	policyCacheTTL = time.Minute
	InvalidatePolicyCache()
	t.Cleanup(func() {
		SetConfigSource(nil)
		policyCacheTTL = previousTTL
		InvalidatePolicyCache()
	})

	wantMax := rateLimitBoundsByKey["rate_limit.global_ip.max"].max
	wantWindow := time.Duration(rateLimitBoundsByKey["rate_limit.global_ip.window_seconds"].min) * time.Second
	for i := 0; i < 2; i++ {
		got := policyGlobalIP.resolve(context.Background())
		if got.maxRequests != wantMax || got.window != wantWindow {
			t.Fatalf("resolve call %d = %d/%v, want clamped %d/%v", i+1, got.maxRequests, got.window, wantMax, wantWindow)
		}
	}
}

func TestKTPUploadPolicyDefaultsAndConfigOverride(t *testing.T) {
	SetConfigSource(nil)
	policyCacheTTL = 0
	got := policyKTPUpload.resolve(context.Background())
	if got.maxRequests != 5 || got.window != 10*time.Minute {
		t.Fatalf("KTP defaults = %d/%v, want 5/10m", got.maxRequests, got.window)
	}

	withBoundsConfig(t, &countingConfigSource{values: map[string]int{
		"rate_limit.ktp_upload.max":            2,
		"rate_limit.ktp_upload.window_seconds": 120,
	}})
	got = policyKTPUpload.resolve(context.Background())
	if got.maxRequests != 2 || got.window != 2*time.Minute {
		t.Fatalf("KTP override = %d/%v, want 2/2m", got.maxRequests, got.window)
	}
}
