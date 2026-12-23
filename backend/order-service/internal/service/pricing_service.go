package service

import (
	"context"
	"fmt"
	"log"
	"math"
	"strings"
	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/featureflags"
	"tembus/order-service/internal/telemetry"
	"time"

	"github.com/google/uuid"
)

type pricingServiceImpl struct {
	pricingRepo     domain.PricingRepository
	mapsRepo        domain.MapsRepository
	redisRepo       domain.RedisRepository
	flagReader      featureflags.FlagReader
	configRepo      domain.ConfigRepository
	ridePricingRepo domain.RidePricingRepository
	rideVehicleRepo domain.RideVehicleRepository
}

func NewPricingService(p domain.PricingRepository, m domain.MapsRepository, r domain.RedisRepository, f featureflags.FlagReader, cr domain.ConfigRepository, ridePricing domain.RidePricingRepository, rideVehicle domain.RideVehicleRepository) domain.PricingService {
	return &pricingServiceImpl{
		pricingRepo:     p,
		mapsRepo:        m,
		redisRepo:       r,
		flagReader:      f,
		configRepo:      cr,
		ridePricingRepo: ridePricing,
		rideVehicleRepo: rideVehicle,
	}
}

func applyRoundingPolicy(amount int64, mode string, precision int64) int64 {
	if precision <= 1 || amount == 0 {
		return amount
	}
	switch mode {
	case "ceil":
		remainder := amount % precision
		if remainder > 0 {
			return amount + (precision - remainder)
		}
		return amount
	case "floor":
		return amount - (amount % precision)
	case "round":
		fallthrough
	default:
		remainder := amount % precision
		if remainder >= precision/2 {
			return amount + (precision - remainder)
		}
		return amount - remainder
	}
}

// Quote cache tuning. The cache TTL is deliberately far below the 10 minute
// quote validity, so a cache hit always has at least 9 minutes left to use.
const (
	quoteCacheTTL          = 60 * time.Second
	quoteCacheLockTTL      = 5 * time.Second
	quoteCacheWaitTimeout  = 2 * time.Second
	quoteCachePollInterval = 25 * time.Millisecond
	quoteCacheMaxCorridors = 32
)

func (s *pricingServiceImpl) Estimate(ctx context.Context, req domain.PricingEstimateRequest) (*domain.PricingEstimateResponse, error) {
	// Retired relay models are refused before anything else: pricing them would
	// hand a stale client a quote for a product that no longer exists, and the
	// order would then be created as an ordinary on-demand parcel.
	if err := domain.ValidateRequestedModels(req.Models); err != nil {
		return nil, err
	}

	// AUD-009 butir 4: kill switch harus menahan HARGA, bukan hanya pembuatan
	// order. Tanpa ini, layanan yang dimatikan operator tetap menampilkan
	// estimasi dan tampak bisa dipesan sampai pengguna gagal di langkah terakhir.
	//
	// Diperiksa SEBELUM cache: harga yang sudah ter-cache tidak boleh lolos hanya
	// karena ia dihitung saat layanan masih hidup.
	//
	// Scope memakai kunci fitur yang sama dengan pembuatan order
	// (`FeatureFlagKeyForModel`), bukan nama model mentah: ride datang sebagai
	// `can_ride` sementara switch-nya terdaftar sebagai `ride_hailing`, dan
	// memakai nama mentah membuat switch operator meleset justru pada order ride.
	//
	// Kota dan zona dikirim kosong karena permintaan estimasi memang tidak
	// membawa keduanya. Itu bukan kelalaian: mengarang nilai dari koordinat akan
	// mempersempit scope lebih dari yang dimaksud operator.
	for _, model := range req.Models {
		gated, gateErr := s.flagReader.IsKillSwitchActive(ctx, "new_order_gate", domain.FeatureFlagKeyForModel(model), req.Market, "", "")
		if gateErr != nil {
			// Gagal membaca switch berarti menutup layanan, bukan membukanya:
			// operator yang menekan tombol darurat tidak boleh mendapat jalan
			// pintas hanya karena penyimpanan flag sedang bermasalah.
			return nil, fmt.Errorf("service availability control unavailable: %w", gateErr)
		}
		if gated {
			return nil, &domain.ModelUnavailableError{
				Model:     model,
				MessageID: "MODEL_UNAVAILABLE",
				UserMsg:   "The selected delivery service is temporarily unavailable for new orders",
			}
		}
	}

	fingerprint := domain.QuoteInputFingerprint(req)
	if cached, err := s.redisRepo.GetCachedQuote(ctx, fingerprint); err == nil && cached != nil {
		telemetry.Default().RecordQuoteCacheHit()
		return s.reissueQuote(ctx, cached)
	}

	// Single-flight: the first caller for this input prices it, the rest wait
	// for its result instead of hammering maps and the config tables.
	lockKey := "quote:" + fingerprint
	acquired, lockErr := s.redisRepo.AcquireLock(ctx, lockKey, quoteCacheLockTTL)
	if lockErr == nil && !acquired {
		if cached := s.waitForQuote(ctx, fingerprint); cached != nil {
			telemetry.Default().RecordQuoteCacheHit()
			telemetry.Default().RecordQuoteCacheCoalesced()
			return s.reissueQuote(ctx, cached)
		}
	}
	if acquired {
		defer func() { releaseLockLogged(ctx, s.redisRepo, lockKey) }()
	}

	telemetry.Default().RecordQuoteCacheMiss()
	resp, err := s.computeEstimate(ctx, req)
	if err != nil {
		return nil, err
	}
	if err := s.redisRepo.SaveCachedQuote(ctx, fingerprint, resp, quoteCacheTTL); err != nil {
		telemetry.Default().RecordQuoteCacheError()
	}
	return resp, nil
}

