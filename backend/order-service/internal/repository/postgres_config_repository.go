package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"tembus/order-service/internal/domain"
)

// Pricing Repository Implementation
func (r *postgresRepo) GetActiveConfig(ctx context.Context, model string) (*domain.PricingConfig, error) {
	if model == "" {
		return nil, fmt.Errorf("pricing model is required")
	}

	query := `
		SELECT
			base_fee,
			per_km_fee,
			price_per_min,
			surge_enabled,
			weather_multiplier,
			traffic_multiplier,
			volumetric_div
		FROM pricing_configs
		WHERE model = $1 AND COALESCE(is_active, TRUE) = TRUE
		ORDER BY updated_at DESC
		LIMIT 1
	`

	config := &domain.PricingConfig{}
	err := r.readDB.QueryRowContext(ctx, query, model).Scan(
		&config.BaseFare,
		&config.PricePerKM,
		&config.PricePerMin,
		&config.SurgeEnabled,
		&config.WeatherMultiplier,
		&config.TrafficMultiplier,
		&config.VolumetricDiv,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("active pricing config not found for model %s", model)
		}
		return nil, err
	}
	if config.BaseFare <= 0 || config.PricePerKM <= 0 || config.VolumetricDiv <= 0 {
		return nil, fmt.Errorf("invalid pricing config for model %s", model)
	}
	return config, nil
}

func (r *postgresRepo) GetDeliveryServiceByCode(ctx context.Context, code string) (*domain.DeliveryServiceProduct, error) {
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
			platform_fee_idr,
			platform_fee_pct,
			COALESCE(platform_commission_percent, 0),
			COALESCE(courier_payout_percent, 0),
			COALESCE(courier_min_payout_idr, 0),
			search_radii_km::text AS search_radii_km,
			proof_geofence_radius_m
		FROM delivery_service_products
		WHERE code = $1 AND is_enabled = TRUE
		LIMIT 1
	`

	service := &domain.DeliveryServiceProduct{}
	var searchRadiiJSON string
	var vehicleTypesJSON string
	err := r.readDB.QueryRowContext(ctx, query, code).Scan(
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
		&service.PlatformFeeIDR,
		&service.PlatformFeePct,
		&service.PlatformCommissionPercent,
		&service.CourierPayoutPercent,
		&service.CourierMinPayoutIDR,
		&searchRadiiJSON,
		&service.ProofGeofenceRadiusM,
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

	return service, nil
}

func (r *postgresRepo) GetConfig(ctx context.Context) (*domain.PricingConfig, error) {
	return r.GetActiveConfig(ctx, "p2p")
}

func (r *postgresRepo) UpdateConfig(ctx context.Context, config *domain.PricingConfig) error {
	if config == nil {
		return fmt.Errorf("pricing config is required")
	}
	if config.BaseFare <= 0 || config.PricePerKM <= 0 || config.VolumetricDiv <= 0 {
		return fmt.Errorf("invalid pricing config")
	}

	query := `
		UPDATE pricing_configs
		SET base_fee = $1,
			per_km_fee = $2,
			price_per_min = $3,
			surge_enabled = $4,
			weather_multiplier = $5,
			traffic_multiplier = $6,
			volumetric_div = $7,
			updated_at = NOW()
		WHERE model = 'p2p' AND COALESCE(is_active, TRUE) = TRUE
	`
	result, err := r.db.ExecContext(
		ctx,
		query,
		config.BaseFare,
		config.PricePerKM,
		config.PricePerMin,
		config.SurgeEnabled,
		config.WeatherMultiplier,
		config.TrafficMultiplier,
		config.VolumetricDiv,
	)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return fmt.Errorf("active p2p pricing config not found")
	}
	return nil
}

// Logistics Extensions
func (r *postgresRepo) GetLogisticsProviderConfig(ctx context.Context, provider string) (float64, float64, error) {
	query := `SELECT COALESCE(discount_pct, 0), COALESCE(markup_pct, 0) FROM logistics_providers WHERE code = $1`
	var discountPct, markupPct float64
	err := r.db.QueryRowContext(ctx, query, provider).Scan(&discountPct, &markupPct)
	return discountPct, markupPct, err
}
