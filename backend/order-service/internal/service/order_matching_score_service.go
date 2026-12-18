package service

import (
	"context"
	"database/sql"
	"errors"
	"github.com/google/uuid"
	"log"
	"math"
	"sort"
	"strings"
	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
	"tembus/order-service/internal/telemetry"
	"time"
)

// matchingCapabilityCode maps the persisted order contract to the capability
// vocabulary used by courier_profiles.service_categories. Legacy package
// models are all represented by the single on_demand capability.
func matchingCapabilityCode(order *domain.Order) string {
	if order == nil {
		return ""
	}
	if subtype := strings.TrimSpace(order.ServiceSubType); subtype != "" {
		return subtype
	}
	category := domain.CanonicalServiceCategoryFor(order)
	if category == nil {
		return ""
	}
	if *category == domain.CanonicalFood {
		return "food_delivery"
	}
	if *category == domain.CanonicalPackageOnDemand {
		return "on_demand"
	}
	if *category == domain.CanonicalRideHailing {
		return "can_ride"
	}
	return ""
}

// filterEligibleDispatchCouriers turns the Redis proximity result into a
// dispatch-safe candidate list. Redis only knows location; the DB check
// enforces approved capability, vehicle/radius rules, and availability state.
func (s *orderServiceImpl) filterEligibleDispatchCouriers(ctx context.Context, order *domain.Order, courierIDs []string, radiusKM float64) []string {
	if s.availabilityRepo == nil {
		return courierIDs
	}
	capability := matchingCapabilityCode(order)
	if capability == "" {
		return courierIDs
	}

	capable, err := s.availabilityRepo.FindCouriersByCapability(ctx, capability, radiusKM, order.PickupLat, order.PickupLng)
	if err != nil {
		log.Printf("[Matching] capability lookup failed for order %s: %v", order.ID, err)
		return nil
	}
	capableSet := make(map[string]struct{}, len(capable))
	for _, courier := range capable {
		if courier != nil {
			capableSet[courier.CourierID] = struct{}{}
		}
	}

	eligible := make([]string, 0, len(courierIDs))
	for _, courierID := range courierIDs {
		if _, ok := capableSet[courierID]; !ok {
			continue
		}
		if s.courierAvailableForMatching(ctx, order, courierID, order.PickupLat, order.PickupLng) {
			eligible = append(eligible, courierID)
		}
	}
	return s.filterByAccessibilityNeeds(ctx, order, eligible)
}

// filterByAccessibilityNeeds menyingkirkan kendaraan yang tidak menyatakan
// kemampuan yang diminta penumpang (L14, Pasal 6 huruf g).
//
// Tanpa langkah ini kebutuhan penumpang hanya tercatat: ia dikirim, divalidasi,
// disimpan, dan dipulihkan saat order dibaca — lalu tidak dipakai memilih
// kendaraan. Penumpang pengguna kursi roda tetap ditawari kendaraan yang tidak
// menyatakannya, dan tidak ada yang terlihat salah.
//
// Hanya berlaku untuk ride. Vertikal lain tidak punya kebutuhan aksesibilitas,
// dan field itu dikosongkan kontrak order untuk mereka.
//
// Kegagalan pembacaan diperlakukan gagal-TERTUTUP, sejalan dengan gate
// ketersediaan: tanpa bukti bahwa kendaraan memenuhi kebutuhan, menawarkannya
// berarti mengklaim kebutuhan itu terpenuhi padahal tidak diketahui. Yang
// berbeda adalah reader yang tidak dipasang sama sekali — itu berarti fitur
// belum diaktifkan di lingkungan tersebut, dan dispatch berjalan seperti biasa
// alih-alih menghentikan seluruh penawaran ride.
func (s *orderServiceImpl) filterByAccessibilityNeeds(ctx context.Context, order *domain.Order, courierIDs []string) []string {
	if len(courierIDs) == 0 || order == nil || len(order.RideAccessibilityNeeds) == 0 {
		return courierIDs
	}
	category := domain.CanonicalServiceCategoryFor(order)
	if category == nil || *category != domain.CanonicalRideHailing {
		return courierIDs
	}
	if s.rideAccessibility == nil {
		return courierIDs
	}

	declared, err := s.rideAccessibility.DeclaredAccessibilityForCouriers(ctx, courierIDs)
	if err != nil {
		log.Printf("[Matching] accessibility lookup failed for order %s: %v", order.ID, err)
		return nil
	}

	kept := make([]string, 0, len(courierIDs))
	for _, courierID := range courierIDs {
		if domain.RideVehicleSatisfiesAccessibility(declared[courierID], order.RideAccessibilityNeeds) {
			kept = append(kept, courierID)
		}
	}
	return kept
}

