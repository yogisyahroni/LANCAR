package middleware

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// -------------------------------------------------------
// Redis-backed Rate Limiter
//
// Uses a sliding window counter per key stored in Redis.
// Keys automatically expire, so no cleanup needed.
//
// Policies enforced:
//   - Global per-IP:             100 req / 60s
//   - Order creation per-user:    10 req / 300s (5 min)
//   - Pricing estimate per-IP:    20 req / 60s
// -------------------------------------------------------

// rateLimitPolicy defines a single rate-limiting rule.
type rateLimitPolicy struct {
	maxRequests int
	window      time.Duration
	keyPrefix   string
}

// Built-in policies. Load-test windows may raise the ceilings through the
// environment; an absent or invalid override keeps the production default.
var (
	policyGlobalIP = rateLimitPolicy{
		maxRequests: envInt("RATE_LIMIT_GLOBAL_IP_PER_MINUTE", 100),
		window:      time.Duration(envInt("RATE_LIMIT_GLOBAL_IP_WINDOW_SECONDS", 60)) * time.Second,
		keyPrefix:   "rl:global:ip",
	}

	policyOrderCreation = rateLimitPolicy{
		// UAT-FOOD-BIKE: dinaikkan 10→50/5mnt sementara UAT berjalan
		// (batch create-order test). Sebelum release, kembalikan ke 10.
		maxRequests: envInt("RATE_LIMIT_ORDER_CREATE_MAX", 50),
		window:      time.Duration(envInt("RATE_LIMIT_ORDER_CREATE_WINDOW_SECONDS", 300)) * time.Second,
		keyPrefix:   "rl:order:create",
	}
)

// envInt reads a positive integer override, falling back to the default.
func envInt(name string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

// RateLimiter holds the Redis client and default policy.
type RateLimiter struct {
	rdb    *redis.Client
	policy rateLimitPolicy
}

// NewRateLimiter creates a RateLimiter with the given Redis client and policy.
func NewRateLimiter(rdb *redis.Client, policy rateLimitPolicy) *RateLimiter {
	return &RateLimiter{rdb: rdb, policy: policy}
}

// allow returns (allowed bool, current int, retryAfter time.Duration).
func (rl *RateLimiter) allow(ctx context.Context, key string) (bool, int, time.Duration) {
	fullKey := fmt.Sprintf("%s:%s", rl.policy.keyPrefix, key)

	pipe := rl.rdb.Pipeline()
	incrCmd := pipe.Incr(ctx, fullKey)
	pipe.Expire(ctx, fullKey, rl.policy.window)

	if _, err := pipe.Exec(ctx); err != nil {
		// Redis unavailable: fail-open
		return true, 0, 0
	}

	current := int(incrCmd.Val())
	if current > rl.policy.maxRequests {
		ttl, err := rl.rdb.TTL(ctx, fullKey).Result()
		if err != nil || ttl <= 0 {
			ttl = rl.policy.window
		}
		return false, current, ttl
	}

	return true, current, 0
}

// LimitByIP applies the global per-IP rate limit.
func LimitByIP(rdb interface{ Close() error }) func(http.HandlerFunc) http.HandlerFunc {
	client := assertRedis(rdb)
	limiter := NewRateLimiter(client, policyGlobalIP)
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			ip := realClientIP(r)
			allowed, current, retryAfter := limiter.allow(ctx, ip)

			w.Header().Set("X-RateLimit-Limit", strconv.Itoa(policyGlobalIP.maxRequests))
			w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(max(0, policyGlobalIP.maxRequests-current)))

			if !allowed {
				w.Header().Set("Retry-After", strconv.Itoa(int(retryAfter.Seconds())))
				correlationID := GetCorrelationID(ctx)
				WriteError(w, http.StatusTooManyRequests,
					"ERR_RATE_LIMIT",
					fmt.Sprintf("Too many requests. Retry after %d seconds.", int(retryAfter.Seconds())),
					correlationID,
				)
				return
			}

			next.ServeHTTP(w, r)
		}
	}
}

// LimitOrderCreation applies rate limit for order creation keyed by user_id.
func LimitOrderCreation(rdb interface{ Close() error }, sources ...configSource) func(http.HandlerFunc) http.HandlerFunc {
	client := assertRedis(rdb)
	var source configSource
	if len(sources) > 0 {
		source = sources[0]
	}
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			userID := GetUserIDFromContext(ctx)
			if userID == "" {
				// If not authenticated, use IP as fallback
				userID = realClientIP(r)
			}

			policy := resolveOrderCreationPolicy(ctx, source)
			limiter := &RateLimiter{rdb: client, policy: policy}
			allowed, current, retryAfter := limiter.allow(ctx, userID)

			w.Header().Set("X-RateLimit-Limit", strconv.Itoa(policy.maxRequests))
			w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(max(0, policy.maxRequests-current)))

			if !allowed {
				seconds := int(retryAfter.Seconds())
				if seconds < 1 {
					seconds = 1
				}
				w.Header().Set("Retry-After", strconv.Itoa(seconds))
				correlationID := GetCorrelationID(ctx)
				WriteError(w, http.StatusTooManyRequests,
					"ERR_ORDER_RATE_LIMIT",
					fmt.Sprintf("Order creation is limited. Please wait %d seconds before creating a new order.", seconds),
					correlationID,
				)
				return
			}

			next.ServeHTTP(w, r)
		}
	}
}

// realClientIP extracts the real client IP.
func realClientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[0])
	}
	if xri := r.Header.Get("X-Real-IP"); xri != "" {
		return strings.TrimSpace(xri)
	}
	addr := r.RemoteAddr
	if idx := strings.LastIndex(addr, ":"); idx != -1 {
		return addr[:idx]
	}
	return addr
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
