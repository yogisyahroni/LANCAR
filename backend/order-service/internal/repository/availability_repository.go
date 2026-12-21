package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"tembus/order-service/internal/domain"
	"time"
)

// hourLimitDispatchPredicate is the ride-dispatch exclusion for hour limits.
// 'ok', 'warning', and 'active_trip_protected' stay matchable (an in-flight
// trip is protected, RH-014.4); 'forced_offline' and 'break_required' never
// receive offers. Pinned as a named constant so tests can lock the allow-list.
const hourLimitDispatchPredicate = " AND driver_hour_limit_state(cp.id, $6::int, $7::int, $8::numeric) IN ('ok', 'warning', 'active_trip_protected')"

type availabilityRepo struct {
	db *sql.DB
}

// driverHourLimitConfig holds the RH-014 thresholds read from env with the
// same conservative UNVERIFIED defaults as admin-service (decision 2.16).
// The SQL function driver_hour_limit_state is the single policy source; these
// values are passed as arguments on every call.
type driverHourLimitConfig struct {
	maxContinuousMinutes  int
	mandatoryBreakMinutes int
	warnRatio             string
}

func loadDriverHourLimitConfig() driverHourLimitConfig {
	readInt := func(key string, fallback int) int {
		v := strings.TrimSpace(os.Getenv(key))
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			return fallback
		}
		return n
	}
	ratio := strings.TrimSpace(os.Getenv("DRIVER_HOUR_WARN_RATIO"))
	f, err := strconv.ParseFloat(ratio, 64)
	if err != nil || f <= 0 || f > 1 {
		ratio = "0.8"
	}
	return driverHourLimitConfig{
		maxContinuousMinutes:  readInt("DRIVER_MAX_CONTINUOUS_MINUTES", 240),
		mandatoryBreakMinutes: readInt("DRIVER_MANDATORY_BREAK_MINUTES", 30),
		warnRatio:             ratio,
	}
}

func NewAvailabilityRepository(db *sql.DB) domain.AvailabilityRepository {
	return &availabilityRepo{db: db}
}

func (r *availabilityRepo) GetAvailabilityState(ctx context.Context, courierID string) (*domain.CourierAvailabilityState, error) {
	query := `
		SELECT courier_id, current_state, presence_state, presence_reason,
		       heartbeat_at, last_transition_at, active_order_id, active_order_type,
		       latitude, longitude, last_location_update, created_at, updated_at
		FROM courier_availability_state 
		WHERE courier_id = $1`

	state := &domain.CourierAvailabilityState{}
	err := r.db.QueryRowContext(ctx, query, courierID).Scan(
		&state.CourierID, &state.CurrentState, &state.PresenceState, &state.PresenceReason,
		&state.HeartbeatAt, &state.LastTransitionAt, &state.ActiveOrderID, &state.ActiveOrderType,
		&state.Latitude, &state.Longitude, &state.LastLocationUpdate,
		&state.CreatedAt, &state.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("availability state not found for courier %s: %w", courierID, err)
	}
	return state, nil
}

func (r *availabilityRepo) UpsertAvailabilityState(ctx context.Context, state *domain.CourierAvailabilityState) error {
	query := `
		INSERT INTO courier_availability_state 
		    (courier_id, current_state, active_order_id, active_order_type, 
		     latitude, longitude, last_location_update, presence_state,
		     heartbeat_at, last_transition_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, 'online', NOW(), NOW(), $8)
		ON CONFLICT (courier_id) DO UPDATE SET
		    current_state = EXCLUDED.current_state,
		    active_order_id = EXCLUDED.active_order_id,
		    active_order_type = EXCLUDED.active_order_type,
		    latitude = EXCLUDED.latitude,
		    longitude = EXCLUDED.longitude,
		    last_location_update = EXCLUDED.last_location_update,
		    heartbeat_at = CASE
		        WHEN courier_availability_state.presence_state = 'online' THEN NOW()
		        ELSE courier_availability_state.heartbeat_at
		    END,
		    updated_at = EXCLUDED.updated_at`

	now := time.Now()
	_, err := r.db.ExecContext(ctx, query,
		state.CourierID, state.CurrentState, state.ActiveOrderID, state.ActiveOrderType,
		state.Latitude, state.Longitude, now, now,
	)
	return err
}

