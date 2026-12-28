package domain

import (
	"time"
)

type OrderStatus string

const (
	StatusPendingPayment OrderStatus = "pending_payment"
	// FOOD-BIKE-020: status food delivery — disisipkan antara pending_payment dan searching.
	StatusPendingMerchant OrderStatus = "pending_merchant"
	// FB-123: order food terjadwal — dibayar, tapi "ditahan" dan belum masuk
	// radar merchant. Diaktivasi worker scheduled_order_worker → pending_merchant
	// mendekati scheduled_at. Bisa di-cancel customer (refund 100%).
	StatusScheduled           OrderStatus = "scheduled"
	StatusPreparing           OrderStatus = "preparing"
	StatusPending             OrderStatus = "pending"
	StatusPendingAssignment   OrderStatus = "pending_assignment"
	StatusReadyForPickup      OrderStatus = "ready_for_pickup"
	StatusSearching           OrderStatus = "searching"
	StatusAssigned            OrderStatus = "assigned"
	StatusAccepted            OrderStatus = "accepted"
	StatusPickupArrived       OrderStatus = "pickup_arrived"
	StatusPickingUp           OrderStatus = "picking_up"
	StatusPickedUp            OrderStatus = "picked_up"
	StatusInboundOrigin       OrderStatus = "inbound_origin"
	StatusOutboundOrigin      OrderStatus = "outbound_origin"
	StatusInboundDestination  OrderStatus = "inbound_destination"
	StatusOutboundDestination OrderStatus = "outbound_destination"
	StatusDelivering          OrderStatus = "delivering"
	StatusDelivered           OrderStatus = "delivered"
	StatusFailedDelivery      OrderStatus = "failed_delivery"
	StatusReturnToSender      OrderStatus = "return_to_sender"
	StatusCancelled           OrderStatus = "cancelled"
	StatusNoCourierFound      OrderStatus = "no_courier_found"

	// Ride-hailing lifecycle. These states belong only to orders whose canonical
	// service category is ride_hailing; package verticals never use them.
	StatusDriverArrived       OrderStatus = "driver_arrived"
	StatusOnTrip              OrderStatus = "on_trip"
	StatusCompleted           OrderStatus = "completed"
	StatusCancelledByCustomer OrderStatus = "cancelled_by_customer"
	StatusCancelledByDriver   OrderStatus = "cancelled_by_driver"
	StatusCancelledNoDriver   OrderStatus = "cancelled_no_driver"
)

