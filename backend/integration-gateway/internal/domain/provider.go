package domain

import "context"

// MapsCapability describes one independently selectable maps capability. A
// provider must not be treated as supporting capabilities it does not declare.
type MapsCapability string

const (
	MapsCapabilityGeocode        MapsCapability = "geocode"
	MapsCapabilityReverseGeocode MapsCapability = "reverse_geocode"
	MapsCapabilityRouting        MapsCapability = "routing"
	MapsCapabilityTraffic        MapsCapability = "traffic"
	MapsCapabilityMapTiles       MapsCapability = "map_tiles"
)

// OTPProvider defines the interface for an external OTP provider (e.g. Zenziva, Twilio)
type OTPProvider interface {
	SendWA(ctx context.Context, to, message string) error
	SendSMS(ctx context.Context, to, message string) error
}

// PaymentProvider defines the interface for an external Payment Gateway (e.g. Midtrans, Xendit)
type PaymentProvider interface {
	CreateInvoice(ctx context.Context, req InvoiceRequest) (*InvoiceResponse, error)
	CreateDisbursement(ctx context.Context, req DisbursementRequest) (*DisbursementResponse, error)
	QueryDisbursement(ctx context.Context, query DisbursementQuery) (*DisbursementResponse, error)
}

type InvoiceRequest struct {
	ReferenceID   string `json:"reference_id"`
	Amount        int64  `json:"amount"`
	Description   string `json:"description"`
	CustomerName  string `json:"customer_name"`
	CustomerEmail string `json:"customer_email"`
}

type InvoiceResponse struct {
	InvoiceURL string
	Token      string // Specific to Midtrans Snap
}

type DisbursementRequest struct {
	ReferenceID        string
	Amount             int64
	BeneficiaryName    string
	BeneficiaryAccount string
	BeneficiaryBank    string
	Notes              string
	// Optional payout context. DOKU Kirim requires sender identity, beneficiary
	// phone and the beneficiary bank code; other providers ignore these fields.
	BeneficiaryPhone     string
	BeneficiaryFirstName string
	BeneficiaryLastName  string
	CustomerNumber       string
	ChannelCode          string
	SenderFirstName      string
	SenderLastName       string
	SenderPersonalID     string
	SenderPersonalIDType string
	SenderCountryCode    string
	Currency             string
}

// DisbursementQuery carries the context a provider needs to resolve an
// ambiguous payout. DOKU check-status needs the beneficiary account and bank
// code in addition to the partner reference.
type DisbursementQuery struct {
	ReferenceID        string
	BeneficiaryAccount string
	BeneficiaryBank    string
}

const (
	DisbursementStatusCompleted = "completed"
	DisbursementStatusPending   = "pending"
	DisbursementStatusFailed    = "failed"
	DisbursementStatusRefunded  = "refunded"
)

type DisbursementResponse struct {
	Status      string `json:"status"`
	ReferenceID string `json:"reference_id,omitempty"`
}

// MapsProvider defines the interface for an external Maps service (e.g. TomTom, Google Maps)
type MapsProvider interface {
	GetDistanceMatrix(ctx context.Context, originLat, originLng, destLat, destLng float64, useTraffic bool) (distanceKM float64, durationMin float64, originAddr, destAddr string, err error)
	OptimizeWaypoints(ctx context.Context, origin Waypoint, waypoints []Waypoint, dest Waypoint, useTraffic bool) (*OptimizedRouteResult, error)
}

// MapsProviderAdapter is the provider registration boundary. Name and
// Capabilities are used for attribution and capability-safe failover.
type MapsProviderAdapter interface {
	MapsProvider
	Name() string
	Capabilities() []MapsCapability
}

type MapsProviderHealth struct {
	Provider            string           `json:"provider"`
	State               string           `json:"state"`
	Capabilities        []MapsCapability `json:"capabilities"`
	ConsecutiveFailures int              `json:"consecutive_failures"`
	LastLatencyMS       int64            `json:"last_latency_ms,omitempty"`
	LastError           string           `json:"last_error,omitempty"`
	QuotaStatus         string           `json:"quota_status"`
}

type DistanceMatrixResult struct {
	DistanceKM  float64 `json:"distance_km"`
	DurationMin float64 `json:"duration_min"`
	OriginAddr  string  `json:"origin_addr"`
	DestAddr    string  `json:"dest_addr"`
	Provider    string  `json:"provider"`
}