func (r *availabilityRepo) FindCouriersByCapability(
	ctx context.Context,
	serviceSubType string,
	radiusKM, lat, lng float64,
) ([]*domain.NearbyCourier, error) {
	// Food delivery: wajib kendaraan 'sepeda' + dalam radius pribadi driver (radius_max_km)
	// (inline check — hindari import cycle service→repository)
	isFood := serviceSubType == "food_delivery"
	// Ride pool is separate from the package/roadside pool in the MVP: the
	// generic OR clause below would otherwise let a tambal_ban/towing courier
	// without the can_ride capability receive ride offers.
	isRide := serviceSubType == "can_ride"

	// Haversine distance calculation in SQL
	query := `
		SELECT 
		    cp.id as courier_id,
		    u.full_name as courier_name,
		    u.photo_url,
		    COALESCE(cp.avg_rating, 0) as avg_rating,
		    COALESCE(cp.rating_count, 0) as rating_count,
		    cp.vehicle_type,
		    cp.vehicle_type_car,
		    NULLIF(cp.vehicle_brand, '') as vehicle_brand,
		    NULLIF(cp.vehicle_model, '') as vehicle_model,
		    NULLIF(cp.vehicle_plate, '') as vehicle_plate,
		    COALESCE(csp.price_amount, 0) as courier_service_price,
		    COALESCE(csp.price_per_hole_idr, 0) as price_per_hole_idr,
            COALESCE(dsp.per_km_idr, 0) as per_km_rate_idr,
		    COALESCE(csp.toll_entry_idr, 0) as toll_entry_idr,
		    COALESCE(csp.toll_exit_idr, 0) as toll_exit_idr,
		    COALESCE(cp.radius_max_km, 1) as radius_max_km,
		    COALESCE(cp.acceptance_rate_pct, 0) as acceptance_rate_pct,
		    COALESCE(cp.completion_rate_pct, 0) as completion_rate_pct,
		    COALESCE(cp.ontime_rate_pct, 0) as ontime_rate_pct,
		    COALESCE(cp.total_deliveries, 0) as total_deliveries,
		    COALESCE(cp.tier, 'regular') as tier,
		    COALESCE(cp.is_verified, FALSE) as is_verified,
		    (SELECT COUNT(*) FROM courier_training_completions ctc WHERE ctc.courier_profile_id = cp.id) as training_count,
		    (SELECT COUNT(*) FROM courier_documents cd WHERE cd.courier_id = cp.id AND cd.is_verified = TRUE AND cd.deleted_at IS NULL) as verified_document_count,
		    (
		        6371 * acos(
		            cos(radians($1)) * cos(radians(cp.current_lat)) *
		            cos(radians(cp.current_lng) - radians($2)) +
		            sin(radians($1)) * sin(radians(cp.current_lat))
		        )
		    ) as distance_km
		FROM courier_profiles cp
		JOIN users u ON cp.user_id = u.id
		LEFT JOIN courier_service_prices csp 
		    ON cp.id = csp.courier_id 
		    AND csp.service_code = $3
		    AND csp.is_active = TRUE
		LEFT JOIN delivery_service_products dsp
		    ON dsp.code = $3
		WHERE 
		    cp.verification_status = 'approved'
		    AND cp.onboarding_status = 'ACTIVE'
		    AND courier_profile_documents_eligible(cp.id)
		    AND cp.is_online = TRUE
		    AND courier_presence_is_matchable(cp.id)
		    AND ($4 = ANY(cp.service_categories) OR cp.allows_tambal_ban = TRUE OR cp.allows_towing = TRUE)
		    AND (
		        6371 * acos(
		            cos(radians($1)) * cos(radians(cp.current_lat)) *
		            cos(radians(cp.current_lng) - radians($2)) +
		            sin(radians($1)) * sin(radians(cp.current_lat))
		        )
		    ) <= $5`

	args := []any{lat, lng, serviceSubType, serviceSubType, radiusKM}

	// Food delivery: hanya kurir bersepeda, dan hanya dalam radius yang dia set sendiri
	if isFood {
		query += `
		    AND cp.vehicle_type = 'sepeda'
		    AND cp.radius_max_km IS NOT NULL
		    AND cp.radius_max_km >= (
		        6371 * acos(
		            cos(radians($1)) * cos(radians(cp.current_lat)) *
		            cos(radians(cp.current_lng) - radians($2)) +
		            sin(radians($1)) * sin(radians(cp.current_lat))
		        )
		    )`
	}

	if isRide {
		// Ride dispatch requires the full identity gate (KTP, face, SIM, STNK,
		// approved vehicle). Non-ride verticals are untouched.
		query += ` AND 'can_ride' = ANY(cp.service_categories) AND courier_identity_ready_for_ride(cp.id)`
		// RH-014: exclude drivers past the hour limit or still inside the
		// mandatory break. The policy lives in driver_hour_limit_state; dispatch
		// must not select drivers the duty gate already forced offline.
		hourCfg := loadDriverHourLimitConfig()
		query += hourLimitDispatchPredicate
		args = append(args, hourCfg.maxContinuousMinutes, hourCfg.mandatoryBreakMinutes, hourCfg.warnRatio)
	}

	query += `
		ORDER BY distance_km ASC
		LIMIT 10`

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var couriers []*domain.NearbyCourier
	for rows.Next() {
		c := &domain.NearbyCourier{}
		err := rows.Scan(
			&c.CourierID, &c.CourierName, &c.PhotoURL, &c.Rating, &c.RatingCount,
			&c.VehicleType, &c.VehicleTypeCar, &c.VehicleBrand, &c.VehicleModel, &c.VehiclePlate,
			&c.CourierServicePrice, &c.PricePerHoleIDR, &c.PerKMRateIDR, &c.TollEntryIDR, &c.TollExitIDR, &c.RadiusMaxKM,
			&c.AcceptanceRatePct, &c.CompletionRatePct, &c.OntimeRatePct, &c.TotalDeliveries,
			&c.Tier, &c.IsVerified, &c.TrainingCount, &c.VerifiedDocumentCount, &c.DistanceKM,
		)
		if err != nil {
			return nil, err
		}
		c.ServiceSubType = serviceSubType
		c.ETAMinutes = int(math.Ceil(c.DistanceKM * 2.5)) // rough estimate
		couriers = append(couriers, c)
	}
	return couriers, nil
}

