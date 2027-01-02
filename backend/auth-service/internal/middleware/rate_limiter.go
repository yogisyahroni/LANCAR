package middleware

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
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
//   - OTP send per-phone:          3 req / 300s (5 min)
//   - OTP verify per-session:      5 attempts / OTP TTL
//   - Auth endpoints per-IP:       20 req / 60s
// -------------------------------------------------------

// rateLimitPolicy defines a single rate-limiting rule.
//
// Angka batasnya TIDAK ditulis di sini. Setiap kebijakan hanya membawa nama kunci
// di `system_configs` beserta default eksplisit; default itu adalah fallback bila
// barisnya belum ada, dan nilainya sengaja tetap sama dengan literal yang dulu
// tertulis di berkas ini supaya perilaku bawaan tidak berubah.
//
// Alasannya datang dari AGENTS.md §6.1: limit OTP membatasi biaya SMS berbayar
// (permukaan yang bisa dipompa lewat SMS pumping), jadi angkanya harus bisa
// diubah operator tanpa membangun ulang layanan.
type rateLimitPolicy struct {
	// keyPrefix is the Redis key prefix for this policy.
	keyPrefix string
	// maxKey dan windowKey adalah kunci `system_configs`.
	maxKey    string
	windowKey string
	// defaultMax dan defaultWindow dipakai saat konfigurasi tidak tersedia.
	defaultMax    int
	defaultWindow time.Duration

	// maxRequests dan window adalah nilai EFEKTIF setelah resolve(). Keduanya
	// diisi oleh resolve() dan hanya boleh dibaca setelahnya.
	maxRequests int
	window      time.Duration
}

// configSource adalah irisan sempit dari ConfigRepository. Rate limiter hanya
// butuh angka, sehingga ia tidak ikut terikat pada perubahan antarmuka lain.
type configSource interface {
	GetIntConfig(ctx context.Context, key string, defaultValue int) int
}

var (
	configMu     sync.RWMutex
	configReader configSource

	// policyCacheTTL membatasi seberapa sering database dibaca. Lima detik
	// dipilih dengan sadar: perubahan admin harus berlaku tanpa restart, tetapi
	// membaca config pada setiap request OTP akan menambah satu query ke jalur
	// terpanas di layanan ini.
	policyCacheTTL = 5 * time.Second

	policyCacheMu sync.Mutex
	policyCache   = map[string]cachedPolicy{}
)

type cachedPolicy struct {
	max       int
	window    time.Duration
	expiresAt time.Time
}

// SetConfigSource memasang pembaca konfigurasi. Tanpa pemanggilan ini seluruh
// kebijakan memakai default - persis perilaku sebelum perubahan ini.
func SetConfigSource(src configSource) {
	configMu.Lock()
	configReader = src
	configMu.Unlock()
	InvalidatePolicyCache()
}

// InvalidatePolicyCache memaksa pembacaan berikutnya mengambil nilai terbaru.
func InvalidatePolicyCache() {
	policyCacheMu.Lock()
	policyCache = map[string]cachedPolicy{}
	policyCacheMu.Unlock()
}

// resolve mengembalikan kebijakan efektif: angka dari `system_configs`, atau
// default bila kuncinya tidak ada.
func (p rateLimitPolicy) resolve(ctx context.Context) rateLimitPolicy {
	if p.maxKey == "" && p.windowKey == "" {
		p.maxRequests, p.window = p.defaultMax, p.defaultWindow
		return p
	}

	cacheKey := p.maxKey + "|" + p.windowKey
	if policyCacheTTL > 0 {
		policyCacheMu.Lock()
		cached, ok := policyCache[cacheKey]
		policyCacheMu.Unlock()
		if ok && time.Now().Before(cached.expiresAt) {
			p.maxRequests, p.window = cached.max, cached.window
			return p
		}
	}

	configMu.RLock()
	reader := configReader
	configMu.RUnlock()

	maxRequests := p.defaultMax
	window := p.defaultWindow
	if reader != nil {
		maxRequests = reader.GetIntConfig(ctx, p.maxKey, p.defaultMax)
		windowSeconds := reader.GetIntConfig(ctx, p.windowKey, int(p.defaultWindow/time.Second))
		if windowSeconds > 0 {
			window = time.Duration(windowSeconds) * time.Second
		}
	}

	// Nol atau negatif diperlakukan sebagai "tidak dikonfigurasi", bukan "tanpa
	// batas". Limit 0 akan memblokir seluruh permintaan OTP, jadi salah ketik
	// admin tidak boleh berubah menjadi pemadaman layanan.
	if maxRequests <= 0 {
		maxRequests = p.defaultMax
	}
	if window <= 0 {
		window = p.defaultWindow
	}

	p.maxRequests, p.window = normalizeRateLimitPolicy(p.maxKey, p.windowKey, maxRequests, window)
	if policyCacheTTL > 0 {
		policyCacheMu.Lock()
		policyCache[cacheKey] = cachedPolicy{
			max:       p.maxRequests,
			window:    p.window,
			expiresAt: time.Now().Add(policyCacheTTL),
		}
		policyCacheMu.Unlock()
	}

	return p
}

