package domain

import (
	"context"
	"time"
)

type PricingEstimateRequest struct {
	PickupLat         float64      `json:"pickup_lat" validate:"required"`
	PickupLng         float64      `json:"pickup_lng" validate:"required"`
	DropoffLat        float64      `json:"dropoff_lat" validate:"required"`
	DropoffLng        float64      `json:"dropoff_lng" validate:"required"`
	Length            float64      `json:"length" validate:"required"`
	Width             float64      `json:"width" validate:"required"`
	Height            float64      `json:"height" validate:"required"`
	Weight            float64      `json:"weight" validate:"required"`
	Models            []string     `json:"models" validate:"required"` // Requested delivery models
	IsARCore          bool         `json:"is_arcore"`
	IsVolumetric      bool         `json:"is_volumetric"`
	PromoCode         string       `json:"promo_code,omitempty"`
	Market            string       `json:"market,omitempty"`
	Currency          string       `json:"currency,omitempty"`
	CurrencyMinorUnit int          `json:"currency_minor_unit,omitempty"`
	PackageFacts      PackageFacts `json:"package_facts,omitempty"`
	// ServiceClass is only read for ride_hailing. Other verticals ignore it so
	// their quote contract stays byte-identical.
	ServiceClass string `json:"service_class,omitempty"`
}

type PackageFacts struct {
	Quantity           int    `json:"quantity"`
	Category           string `json:"category,omitempty"`
	ItemDescription    string `json:"item_description,omitempty"`
	ItemValueIDR       int64  `json:"item_value_idr,omitempty"`
	Fragile            bool   `json:"fragile"`
	Prohibited         bool   `json:"prohibited"`
	SizeTier           string `json:"size_tier,omitempty"`
	DeliveryCodePolicy string `json:"delivery_code_policy,omitempty"`
	ReceiverName       string `json:"receiver_name,omitempty"`
	ReceiverPhone      string `json:"receiver_phone,omitempty"`
}

