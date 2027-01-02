package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

type fakeIntConfig struct {
	values map[string]int
}

func (f fakeIntConfig) GetIntConfig(_ context.Context, key string, fallback int) int {
	if value, ok := f.values[key]; ok {
		return value
	}
	return fallback
}

func newMiniRedisClient(t *testing.T) (*miniredis.Miniredis, *redis.Client) {
	t.Helper()
	srv, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis: %v", err)
	}
	client := redis.NewClient(&redis.Options{
		Addr:       srv.Addr(),
		MaxRetries: -1,
	})
	t.Cleanup(func() { _ = client.Close() })
	return srv, client
}

func TestResolveOrderCreationPolicyBoundsAndFallback(t *testing.T) {
	t.Setenv("RATE_LIMIT_ORDER_CREATE_MAX", "")
	t.Setenv("RATE_LIMIT_ORDER_CREATE_WINDOW_SECONDS", "")
	ctx := context.Background()

	defaults := resolveOrderCreationPolicy(ctx, nil)
	if defaults.maxRequests != 50 || defaults.window != 300*time.Second {
		t.Fatalf("defaults = %d/%v, want 50/300s", defaults.maxRequests, defaults.window)
	}

	overridden := resolveOrderCreationPolicy(ctx, fakeIntConfig{values: map[string]int{
		"rate_limit.order_create.max":            2,
		"rate_limit.order_create.window_seconds": 60,
	}})
	if overridden.maxRequests != 2 || overridden.window != 60*time.Second {
		t.Fatalf("override = %d/%v, want 2/60s", overridden.maxRequests, overridden.window)
	}

	clamped := resolveOrderCreationPolicy(ctx, fakeIntConfig{values: map[string]int{
		"rate_limit.order_create.max":            999999,
		"rate_limit.order_create.window_seconds": 1,
	}})
	if clamped.maxRequests != 1000 {
		t.Errorf("above-max max = %d, want 1000", clamped.maxRequests)
	}
	if clamped.window != 30*time.Second {
		t.Errorf("below-min window = %v, want 30s", clamped.window)
	}

	zero := resolveOrderCreationPolicy(ctx, fakeIntConfig{values: map[string]int{
		"rate_limit.order_create.max":            0,
		"rate_limit.order_create.window_seconds": 0,
	}})
	if zero.maxRequests != 50 || zero.window != 300*time.Second {
		t.Errorf("zero config must fall back, not disable: got %d/%v", zero.maxRequests, zero.window)
	}
}

func TestLimitOrderCreationConfigDriven429AndHeaders(t *testing.T) {
	_, client := newMiniRedisClient(t)
	source := fakeIntConfig{values: map[string]int{
		"rate_limit.order_create.max":            2,
		"rate_limit.order_create.window_seconds": 60,
	}}
	handler := LimitOrderCreation(client, source)(dummyOKHandler)

	do := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/orders", nil)
		req = req.WithContext(context.WithValue(req.Context(), UserIDKey, "order-user-1"))
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		return rr
	}

	for i := 1; i <= 2; i++ {
		rr := do()
		if rr.Code != http.StatusOK {
			t.Fatalf("request %d: expected 200, got %d", i, rr.Code)
		}
		if rr.Header().Get("X-RateLimit-Limit") != "2" {
			t.Errorf("request %d: X-RateLimit-Limit = %q, want 2", i, rr.Header().Get("X-RateLimit-Limit"))
		}
	}

	blocked := do()
	if blocked.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d", blocked.Code)
	}
	retryAfter, err := strconv.Atoi(blocked.Header().Get("Retry-After"))
	if err != nil || retryAfter < 1 {
		t.Errorf("Retry-After = %q, want positive integer", blocked.Header().Get("Retry-After"))
	}
	if blocked.Header().Get("X-RateLimit-Limit") != "2" || blocked.Header().Get("X-RateLimit-Remaining") != "0" {
		t.Errorf("unexpected headers: limit=%q remaining=%q",
			blocked.Header().Get("X-RateLimit-Limit"), blocked.Header().Get("X-RateLimit-Remaining"))
	}
	if !strings.Contains(blocked.Body.String(), "ERR_ORDER_RATE_LIMIT") {
		t.Errorf("body missing ERR_ORDER_RATE_LIMIT: %s", blocked.Body.String())
	}
}

func TestLimitOrderCreationZeroConfigUsesDefaultAndRedisDownFailsOpen(t *testing.T) {
	srv, client := newMiniRedisClient(t)
	t.Setenv("RATE_LIMIT_ORDER_CREATE_MAX", "")
	t.Setenv("RATE_LIMIT_ORDER_CREATE_WINDOW_SECONDS", "")
	source := fakeIntConfig{values: map[string]int{
		"rate_limit.order_create.max":            0,
		"rate_limit.order_create.window_seconds": 0,
	}}
	handler := LimitOrderCreation(client, source)(dummyOKHandler)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/orders", nil)
	req = req.WithContext(context.WithValue(req.Context(), UserIDKey, "order-user-2"))
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	if rr.Header().Get("X-RateLimit-Limit") != "50" {
		t.Errorf("zero config should fall back to default 50, got %q", rr.Header().Get("X-RateLimit-Limit"))
	}

	srv.Close()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/orders", nil)
	req = req.WithContext(context.WithValue(req.Context(), UserIDKey, "order-user-3"))
	rr = httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("Redis down must fail open, got %d", rr.Code)
	}
}

func dummyOKHandler(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
}
