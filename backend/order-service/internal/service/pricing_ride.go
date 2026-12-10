package service

import (
	"context"
	"fmt"
	"log"
	"math/big"
	"os"
	"strconv"
	"strings"
	"time"

	"tembus/order-service/internal/domain"

	"github.com/google/uuid"
)

// Ride pricing is deliberately separate from the parcel/food pipeline: the
// regulated tariff table replaces base fare, distance fare and surcharges, so
// running ride quotes through the delivery formula would charge the wrong
// money. Every amount below is integer or rational, never float64.
const (
	rideMinFareDistanceKM  = 4
	ridePercentScale       = 100
	rideBasisPointsScale   = 10000
	rideQuoteValidity      = 10 * time.Minute
	rideFeatureFlagKey     = "ride_hailing"
	rideServiceCodeForBill = string(domain.CanonicalRideHailing)
)

// computeRideEstimate prices one ride from the versioned tariff band and
// policy. It runs before the delivery service lookup because no
// delivery_service_products row exists for ride_hailing.
func (s *pricingServiceImpl) computeRideEstimate(
	ctx context.Context,
	req domain.PricingEstimateRequest,
	requestedModel string,
	distKM, durMin float64,
	originAddr, destAddr, currency string,
	currencyMinorUnit int,
) (*domain.PricingEstimateResponse, error) {
	if s.ridePricingRepo == nil || s.rideVehicleRepo == nil {
		return nil, fmt.Errorf("ride pricing dependencies are not wired")
	}
	serviceClass := strings.ToUpper(strings.TrimSpace(req.ServiceClass))
	if serviceClass == "" {
		return nil, domain.ErrRideServiceClassRequired
	}

	rules, err := s.rideVehicleRepo.CurrentServiceClassRules(ctx)
	if err != nil {
		return nil, fmt.Errorf("load ride service class rules: %w", err)
	}
	var rule *domain.RideServiceClassRule
	for i := range rules {
		if strings.EqualFold(rules[i].ServiceClass, serviceClass) {
			rule = &rules[i]
			break
		}
	}
	if rule == nil {
		// Wrapped so the log keeps the rejected code while callers can match the
		// sentinel with errors.Is.
		return nil, fmt.Errorf("ride service_class %q: %w", serviceClass, domain.ErrRideServiceClassUnavailable)
	}

	zoneCode, err := resolveRideZoneCode(ctx, s.pricingRepo, req.PickupLat, req.PickupLng)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	band, err := s.ridePricingRepo.TariffBand(ctx, rule.VehicleType, zoneCode, now)
	if err != nil {
		return nil, fmt.Errorf("load ride tariff band: %w", err)
	}
	if band == nil {
		return nil, domain.ErrRideTariffUnavailable
	}
	if err := band.Usable(rideFixtureAllowed()); err != nil {
		return nil, err
	}

	policy, err := s.ridePricingRepo.CurrentPolicy(ctx)
	if err != nil {
		return nil, fmt.Errorf("load ride pricing policy: %w", err)
	}
	if policy == nil {
		return nil, fmt.Errorf("ride pricing policy is not configured")
	}
	if err := policy.Validate(); err != nil {
		return nil, err
	}
	commissionBPS := policy.CommissionRateBPS(rule.VehicleType)

	// RH-013: surge is resolved before the fare is built so the band components
	// are scaled instead of a surcharge being appended afterwards.
	market := normalizePricingMarket(req.Market)
	_, decision, err := evaluateDynamicPricing(ctx, s.redisRepo, s.pricingRepo, s.configRepo, rideServiceCodeForBill, market, req.PickupLat, req.PickupLng)
	if err != nil {
		return nil, fmt.Errorf("ride dynamic pricing: %w", err)
	}

	perKM, err := rideInterpolate(band.MinPerKMIDR, band.MaxPerKMIDR, rule.PositionPct)
	if err != nil {
		return nil, err
	}
	minFare, err := rideInterpolate(band.MinFareFirst4KMIDRMin, band.MinFareFirst4KMIDRMax, rule.PositionPct)
	if err != nil {
		return nil, err
	}
	perKM, err = rideApplySurge(perKM, band.MaxPerKMIDR, decision.Multiplier)
	if err != nil {
		return nil, err
	}
	minFare, err = rideApplySurge(minFare, band.MinFareFirst4KMIDRMax, decision.Multiplier)
	if err != nil {
		return nil, err
	}
	distanceIDR, excessKM, err := rideDistanceFare(distKM, perKM)
	if err != nil {
		return nil, err
	}
	netFare := minFare + distanceIDR
	if netFare <= 0 {
		return nil, fmt.Errorf("ride tariff produced a non-positive fare")
	}
	// Defence in depth: a computation must never leave the configured range.
	if perKM < band.MinPerKMIDR || perKM > band.MaxPerKMIDR ||
		minFare < band.MinFareFirst4KMIDRMin || minFare > band.MinFareFirst4KMIDRMax {
		return nil, fmt.Errorf("ride tariff computation fell outside the configured band")
	}

	customerFare, courierEarning, err := rideSplitFare(netFare, commissionBPS, policy.TariffIncludesAppFee)
	if err != nil {
		return nil, err
	}

	policyVersionText := fmt.Sprintf("ride-pricing-v%d", policy.Version)
	components := []domain.PricingComponent{
		pricingComponent("ride_fare", domain.PricingComponentCustomerCharge, customerFare, true),
		pricingComponent("courier_earning", domain.PricingComponentCourierEarning, courierEarning, false),
	}
	breakdown, err := buildPricingBreakdown(ctx, s.configRepo, rideServiceCodeForBill, market, policyVersionText, components)
	if err != nil {
		return nil, fmt.Errorf("pricing reconciliation: %w", err)
	}
	breakdown.TriggerContext = decision.TriggerContext
	platformAmount := breakdown.PlatformAmountIDR

	quoteID := uuid.New().String()
	resp := &domain.PricingEstimateResponse{
		EstimateID:               quoteID,
		QuoteID:                  quoteID,
		InputFingerprint:         domain.QuoteInputFingerprint(req),
		PickupAddress:            originAddr,
		DropoffAddress:           destAddr,
		DistanceKM:               distKM,
		DurationMin:              durMin,
		BasePriceIDR:             minFare,
		DistanceFeeIDR:           distanceIDR,
		TotalPriceIDR:            customerFare,
		ExpiresAt:                now.Add(rideQuoteValidity),
		PickupLat:                req.PickupLat,
		PickupLng:                req.PickupLng,
		DropoffLat:               req.DropoffLat,
		DropoffLng:               req.DropoffLng,
		Model:                    requestedModel,
		Length:                   req.Length,
		Width:                    req.Width,
		Height:                   req.Height,
		Weight:                   req.Weight,
		PackageFacts:             req.PackageFacts,
		ServiceCategory:          string(domain.CanonicalRideHailing),
		ServiceClass:             serviceClass,
		TariffBandID:             band.ID.String(),
		RidePricingPolicyVersion: policy.Version,
		Currency:                 currency,
		CurrencyMinorUnit:        currencyMinorUnit,
		ETASource:                "maps.traffic",
		PricingRuleVersion:       policyVersionText,
		SurgeMultiplier:          decision.Multiplier,
		Market:                   breakdown.Market,
		PricingBreakdown:         breakdown,
		PriceComponents: map[string]int64{
			"base_fare_idr":       minFare,
			"distance_fee_idr":    distanceIDR,
			"customer_total_idr":  customerFare,
			"courier_earning_idr": courierEarning,
			"platform_amount_idr": platformAmount,
			"total_price_idr":     customerFare,
		},
	}
	resp.ApplyMoneyContract()
	resp.SnapshotHash = domain.QuoteSnapshotHash(*resp)
	log.Printf("[PricingQuote] quote_id=%s ride_class=%s vehicle=%s zone=%s band=%s policy=%d surge=%.4f excess_km=%s customer_total=%d",
		quoteID, serviceClass, rule.VehicleType, zoneCode, band.ID, policy.Version, decision.Multiplier, excessKM.FloatString(3), customerFare)

	if err := s.redisRepo.SaveEstimate(ctx, resp); err != nil {
		return nil, fmt.Errorf("cache error: %w", err)
	}
	return resp, nil
}

