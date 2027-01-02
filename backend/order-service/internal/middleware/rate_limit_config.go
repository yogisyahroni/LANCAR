package middleware

import (
	"context"
	"time"
)

const (
	orderCreateMaxMin               = 1
	orderCreateMaxMax               = 1000
	orderCreateMaxDefault           = 50
	orderCreateWindowSecondsMin     = 30
	orderCreateWindowSecondsMax     = 3600
	orderCreateWindowSecondsDefault = 300
)

type configSource interface {
	GetIntConfig(ctx context.Context, key string, fallback int) int
}

func clampOrderCreationValue(value, min, max, fallback int) int {
	if value <= 0 {
		return fallback
	}
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}

// resolveOrderCreationPolicy reads the versioned config values and keeps them
// inside explicit bounds. Missing, zero, or negative values fall back to the
// default instead of disabling the limiter.
func resolveOrderCreationPolicy(ctx context.Context, source configSource) rateLimitPolicy {
	maxRequests := orderCreateMaxDefault
	windowSeconds := orderCreateWindowSecondsDefault

	if source != nil {
		maxRequests = source.GetIntConfig(ctx, "rate_limit.order_create.max", orderCreateMaxDefault)
		windowSeconds = source.GetIntConfig(ctx, "rate_limit.order_create.window_seconds", orderCreateWindowSecondsDefault)
	}

	maxRequests = clampOrderCreationValue(maxRequests, orderCreateMaxMin, orderCreateMaxMax, orderCreateMaxDefault)
	windowSeconds = clampOrderCreationValue(windowSeconds, orderCreateWindowSecondsMin, orderCreateWindowSecondsMax, orderCreateWindowSecondsDefault)

	return rateLimitPolicy{
		maxRequests: maxRequests,
		window:      time.Duration(windowSeconds) * time.Second,
		keyPrefix:   policyOrderCreation.keyPrefix,
	}
}