// Built-in policies. Ekspor nama variabelnya saja; angka diambil dari config.
var (
	policyGlobalIP = rateLimitPolicy{
		keyPrefix:     "rl:global:ip",
		maxKey:        "rate_limit.global_ip.max",
		windowKey:     "rate_limit.global_ip.window_seconds",
		defaultMax:    100,
		defaultWindow: 60 * time.Second,
	}

	// policyOTPSend mengatur batas per-IP untuk pengiriman OTP. Ia dipisahkan
	// dari batas per-nomor karena dua pola penyalahgunaan yang berbeda: penyerang
	// yang menyapu banyak nomor terlihat sebagai banyak IP, sedangkan OTP bombing
	// menghantam satu nomor. Keduanya perlu ambang sendiri.
	policyOTPSend = rateLimitPolicy{
		keyPrefix:     "rl:otp:send",
		maxKey:        "rate_limit.otp_send_ip.max",
		windowKey:     "rate_limit.otp_send_ip.window_seconds",
		defaultMax:    3,
		defaultWindow: 5 * time.Minute,
	}

	// policyOTPSendPhone mengatur batas per-nomor.
	//
	// Default 3 per 5 menit SENGAJA sama dengan perilaku sebelum pemisahan ini.
	// Memisahkan per-nomor dari per-IP adalah perubahan struktur; mengubah
	// ketatnya sekaligus akan menjadi pelonggaran kontrol keamanan yang tidak
	// pernah diputuskan siapa pun. Setelah pemisahan ini, operator bisa
	// mengetatkan atau melonggarkan lewat config - dan itu keputusan mereka,
	// bukan efek samping refactor.
	policyOTPSendPhone = rateLimitPolicy{
		keyPrefix:     "rl:otp:send:phone",
		maxKey:        "rate_limit.otp_send_phone.max",
		windowKey:     "rate_limit.otp_send_phone.window_seconds",
		defaultMax:    3,
		defaultWindow: 5 * time.Minute,
	}

	policyOTPVerify = rateLimitPolicy{
		keyPrefix:     "rl:otp:verify",
		maxKey:        "rate_limit.otp_verify_ip.max",
		windowKey:     "rate_limit.otp_verify_ip.window_seconds",
		defaultMax:    5,
		defaultWindow: 10 * time.Minute, // 10 min — longer than OTP TTL
	}

	policyAuthIP = rateLimitPolicy{
		keyPrefix:     "rl:auth:ip",
		maxKey:        "rate_limit.auth_ip.max",
		windowKey:     "rate_limit.auth_ip.window_seconds",
		defaultMax:    20,
		defaultWindow: 60 * time.Second,
	}
)

// RateLimiter holds the Redis client and default policy.
type RateLimiter struct {
	rdb    *redis.Client
	policy rateLimitPolicy
}

// NewRateLimiter creates a RateLimiter with the given Redis client and policy.
func NewRateLimiter(rdb *redis.Client, policy rateLimitPolicy) *RateLimiter {
	return &RateLimiter{rdb: rdb, policy: policy}
}

// -------------------------------------------------------
// Core: sliding window increment via INCR + EXPIRE
// -------------------------------------------------------

// allow returns (allowed bool, current int, retryAfter time.Duration).
// Uses Redis INCR + EXPIRE for an approximate sliding window.
func (rl *RateLimiter) allow(ctx context.Context, key string) (bool, int, time.Duration) {
	// Kebijakan di-resolve per pemanggilan: inilah yang membuat perubahan dari
	// admin berlaku tanpa restart. Tanpa resolve, limiter memakai default yang
	// dirakit sekali saat paket diinisialisasi.
	policy := rl.policy.resolve(ctx)

	fullKey := fmt.Sprintf("%s:%s", policy.keyPrefix, key)

	pipe := rl.rdb.Pipeline()
	incrCmd := pipe.Incr(ctx, fullKey)
	pipe.Expire(ctx, fullKey, policy.window)

	if _, err := pipe.Exec(ctx); err != nil {
		// Redis unavailable: fail-open (allow the request, log the error).
		// In production, consider fail-closed for critical endpoints.
		return true, 0, 0
	}

	current := int(incrCmd.Val())
	if current > policy.maxRequests {
		// Calculate remaining TTL for Retry-After header.
		ttl, err := rl.rdb.TTL(ctx, fullKey).Result()
		if err != nil || ttl <= 0 {
			ttl = policy.window
		}
		return false, current, ttl
	}

	return true, current, 0
}