// GetCourierByID — detail satu teknisi (tanpa filter radius; jarak dihitung
// dari lat/lng user bila valid, fallback 0). Fix 404: sebelumnya detail
// memakai FindCouriersByCapability dengan lat/lng 0 → haversine dari (0,0)
// ≈ 11.000 km > radius 50 km → courier selalu terfilter.
func (r *availabilityRepo) GetCourierByID(ctx context.Context, courierID, serviceSubType string, lat, lng float64) (*domain.NearbyCourier, error) {
	if lat == 0 && lng == 0 {
		lat, lng = -6.2, 106.816666 // fallback Jakarta (home default)
	}
	query := `
		SELECT
		    cp.id as courier_id,
		    u.full_name as courier_name,
		    u.photo_url,
		    COALESCE(cp.avg_rating, 0) as avg_rating,
		    COALESCE(cp.rating_count, 0) as rating_count,
		    cp.vehicle_type,
		    cp.vehicle_type_car,
		    NULLIF(cp.vehicle_brand, '') as vehicle_brand,
		    NULLIF(cp.vehicle_model, '') as vehicle_model,
		    NULLIF(cp.vehicle_plate, '') as vehicle_plate,
		    COALESCE(csp.price_amount, 0) as courier_service_price,
		    COALESCE(csp.price_per_hole_idr, 0) as price_per_hole_idr,
            COALESCE(dsp.per_km_idr, 0) as per_km_rate_idr,
		    COALESCE(csp.toll_entry_idr, 0) as toll_entry_idr,
		    COALESCE(csp.toll_exit_idr, 0) as toll_exit_idr,
		    COALESCE(cp.radius_max_km, 1) as radius_max_km,
		    COALESCE(cp.acceptance_rate_pct, 0) as acceptance_rate_pct,
		    COALESCE(cp.completion_rate_pct, 0) as completion_rate_pct,
		    COALESCE(cp.ontime_rate_pct, 0) as ontime_rate_pct,
		    COALESCE(cp.total_deliveries, 0) as total_deliveries,
		    COALESCE(cp.tier, 'regular') as tier,
		    COALESCE(cp.is_verified, FALSE) as is_verified,
		    (SELECT COUNT(*) FROM courier_training_completions ctc WHERE ctc.courier_profile_id = cp.id) as training_count,
		    (SELECT COUNT(*) FROM courier_documents cd WHERE cd.courier_id = cp.id AND cd.is_verified = TRUE AND cd.deleted_at IS NULL) as verified_document_count,
		    (
		        6371 * acos(
		            cos(radians($2)) * cos(radians(cp.current_lat)) *
		            cos(radians(cp.current_lng) - radians($3)) +
		            sin(radians($2)) * sin(radians(cp.current_lat))
		        )
		    ) as distance_km
		FROM courier_profiles cp
		JOIN users u ON cp.user_id = u.id
		LEFT JOIN courier_service_prices csp
		    ON cp.id = csp.courier_id
		    AND csp.service_code = $4
		    AND csp.is_active = TRUE
		LEFT JOIN delivery_service_products dsp
		    ON dsp.code = $4
		WHERE cp.id = $1
		  AND cp.verification_status = 'approved'
		  AND cp.onboarding_status = 'ACTIVE'
		  AND courier_profile_documents_eligible(cp.id)
		  AND ($4 = ANY(cp.service_categories) OR cp.allows_tambal_ban = TRUE OR cp.allows_towing = TRUE)`

	c := &domain.NearbyCourier{}
	err := r.db.QueryRowContext(ctx, query, courierID, lat, lng, serviceSubType).Scan(
		&c.CourierID, &c.CourierName, &c.PhotoURL, &c.Rating, &c.RatingCount,
		&c.VehicleType, &c.VehicleTypeCar, &c.VehicleBrand, &c.VehicleModel, &c.VehiclePlate,
		&c.CourierServicePrice, &c.PricePerHoleIDR, &c.PerKMRateIDR, &c.TollEntryIDR, &c.TollExitIDR, &c.RadiusMaxKM,
		&c.AcceptanceRatePct, &c.CompletionRatePct, &c.OntimeRatePct, &c.TotalDeliveries,
		&c.Tier, &c.IsVerified, &c.TrainingCount, &c.VerifiedDocumentCount, &c.DistanceKM,
	)
	if err != nil {
		return nil, err
	}
	c.ServiceSubType = serviceSubType
	c.ETAMinutes = int(math.Ceil(c.DistanceKM * 2.5)) // rough estimate
	return c, nil
}

