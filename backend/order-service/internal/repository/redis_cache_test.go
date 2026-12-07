package repository

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"tembus/order-service/internal/domain"
)

func newMiniredisRepo(t *testing.T) (domain.RedisRepository, *miniredis.Miniredis) {
	t.Helper()
	server, err := miniredis.Run()
	if err != nil {
		t.Fatalf("failed to start miniredis: %v", err)
	}
	t.Cleanup(server.Close)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	return NewRedisRepository(client), server
}

func TestQuoteCache_RoundTripAndGenerationInvalidation(t *testing.T) {
	ctx := context.Background()
	repo, server := newMiniredisRepo(t)
	estimate := &domain.PricingEstimateResponse{
		EstimateID:    "est-1",
		QuoteID:       "est-1",
		TotalPriceIDR: 25000,
	}

	if _, err := repo.GetCachedQuote(ctx, "fp-1"); err == nil {
		t.Fatal("expected a miss on an empty cache")
	}

	if err := repo.SaveCachedQuote(ctx, "fp-1", estimate, time.Minute); err != nil {
		t.Fatalf("SaveCachedQuote failed: %v", err)
	}
	hit, err := repo.GetCachedQuote(ctx, "fp-1")
	if err != nil {
		t.Fatalf("expected a hit, got error: %v", err)
	}
	if hit.EstimateID != "est-1" || hit.TotalPriceIDR != 25000 {
		t.Errorf("cached quote round-tripped wrong: %+v", hit)
	}
	if keys := server.Keys(); len(keys) != 1 {
		t.Errorf("expected a single cache key, got %v", keys)
	}

	if err := repo.InvalidateQuoteCache(ctx); err != nil {
		t.Fatalf("InvalidateQuoteCache failed: %v", err)
	}
	if _, err := repo.GetCachedQuote(ctx, "fp-1"); err == nil {
		t.Error("expected a miss after invalidation, the old generation must not be served")
	}
	if err := repo.SaveCachedQuote(ctx, "fp-1", estimate, time.Minute); err != nil {
		t.Fatalf("SaveCachedQuote after invalidation failed: %v", err)
	}
	if _, err := repo.GetCachedQuote(ctx, "fp-1"); err != nil {
		t.Errorf("expected a hit in the new generation, got error: %v", err)
	}
}

func TestQuoteCache_EntryExpires(t *testing.T) {
	ctx := context.Background()
	repo, server := newMiniredisRepo(t)
	estimate := &domain.PricingEstimateResponse{EstimateID: "est-2"}

	if err := repo.SaveCachedQuote(ctx, "fp-2", estimate, 30*time.Second); err != nil {
		t.Fatalf("SaveCachedQuote failed: %v", err)
	}
	server.FastForward(31 * time.Second)
	if _, err := repo.GetCachedQuote(ctx, "fp-2"); err == nil {
		t.Error("expected the cache entry to expire with its TTL")
	}
}