// -------------------------------------------------------
// Middleware factories — one per policy
// -------------------------------------------------------

// LimitByIP applies the global per-IP rate limit.
// Use this as the outermost middleware on all public endpoints.
func LimitByIP(rdb *redis.Client) func(http.HandlerFunc) http.HandlerFunc {
	limiter := NewRateLimiter(rdb, policyGlobalIP)
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			ip := realClientIP(r)
			allowed, current, retryAfter := limiter.allow(ctx, ip)

			// Header memakai kebijakan yang sudah di-resolve, bukan variabel paket
			// mentah - variabel paket hanya membawa default, bukan nilai efektif.
			effective := policyGlobalIP.resolve(ctx)

			// Always expose rate limit headers (RFC 6585)
			w.Header().Set("X-RateLimit-Limit", strconv.Itoa(effective.maxRequests))
			w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(max(0, effective.maxRequests-current)))

			if !allowed {
				w.Header().Set("Retry-After", strconv.Itoa(int(retryAfter.Seconds())))
				correlationID := GetCorrelationID(ctx)
				WriteError(w, http.StatusTooManyRequests,
					"ERR_RATE_LIMIT",
					fmt.Sprintf("Too many requests. Retry after %d seconds.", int(retryAfter.Seconds())),
					correlationID,
					GetRequestID(ctx),
					GetTraceID(ctx),
				)
				return
			}

			next.ServeHTTP(w, r)
		}
	}
}

// LimitOTPSend applies the OTP send rate limit keyed by phone number.
// Expects the phone number to be extracted from the request body.
// Since the body is not parsed yet at middleware time, we key by IP here;
// the handler itself should do secondary validation by phone.
func LimitOTPSend(rdb *redis.Client) func(http.HandlerFunc) http.HandlerFunc {
	limiter := NewRateLimiter(rdb, policyOTPSend)
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			// Key by IP + endpoint for OTP send (phone extracted in handler)
			ip := realClientIP(r)
			key := fmt.Sprintf("%s:%s", ip, r.URL.Path)
			allowed, _, retryAfter := limiter.allow(ctx, key)

			if !allowed {
				w.Header().Set("Retry-After", strconv.Itoa(int(retryAfter.Seconds())))
				correlationID := GetCorrelationID(ctx)
				WriteError(w, http.StatusTooManyRequests,
					"ERR_OTP_RATE_LIMIT",
					fmt.Sprintf("OTP requests are limited. Please wait %d seconds before requesting a new OTP.", int(retryAfter.Seconds())),
					correlationID,
					GetRequestID(ctx),
					GetTraceID(ctx),
				)
				return
			}

			next.ServeHTTP(w, r)
		}
	}
}

// LimitOTPVerify applies the OTP verification attempt rate limit.
// Key: IP address (coarse) — handler enforces per-OTP-session limit separately.
func LimitOTPVerify(rdb *redis.Client) func(http.HandlerFunc) http.HandlerFunc {
	limiter := NewRateLimiter(rdb, policyOTPVerify)
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			ip := realClientIP(r)
			allowed, _, retryAfter := limiter.allow(ctx, ip)

			if !allowed {
				w.Header().Set("Retry-After", strconv.Itoa(int(retryAfter.Seconds())))
				correlationID := GetCorrelationID(ctx)
				WriteError(w, http.StatusTooManyRequests,
					"ERR_OTP_VERIFY_RATE_LIMIT",
					"Too many OTP verification attempts. Your IP has been temporarily blocked.",
					correlationID,
					GetRequestID(ctx),
					GetTraceID(ctx),
				)
				return
			}

			next.ServeHTTP(w, r)
		}
	}
}