// rideApplySurge scales one band component and clamps it to the band ceiling,
// so a demand multiplier can never push the regulated rate above its maximum.
func rideApplySurge(amount, ceiling int64, multiplier float64) (int64, error) {
	if multiplier == 1 {
		return amount, nil
	}
	surged, err := domain.LegacyIDR(amount).MultiplyFloatRate(multiplier)
	if err != nil {
		return 0, fmt.Errorf("apply ride surge: %w", err)
	}
	if surged.AmountMinor > ceiling {
		return ceiling, nil
	}
	return surged.AmountMinor, nil
}

// rideFixtureAllowed reads the runtime environment the same way the rest of the
// service does; an unset environment fails closed like production.
func rideFixtureAllowed() bool {
	environment := strings.TrimSpace(os.Getenv("ENVIRONMENT"))
	if environment == "" {
		environment = os.Getenv("NODE_ENV")
	}
	return domain.RidePricingEnvironmentAllowsFixture(environment)
}

// rideInterpolate returns min + (max-min)*pct/100 rounded half up using integer
// arithmetic, so an amount never passes through float64.
func rideInterpolate(min, max int64, pct int) (int64, error) {
	if max < min {
		return 0, fmt.Errorf("ride tariff band max %d is below min %d", max, min)
	}
	if pct < 0 || pct > 100 {
		return 0, fmt.Errorf("ride service class position %d is outside 0-100", pct)
	}
	span := (max - min) * int64(pct)
	return min + (span*2+ridePercentScale)/(2*ridePercentScale), nil
}

