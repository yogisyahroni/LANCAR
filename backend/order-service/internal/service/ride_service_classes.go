package service

import (
	"context"
	"strings"
	"time"

	"tembus/order-service/internal/domain"
)

// RH-022/023 (paket 06): the customer ride class selector must show only the
// service classes that are actually quotable for the pickup zone. Rules and
// tariff bands are the server-side source of truth; the client never
// hard-codes class codes.

type RideClassesService struct {
	rideVehicleRepo domain.RideVehicleRepository
	ridePricingRepo domain.RidePricingRepository
	pricingRepo     domain.PricingRepository
}

func NewRideClassesService(
	rideVehicleRepo domain.RideVehicleRepository,
	ridePricingRepo domain.RidePricingRepository,
	pricingRepo domain.PricingRepository,
) *RideClassesService {
	return &RideClassesService{
		rideVehicleRepo: rideVehicleRepo,
		ridePricingRepo: ridePricingRepo,
		pricingRepo:     pricingRepo,
	}
}

// RideServiceClassesResult is the wire payload for GET /ride/service-classes.
// The JSON tags are part of the mobile contract (snake_case, like the per-class
// fields): without them Go emitted ZoneCode/Classes and every client parse
// produced an empty class list, so the selector always said "no service"
// (found live 2026-12-08).
type RideServiceClassesResult struct {
	ZoneCode string                          `json:"zone_code"`
	Classes  []domain.RideServiceClassOption `json:"classes"`
}

// ListForPickup resolves the pickup zone (optional) and returns the active
// service classes with per-zone availability. An empty zone code means the
// caller sent no coordinates: every class is listed as unavailable so the
// selector fails closed instead of showing an unquotable class.
func (s *RideClassesService) ListForPickup(ctx context.Context, pickupLat, pickupLng *float64) (*RideServiceClassesResult, error) {
	if s.rideVehicleRepo == nil || s.ridePricingRepo == nil || s.pricingRepo == nil {
		return nil, domain.ErrRideClassesUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	zoneCode := ""
	if pickupLat != nil && pickupLng != nil {
		resolved, err := resolveRideZoneCode(ctx, s.pricingRepo, *pickupLat, *pickupLng)
		if err != nil {
			return nil, domain.ErrRideZoneUnresolved
		}
		zoneCode = resolved
	}

	rules, err := s.rideVehicleRepo.CurrentServiceClassRules(ctx)
	if err != nil {
		return nil, domain.ErrRideClassesUnavailable
	}

	zoneBands := map[string]*domain.RideTariffBand{}
	if zoneCode != "" {
		seenTypes := map[string]bool{}
		for _, rule := range rules {
			if !rule.Active {
				continue
			}
			vehicleType := strings.ToUpper(strings.TrimSpace(rule.VehicleType))
			if vehicleType == "" || seenTypes[vehicleType] {
				continue
			}
			seenTypes[vehicleType] = true
			band, bandErr := s.ridePricingRepo.TariffBand(ctx, vehicleType, zoneCode, time.Now())
			if bandErr != nil {
				continue
			}
			zoneBands[vehicleType] = band
		}
	}

	options, evalErr := domain.EvaluateRideServiceClassOptions(rules, zoneBands, rideFixtureAllowed())
	if evalErr != nil {
		return nil, evalErr
	}
	if options == nil {
		options = []domain.RideServiceClassOption{}
	}
	return &RideServiceClassesResult{ZoneCode: zoneCode, Classes: options}, nil
}