// courierAvailableForMatching is the dispatch gate. It is deliberately
// fail-closed: an unreadable or absent availability state means there is no
// proof the courier is free, so the courier is excluded instead of being
// treated as idle.
//
// Documented policy for sql.ErrNoRows: no row means the courier never declared
// presence through the availability service. Courier profiles that only carry
// the legacy is_online flag can still pass FindCouriersByCapability, so this
// gate is what stops them from receiving offers before presence is recorded.
func (s *orderServiceImpl) courierAvailableForMatching(ctx context.Context, order *domain.Order, courierID string, pickupLat, pickupLng float64) bool {
	orderID := ""
	if order != nil {
		orderID = order.ID
	}
	state, err := s.availabilityRepo.GetAvailabilityState(ctx, courierID)
	if err != nil {
		correlationID := middleware.GetCorrelationID(ctx)
		if errors.Is(err, sql.ErrNoRows) {
			telemetry.Default().RecordDispatchAvailabilityMissingState()
			log.Printf("[Matching] courier %s has no availability state; excluded from dispatch for order %s (correlation_id=%s)", courierID, orderID, correlationID)
			return false
		}
		telemetry.Default().RecordDispatchAvailabilityError()
		log.Printf("[Matching] availability lookup failed for courier %s; excluded from dispatch for order %s (correlation_id=%s): %v", courierID, orderID, correlationID, err)
		return false
	}
	if state == nil {
		telemetry.Default().RecordDispatchAvailabilityMissingState()
		log.Printf("[Matching] courier %s returned an empty availability state; excluded from dispatch for order %s (correlation_id=%s)", courierID, orderID, middleware.GetCorrelationID(ctx))
		return false
	}
	if state.PresenceState != "" && state.PresenceState != "online" {
		return false
	}
	staleAfterSeconds := 600
	if s.configRepo != nil {
		staleAfterSeconds = s.configRepo.GetIntConfig(ctx, "courier_presence_stale_after_seconds", staleAfterSeconds)
	}
	if state.HeartbeatAt != nil && time.Since(*state.HeartbeatAt) > time.Duration(staleAfterSeconds)*time.Second {
		return false
	}

	switch state.CurrentState {
	case domain.AvailabilityStateIdle:
		return true
	case domain.AvailabilityStateNavigatingToPickup:
		// A ride driver finishing another trip is judged by the chained rules
		// (route distance from the active drop-off, remaining time) instead of
		// the parcel proximity heuristic. Without the ride service there is no
		// proof the chain is allowed, so the driver is excluded.
		if order != nil && order.ServiceCategory == domain.CanonicalRideHailing {
			if s.rideDispatchSvc == nil {
				log.Printf("[Matching] ride dispatch service is not wired; courier %s excluded for order %s (correlation_id=%s)", courierID, orderID, middleware.GetCorrelationID(ctx))
				return false
			}
			driverUUID, parseErr := uuid.Parse(courierID)
			if parseErr != nil {
				log.Printf("[Matching] courier id %q is not a uuid; excluded from ride dispatch for order %s (correlation_id=%s)", courierID, orderID, middleware.GetCorrelationID(ctx))
				return false
			}
			eligible, chainErr := s.rideDispatchSvc.ChainedOfferEligible(ctx, order, driverUUID)
			if chainErr != nil {
				log.Printf("[Matching] chained eligibility failed for courier %s; excluded from ride dispatch for order %s (correlation_id=%s): %v", courierID, orderID, middleware.GetCorrelationID(ctx), chainErr)
				return false
			}
			return eligible
		}
		distanceKM, distanceErr := s.availabilityRepo.EstimateDistanceKM(ctx, state.Latitude, state.Longitude, pickupLat, pickupLng)
		if distanceErr != nil || distanceKM > 2.0 {
			return false
		}
		remainingMinutes, remainingErr := s.availabilityRepo.GetActiveOrderRemainingMinutes(ctx, courierID)
		if remainingErr != nil || remainingMinutes < 15 {
			return false
		}
		return int(math.Ceil(distanceKM*2.5)) <= 10
	default:
		return false
	}
}

