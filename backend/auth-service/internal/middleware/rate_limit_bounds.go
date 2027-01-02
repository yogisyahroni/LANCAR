package middleware

import (
	"fmt"
	"net/http"
	"strconv"
	"time"
)

type rateLimitBounds struct {
	min          int
	max          int
	defaultValue int
}

// Explicit bounds for every rate_limit.* key consumed by auth-service.
// Values outside the range are clamped at runtime; consumers never disable a
// limit because of a zero, negative, or oversized configuration value.
var rateLimitBoundsByKey = map[string]rateLimitBounds{
	"rate_limit.global_ip.max":                 {min: 1, max: 10000, defaultValue: 100},
	"rate_limit.global_ip.window_seconds":      {min: 10, max: 3600, defaultValue: 60},
	"rate_limit.auth_ip.max":                   {min: 1, max: 1000, defaultValue: 20},
	"rate_limit.auth_ip.window_seconds":        {min: 10, max: 3600, defaultValue: 60},
	"rate_limit.otp_send_ip.max":               {min: 1, max: 100, defaultValue: 3},
	"rate_limit.otp_send_ip.window_seconds":    {min: 30, max: 3600, defaultValue: 300},
	"rate_limit.otp_send_phone.max":            {min: 1, max: 50, defaultValue: 3},
	"rate_limit.otp_send_phone.window_seconds": {min: 30, max: 3600, defaultValue: 300},
	"rate_limit.otp_verify_ip.max":             {min: 1, max: 100, defaultValue: 5},
	"rate_limit.otp_verify_ip.window_seconds":  {min: 60, max: 3600, defaultValue: 600},
	"rate_limit.ktp_upload.max":                {min: 1, max: 100, defaultValue: 5},
	"rate_limit.ktp_upload.window_seconds":     {min: 60, max: 3600, defaultValue: 600},
}

func normalizeRateLimitValue(key string, value int) int {
	bounds, ok := rateLimitBoundsByKey[key]
	if !ok {
		return value
	}
	if value <= 0 {
		return bounds.defaultValue
	}
	if value < bounds.min {
		return bounds.min
	}
	if value > bounds.max {
		return bounds.max
	}
	return value
}

func normalizeRateLimitPolicy(maxKey, windowKey string, maxRequests int, window time.Duration) (int, time.Duration) {
	maxRequests = normalizeRateLimitValue(maxKey, maxRequests)
	windowSeconds := normalizeRateLimitValue(windowKey, int(window/time.Second))
	return maxRequests, time.Duration(windowSeconds) * time.Second
}

var policyKTPUpload = rateLimitPolicy{
	keyPrefix:     "rl:courier:ktp",
	maxKey:        "rate_limit.ktp_upload.max",
	windowKey:     "rate_limit.ktp_upload.window_seconds",
	defaultMax:    5,
	defaultWindow: 10 * time.Minute,
}

// LimitKTPUpload limits courier KTP document uploads per authenticated user.
func LimitKTPUpload(rdb interface{ Close() error }) func(http.HandlerFunc) http.HandlerFunc {
	limiter := NewRateLimiter(assertRedis(rdb), policyKTPUpload)
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			key := GetUserIDFromContext(ctx)
			if key == "" {
				key = realClientIP(r)
			}
			allowed, current, retryAfter := limiter.allow(ctx, key)
			effective := policyKTPUpload.resolve(ctx)

			w.Header().Set("X-RateLimit-Limit", strconv.Itoa(effective.maxRequests))
			w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(max(0, effective.maxRequests-current)))

			if !allowed {
				seconds := int(retryAfter.Seconds())
				if seconds < 1 {
					seconds = 1
				}
				w.Header().Set("Retry-After", strconv.Itoa(seconds))
				WriteError(w, http.StatusTooManyRequests,
					"ERR_KTP_UPLOAD_RATE_LIMIT",
					fmt.Sprintf("Too many document upload attempts. Retry after %d seconds.", seconds),
					GetCorrelationID(ctx),
					GetRequestID(ctx),
					GetTraceID(ctx),
				)
				return
			}

			next.ServeHTTP(w, r)
		}
	}
}