// LimitAuthEndpoints applies stricter per-IP limit for all auth endpoints.
// Protects against credential stuffing and brute-force attacks.
func LimitAuthEndpoints(rdb *redis.Client) func(http.HandlerFunc) http.HandlerFunc {
	limiter := NewRateLimiter(rdb, policyAuthIP)
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			ip := realClientIP(r)
			allowed, current, retryAfter := limiter.allow(ctx, ip)

			effective := policyAuthIP.resolve(ctx)
			w.Header().Set("X-RateLimit-Limit", strconv.Itoa(effective.maxRequests))
			w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(max(0, effective.maxRequests-current)))

			if !allowed {
				w.Header().Set("Retry-After", strconv.Itoa(int(retryAfter.Seconds())))
				correlationID := GetCorrelationID(ctx)
				WriteError(w, http.StatusTooManyRequests,
					"ERR_AUTH_RATE_LIMIT",
					fmt.Sprintf("Too many authentication attempts from your IP. Retry after %d seconds.", int(retryAfter.Seconds())),
					correlationID,
					GetRequestID(ctx),
					GetTraceID(ctx),
				)
				return
			}

			next.ServeHTTP(w, r)
		}
	}
}

// -------------------------------------------------------
// Phone-based OTP rate limiting (called from handler layer)
// -------------------------------------------------------

// CheckOTPPhoneLimit checks rate limit by phone number from the handler.
// Returns (allowed bool, retryAfterSeconds int).
// Call this AFTER parsing the phone number from the request body.
func CheckOTPPhoneLimit(ctx context.Context, rdb *redis.Client, phoneNumber string) (bool, int) {
	// Batas per-nomor memakai kebijakannya sendiri. Sebelumnya fungsi ini memakai
	// policyOTPSend yang sama dengan batas per-IP, sehingga mengetatkan salah
	// satunya ikut mengetatkan yang lain tanpa cara memisahkannya.
	limiter := NewRateLimiter(rdb, policyOTPSendPhone)
	// Sanitize phone for Redis key (remove non-alphanumeric)
	safePhone := sanitizePhoneKey(phoneNumber)
	allowed, _, retryAfter := limiter.allow(ctx, safePhone)
	return allowed, int(retryAfter.Seconds())
}

// -------------------------------------------------------
// Helpers
// -------------------------------------------------------

// realClientIP extracts the real client IP.
//
// LGN-02: X-Forwarded-For spoofing mitigation.
// XFF is ONLY trusted when the actual TCP connection (RemoteAddr) comes from
// a configured trusted proxy. Set TRUSTED_PROXY_IP to the IP of your Nginx /
// load balancer. Without this, attackers can inject arbitrary IPs via XFF to
// bypass per-IP rate limiting.
//
// Examples:
//
//	TRUSTED_PROXY_IP=10.0.0.1      → single proxy
//	TRUSTED_PROXY_IP=10.0.0.1,10.0.0.2 → multiple proxies
func realClientIP(r *http.Request) string {
	remoteAddr := r.RemoteAddr
	remoteHost := remoteAddr
	if idx := strings.LastIndex(remoteAddr, ":"); idx != -1 {
		remoteHost = remoteAddr[:idx]
	}

	// Only trust X-Forwarded-For if the connection is from a known proxy
	trustedProxies := os.Getenv("TRUSTED_PROXY_IP")
	if trustedProxies != "" {
		for _, proxy := range strings.Split(trustedProxies, ",") {
			if strings.TrimSpace(proxy) == remoteHost {
				// Connection is from our trusted proxy — XFF is reliable
				if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
					return strings.TrimSpace(strings.Split(xff, ",")[0])
				}
				if xri := r.Header.Get("X-Real-IP"); xri != "" {
					return strings.TrimSpace(xri)
				}
				break
			}
		}
		// Remote is NOT a trusted proxy — use direct connection IP (don't trust headers)
		return remoteHost
	}

	// No trusted proxy configured: fall back to direct TCP connection IP.
	// SECURITY 2026 — X-Forwarded-For Spoofing Risk:
	// Membaca XFF tanpa trusted proxy = siapapun bisa inject IP palsu.
	// Saat penyerang kirim: X-Forwarded-For: 1.2.3.4 → rate limiter melihat 1.2.3.4
	// bukan IP asli penyerang. Ini memungkinkan brute force melewati per-IP throttle.
	// Real breach: serangan login massal dengan rotasi XFF header (terjadi di fintech 2024).
	//
	// MITIGASI: Selalu set TRUSTED_PROXY_IP di environment production.
	// Jika tidak di-set, HANYA gunakan RemoteAddr (tidak baca XFF).
	if os.Getenv("TRUSTED_PROXY_IP") == "" {
		// Tidak ada trusted proxy — jangan percaya XFF
		// Log warning hanya sekali via sync.Once di startup (tidak di sini untuk avoid spam)
		return remoteHost
	}
	return remoteHost
}

// sanitizePhoneKey removes non-alphanumeric characters for safe Redis keys.
func sanitizePhoneKey(phone string) string {
	var sb strings.Builder
	for _, r := range phone {
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '+' {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

// max returns the larger of two ints (Go 1.21+ has built-in max, but keep for compat).
func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