type PricingEstimateResponse struct {
	EstimateID       string `json:"estimate_id"`
	QuoteID          string `json:"quote_id"`
	InputFingerprint string `json:"input_fingerprint"`
	SnapshotHash     string `json:"snapshot_hash"`
	// Experiment metadata is part of the immutable quote contract.
	ExperimentID                   string            `json:"experiment_id,omitempty"`
	ExperimentVariant              string            `json:"experiment_variant,omitempty"`
	ExperimentAssignmentKey        string            `json:"experiment_assignment_key,omitempty"`
	ExperimentPricingRuleVersion   string            `json:"experiment_pricing_rule_version,omitempty"`
	ExperimentQuoteWindowExpiresAt *time.Time        `json:"experiment_quote_window_expires_at,omitempty"`
	ServiceCategory                string            `json:"service_category"`
	Currency                       string            `json:"currency"`
	CurrencyMinorUnit              int               `json:"currency_minor_unit"`
	ETASource                      string            `json:"eta_source"`
	ETAMinutes                     int               `json:"eta_minutes,omitempty"`
	PrepMinutes                    int               `json:"prep_minutes,omitempty"`
	PickupTravelMinutes            int               `json:"pickup_travel_minutes,omitempty"`
	TrafficMinutes                 *int              `json:"traffic_minutes,omitempty"`
	BatchingMinutes                *int              `json:"batching_minutes,omitempty"`
	SupplyStatus                   string            `json:"supply_status,omitempty"`
	Confidence                     string            `json:"confidence,omitempty"`
	PricingRuleVersion             string            `json:"pricing_rule_version"`
	PriceComponents                map[string]int64  `json:"price_components"`
	PriceComponentsMinor           map[string]int64  `json:"price_components_minor"`
	BasePriceMinor                 int64             `json:"base_price_minor"`
	DistanceFeeMinor               int64             `json:"distance_fee_minor"`
	VolumetricSurchargeMinor       int64             `json:"volumetric_surcharge_minor"`
	DynamicPriceMinor              int64             `json:"dynamic_price_minor"`
	DiscountMinor                  int64             `json:"discount_minor"`
	InsuranceFeeMinor              int64             `json:"insurance_fee_minor"`
	PlatformFeeMinor               int64             `json:"platform_fee_minor"`
	PromoSubsidyMinor              int64             `json:"promo_subsidy_minor"`
	Market                         string            `json:"market,omitempty"`
	PricingBreakdown               *PricingBreakdown `json:"pricing_breakdown,omitempty"`
	PickupAddress                  string            `json:"pickup_address"`
	DropoffAddress                 string            `json:"dropoff_address"`
	DistanceKM                     float64           `json:"distance_km"`
	DurationMin                    float64           `json:"duration_min"`
	IncludedDistanceKM             float64           `json:"included_distance_km"`
	DistanceFeeIDR                 int64             `json:"distance_fee_idr"`
	BasePriceIDR                   int64             `json:"base_price_idr"`
	VolumetricWeightKG             float64           `json:"volumetric_weight_kg"`
	VolumetricSurchargeIDR         int64             `json:"volumetric_surcharge_idr"`
	DynamicPriceIDR                int64             `json:"dynamic_price_idr"`
	SurgeFeeIDR                    int64             `json:"surge_fee_idr"`
	SurgeMultiplier                float64           `json:"surge_multiplier"`
	WeatherMultiplier              float64           `json:"weather_multiplier"`
	TrafficMultiplier              float64           `json:"traffic_multiplier"`
	InsuranceFeeIDR                int64             `json:"insurance_fee_idr"`
	DiscountIDR                    int64             `json:"discount_idr"`
	PromoSubsidyIDR                int64             `json:"promo_subsidy_idr"`
	MembershipSubsidyIDR           int64             `json:"membership_subsidy_idr,omitempty"`
	PromoCode                      string            `json:"promo_code,omitempty"`
	PromoSponsor                   string            `json:"promo_sponsor,omitempty"`
	MDREstimateIDR                 int64             `json:"mdr_estimate_idr"`
	TaxIDR                         int64             `json:"tax_idr"`
	// PlatformFeeIDR adalah biaya layanan operasional.
	// Dikonfigurasi dari tabel delivery_service_products (platform_fee_idr, platform_fee_pct).
	// Tidak diekspos sebagai line-item ke customer — sudah tercakup dalam TotalPriceIDR.
	PlatformFeeIDR  int64     `json:"platform_fee_idr"`
	PlatformFeePct  float64   `json:"platform_fee_pct"`
	TotalPriceIDR   int64     `json:"total_price_idr"`
	TotalPriceMinor int64     `json:"total_price_minor"`
	ExpiresAt       time.Time `json:"expires_at"`

	// Original coords for order creation
	PickupLat    float64      `json:"pickup_lat"`
	PickupLng    float64      `json:"pickup_lng"`
	DropoffLat   float64      `json:"dropoff_lat"`
	DropoffLng   float64      `json:"dropoff_lng"`
	Model        string       `json:"model"` // Selected delivery model
	Length       float64      `json:"length,omitempty"`
	Width        float64      `json:"width,omitempty"`
	Height       float64      `json:"height,omitempty"`
	Weight       float64      `json:"weight,omitempty"`
	PackageFacts PackageFacts `json:"package_facts,omitempty"`
	// Food quote payload is stored in the existing Redis quote envelope so
	// order creation can consume the exact server-calculated snapshot.
	FoodMerchantID     string                 `json:"food_merchant_id,omitempty"`
	FoodItems          []FoodOrderItemRequest `json:"food_items,omitempty"`
	FoodDropoffAddress string                 `json:"food_dropoff_address,omitempty"`
	FoodDropoffCity    string                 `json:"food_dropoff_city,omitempty"`
	FoodDropoffZipCode string                 `json:"food_dropoff_zip_code,omitempty"`
	FoodVoucherCode    string                 `json:"food_voucher_code,omitempty"`
	FoodScheduledAt    *time.Time             `json:"food_scheduled_at,omitempty"`
	FoodMembershipID   string                 `json:"food_membership_id,omitempty"`
	// Ride quote provenance. Empty/zero for every other vertical.
	ServiceClass             string `json:"service_class,omitempty"`
	TariffBandID             string `json:"tariff_band_id,omitempty"`
	RidePricingPolicyVersion int64  `json:"ride_pricing_policy_version,omitempty"`
}

func (q PricingEstimateResponse) QuoteIDOrEstimateID() string {
	if q.QuoteID != "" {
		return q.QuoteID
	}
	return q.EstimateID
}

type PricingConfig struct {
	BaseFare          int64              `json:"base_fare"`
	PricePerKM        int64              `json:"price_per_km"`
	PricePerMin       int64              `json:"price_per_min"`
	SurgeEnabled      bool               `json:"surge_enabled"`
	WeatherMultiplier float64            `json:"weather_multiplier"`
	TrafficMultiplier float64            `json:"traffic_multiplier"`
	ZoneMultipliers   map[string]float64 `json:"zone_multipliers"`
	VolumetricDiv     float64            `json:"volumetric_div"` // default 6000
}