func (r *availabilityRepo) GetDeliveryServiceByCode(ctx context.Context, code string) (*domain.DeliveryServiceProduct, error) {
	if code == "" {
		return nil, fmt.Errorf("delivery service code is required")
	}

	query := `
		SELECT
			code,
			name,
			base_fare_idr,
			per_km_idr,
			included_distance_km,
			uses_size_tier,
			max_distance_km,
			max_weight_kg,
			COALESCE(to_json(vehicle_types)::text, '[]') AS vehicle_types,
			batching_allowed,
			max_eta_minutes,
			provider_search_timeout_minutes,
			description,
			metadata,
			platform_fee_idr,
			platform_fee_pct,
			COALESCE(platform_commission_percent, 0),
			COALESCE(courier_payout_percent, 0),
			COALESCE(courier_min_payout_idr, 0),
			search_radii_km::text AS search_radii_km
		FROM delivery_service_products
		WHERE code = $1
		LIMIT 1
	`

	service := &domain.DeliveryServiceProduct{}
	var searchRadiiJSON string
	var vehicleTypesJSON string
	var metadataJSON []byte
	err := r.db.QueryRowContext(ctx, query, code).Scan(
		&service.Code,
		&service.Name,
		&service.BaseFareIDR,
		&service.PerKmIDR,
		&service.IncludedDistanceKM,
		&service.UsesSizeTier,
		&service.MaxDistanceKM,
		&service.MaxWeightKG,
		&vehicleTypesJSON,
		&service.BatchingAllowed,
		&service.MaxETAMinutes,
		&service.ProviderSearchTimeoutMinutes,
		&service.Description,
		&metadataJSON,
		&service.PlatformFeeIDR,
		&service.PlatformFeePct,
		&service.PlatformCommissionPercent,
		&service.CourierPayoutPercent,
		&service.CourierMinPayoutIDR,
		&searchRadiiJSON,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("active delivery service not found for code %s", code)
		}
		return nil, err
	}

	if err := json.Unmarshal([]byte(searchRadiiJSON), &service.SearchRadiiKM); err != nil || len(service.SearchRadiiKM) == 0 {
		return nil, fmt.Errorf("invalid search radius configuration for service %s", code)
	}
	if err := json.Unmarshal([]byte(vehicleTypesJSON), &service.VehicleTypes); err != nil {
		service.VehicleTypes = nil
	}
	if len(metadataJSON) > 0 {
		if err := json.Unmarshal(metadataJSON, &service.Metadata); err != nil {
			service.Metadata = map[string]any{}
		}
	}
	return service, nil
}

