package service_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/featureflags"
	"tembus/order-service/internal/service"
)

// cacheRedisRepo is the in-memory stand-in for the Redis quote cache. It keeps
// the same generation-prefix semantics the real repository uses, so the tests
// exercise the real key layout instead of a simplified one.
type cacheRedisRepo struct {
	*MockRedisRepo
	mu         sync.Mutex
	generation int
	entries    map[string]*domain.PricingEstimateResponse
	estimates  map[string]*domain.PricingEstimateResponse
	locks      map[string]bool
}

func newCacheRedisRepo() *cacheRedisRepo {
	return &cacheRedisRepo{
		MockRedisRepo: &MockRedisRepo{Multiplier: 1.0},
		entries:       make(map[string]*domain.PricingEstimateResponse),
		estimates:     make(map[string]*domain.PricingEstimateResponse),
		locks:         make(map[string]bool),
	}
}

// SaveEstimate/GetEstimate keep the per-id entry a booking loads, so a test can
// assert what a locked quote still says after the configuration changes.
func (c *cacheRedisRepo) SaveEstimate(ctx context.Context, estimate *domain.PricingEstimateResponse) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.estimates[estimate.EstimateID] = estimate
	return nil
}

func (c *cacheRedisRepo) GetEstimate(ctx context.Context, estimateID string) (*domain.PricingEstimateResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.estimates[estimateID], nil
}

func (c *cacheRedisRepo) key(fingerprint string) string {
	return fmt.Sprintf("quote:%d:%s", c.generation, fingerprint)
}

func (c *cacheRedisRepo) GetCachedQuote(ctx context.Context, fingerprint string) (*domain.PricingEstimateResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.entries[c.key(fingerprint)], nil
}

func (c *cacheRedisRepo) SaveCachedQuote(ctx context.Context, fingerprint string, estimate *domain.PricingEstimateResponse, ttl time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[c.key(fingerprint)] = estimate
	return nil
}

func (c *cacheRedisRepo) InvalidateQuoteCache(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.generation++
	return nil
}

func (c *cacheRedisRepo) AcquireLock(ctx context.Context, key string, expiration time.Duration) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.locks[key] {
		return false, nil
	}
	c.locks[key] = true
	return true, nil
}

func (c *cacheRedisRepo) ReleaseLock(ctx context.Context, key string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.locks, key)
	return nil
}

type countingMapsRepo struct {
	*MockMapsRepo
	mu    sync.Mutex
	calls int
	delay time.Duration
}

func (c *countingMapsRepo) GetDistanceMatrix(ctx context.Context, originLat, originLng, destLat, destLng float64, useTraffic bool) (float64, float64, string, string, error) {
	c.mu.Lock()
	c.calls++
	c.mu.Unlock()
	if c.delay > 0 {
		time.Sleep(c.delay)
	}
	return c.MockMapsRepo.GetDistanceMatrix(ctx, originLat, originLng, destLat, destLng, useTraffic)
}

func (c *countingMapsRepo) callCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.calls
}

func newCacheTestService(redis *cacheRedisRepo, maps *countingMapsRepo) domain.PricingService {
	pricing := &MockPricingRepo{Config: &domain.PricingConfig{
		BaseFare: 10000, PricePerKM: 2000, PricePerMin: 100, VolumetricDiv: 6000,
	}}
	flags := &MockFlagReader{Flags: map[string]*featureflags.FeatureFlag{}}
	config := &MockConfigRepo{Configs: map[string]interface{}{}}
	return service.NewPricingService(pricing, maps, redis, flags, config, nil, nil)
}

func cacheTestRequest() *domain.PricingEstimateRequest {
	return &domain.PricingEstimateRequest{
		PickupLat: -6.2, PickupLng: 106.8,
		DropoffLat: -6.21, DropoffLng: 106.83,
		Length: 20, Width: 20, Height: 20, Weight: 2,
		Models: []string{"tembus_instant"},
	}
}