type PricingService interface {
	EstimatePrice(ctx context.Context, req *PricingEstimateRequest) (*PricingEstimateResponse, error)
	GetConfig(ctx context.Context) (*PricingConfig, error)
	UpdateConfig(ctx context.Context, config *PricingConfig) error
	SimulatePrice(ctx context.Context, req *PricingEstimateRequest) (*PricingEstimateResponse, error)
	CalculateMerchantFee(ctx context.Context, itemPrice int64) int64
}

type DeliveryServiceProduct struct {
	Code                         string         `json:"code"`
	Name                         string         `json:"name"`
	BaseFareIDR                  int64          `json:"base_fare_idr"`
	PerKmIDR                     int64          `json:"per_km_idr"`
	IncludedDistanceKM           float64        `json:"included_distance_km"`
	UsesSizeTier                 bool           `json:"uses_size_tier"`
	MaxDistanceKM                *float64       `json:"max_distance_km"`
	MaxWeightKG                  *float64       `json:"max_weight_kg"`
	PlatformFeeIDR               int64          `json:"platform_fee_idr"`
	PlatformFeePct               float64        `json:"platform_fee_pct"`
	PlatformCommissionPercent    float64        `json:"platform_commission_percent"`
	CourierPayoutPercent         float64        `json:"courier_payout_percent"`
	CourierMinPayoutIDR          int64          `json:"courier_min_payout_idr"`
	ExtraDropoffFeeIDR           int64          `json:"extra_dropoff_fee_idr"`
	SearchRadiiKM                []float64      `json:"search_radii_km"`
	VehicleTypes                 []string       `json:"vehicle_types,omitempty"`
	BatchingAllowed              bool           `json:"batching_allowed"`
	MaxETAMinutes                int            `json:"max_eta_minutes"`
	ProviderSearchTimeoutMinutes int            `json:"provider_search_timeout_minutes"`
	Description                  string         `json:"description"`
	Metadata                     map[string]any `json:"metadata,omitempty"`
	// ProofGeofenceRadiusM is the per-product ePOD fence. A narrow merchant
	// (food, 15 m) needs a tighter fence than a parcel the courier hands over at
	// a guard post. Nil means "not set for this product", which lets the reader
	// fall through instead of treating a zero as a real radius.
	ProofGeofenceRadiusM *int `json:"proof_geofence_radius_m,omitempty"`
}

type PricingRepository interface {
	GetActiveConfig(ctx context.Context, model string) (*PricingConfig, error)
	GetDeliveryServiceByCode(ctx context.Context, code string) (*DeliveryServiceProduct, error)
	UpdateConfig(ctx context.Context, config *PricingConfig) error
	CheckCoverage(ctx context.Context, lat, lng float64) (bool, error)
}

type Waypoint struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

type OptimizedRouteResult struct {
	DistanceKM       float64
	DurationMin      float64
	OptimizedIndices []int
}

type MapsRepository interface {
	GetDistanceMatrix(ctx context.Context, originLat, originLng, destLat, destLng float64, useTraffic bool) (distanceKM float64, durationMin float64, originAddr, destAddr string, err error)
	OptimizeWaypoints(ctx context.Context, origin Waypoint, waypoints []Waypoint, dest Waypoint, useTraffic bool) (*OptimizedRouteResult, error)
}

type RedisRepository interface {
	SaveEstimate(ctx context.Context, estimate *PricingEstimateResponse) error
	GetEstimate(ctx context.Context, estimateID string) (*PricingEstimateResponse, error)
	GetConfig(ctx context.Context) (*PricingConfig, error)
	UpdateConfig(ctx context.Context, config *PricingConfig) error
	GetMultiplier(ctx context.Context, zoneID string) (float64, error)

	// Courier GEO methods
	UpdateCourierLocation(ctx context.Context, courierID string, lat, lng float64) error
	FindNearbyCouriers(ctx context.Context, lat, lng float64, radiusKM float64) ([]string, error)

	// Distributed Lock
	AcquireLock(ctx context.Context, key string, expiration time.Duration) (bool, error)
	ReleaseLock(ctx context.Context, key string) error

	// Quote result cache, keyed by request fingerprint. A cache hit lets the
	// pricing service return the same prices without another maps call.
	GetCachedQuote(ctx context.Context, fingerprint string) (*PricingEstimateResponse, error)
	SaveCachedQuote(ctx context.Context, fingerprint string, estimate *PricingEstimateResponse, ttl time.Duration) error
	InvalidateQuoteCache(ctx context.Context) error
}

type EventBus interface {
	Publish(ctx context.Context, topic string, payload interface{}) error
	Subscribe(ctx context.Context, topic string) (<-chan string, error)
}