// waitForQuote polls for the quote another request is computing. It gives up
// and lets the caller compute its own copy rather than stalling a request.
func (s *pricingServiceImpl) waitForQuote(ctx context.Context, fingerprint string) *domain.PricingEstimateResponse {
	deadline := time.Now().Add(quoteCacheWaitTimeout)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(quoteCachePollInterval):
		}
		if cached, err := s.redisRepo.GetCachedQuote(ctx, fingerprint); err == nil && cached != nil {
			return cached
		}
	}
	return nil
}

// reissueQuote turns a cached quote into a fresh one: same prices and snapshot
// facts, new identity, and the per-id estimate entry order creation reads.
func (s *pricingServiceImpl) reissueQuote(ctx context.Context, cached *domain.PricingEstimateResponse) (*domain.PricingEstimateResponse, error) {
	quote := *cached
	quoteID := uuid.New().String()
	quote.EstimateID = quoteID
	quote.QuoteID = quoteID
	quote.SnapshotHash = domain.QuoteSnapshotHash(quote)
	if err := s.redisRepo.SaveEstimate(ctx, &quote); err != nil {
		return nil, fmt.Errorf("cache error: %w", err)
	}
	log.Printf("[PricingQuote] cache_hit quote_id=%s input_fingerprint=%s", quoteID, quote.InputFingerprint)
	return &quote, nil
}