// A repeated identical request must be served from the cache: same prices, a
// new quote identity, and no second maps call.
func TestEstimate_SecondIdenticalRequestHitsCache(t *testing.T) {
	redis := newCacheRedisRepo()
	maps := &countingMapsRepo{MockMapsRepo: &MockMapsRepo{DistKM: 5, DurMin: 15}}
	svc := newCacheTestService(redis, maps)
	req := cacheTestRequest()

	first, err := svc.EstimatePrice(context.Background(), req)
	if err != nil {
		t.Fatalf("first estimate failed: %v", err)
	}
	second, err := svc.EstimatePrice(context.Background(), req)
	if err != nil {
		t.Fatalf("second estimate failed: %v", err)
	}

	if maps.callCount() != 1 {
		t.Errorf("expected 1 maps call, got %d", maps.callCount())
	}
	if first.TotalPriceIDR != second.TotalPriceIDR {
		t.Errorf("cached price drifted: %d vs %d", first.TotalPriceIDR, second.TotalPriceIDR)
	}
	if first.EstimateID == second.EstimateID {
		t.Error("cache hit must re-stamp a fresh estimate id")
	}
	if second.QuoteID != second.EstimateID {
		t.Errorf("re-stamped quote id must match estimate id, got %s vs %s", second.QuoteID, second.EstimateID)
	}
	if second.SnapshotHash == "" {
		t.Error("re-stamped quote must carry a recomputed snapshot hash")
	}
}

// Concurrent identical requests must coalesce: one computation, N responses.
func TestEstimate_ConcurrentIdenticalRequestsCoalesce(t *testing.T) {
	redis := newCacheRedisRepo()
	maps := &countingMapsRepo{MockMapsRepo: &MockMapsRepo{DistKM: 5, DurMin: 15}, delay: 100 * time.Millisecond}
	svc := newCacheTestService(redis, maps)
	req := cacheTestRequest()

	const callers = 8
	ids := make([]string, callers)
	var wg sync.WaitGroup
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			resp, err := svc.EstimatePrice(context.Background(), req)
			if err != nil {
				t.Errorf("caller %d failed: %v", index, err)
				return
			}
			ids[index] = resp.EstimateID
		}(i)
	}
	wg.Wait()

	if got := maps.callCount(); got != 1 {
		t.Errorf("expected 1 maps call for %d concurrent callers, got %d", callers, got)
	}
	seen := make(map[string]bool, callers)
	for _, id := range ids {
		if seen[id] {
			t.Errorf("duplicate estimate id handed out: %s", id)
		}
		seen[id] = true
	}
}

// A pricing config change must invalidate the cache, so the next request prices
// from scratch instead of serving stale prices.
func TestEstimate_ConfigChangeInvalidatesCache(t *testing.T) {
	redis := newCacheRedisRepo()
	maps := &countingMapsRepo{MockMapsRepo: &MockMapsRepo{DistKM: 5, DurMin: 15}}
	svc := newCacheTestService(redis, maps)
	req := cacheTestRequest()

	if _, err := svc.EstimatePrice(context.Background(), req); err != nil {
		t.Fatalf("first estimate failed: %v", err)
	}
	if _, err := svc.EstimatePrice(context.Background(), req); err != nil {
		t.Fatalf("cached estimate failed: %v", err)
	}
	if maps.callCount() != 1 {
		t.Fatalf("expected cache hit before config change, maps calls=%d", maps.callCount())
	}

	if err := svc.UpdateConfig(context.Background(), &domain.PricingConfig{BaseFare: 12000, PricePerKM: 2500}); err != nil {
		t.Fatalf("UpdateConfig failed: %v", err)
	}
	if _, err := svc.EstimatePrice(context.Background(), req); err != nil {
		t.Fatalf("post-invalidation estimate failed: %v", err)
	}
	if maps.callCount() != 2 {
		t.Errorf("expected a fresh computation after invalidation, maps calls=%d", maps.callCount())
	}
}