type Order struct {
	ID              string      `json:"id"`
	OrderNumber     string      `json:"order_number"`
	CustomerID      string      `json:"customer_id"`
	Model           string      `json:"model"`
	Status          OrderStatus `json:"status"`
	PickupAddress   string      `json:"pickup_address"`
	PickupCity      string      `json:"pickup_city,omitempty"`
	PickupZipCode   string      `json:"pickup_zip_code,omitempty"`
	PickupLat       float64     `json:"pickup_lat"`
	PickupLng       float64     `json:"pickup_lng"`
	DropoffAddress  string      `json:"dropoff_address"`
	DropoffCity     string      `json:"dropoff_city,omitempty"`
	DropoffZipCode  string      `json:"dropoff_zip_code,omitempty"`
	DropoffLat      float64     `json:"dropoff_lat"`
	DropoffLng      float64     `json:"dropoff_lng"`
	Length          float64     `json:"length,omitempty"`
	Width           float64     `json:"width,omitempty"`
	Height          float64     `json:"height,omitempty"`
	Weight          float64     `json:"weight,omitempty"`
	ItemDescription string      `json:"item_description,omitempty"`
	ItemCategory    string      `json:"item_category,omitempty" db:"-"`
	ItemImageURL    string      `json:"item_image_url,omitempty"`
	// FB-121: catatan keseluruhan order (ditulis customer saat checkout).
	OrderNotes               string  `json:"order_notes,omitempty"`
	DistanceKM               float64 `json:"distance_km"`
	IncludedDistanceKM       float64 `json:"included_distance_km"`
	Currency                 string  `json:"currency" db:"currency_code"`
	CurrencyMinorUnit        int     `json:"currency_minor_unit" db:"currency_minor_unit"`
	BasePriceMinor           int64   `json:"base_price_minor" db:"base_price_minor"`
	DistanceFeeMinor         int64   `json:"distance_fee_minor" db:"distance_fee_minor"`
	VolumetricSurchargeMinor int64   `json:"volumetric_surcharge_minor" db:"volumetric_surcharge_minor"`
	DynamicPriceMinor        int64   `json:"dynamic_price_minor" db:"dynamic_price_minor"`
	DiscountMinor            int64   `json:"discount_minor" db:"discount_minor"`
	InsurancePremiumMinor    int64   `json:"insurance_premium_minor" db:"insurance_premium_minor"`
	PlatformFeeMinor         int64   `json:"platform_fee_minor" db:"platform_fee_minor"`
	PromoSubsidyMinor        int64   `json:"promo_subsidy_minor" db:"promo_subsidy_minor"`
	TotalPriceMinor          int64   `json:"total_price_minor" db:"total_price_minor"`
	DPPMinor                 int64   `json:"dpp_minor,omitempty" db:"dpp_minor"`
	PPNMinor                 int64   `json:"ppn_minor,omitempty" db:"ppn_minor"`
	DistanceFeeIDR           int64   `json:"distance_fee_idr"`
	// FB-123: order food terjadwal — scheduled_at kapan order mulai diproses
	// merchant (aktivasi → pending_merchant). NULL = pesan langsung.
	// IsScheduled = turunan dari scheduled_at (computed saat scan).
	ScheduledAt            *time.Time `json:"scheduled_at,omitempty"`
	IsScheduled            bool       `json:"is_scheduled"`
	BasePriceIDR           int64      `json:"base_price_idr"`
	VolumetricWeightKG     float64    `json:"volumetric_weight_kg"`
	VolumetricSurchargeIDR int64      `json:"volumetric_surcharge_idr"`
	DynamicPriceIDR        int64      `json:"dynamic_price_idr"`
	SurgeFeeIDR            int64      `json:"surge_fee_idr"`
	DiscountIDR            int64      `json:"discount_idr"`
	PromoCode              string     `json:"promo_code,omitempty"`
	PromoSponsor           string     `json:"promo_sponsor,omitempty"`
	SurgeMultiplier        float64    `json:"surge_multiplier"`
	WeatherMultiplier      float64    `json:"weather_multiplier"`
	TrafficMultiplier      float64    `json:"traffic_multiplier"`
	PricingSnapshot        string     `json:"pricing_snapshot,omitempty"`
	TotalPriceIDR          int64      `json:"total_price_idr"`
	TaxRuleCode            string     `json:"tax_rule_code,omitempty"`
	TaxRuleVersion         string     `json:"tax_rule_version,omitempty" db:"tax_rule_version"`
	TaxJurisdiction        string     `json:"tax_jurisdiction,omitempty" db:"tax_jurisdiction"`
	PPNRateEffectivePct    float64    `json:"ppn_rate_effective_pct,omitempty"`
	PPNRateStatutoryPct    float64    `json:"ppn_rate_statutory_pct,omitempty"`
	DPPIDR                 int64      `json:"dpp_idr,omitempty"`
	PPNIDR                 int64      `json:"ppn_idr,omitempty"`
	TaxInvoiceRequired     bool       `json:"tax_invoice_required,omitempty"`
	TaxInvoiceStatus       string     `json:"tax_invoice_status,omitempty"`
	PlatformFeeIDR         int64      `json:"platform_fee_idr"`
	PlatformFeePct         float64    `json:"platform_fee_pct"`
	PromoSubsidyIDR        int64      `json:"promo_subsidy_idr"`
	MembershipSubsidyIDR   int64      `json:"membership_subsidy_idr,omitempty" db:"-"`
	HandoverToken          string     `json:"handover_token"`
	// RH-011 boarding PIN: plaintext only populated at booking create time
	// (returned to the customer once) or on the customer detail path at
	// driver_arrived (decrypted from BoardingPINEncrypted by the handler
	// through ResolveBoardingPINExposure); only the HMAC hash is persisted for
	// the gate.
	BoardingPIN          string       `json:"boarding_pin,omitempty"`
	BoardingPINHash      string       `json:"-"`
	BoardingPINEncrypted []byte       `json:"-"`
	QRCodeURL            string       `json:"qr_code_url,omitempty"`
	CancellationReason   string       `json:"cancellation_reason,omitempty"`
	DispatchExpiry       *time.Time   `json:"dispatch_expiry,omitempty"`
	BatchID              *string      `json:"batch_id,omitempty"`
	SequenceNo           *int         `json:"sequence_no,omitempty"`
	CourierID            *string      `json:"courier_id,omitempty"` // Added for S2-OS-01
	LogisticsProvider    string       `json:"logistics_provider,omitempty"`
	LogisticsServiceType string       `json:"logistics_service_type,omitempty"`
	LogisticsTariffIDR   int64        `json:"logistics_tariff_idr,omitempty"`
	LogisticsNetCostIDR  int64        `json:"logistics_net_cost_idr,omitempty"`
	AWB                  string       `json:"awb_number,omitempty"`
	TrackingURL          string       `json:"tracking_url,omitempty"`
	ReceiverName         string       `json:"receiver_name,omitempty"`
	ReceiverPhone        string       `json:"receiver_phone,omitempty"`
	RoutingCode          string       `json:"routing_code,omitempty"`
	Courier              *CourierInfo `json:"courier,omitempty"`                 // Added for Courier Profile
	CourierRating        *float64     `json:"courier_rating,omitempty"`          // Rating 1-5 diberikan customer setelah delivered
	RatingComment        *string      `json:"rating_comment,omitempty"`          // Komentar opsional
	RatingReminderCount  int          `json:"rating_reminder_count,omitempty"`   // Sudah berapa kali diingatkan
	LastRatingReminderAt *time.Time   `json:"last_rating_reminder_at,omitempty"` // Kapan terakhir diingatkan
	// Food delivery (FOOD-BIKE-006): service_sub_type + merchant fields
	ServiceSubType  string                   `json:"service_sub_type,omitempty" db:"service_sub_type"`
	ServiceCode     string                   `json:"service_code,omitempty" db:"service_code"`
	ServiceCategory CanonicalServiceCategory `json:"service_category,omitempty" db:"service_category"`
	ContractVersion string                   `json:"contract_version" db:"contract_version"`

	// F5: kontrak tunggu yang dibeli penumpang di muka.
	//
	// Yang disimpan adalah APA YANG DISEPAKATI saat pembelian, bukan hasil
	// hitungan saat dibaca: nominal dibekukan supaya perubahan tarif tidak
	// mengubah tagihan yang sudah dibayar, dan struk dapat menjelaskan angkanya
	// berbulan-bulan kemudian.
	//
	// WaitingBlockMinutes = 0 berarti tidak ada kontrak. Nilai nol itu disengaja:
	// default berarti "tidak berjanji", bukan janji terpendek.
	WaitingBlockMinutes      int                  `json:"waiting_block_minutes,omitempty" db:"waiting_block_minutes"`
	WaitingPrepaidIDR        int64                `json:"waiting_prepaid_idr,omitempty" db:"waiting_prepaid_idr"`
	WaitingPolicyVersion     int64                `json:"waiting_policy_version,omitempty" db:"waiting_policy_version"`
	WaitingContractStartedAt *time.Time           `json:"waiting_contract_started_at,omitempty" db:"waiting_contract_started_at"`
	WaitingContractEndsAt    *time.Time           `json:"waiting_contract_ends_at,omitempty" db:"waiting_contract_ends_at"`
	WaitingCancelledAt       *time.Time           `json:"waiting_cancelled_at,omitempty" db:"waiting_cancelled_at"`
	WaitingForfeitedIDR      int64                `json:"waiting_forfeited_idr,omitempty" db:"waiting_forfeited_idr"`
	WaitingRefundedIDR       int64                `json:"waiting_refunded_idr,omitempty" db:"waiting_refunded_idr"`
	QuoteID                  string               `json:"quote_id,omitempty" db:"quote_id"`
	StateVersion             int64                `json:"state_version" db:"state_version"`
	CorrelationID            string               `json:"correlation_id,omitempty" db:"correlation_id"`
	PaymentStatus            string               `json:"payment_status,omitempty" db:"payment_status"`
	ActorOwnership           OrderActorOwnership  `json:"actor_ownership" db:"-"`
	ServiceMetadata          OrderServiceMetadata `json:"service_metadata" db:"-"`
	// RideAccessibilityNeeds menyatakan kebutuhan khusus penumpang (L14, Pasal 6
	// huruf g): ruang kursi roda, kursi anak, hewan pendamping, dukungan komunikasi.
	// Divalidasi terhadap katalog tertutup saat order dibuat, lalu disimpan di
	// metadata ride supaya kendaraan bisa dicocokkan dengan kebutuhan ini.
	//
	// Kosong berarti "tidak ada kebutuhan khusus", bukan "data tidak dikirim" —
	// keduanya dibedakan oleh ada tidaknya blok ride pada metadata.
	RideAccessibilityNeeds []string `json:"ride_accessibility_needs,omitempty" db:"-"`
	MerchantID             *string  `json:"merchant_id,omitempty" db:"merchant_id"`
	// BranchID is derived server-side from the selected merchant menu items.
	// It scopes food orders to one operational outlet without trusting a client
	// supplied branch identifier.
	BranchID           *string    `json:"branch_id,omitempty" db:"branch_id"`
	MerchantName       *string    `json:"merchant_name,omitempty" db:"merchant_name"` // LEFT JOIN merchants (FOOD-BIKE-060)
	MerchantAcceptedAt *time.Time `json:"merchant_accepted_at,omitempty" db:"merchant_accepted_at"`
	// AssignedAt is when a driver was assigned this order. RH-017 measures the
	// ride cancellation free window from driver acceptance, not from order
	// creation, so the rule needs this timestamp to be readable rather than
	// recomputed from the status history.
	AssignedAt *time.Time `json:"assigned_at,omitempty" db:"assigned_at"`
	// DriverArrivedAt is when the driver marked arrival at the pickup point.
	// RH-017 starts the passenger no-show wait clock here rather than at
	// acceptance, so a driver stuck in traffic does not consume the passenger's
	// patience. NULL means arrival was never marked, which the rule treats as a
	// data defect rather than as an expired timer.
	DriverArrivedAt      *time.Time `json:"driver_arrived_at,omitempty" db:"driver_arrived_at"`
	PrepTimeMinutes      *int       `json:"prep_time_minutes,omitempty" db:"prep_time_minutes"`
	FoodReadyAt          *time.Time `json:"food_ready_at,omitempty" db:"food_ready_at"`
	FoodETAPredictedAt   *time.Time `json:"food_eta_predicted_at,omitempty" db:"food_eta_predicted_at"`
	FoodETAActualReadyAt *time.Time `json:"food_eta_actual_ready_at,omitempty" db:"food_eta_actual_ready_at"`
	PickedUpAt           *time.Time `json:"picked_up_at,omitempty" db:"picked_up_at"`
	DeliveredAt          *time.Time `json:"delivered_at,omitempty" db:"delivered_at"`
	// FB-089: contactless delivery — antar tanpa kontak fisik, POD tetap wajib.
	Contactless bool `json:"contactless,omitempty" db:"contactless"`

	// FOOD-2026-016: checkout options — cutlery, delivery note, gift mode, privacy.
	Cutlery         string `json:"cutlery,omitempty" db:"cutlery"`
	DeliveryNote    string `json:"delivery_note,omitempty" db:"delivery_note"`
	GiftMode        bool   `json:"gift_mode,omitempty" db:"gift_mode"`
	ReceiverPrivacy string `json:"receiver_privacy,omitempty" db:"receiver_privacy"`
	// FOOD-2026-020: optional server-managed shared food cart.
	GroupOrderID string `json:"group_order_id,omitempty" db:"group_order_id"`

	TambalBanReport *TambalBanReport `json:"tambal_ban_report,omitempty"` // Laporan Tambal Ban
	TowingReport    *TowingReport    `json:"towing_report,omitempty"`     // Laporan Towing
	CreatedAt       time.Time        `json:"created_at"`
	UpdatedAt       time.Time        `json:"updated_at"`
}