func (s *pricingServiceImpl) computeEstimate(ctx context.Context, req domain.PricingEstimateRequest) (*domain.PricingEstimateResponse, error) {
	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if currency == "" {
		currency = "IDR"
	}
	currency, currencyMinorUnit, err := domain.NormalizeCurrency(currency)
	if err != nil {
		return nil, fmt.Errorf("invalid quote currency: %w", err)
	}
	if req.CurrencyMinorUnit != 0 && req.CurrencyMinorUnit != currencyMinorUnit {
		return nil, fmt.Errorf("quote currency minor unit mismatch for %s: got %d, want %d", currency, req.CurrencyMinorUnit, currencyMinorUnit)
	}
	// Existing pricing configuration is denominated in IDR. Never label those
	// integers as another currency until an explicit FX rate is configured.
	if currency != "IDR" {
		return nil, fmt.Errorf("pricing for %s is unavailable: currency-aware pricing configuration is not configured", currency)
	}
	if !validOrderCoordinate(req.PickupLat, req.PickupLng) || !validOrderCoordinate(req.DropoffLat, req.DropoffLng) {
		return nil, domain.ErrInvalidCoordinates
	}
	if req.PackageFacts.Quantity < 0 || req.PackageFacts.Prohibited {
		return nil, domain.ErrForbiddenItem
	}

	// 0.1 Check Coverage for Pickup and Dropoff
	pickupCovered, err := s.pricingRepo.CheckCoverage(ctx, req.PickupLat, req.PickupLng)
	if err != nil {
		return nil, fmt.Errorf("coverage check error: %w", err)
	}
	if !pickupCovered {
		return nil, domain.ErrLocationNotCovered
	}

	dropoffCovered, err := s.pricingRepo.CheckCoverage(ctx, req.DropoffLat, req.DropoffLng)
	if err != nil {
		return nil, fmt.Errorf("coverage check error: %w", err)
	}
	if !dropoffCovered {
		return nil, domain.ErrLocationNotCovered
	}

	// 1. Get traffic-aware distance and duration from the configured maps provider
	distKM, durMin, originAddr, destAddr, err := s.mapsRepo.GetDistanceMatrix(ctx, req.PickupLat, req.PickupLng, req.DropoffLat, req.DropoffLng, true)
	if err != nil {
		return nil, fmt.Errorf("maps error: %w", err)
	}

	// 2. Determine which model was requested
	var requestedModel string
	if len(req.Models) > 0 {
		requestedModel = req.Models[0]
	} else {
		requestedModel = "p2p" // Fallback to legacy default if none specified
	}

	// 2.5 Ride-hailing prices from its own versioned tariff table. The
	// delivery product lookup below has no ride row and the parcel formula
	// would charge the wrong money, so the branch returns a full quote.
	if domain.CanonicalServiceCategoryForModel(requestedModel) == string(domain.CanonicalRideHailing) {
		enabled, _ := s.flagReader.IsFeatureFlagEnabled(ctx, rideFeatureFlagKey, false)
		if !enabled {
			return nil, fmt.Errorf("ride_hailing is disabled")
		}
		return s.computeRideEstimate(ctx, req, requestedModel, distKM, durMin, originAddr, destAddr, currency, currencyMinorUnit)
	}

	// 3. Get Delivery Service Product
	serviceProduct, err := s.pricingRepo.GetDeliveryServiceByCode(ctx, requestedModel)
	if err != nil {
		// Fallback to p2p lookup in legacy table if not found in delivery_service_products?
		// Better to just error out cleanly or support a hard fallback to p2p
		// For now, let's assume all valid codes are in the delivery_service_products table.
		return nil, &domain.ModelUnavailableError{
			Model:     requestedModel,
			MessageID: "MSG_MODEL_UNAVAILABLE",
			UserMsg:   fmt.Sprintf("Delivery model %s is currently unavailable", requestedModel),
		}
	}

	// 3.5 Check Flags
	if req.IsARCore {
		arcoreEnabled, _ := s.flagReader.IsFeatureFlagEnabled(ctx, "arcore_scanning", false)
		if !arcoreEnabled {
			return nil, fmt.Errorf("Feature ARCore Scanning is disabled")
		}
	}
	if req.IsVolumetric {
		volumetricEnabled, _ := s.flagReader.IsFeatureFlagEnabled(ctx, "volumetric_scanning", false)
		if !volumetricEnabled {
			return nil, fmt.Errorf("Feature Volumetric Scanning is disabled")
		}
	}

	// 4. Calculate Volumetric Weight
	volumetricDiv := s.configRepo.GetFloatConfig(ctx, "volumetric_div", 6000.0)
	volWeight := (req.Length * req.Width * req.Height) / volumetricDiv
	effectiveWeight := req.Weight
	if serviceProduct.UsesSizeTier {
		effectiveWeight = math.Max(req.Weight, volWeight)
	}

	if serviceProduct.MaxWeightKG != nil && effectiveWeight > *serviceProduct.MaxWeightKG {
		return nil, fmt.Errorf("weight exceeds maximum allowed for this service")
	}
	if serviceProduct.MaxDistanceKM != nil && distKM > *serviceProduct.MaxDistanceKM {
		return nil, fmt.Errorf("distance exceeds maximum allowed for this service")
	}

	// 5. Calculate Base Prices
	baseFare := int64(serviceProduct.BaseFareIDR)
	var distanceFare int64 = 0

	if distKM > serviceProduct.IncludedDistanceKM {
		chargeableDistance := distKM - serviceProduct.IncludedDistanceKM
		distanceMoney, moneyErr := domain.LegacyIDR(serviceProduct.PerKmIDR).MultiplyFloatRate(chargeableDistance)
		if moneyErr != nil {
			return nil, fmt.Errorf("calculate distance fare: %w", moneyErr)
		}
		distanceFare = distanceMoney.AmountMinor
	}

	durationFare := int64(0) // Duration fare can be configured via system_configs if needed in the future

	subtotal := baseFare + distanceFare + durationFare

	// 5.1 Apply Weight Bracket Surcharge
	var weightSurcharge int64 = 0
	if serviceProduct.UsesSizeTier {
		tier1Surcharge := s.configRepo.GetFloatConfig(ctx, "weight_surcharge_tier1", 0.15)
		tier2Surcharge := s.configRepo.GetFloatConfig(ctx, "weight_surcharge_tier2", 0.30)

		tier1Weight := s.configRepo.GetFloatConfig(ctx, "weight_tier1_threshold_kg", 2.0)
		tier2Weight := s.configRepo.GetFloatConfig(ctx, "weight_tier2_threshold_kg", 5.0)

		if effectiveWeight > tier2Weight {
			surcharge, moneyErr := domain.LegacyIDR(subtotal).MultiplyFloatRate(tier2Surcharge)
			if moneyErr != nil {
				return nil, fmt.Errorf("calculate tier 2 weight surcharge: %w", moneyErr)
			}
			weightSurcharge = surcharge.AmountMinor
		} else if effectiveWeight > tier1Weight {
			surcharge, moneyErr := domain.LegacyIDR(subtotal).MultiplyFloatRate(tier1Surcharge)
			if moneyErr != nil {
				return nil, fmt.Errorf("calculate tier 1 weight surcharge: %w", moneyErr)
			}
			weightSurcharge = surcharge.AmountMinor
		}
	}
	subtotal += weightSurcharge

	// 6. Apply the versioned, scoped dynamic pricing policy. The zone is
	// resolved server-side from pickup coordinates; clients cannot select a
	// cheaper zone by changing a request field.
	market := normalizePricingMarket(req.Market)
	policy, decision, err := evaluateDynamicPricing(ctx, s.redisRepo, s.pricingRepo, s.configRepo, serviceProduct.Code, market, req.PickupLat, req.PickupLng)
	if err != nil {
		return nil, fmt.Errorf("dynamic pricing evaluation: %w", err)
	}
	totalMultiplier := decision.Multiplier
	trafficMultiplier := 1.0
	if decision.PeakApplied {
		trafficMultiplier = policy.PeakMultiplier
	}
	weatherMultiplier := 1.0

	dynamicPrice, err := dynamicPriceAdjustment(subtotal, totalMultiplier)
	if err != nil {
		return nil, err
	}
	priceAfterSurge := subtotal + dynamicPrice

	var insuranceFee int64 = 0
	insuranceEnabled, _ := s.flagReader.IsFeatureFlagEnabled(ctx, "package_insurance", false)
	if insuranceEnabled {
		insuranceFee = int64(s.configRepo.GetIntConfig(ctx, "insurance_fee_idr", 5000))
		priceAfterSurge += insuranceFee
	}

	// 7. Apply Platform Fee (Biaya Layanan Operasional) with Min Threshold PRC-002
	fixedPlatformFee := serviceProduct.PlatformFeeIDR
	// `platform_fee_pct` sekarang disimpan dalam PERSEN (1.5 = 1,5%), bukan fraksi.
	// Migrasi 20261216000002 mengubah datanya; pemanggil yang masih memakai
	// MultiplyFloatRate akan menghasilkan 100x lebih kecil dari seharusnya.
	pctPlatformFeeMoney, err := domain.LegacyIDR(priceAfterSurge).MultiplyPercent(serviceProduct.PlatformFeePct)
	if err != nil {
		return nil, fmt.Errorf("calculate platform fee percentage: %w", err)
	}
	pctPlatformFee := pctPlatformFeeMoney.AmountMinor
	platformFee := int64(fixedPlatformFee) + pctPlatformFee
	minPlatformFee := int64(s.configRepo.GetIntConfig(ctx, "min_platform_fee_idr", 1000))
	if platformFee < minPlatformFee {
		platformFee = minPlatformFee
	}

	// 7.1 Promo & Discount Accounting PRC-004
	var discountIDR int64 = 0
	var promoSubsidyIDR int64 = 0
	promoSponsor := "platform"
	if req.PromoCode != "" {
		maxSubsidy := int64(s.configRepo.GetIntConfig(ctx, "max_discount_subsidy_idr", 25000))
		// Apply configurable discount if promo code provided
		discountPct := s.configRepo.GetFloatConfig(ctx, "promo_discount_pct_"+req.PromoCode, 0.10)
		rawDiscountMoney, moneyErr := domain.LegacyIDR(priceAfterSurge).MultiplyFloatRate(discountPct)
		if moneyErr != nil {
			return nil, fmt.Errorf("calculate promotional discount: %w", moneyErr)
		}
		rawDiscount := rawDiscountMoney.AmountMinor
		if rawDiscount > maxSubsidy {
			rawDiscount = maxSubsidy
		}
		discountIDR = rawDiscount
		promoSponsor = s.configRepo.GetStringConfig(ctx, "promo_sponsor_"+req.PromoCode, "platform")
		if promoSponsor == "platform" {
			promoSubsidyIDR = discountIDR
		}
	}

	totalBeforeRounding := priceAfterSurge + platformFee - discountIDR
	if totalBeforeRounding < 0 {
		totalBeforeRounding = 0
	}

	// 7.2 Dynamic Configurable Rounding Policy PRC-002
	roundingMode := s.configRepo.GetStringConfig(ctx, "pricing_rounding_mode", "round")
	roundingPrecision := int64(s.configRepo.GetIntConfig(ctx, "pricing_rounding_precision_idr", 100))
	totalPrice := applyRoundingPolicy(totalBeforeRounding, roundingMode, roundingPrecision)

	pricingRuleVersion := policy.PolicyVersion
	courierPayoutPercent := serviceProduct.CourierPayoutPercent
	if courierPayoutPercent <= 0 {
		courierPayoutPercent = s.configRepo.GetFloatConfig(ctx, "courier_payout_percent", 80)
	}
	if courierPayoutPercent < 0 || courierPayoutPercent > 100 {
		return nil, fmt.Errorf("invalid courier payout policy percent %.3f", courierPayoutPercent)
	}
	transportGross := baseFare + distanceFare + weightSurcharge + dynamicPrice
	if transportGross < 0 {
		transportGross = 0
	}
	courierEarningMoney, err := domain.LegacyIDR(transportGross).MultiplyPercent(courierPayoutPercent)
	if err != nil {
		return nil, fmt.Errorf("calculate courier earning: %w", err)
	}
	courierEarning := courierEarningMoney.AmountMinor
	components := []domain.PricingComponent{
		pricingComponent("base_fare", domain.PricingComponentCustomerCharge, baseFare, true),
		pricingComponent("distance_fee", domain.PricingComponentCustomerCharge, distanceFare, true),
		pricingComponent("weight_surcharge", domain.PricingComponentCustomerCharge, weightSurcharge, true),
		pricingComponent("dynamic_adjustment", domain.PricingComponentCustomerAdjustment, dynamicPrice, true),
		pricingComponent("insurance_fee", domain.PricingComponentCustomerCharge, insuranceFee, true),
		pricingComponent("platform_fee", domain.PricingComponentCustomerCharge, platformFee, true),
		pricingComponent("promo_discount", domain.PricingComponentCustomerDiscount, discountIDR, true),
		pricingComponent("courier_earning", domain.PricingComponentCourierEarning, courierEarning, false),
	}
	roundingAdjustment := totalPrice - (totalBeforeRounding)
	if roundingAdjustment != 0 {
		components = append(components, pricingComponent("rounding_adjustment", domain.PricingComponentCustomerAdjustment, roundingAdjustment, true))
	}
	breakdown, err := buildPricingBreakdown(ctx, s.configRepo, serviceProduct.Code, market, pricingRuleVersion, components)
	if err != nil {
		return nil, fmt.Errorf("pricing reconciliation: %w", err)
	}
	breakdown.TriggerContext = decision.TriggerContext

	// 8. Create Response with Complete Snapshot PRC-001 to PRC-004
	quoteID := uuid.New().String()
	resp := &domain.PricingEstimateResponse{
		EstimateID:             quoteID, // legacy field retained as the quote ID
		QuoteID:                quoteID,
		InputFingerprint:       domain.QuoteInputFingerprint(req),
		PickupAddress:          originAddr,
		DropoffAddress:         destAddr,
		DistanceKM:             distKM,
		IncludedDistanceKM:     serviceProduct.IncludedDistanceKM,
		DistanceFeeIDR:         distanceFare,
		DurationMin:            durMin,
		BasePriceIDR:           baseFare,
		VolumetricWeightKG:     volWeight,
		VolumetricSurchargeIDR: weightSurcharge,
		DynamicPriceIDR:        dynamicPrice,
		SurgeFeeIDR:            dynamicPrice,
		SurgeMultiplier:        totalMultiplier,
		WeatherMultiplier:      weatherMultiplier,
		TrafficMultiplier:      trafficMultiplier,
		InsuranceFeeIDR:        insuranceFee,
		DiscountIDR:            discountIDR,
		PromoSubsidyIDR:        promoSubsidyIDR,
		PromoCode:              req.PromoCode,
		PromoSponsor:           promoSponsor,
		PlatformFeeIDR:         platformFee,
		PlatformFeePct:         serviceProduct.PlatformFeePct,
		TotalPriceIDR:          totalPrice,
		ExpiresAt:              time.Now().Add(10 * time.Minute),
		PickupLat:              req.PickupLat,
		PickupLng:              req.PickupLng,
		DropoffLat:             req.DropoffLat,
		DropoffLng:             req.DropoffLng,
		Model:                  serviceProduct.Code,
		Length:                 req.Length,
		Width:                  req.Width,
		Height:                 req.Height,
		Weight:                 req.Weight,
		PackageFacts:           req.PackageFacts,
		ServiceCategory:        domain.CanonicalServiceCategoryForModel(serviceProduct.Code),
		Currency:               currency,
		CurrencyMinorUnit:      currencyMinorUnit,
		ETASource:              "maps.traffic",
		PricingRuleVersion:     pricingRuleVersion,
		Market:                 breakdown.Market,
		PricingBreakdown:       breakdown,
		PriceComponents: map[string]int64{
			"base_fare_idr":        baseFare,
			"distance_fee_idr":     distanceFare,
			"weight_surcharge_idr": weightSurcharge,
			"dynamic_price_idr":    dynamicPrice,
			"insurance_fee_idr":    insuranceFee,
			"platform_fee_idr":     platformFee,
			"discount_idr":         discountIDR,
			"customer_total_idr":   totalPrice,
			"courier_earning_idr":  courierEarning,
			"merchant_payable_idr": breakdown.MerchantPayableIDR,
			"platform_amount_idr":  breakdown.PlatformAmountIDR,
			"total_price_idr":      totalPrice,
		},
	}
	resp.ApplyMoneyContract()
	resp.SnapshotHash = domain.QuoteSnapshotHash(*resp)
	log.Printf("[PricingQuote] quote_id=%s policy_version=%s service=%s market=%s trigger_context=%v", resp.QuoteID, pricingRuleVersion, serviceProduct.Code, market, decision.TriggerContext)

	// 9. Cache in Redis
	if err := s.redisRepo.SaveEstimate(ctx, resp); err != nil {
		return nil, fmt.Errorf("cache error: %w", err)
	}

	return resp, nil
}

