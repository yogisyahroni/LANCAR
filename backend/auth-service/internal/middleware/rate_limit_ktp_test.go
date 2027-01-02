package middleware_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"tembus/auth-service/internal/middleware"
)

type staticIntConfig struct {
	values map[string]int
}

func (s staticIntConfig) GetIntConfig(_ context.Context, key string, fallback int) int {
	if value, ok := s.values[key]; ok {
		return value
	}
	return fallback
}

func TestLimitKTPUploadBlocksOverConfiguredLimitWithHeaders(t *testing.T) {
	rdb := newTestRedis(t)
	userID := fmt.Sprintf("user-ktp-%d", time.Now().UnixNano())
	key := "rl:courier:ktp:" + userID
	flushTestKeys(t, rdb, key)
	defer flushTestKeys(t, rdb, key)

	middleware.SetConfigSource(staticIntConfig{values: map[string]int{
		"rate_limit.ktp_upload.max":            2,
		"rate_limit.ktp_upload.window_seconds": 60,
	}})
	t.Cleanup(func() { middleware.SetConfigSource(nil) })
	middleware.InvalidatePolicyCache()

	handler := middleware.LimitKTPUpload(rdb)(dummyHandler)

	doRequest := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/couriers/verify-ktp", nil)
		req.RemoteAddr = "10.3.3.3:5000"
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, userID))
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		return rr
	}

	for i := 1; i <= 2; i++ {
		rr := doRequest()
		if rr.Code != http.StatusOK {
			t.Fatalf("request %d: expected 200, got %d", i, rr.Code)
		}
		if got := rr.Header().Get("X-RateLimit-Limit"); got != "2" {
			t.Errorf("request %d: X-RateLimit-Limit = %q, want 2", i, got)
		}
	}

	blocked := doRequest()
	if blocked.Code != http.StatusTooManyRequests {
		t.Fatalf("third request expected 429, got %d", blocked.Code)
	}
	retryAfter, err := strconv.Atoi(blocked.Header().Get("Retry-After"))
	if err != nil || retryAfter < 1 {
		t.Errorf("Retry-After = %q, want positive integer", blocked.Header().Get("Retry-After"))
	}
	if blocked.Header().Get("X-RateLimit-Limit") != "2" || blocked.Header().Get("X-RateLimit-Remaining") != "0" {
		t.Errorf("unexpected rate headers: limit=%q remaining=%q",
			blocked.Header().Get("X-RateLimit-Limit"), blocked.Header().Get("X-RateLimit-Remaining"))
	}
	if !strings.Contains(blocked.Body.String(), "ERR_KTP_UPLOAD_RATE_LIMIT") {
		t.Errorf("body missing error code: %s", blocked.Body.String())
	}
}

func TestLimitKTPUploadZeroConfigFallsBackAndFailsOpenWithoutRedis(t *testing.T) {
	middleware.SetConfigSource(staticIntConfig{values: map[string]int{
		"rate_limit.ktp_upload.max":            0,
		"rate_limit.ktp_upload.window_seconds": 0,
	}})
	t.Cleanup(func() { middleware.SetConfigSource(nil) })
	middleware.InvalidatePolicyCache()

	downRedis := redis.NewClient(&redis.Options{
		Addr:        "127.0.0.1:1",
		MaxRetries:  -1,
		DialTimeout: 50 * time.Millisecond,
	})
	t.Cleanup(func() { _ = downRedis.Close() })

	handler := middleware.LimitKTPUpload(downRedis)(dummyHandler)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/couriers/verify-ktp", nil)
	req.RemoteAddr = "10.3.3.4:5000"
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("Redis down must fail open: got %d", rr.Code)
	}
	if rr.Header().Get("X-RateLimit-Limit") != "5" {
		t.Errorf("zero config must fall back to default 5, got %q", rr.Header().Get("X-RateLimit-Limit"))
	}
}

func TestKTPUploadRoutesAreWiredToLimiter(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "cmd", "api", "main.go"))
	if err != nil {
		t.Fatalf("cannot read main.go: %v", err)
	}
	text := string(src)
	for _, want := range []string{
		"middleware.LimitKTPUpload(rdb)(handler.RequireMethod(http.MethodPost, h.VerifyKTP))",
		"middleware.LimitKTPUpload(rdb)(handler.RequireMethod(http.MethodPost, h.UploadCourierDocument))",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("main.go missing route limiter wiring: %s", want)
		}
	}
}