func (r *availabilityRepo) GetCourierServicePrice(ctx context.Context, courierID, serviceCode string) (int64, error) {
	query := `SELECT price_amount FROM courier_service_prices WHERE courier_id = $1 AND service_code = $2 AND is_active = TRUE`
	var price int64
	err := r.db.QueryRowContext(ctx, query, courierID, serviceCode).Scan(&price)
	if err != nil {
		return 0, err
	}
	return price, nil
}

func (r *availabilityRepo) EstimateDistanceKM(ctx context.Context, lat1, lng1, lat2, lng2 float64) (float64, error) {
	// Haversine formula
	const earthRadiusKM = 6371.0
	dLat := (lat2 - lat1) * math.Pi / 180.0
	dLng := (lng2 - lng1) * math.Pi / 180.0
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*math.Pi/180.0)*math.Cos(lat2*math.Pi/180.0)*
			math.Sin(dLng/2)*math.Sin(dLng/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return earthRadiusKM * c, nil
}

func (r *availabilityRepo) GetCourierVehicleType(ctx context.Context, courierID string) (string, *string, error) {
	query := `
		SELECT cp.vehicle_type, cp.vehicle_type_car
		FROM courier_profiles cp
		WHERE cp.id = $1`

	var vehicleType string
	var vehicleTypeCar *string
	err := r.db.QueryRowContext(ctx, query, courierID).Scan(&vehicleType, &vehicleTypeCar)
	if err != nil {
		return "", nil, fmt.Errorf("courier vehicle not found for %s: %w", courierID, err)
	}
	return vehicleType, vehicleTypeCar, nil
}

func (r *availabilityRepo) GetActiveOrderRemainingMinutes(ctx context.Context, courierID string) (int, error) {
	// Find active order for this courier and estimate remaining time
	// Uses updated_at as proxy for when the order was last touched,
	// combined with a default SLA estimate
	query := `
		SELECT o.id, o.created_at, o.status
		FROM orders o
		-- orders tidak punya courier_id; kurir pada order tercatat di
		-- order_legs.courier_id. Query lama gagal 42703 sehingga sisa waktu
		-- order aktif tidak pernah bisa dihitung.
		JOIN order_legs ol ON ol.order_id = o.id AND ol.leg_number = 1
		WHERE ol.courier_id = $1
		  AND o.status IN ('assigned', 'picked_up', 'in_transit', 'navigating', 'arriving', 'arrived')
		ORDER BY o.updated_at DESC
		LIMIT 1`

	var orderID string
	var createdAt time.Time
	var status string
	err := r.db.QueryRowContext(ctx, query, courierID).Scan(&orderID, &createdAt, &status)
	if err != nil {
		// No active order = assume plenty of time
		return 999, nil
	}

	// Estimate remaining time based on order age and status
	elapsed := time.Since(createdAt)
	elapsedMinutes := int(elapsed.Minutes())

	// Default SLA: 60 minutes total for on-demand, 90 for towing
	// If order has been active for less than 45 min, assume at least 15 min remaining
	slaMinutes := 60
	if status == "in_transit" {
		slaMinutes = 45 // transit is usually shorter
	}

	remaining := slaMinutes - elapsedMinutes
	if remaining < 0 {
		remaining = 0
	}

	return remaining, nil
}

// UpdateCourierRadius — FOOD-BIKE-029: set radius_max_km driver
// (CHECK constraint: 1,2,4,6,10,12,14,16,18,20). Dipanggil saat driver
// mengubah radius jangkauan food delivery dari app.
// courierID dari JWT = users.id → resolve ke courier_profiles.id dulu.
func (r *availabilityRepo) UpdateCourierRadius(ctx context.Context, courierID string, radiusKM int) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE courier_profiles SET radius_max_km = $1, updated_at = NOW()
		 WHERE user_id = $2`,
		radiusKM, courierID,
	)
	return err
}

// ============================================================
// Service Report Repository
// ============================================================