func (s *orderServiceImpl) scoreCouriers(ctx context.Context, courierIDs []string, order *domain.Order, totalWeight float64, packageCount int) []scoredCourier {
	policy := domain.DefaultDispatchScoringPolicy()
	if s.marketplaceIntelligence != nil {
		policy = s.marketplaceIntelligence.Policy(ctx)
	}
	serviceProduct, productErr := s.pricingRepo.GetDeliveryServiceByCode(ctx, providerSearchCatalogCode(order))
	if productErr != nil {
		serviceProduct = nil
	}
	deliveryDistanceKM := order.DistanceKM
	if deliveryDistanceKM <= 0 {
		deliveryDistanceKM = haversineKM(order.PickupLat, order.PickupLng, order.DropoffLat, order.DropoffLng)
	}
	deliveryTravelMinutes := deliveryDistanceKM / policy.AverageSpeedKMPH * 60
	if s.mapsRepo != nil {
		if _, duration, _, _, err := s.mapsRepo.GetDistanceMatrix(ctx, order.PickupLat, order.PickupLng, order.DropoffLat, order.DropoffLng, true); err == nil && duration >= 0 && !math.IsNaN(duration) && !math.IsInf(duration, 0) {
			deliveryTravelMinutes = duration
		} else if err != nil {
			log.Printf("[Matching] maps ETA unavailable for order %s; using deterministic speed fallback: %v", order.ID, err)
		}
	}
	isFood := isFoodDispatchOrder(order)
	now := time.Now().UTC()
	scored := make([]scoredCourier, 0, len(courierIDs))
	for _, id := range courierIDs {
		courierUUID, err := uuid.Parse(id)
		if err != nil {
			log.Printf("Skipping courier %s: invalid UUID from courier location index", id)
			continue
		}
		stats, err := s.relayRepo.GetCourierDispatchScoreStats(ctx, courierUUID, order.PickupLat, order.PickupLng)
		if err != nil {
			log.Printf("Skipping courier %s: dispatch score stats unavailable: %v", id, err)
			continue
		}

		// Basecamp Photo Lock Check
		if !stats.ProfilePhotoLocked {
			log.Printf("Skipping courier %s: profile photo has not been locked at basecamp yet", id)
			continue
		}

		// Capacity filtering
		if stats.MaxWeightCapacityKg != nil && totalWeight > *stats.MaxWeightCapacityKg {
			log.Printf("Skipping courier %s: total batch weight (%f kg) exceeds max capacity (%f kg)", id, totalWeight, *stats.MaxWeightCapacityKg)
			continue
		}

		if stats.MaxPackagesCapacity != nil && packageCount > *stats.MaxPackagesCapacity {
			log.Printf("Skipping courier %s: order packages (%d) exceeds max capacity (%d)", id, packageCount, *stats.MaxPackagesCapacity)
			continue
		}

		// S3-OS-01: Rating minimum threshold — kurir rating < 3.5 difilter
		minRating := s.configRepo.GetFloatConfig(ctx, "min_courier_rating_threshold", 3.5)
		if stats.AvgRating < minRating {
			log.Printf("Skipping courier %s: avg rating %.1f below threshold %.1f", id, stats.AvgRating, minRating)
			continue
		}

		vehicleFit := dispatchVehicleFit(stats.VehicleType, serviceProduct)
		marketplaceScore := 1.0
		if serviceProduct != nil && serviceProduct.MaxDistanceKM != nil && deliveryDistanceKM > *serviceProduct.MaxDistanceKM {
			marketplaceScore = 0
		}
		if serviceProduct != nil && serviceProduct.MaxWeightKG != nil && totalWeight > *serviceProduct.MaxWeightKG {
			marketplaceScore = 0
		}

		courierTravelMinutes := clampFloat(stats.DistanceMeters/1000/policy.AverageSpeedKMPH*60, 0, policy.MaxETAMinutes)
		activeWorkload := dispatchActiveWorkload(ctx, s.availabilityRepo, id)
		prepReadyAt := order.FoodReadyAt
		if isFood && prepReadyAt == nil && order.PrepTimeMinutes != nil && *order.PrepTimeMinutes > 0 {
			derivedReadyAt := now.Add(time.Duration(*order.PrepTimeMinutes) * time.Minute)
			prepReadyAt = &derivedReadyAt
		}
		batchingMinutes := 0.0
		isBatch := packageCount > 1 || order.BatchID != nil
		if isBatch {
			batchingMinutes = float64(packageCount-1) * 2
		}
		foodScore := 1.0
		var foodSignals domain.FoodMatchingSignals
		if isFood {
			prepRemaining := 0.0
			if prepReadyAt != nil && prepReadyAt.After(now) {
				prepRemaining = prepReadyAt.Sub(now).Minutes()
			}
			batchingAllowed := serviceProduct != nil && serviceProduct.BatchingAllowed
			foodSignals = domain.BuildFoodMatchingSignals(prepRemaining, courierTravelMinutes, batchingAllowed, isBatch, batchingMinutes, policy.MaxFoodWaitMinutes, policy.MaxBatchDetourMinutes)
			foodScore = foodSignals.Score
		}
		input := domain.DispatchCandidateInput{
			CandidateID:                id,
			ServiceCode:                order.Model,
			VehicleType:                stats.VehicleType,
			RequiredVehicleTypes:       serviceProductVehicleTypes(serviceProduct),
			DistanceKM:                 stats.DistanceMeters / 1000,
			CourierTravelMinutes:       courierTravelMinutes,
			DeliveryTravelMinutes:      deliveryTravelMinutes,
			ActiveWorkload:             activeWorkload,
			AcceptanceRate:             stats.AcceptanceRatePct,
			CompletionRate:             stats.CompletionRatePct,
			CourierScore:               stats.CourierScore,
			AverageRating:              stats.AvgRating,
			CapabilityFit:              1,
			VehicleFit:                 vehicleFit,
			MarketplaceConstraintScore: marketplaceScore,
			FoodMatchingScore:          foodScore,
			BatchingMinutes:            batchingMinutes,
			PrepReadyAt:                prepReadyAt,
			Now:                        now,
			IsFood:                     isFood,
			IsBatch:                    isBatch,
		}
		var decision domain.DispatchDecision
		if s.marketplaceIntelligence == nil {
			decision, _ = domain.ScoreDispatchCandidate(policy, input)
			decision.UsedFallback = true
			decision.FallbackReason = "intelligence_not_configured"
		} else {
			decision = s.marketplaceIntelligence.EvaluateWithPolicy(ctx, input, policy)
		}
		decision.FoodSignals = foodSignals
		if marketplaceScore == 0 {
			decision.Eligible = false
			decision.ConstraintReasons = append(decision.ConstraintReasons, "service_product_constraint")
		}
		if serviceProduct != nil && serviceProduct.MaxETAMinutes > 0 && decision.ETA.TotalMinutes > float64(serviceProduct.MaxETAMinutes) {
			decision.Eligible = false
			decision.ConstraintReasons = append(decision.ConstraintReasons, "service_product_eta_constraint")
		}
		if vehicleFit == 0 {
			decision.Eligible = false
			decision.ConstraintReasons = append(decision.ConstraintReasons, "vehicle_type_constraint")
		}
		if !decision.Eligible {
			log.Printf("[Matching] Skipping courier %s due to dispatch constraints: %s", id, strings.Join(decision.ConstraintReasons, ","))
			continue
		}

		var tierRank int
		switch stats.Tier {
		case "god_mode":
			tierRank = 4
		case "gold":
			tierRank = 3
		case "silver":
			tierRank = 2
		default:
			tierRank = 1
		}

		scored = append(scored, scoredCourier{ID: id, Score: decision.Score, TierRank: tierRank, Decision: decision})
	}

	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].TierRank != scored[j].TierRank {
			return scored[i].TierRank > scored[j].TierRank
		}
		return scored[i].Score > scored[j].Score
	})
	for rank := range scored {
		if s.marketplaceIntelligence != nil {
			s.marketplaceIntelligence.RecordDecision(ctx, order, scored[rank].ID, scored[rank].Decision, rank+1)
		}
	}
	return scored
}

func (s *orderServiceImpl) proximityScoreFromDistance(ctx context.Context, distanceMeters float64) float64 {
	if distanceMeters <= 0 {
		return 1
	}

	maxRadius := s.configRepo.GetFloatConfig(ctx, "max_proximity_radius_m", 10000.0)
	if maxRadius <= 0 {
		maxRadius = 10000.0
	}

	score := 1 - (distanceMeters / maxRadius)
	return clampFloat(score, 0, 1)
}
