package service

import (
	"context"
	"log"
	"strconv"
	"strings"
	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/telemetry"
	"time"
)

// WarmCorridor is one origin/destination/model combination that is worth
// keeping in the quote cache.
type WarmCorridor struct {
	PickupLat  float64
	PickupLng  float64
	DropoffLat float64
	DropoffLng float64
	Model      string
}

// ParseWarmCorridors reads "lat,lng,lat,lng,model" entries, skipping malformed
// ones. The count is capped so a bad env value cannot turn into a curl loop.
func ParseWarmCorridors(raw string) []WarmCorridor {
	corridors := make([]WarmCorridor, 0)
	for _, entry := range strings.Split(raw, ";") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		parts := strings.Split(entry, ",")
		if len(parts) != 5 {
			log.Printf("[QuoteCacheWarmer] skipping malformed corridor %q, want lat,lng,lat,lng,model", entry)
			continue
		}
		values := make([]float64, 4)
		ok := true
		for i := 0; i < 4; i++ {
			parsed, err := strconv.ParseFloat(strings.TrimSpace(parts[i]), 64)
			if err != nil {
				ok = false
				break
			}
			values[i] = parsed
		}
		model := strings.TrimSpace(parts[4])
		if !ok || model == "" {
			log.Printf("[QuoteCacheWarmer] skipping malformed corridor %q", entry)
			continue
		}
		corridors = append(corridors, WarmCorridor{
			PickupLat: values[0], PickupLng: values[1],
			DropoffLat: values[2], DropoffLng: values[3], Model: model,
		})
		if len(corridors) == quoteCacheMaxCorridors {
			break
		}
	}
	return corridors
}

// RunQuoteCacheWarmer re-prices every configured corridor on a ticker until
// ctx is done. It warms the same public estimate path real traffic uses, so a
// warmed corridor behaves exactly like a cached one.
func RunQuoteCacheWarmer(ctx context.Context, svc domain.PricingService, corridors []WarmCorridor, interval time.Duration) {
	if len(corridors) == 0 || interval <= 0 {
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		for _, corridor := range corridors {
			warmCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			_, err := svc.EstimatePrice(warmCtx, &domain.PricingEstimateRequest{
				PickupLat: corridor.PickupLat, PickupLng: corridor.PickupLng,
				DropoffLat: corridor.DropoffLat, DropoffLng: corridor.DropoffLng,
				Length: 20, Width: 20, Height: 20, Weight: 2,
				Models: []string{corridor.Model},
			})
			cancel()
			if err != nil {
				log.Printf("[QuoteCacheWarmer] corridor %s failed: %v", corridor.Model, err)
				continue
			}
			telemetry.Default().RecordQuoteCacheWarm()
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