func validOrderCoordinate(lat, lng float64) bool {
	return !math.IsNaN(lat) && !math.IsInf(lat, 0) &&
		!math.IsNaN(lng) && !math.IsInf(lng, 0) &&
		lat >= -90 && lat <= 90 && lng >= -180 && lng <= 180 &&
		!(lat == 0 && lng == 0)
}

func (s *pricingServiceImpl) EstimatePrice(ctx context.Context, req *domain.PricingEstimateRequest) (*domain.PricingEstimateResponse, error) {
	return s.Estimate(ctx, *req)
}

func (s *pricingServiceImpl) GetConfig(ctx context.Context) (*domain.PricingConfig, error) {
	return s.pricingRepo.GetActiveConfig(ctx, "p2p")
}

func (s *pricingServiceImpl) UpdateConfig(ctx context.Context, config *domain.PricingConfig) error {
	if err := s.pricingRepo.UpdateConfig(ctx, config); err != nil {
		return err
	}
	// Pricing changed, so every cached quote is stale. Bumping the generation
	// drops the whole quote namespace without scanning keys.
	if err := s.redisRepo.InvalidateQuoteCache(ctx); err != nil {
		telemetry.Default().RecordQuoteCacheError()
		log.Printf("[PricingQuote] quote cache invalidation failed: %v", err)
	}
	return nil
}

func (s *pricingServiceImpl) SimulatePrice(ctx context.Context, req *domain.PricingEstimateRequest) (*domain.PricingEstimateResponse, error) {
	return s.Estimate(ctx, *req)
}

func (s *pricingServiceImpl) CalculateMerchantFee(ctx context.Context, itemPrice int64) int64 {
	// e.g. "merchant_transaction_fee_pct" defaulting to 0.025 (2.5%)
	feePct := s.configRepo.GetFloatConfig(ctx, "merchant_transaction_fee_pct", 0.025)
	fee, err := domain.LegacyIDR(itemPrice).MultiplyFloatRate(feePct)
	if err != nil {
		return 0
	}
	return fee.AmountMinor
}
