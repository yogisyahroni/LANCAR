package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"tembus/order-service/internal/domain"
	"time"

	"github.com/redis/go-redis/v9"
)

type redisRepo struct {
	client *redis.Client
}

func NewRedisRepository(client *redis.Client) domain.RedisRepository {
	return &redisRepo{client: client}
}

func (r *redisRepo) SaveEstimate(ctx context.Context, estimate *domain.PricingEstimateResponse) error {
	data, err := json.Marshal(estimate)
	if err != nil {
		return err
	}

	key := fmt.Sprintf("estimate:%s", estimate.EstimateID)
	return r.client.Set(ctx, key, data, 10*time.Minute).Err()
}

func (r *redisRepo) GetEstimate(ctx context.Context, estimateID string) (*domain.PricingEstimateResponse, error) {
	key := fmt.Sprintf("estimate:%s", estimateID)
	data, err := r.client.Get(ctx, key).Result()
	if err != nil {
		return nil, err
	}

	estimate := &domain.PricingEstimateResponse{}
	if err := json.Unmarshal([]byte(data), estimate); err != nil {
		return nil, err
	}

	return estimate, nil
}

func (r *redisRepo) GetMultiplier(ctx context.Context, zoneID string) (float64, error) {
	key := fmt.Sprintf("surge_multiplier:%s", zoneID)
	val, err := r.client.Get(ctx, key).Result()
	if err == redis.Nil {
		// Try global if zone not found
		val, err = r.client.Get(ctx, "surge_multiplier:global").Result()
		if err == redis.Nil {
			return 1.0, nil
		}
	}
	if err != nil {
		return 1.0, err
	}

	multiplier, err := strconv.ParseFloat(val, 64)
	if err != nil {
		return 1.0, nil
	}

	return multiplier, nil
}

func (r *redisRepo) GetConfig(ctx context.Context) (*domain.PricingConfig, error) {
	val, err := r.client.Get(ctx, "pricing_config").Result()
	if err != nil {
		return nil, err
	}
	var config domain.PricingConfig
	if err := json.Unmarshal([]byte(val), &config); err != nil {
		return nil, err
	}
	return &config, nil
}

func (r *redisRepo) UpdateConfig(ctx context.Context, config *domain.PricingConfig) error {
	data, err := json.Marshal(config)
	if err != nil {
		return err
	}
	return r.client.Set(ctx, "pricing_config", data, 0).Err()
}

func (r *redisRepo) UpdateCourierLocation(ctx context.Context, courierID string, lat, lng float64) error {
	return r.client.GeoAdd(ctx, "courier_locations", &redis.GeoLocation{
		Name:      courierID,
		Latitude:  lat,
		Longitude: lng,
	}).Err()
}

func (r *redisRepo) FindNearbyCouriers(ctx context.Context, lat, lng float64, radiusKM float64) ([]string, error) {
	return r.client.GeoSearch(ctx, "courier_locations", &redis.GeoSearchQuery{
		Longitude:  lng,
		Latitude:   lat,
		Radius:     radiusKM,
		RadiusUnit: "km",
	}).Result()
}

func (r *redisRepo) AcquireLock(ctx context.Context, key string, expiration time.Duration) (bool, error) {
	return r.client.SetNX(ctx, "lock:"+key, "locked", expiration).Result()
}

func (r *redisRepo) ReleaseLock(ctx context.Context, key string) error {
	return r.client.Del(ctx, "lock:"+key).Err()
}

// quoteCacheGenerationKey holds a counter that is bumped on every pricing
// change. Embedding it in the cache key invalidates the whole quote cache
// without a scan. If the counter is missing we fall back to "0" so a cold
// Redis still works.
const quoteCacheGenerationKey = "quote:gen"

func (r *redisRepo) GetCachedQuote(ctx context.Context, fingerprint string) (*domain.PricingEstimateResponse, error) {
	prefix, err := r.client.Get(ctx, quoteCacheGenerationKey).Result()
	if err != nil || prefix == "" {
		prefix = "0"
	}
	data, err := r.client.Get(ctx, "quote:"+prefix+":"+fingerprint).Result()
	if err != nil {
		return nil, err
	}
	estimate := &domain.PricingEstimateResponse{}
	if err := json.Unmarshal([]byte(data), estimate); err != nil {
		return nil, err
	}
	return estimate, nil
}

func (r *redisRepo) SaveCachedQuote(ctx context.Context, fingerprint string, estimate *domain.PricingEstimateResponse, ttl time.Duration) error {
	data, err := json.Marshal(estimate)
	if err != nil {
		return err
	}
	generation, err := r.client.Get(ctx, quoteCacheGenerationKey).Result()
	if err != nil || generation == "" {
		generation = "0"
	}
	return r.client.Set(ctx, "quote:"+generation+":"+fingerprint, data, ttl).Err()
}

func (r *redisRepo) InvalidateQuoteCache(ctx context.Context) error {
	return r.client.Incr(ctx, quoteCacheGenerationKey).Err()
}