// rideDistanceFare charges only the distance beyond the first four kilometres.
// The distance arrives as a float from maps, so it is converted to an exact
// decimal before any multiplication.
func rideDistanceFare(distKM float64, perKM int64) (int64, *big.Rat, error) {
	km, ok := new(big.Rat).SetString(strconv.FormatFloat(distKM, 'f', -1, 64))
	if !ok {
		return 0, nil, fmt.Errorf("invalid ride distance %v", distKM)
	}
	if km.Sign() < 0 {
		return 0, nil, fmt.Errorf("ride distance must not be negative")
	}
	meters := new(big.Rat).Mul(km, new(big.Rat).SetInt64(1000))
	meters.Sub(meters, new(big.Rat).SetInt64(rideMinFareDistanceKM*1000))
	if meters.Sign() < 0 {
		meters.SetInt64(0)
	}
	excessKM := new(big.Rat).Quo(meters, new(big.Rat).SetInt64(1000))
	amount := new(big.Rat).Mul(excessKM, new(big.Rat).SetInt64(perKM))
	return rideRoundHalfUp(amount), excessKM, nil
}

// rideSplitFare turns the tariff figure into what the customer pays and what
// the driver earns. When the band already includes the app fee, commission is
// deducted from it; when it does not, the commission is added on top.
func rideSplitFare(netFare int64, commissionBPS int, includesAppFee bool) (int64, int64, error) {
	if netFare <= 0 {
		return 0, 0, fmt.Errorf("ride fare must be positive")
	}
	if commissionBPS < 0 || commissionBPS > rideBasisPointsScale {
		return 0, 0, fmt.Errorf("ride commission %d bps is outside 0-10000", commissionBPS)
	}
	if includesAppFee {
		earning := new(big.Rat).Mul(
			new(big.Rat).SetInt64(netFare),
			new(big.Rat).SetFrac64(int64(rideBasisPointsScale-commissionBPS), rideBasisPointsScale),
		)
		return netFare, rideRoundHalfUp(earning), nil
	}
	netShare := rideBasisPointsScale - commissionBPS
	if netShare <= 0 {
		return 0, 0, fmt.Errorf("ride commission %d bps leaves nothing for the driver", commissionBPS)
	}
	gross := new(big.Rat).Mul(
		new(big.Rat).SetInt64(netFare),
		new(big.Rat).SetFrac64(int64(rideBasisPointsScale), int64(netShare)),
	)
	return rideRoundHalfUp(gross), netFare, nil
}

// rideRoundHalfUp rounds a non-negative rational to an integer, half away from
// zero. floor(2n/d + 1/2) is exact for integer n and positive d.
func rideRoundHalfUp(value *big.Rat) int64 {
	if value.Sign() <= 0 {
		return 0
	}
	numerator := new(big.Int).Mul(value.Num(), big.NewInt(2))
	numerator.Add(numerator, value.Denom())
	denominator := new(big.Int).Mul(value.Denom(), big.NewInt(2))
	return new(big.Int).Quo(numerator, denominator).Int64()
}