// MapsProviderWithMetadata lets the transport preserve the provider that
// actually answered a request while keeping MapsProvider backwards compatible.
type MapsProviderWithMetadata interface {
	MapsProvider
	GetDistanceMatrixWithMetadata(ctx context.Context, originLat, originLng, destLat, destLng float64, useTraffic bool) (DistanceMatrixResult, error)
	OptimizeWaypointsWithMetadata(ctx context.Context, origin Waypoint, waypoints []Waypoint, dest Waypoint, useTraffic bool) (*OptimizedRouteResult, error)
}

type Waypoint struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

type OptimizedRouteResult struct {
	DistanceKM       float64 `json:"distance_km"`
	DurationMin      float64 `json:"duration_min"`
	OptimizedIndices []int   `json:"optimized_indices"`
	Provider         string  `json:"provider,omitempty"`
}

// Logistics3PLProvider is kept as a compatibility composition for existing
// integrations. New orchestration code should use the capability interfaces
// and ProviderRegistration instead of assuming every provider supports all
// operations.
type Logistics3PLProvider interface {
	TariffProvider
	ShipmentProvider
	TrackingPullProvider
}

type TariffRequest struct {
	OriginCode      string  `json:"origin_code"`
	DestinationCode string  `json:"destination_code"`
	WeightKG        float64 `json:"weight_kg"`
	LengthCM        float64 `json:"length_cm,omitempty"`
	WidthCM         float64 `json:"width_cm,omitempty"`
	HeightCM        float64 `json:"height_cm,omitempty"`
	ItemValueIDR    int64   `json:"item_value_idr,omitempty"`
	Category        string  `json:"category,omitempty"`
	Insurance       bool    `json:"insurance,omitempty"`
	COD             bool    `json:"cod,omitempty"`
	ServiceType     string  `json:"service_type"` // e.g., REG, YES, EZ
}

type TariffResponse struct {
	Provider     string                `json:"provider"`
	Source       string                `json:"source,omitempty"`
	Capabilities []LogisticsCapability `json:"capabilities,omitempty"`
	Services     []TariffServiceOption `json:"services"`
}

type TariffServiceOption struct {
	ServiceCode        string   `json:"service_code"`
	ServiceName        string   `json:"service_name"`
	TariffGross        int64    `json:"tariff_gross"` // Harga kotor dari provider (dalam IDR)
	EstimatedDays      string   `json:"estimated_days,omitempty"`
	ChargeableWeightKG float64  `json:"chargeable_weight_kg,omitempty"`
	Capabilities       []string `json:"capabilities,omitempty"`
	Limitations        []string `json:"limitations,omitempty"`
}

type LogisticsOrderRequest struct {
	IdempotencyKey  string  `json:"idempotency_key,omitempty"`
	FirstMileMode   string  `json:"first_mile_mode,omitempty"`
	ReferenceID     string  `json:"reference_id"`
	SenderName      string  `json:"sender_name"`
	SenderPhone     string  `json:"sender_phone"`
	SenderAddress   string  `json:"sender_address"`
	SenderCity      string  `json:"sender_city"`
	SenderZipCode   string  `json:"sender_zip_code"`
	ReceiverName    string  `json:"receiver_name"`
	ReceiverPhone   string  `json:"receiver_phone"`
	ReceiverAddress string  `json:"receiver_address"`
	ReceiverCity    string  `json:"receiver_city"`
	ReceiverZipCode string  `json:"receiver_zip_code"`
	OriginCode      string  `json:"origin_code"`
	DestinationCode string  `json:"destination_code"`
	WeightKG        float64 `json:"weight_kg"`
	ItemDescription string  `json:"item_description"`
	ItemValue       int64   `json:"item_value"`
	ServiceType     string  `json:"service_type"`
}

type LogisticsOrderResponse struct {
	ReferenceID string `json:"reference_id"`
	AWBNumber   string `json:"awb_number"`
	Provider    string `json:"provider"`
	ServiceType string `json:"service_type"`
	BookingCode string `json:"booking_code"`
	TotalAmount int64  `json:"total_amount"`
}

type TrackingResponse struct {
	AWBNumber    string          `json:"awb_number"`
	Provider     string          `json:"provider"`
	Status       string          `json:"status"` // e.g., MANIFESTED, IN_TRANSIT, DELIVERED
	StatusDetail string          `json:"status_detail"`
	History      []TrackingEvent `json:"history"`
}

type TrackingEvent struct {
	Timestamp string `json:"timestamp"`
	Status    string `json:"status"`
	Location  string `json:"location"`
	Note      string `json:"note"`
}
