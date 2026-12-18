package domain

import (
	"context"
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

type CourierInfo struct {
	ID               string  `json:"id"`
	FullName         string  `json:"full_name"`
	ProfilePhotoURL  string  `json:"profile_photo_url"`
	Initial          string  `json:"initial"`
	VehicleType      string  `json:"vehicle_type"`
	VehiclePlate     string  `json:"vehicle_plate"`
	AvgPartnerRating float64 `json:"avg_partner_rating"`
}

// CourierTripSummary is one past ride reduced to what a fraud rule needs. It is
// deliberately not an Order: a rule that reads whole orders tends to start
// reading addresses and phone numbers it does not need, and a fraud check must
// not become a second copy of the customer record.
//
// All amounts are integer Rupiah and all distances are integer metres, matching
// the rest of the ride money path.
type CourierTripSummary struct {
	OrderID            string
	CustomerID         string
	CourierID          string
	DistanceMetres     int64
	HadPickupIncentive bool
	// BoardingPINLocked records that this trip's boarding PIN reached the attempt
	// ceiling (RH-011), i.e. the PIN was not simply mistyped once.
	BoardingPINLocked bool
	// RouteDeviationAlerted records that a route-deviation alert was raised for
	// this trip by the safety monitor.
	RouteDeviationAlerted bool
	OccurredAt            time.Time
}

type CreateOrderRequest struct {
	EstimateID            string `json:"estimate_id" validate:"required"` // For on-demand, or tariff ID for 3PL
	QuoteInputFingerprint string `json:"quote_input_fingerprint,omitempty"`
	QuoteSnapshotHash     string `json:"quote_snapshot_hash,omitempty"`
	ItemDescription       string `json:"item_description" validate:"required,min=5"`
	// Category barang: document, electronic, food, fragile, dll.
	// Nilai terlarang (gas, chemical, weapon, flammable, explosive) dicegah (TC-LOG-005).
	Category     string `json:"category,omitempty"`
	ItemImageURL string `json:"item_image_url,omitempty"`
	IsScheduled  bool   `json:"is_scheduled"`
	// Logistics fields (optional if using on-demand)
	LogisticsProvider    string  `json:"logistics_provider,omitempty"`
	LogisticsServiceType string  `json:"logistics_service_type,omitempty"`
	LogisticsTariffIDR   int64   `json:"logistics_tariff_idr,omitempty"`
	LogisticsNetCostIDR  int64   `json:"logistics_net_cost_idr,omitempty"`
	PickupAddress        string  `json:"pickup_address,omitempty"`
	PickupCity           string  `json:"pickup_city,omitempty"`
	PickupZipCode        string  `json:"pickup_zip_code,omitempty"`
	PickupLat            float64 `json:"pickup_lat,omitempty"`
	PickupLng            float64 `json:"pickup_lng,omitempty"`
	DropoffAddress       string  `json:"dropoff_address,omitempty"`
	DropoffCity          string  `json:"dropoff_city,omitempty"`
	DropoffZipCode       string  `json:"dropoff_zip_code,omitempty"`
	MarketCode           string  `json:"market_code,omitempty"`
	DropoffLat           float64 `json:"dropoff_lat,omitempty"`
	DropoffLng           float64 `json:"dropoff_lng,omitempty"`
	Length               float64 `json:"length,omitempty"`
	Width                float64 `json:"width,omitempty"`
	Height               float64 `json:"height,omitempty"`
	Weight               float64 `json:"weight,omitempty"`
	ReceiverName         string  `json:"receiver_name,omitempty"`
	ReceiverPhone        string  `json:"receiver_phone,omitempty"`
	// FB-078: kode voucher diskon (opsional) — divalidasi server-side.
	VoucherCode string `json:"voucher_code,omitempty"`

	// F6: memesan ride untuk orang lain.
	//
	// Ketiga field ini hanya dibaca untuk ride; vertikal lain mengabaikannya.
	// Relationship kosong berarti klien lama yang belum mengenal fitur ini, dan
	// diperlakukan sebagai "self" supaya perilaku lama tidak berubah sama sekali.
	PassengerRelationship string `json:"passenger_relationship,omitempty"`
	PassengerName         string `json:"passenger_name,omitempty"`
	PassengerPhone        string `json:"passenger_phone,omitempty"`
	// PassengerConsent adalah pernyataan pemesan bahwa penumpang sudah tahu
	// namanya akan dibagikan ke driver. Tanpa ini, pemesanan untuk orang lain
	// ditolak: penumpang tidak membuka aplikasi, jadi pemesan satu-satunya yang
	// bisa memastikan.
	PassengerConsent bool `json:"passenger_consent,omitempty"`
	// PassengerID opsional: penumpang boleh punya akun, tetapi tidak wajib —
	// justru orang tanpa akun yang paling sering dipesankan.
	PassengerID string `json:"passenger_id,omitempty"`

	// F5: blok tunggu yang dibeli penumpang, dalam menit (10/20/30).
	//
	// Nol berarti tidak membeli kontrak, dan itu default yang benar: menunggu
	// bukan sesuatu yang otomatis dibayar, melainkan jasa yang dipilih penumpang.
	// Nilainya divalidasi dan dihargai ulang di server dari konfigurasi yang
	// berlaku, bukan dari angka yang dikirim klien.
	WaitingBlockMinutes int `json:"waiting_block_minutes,omitempty"`

	// L14 / Pasal 6 huruf g: kebutuhan khusus penumpang saat memesan ride.
	//
	// Divalidasi saat order dibuat dan ditolak bila kodenya tidak dikenal. Menerima
	// kode bebas akan membuat penumpang meminta sesuatu yang tidak bisa dicocokkan
	// oleh kendaraan mana pun, lalu menunggu tanpa batas.
	//
	// Kosong berarti tidak ada kebutuhan khusus. Vertikal lain mengabaikannya.
	RideAccessibilityNeeds []string `json:"ride_accessibility_needs,omitempty"`
}

// ─────────────────────────────────────────────────────────────
// FOOD DELIVERY — Pemesanan Multi-Item (FOOD-BIKE-072)
// Terpisah dari CreateOrderRequest yang 100% parcel-single.
// Harga item TIDAK dikirim client — dihitung ulang server-side
// dari merchant_menu_items (zero-trust, anti price manipulation).
// ─────────────────────────────────────────────────────────────

// FoodOrderItemVariantRequest — satu pilihan varian yang dipilih customer.

// FoodOrderItem — snapshot item saat order (nama & harga beku di waktu order,
// jangan ambil live dari menu supaya tidak berubah kalau merchant update).

// FoodOrderItemVariant — snapshot satu pilihan varian di item order.

// FoodMerchantInfo — data merchant yang dibutuhkan order-service untuk
// validasi & pickup location (diambil dari tabel merchants).

// MenuItemVariant — grup varian sebuah menu item (dengan opsi-opsinya).

// MenuItemVariantOption — satu opsi dalam grup varian (harga delta IDR).

// ── FB-084 REORDER — validasi ulang item order lama sebelum "Pesan Lagi" ──
// ReorderCheckItem: perbandingan snapshot harga saat order vs harga menu
// sekarang + availability. Client pakai ini untuk (a) prefill cart dan
// (b) menampilkan perbedaan harga kalau berubah.

// ReorderCheckResult — hasil validasi ulang satu order food utk reorder.
// TotalOld = total snapshot saat order; TotalNew = total harga saat ini.

// FoodRepository — akses merchant/menu/items untuk order-service.
// (merchant-service terpisah; order-service cuma butuh baca + tulis order items)

// ScheduledFoodOrder — FB-123: order terjadwal yang sudah due untuk aktivasi.
// Ringan (bukan full Order) — hanya field yang dibutuhkan worker.

// FoodBatch — FB-088: dua order food dari merchant sama yang digabung
// jadi satu trip courier (pickup sekali, antar dua titik).

// SubmitRatingRequest adalah request body dari customer untuk memberi rating ke kurir.
// Rating bersifat opsional (1-5 bintang), kurir tidak bisa rating dirinya sendiri.
// Backend wajib memvalidasi: OrderStatus == 'delivered' && CourierRating == nil.
type SubmitRatingRequest struct {
	Rating  float64 `json:"rating" validate:"required,min=1,max=5"`
	Comment string  `json:"comment,omitempty"`
}

// SubmitPassengerRatingRequest adalah request body dari driver untuk menilai
// penumpang pada ride yang sudah selesai (F1).
type SubmitPassengerRatingRequest struct {
	Score   int      `json:"score"`
	Comment string   `json:"comment,omitempty"`
	Tags    []string `json:"tags,omitempty"`
}

type BulkOrderDestination struct {
	EstimateID      string `json:"estimate_id" validate:"required"`
	ItemDescription string `json:"item_description" validate:"required,min=5"`
	ItemImageURL    string `json:"item_image_url,omitempty"`
}

type CreateBulkOrderRequest struct {
	Destinations []BulkOrderDestination `json:"destinations" validate:"required,min=2,max=5"`
	IsScheduled  bool                   `json:"is_scheduled"`
}

// OrderService and its focused sub-interfaces live in order_service_contracts.go.

type OrderRepository interface {
	Create(ctx context.Context, order *Order) error
	GetByID(ctx context.Context, id string) (*Order, error)
	GetByOrderNumber(ctx context.Context, orderNumber string) (*Order, error)
	GetByAWB(ctx context.Context, awb string) (*Order, error)
	GetByBatchID(ctx context.Context, batchID string) ([]*Order, error)
	ListByUserID(ctx context.Context, userID string, filter map[string]interface{}) ([]*Order, error)
	UpdateStatus(ctx context.Context, id string, status OrderStatus) error
	// UpdateLegsStatus — FB-121: tandai leg aktif order sbg final (delivered/cancelled).
	UpdateLegsStatus(ctx context.Context, orderID string, status OrderStatus) error
	// GetCourierIDByUserID — AUDIT-FIX m5: courier_profiles.id milik user.
	GetCourierIDByUserID(ctx context.Context, userID string) (string, error)
	// UpdateOrderAWB menyimpan nomor AWB dan tracking URL ke order setelah AWB berhasil dibuat.
	UpdateOrderAWB(ctx context.Context, orderID, awbNumber, trackingURL string) error
	UpdateDimensions(ctx context.Context, id string, length, width, height, weight float64) error
	CancelExpiredOrders(ctx context.Context, timeout time.Duration) (int64, error)
	AssignCourier(ctx context.Context, orderID string, courierID string) error
	GetCourierInfo(ctx context.Context, courierID string) (*CourierInfo, error)
	GetActiveCourierOrder(ctx context.Context, courierID string) (string, error)
	// ListRecentTripsByCourier returns the ride orders a courier worked since
	// `since`, oldest-last, reduced to the fields a fraud rule needs. It exists
	// so RH-016 can judge a driver's recent pattern without loading whole
	// orders: the caller only needs distance, the counterpart customer and
	// whether a subsidy was paid on each past trip.
	ListRecentTripsByCourier(ctx context.Context, courierID string, since time.Time, limit int) ([]CourierTripSummary, error)
	GetPendingAssignmentOrders(ctx context.Context, threshold time.Duration) ([]*Order, error)
	SetDispatchExpiry(ctx context.Context, orderID string, expiry time.Time) error
	ListMeetingPoints(ctx context.Context, lat, lng float64, radiusKM float64) ([]MeetingPoint, error)
	CreateMeetingPoint(ctx context.Context, mp *MeetingPoint) error
	UpdateMeetingPoint(ctx context.Context, mp *MeetingPoint) error
	DeleteMeetingPoint(ctx context.Context, id string) error
	GetMeetingPointAnalytics(ctx context.Context) ([]MeetingPointAnalytics, error)
	SaveScan(ctx context.Context, scan *PackageScan) error
	GetScansForOrder(ctx context.Context, orderID string) ([]*PackageScan, error)
	CreateConsolidationBag(ctx context.Context, bag *ConsolidationBag) error
	GetConsolidationBag(ctx context.Context, bagNumber string) (*ConsolidationBag, error)
	UpdateConsolidationBagStatus(ctx context.Context, bagNumber string, status string) error
	GetLatestScanForOrder(ctx context.Context, orderID string) (*PackageScan, error)
	GetScansByBagNumber(ctx context.Context, bagNumber string) ([]*PackageScan, error)
	// SaveOrderRating menyimpan rating (1-5) dan comment ke tabel orders.
	// Juga menaikkan avg_rating kurir di tabel courier_profiles secara atomik.
	SaveOrderRating(ctx context.Context, orderID string, courierID string, rating float64, comment string) error
	// SaveMerchantRating menyimpan rating makanan ke merchant_ratings (FOOD-BIKE-059/060).
	SaveMerchantRating(ctx context.Context, orderID string, merchantID string, ratedBy string, rating float64, comment string) error
	// SavePassengerRating menyimpan penilaian driver terhadap penumpang (F1).
	// Satu baris per arah per order via UNIQUE (order_id, driver_id).
	SavePassengerRating(ctx context.Context, orderID string, driverID string, customerID string, score int, comment string, tags []string) error
	// GetPassengerRatingSummary menghitung agregat penilaian penumpang oleh driver.
	GetPassengerRatingSummary(ctx context.Context, customerID string) (RideRatingSummary, error)
	// GetDeliveredUnratedOrders mengambil order dengan status delivered, belum di-rating
	// (courier_rating IS NULL), reminder_count < maxReminder, dan last_rating_reminder_at
	// lebih dari 12 jam yang lalu (atau NULL). Dipakai oleh worker notifikasi.
	GetDeliveredUnratedOrders(ctx context.Context, customerID string, maxReminder int, reminderIntervalHours int) ([]*Order, error)
	// IncrementRatingReminderCount menaikkan reminder_count dan update last_rating_reminder_at.
	IncrementRatingReminderCount(ctx context.Context, orderID string) error

	// Logistics Extensions
	GetLogisticsProviderConfig(ctx context.Context, provider string) (discountPct float64, markupPct float64, err error)
	GetUserSenderName(ctx context.Context, userID string) (string, error)

	// FOOD-BIKE-066: Ghost Detection — driver accept tapi tidak bergerak.
	// GetGhostedAcceptedOrders mengembalikan order status 'accepted' yang
	// tidak ada progress (updated_at lama) — kandidat soft_ghosting.
	GetGhostedAcceptedOrders(ctx context.Context, timeout time.Duration) ([]*Order, error)
	// ReleaseGhostedOrder melepas driver dari order: courier_id → NULL,
	// status → searching (order bisa diambil driver lain), dispatch_expiry direset.
	ReleaseGhostedOrder(ctx context.Context, orderID string) error
}

type MeetingPoint struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Latitude  float64   `json:"latitude"`
	Longitude float64   `json:"longitude"`
	Category  string    `json:"category"` // hub, fuel_station, convenience_store
	Address   string    `json:"address"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type MeetingPointAnalytics struct {
	MeetingPointID string  `json:"meeting_point_id"`
	Name           string  `json:"name"`
	Latitude       float64 `json:"latitude"`
	Longitude      float64 `json:"longitude"`
	Category       string  `json:"category"`
	Address        string  `json:"address"`
	IsActive       bool    `json:"is_active"`
	UsageCount     int     `json:"usage_count"`
	AvgWaitTimeMin float64 `json:"avg_wait_time_min"`
}

type OrderEventRepository interface {
	SaveEvent(ctx context.Context, event OrderEvent) error
	// NextEventVersion returns the next monotonic version for the given order.
	// Used by the server to stamp event ordering before publishing (CORE-2026-007).
	NextEventVersion(ctx context.Context, orderID string) (uint64, error)
	ListEventsByUserID(ctx context.Context, userID string, since time.Time) ([]OrderEvent, error)
	ListEventsByOrderID(ctx context.Context, orderID string) ([]OrderEvent, error)
}

type OrderEvent struct {
	ID        string      `json:"id"`
	OrderID   string      `json:"order_id"`
	UserID    string      `json:"user_id"`
	Status    OrderStatus `json:"status"`
	Message   string      `json:"message,omitempty"`
	CreatedAt time.Time   `json:"created_at"`
	// Version is a monotonically increasing sequence number per order, set
	// server-side. Clients use it to discard out-of-order/duplicate events
	// (CORE-2026-007).
	Version uint64 `json:"version"`
	// CorrelationID links related events across services for tracing
	// (CORE-2026-007).
	CorrelationID string `json:"correlation_id,omitempty"`
}

type MeetingPointService interface {
	SuggestMeetingPoint(ctx context.Context, pickupLat, pickupLng, dropoffLat, dropoffLng float64) ([]map[string]interface{}, error)
	CreateMeetingPoint(ctx context.Context, mp *MeetingPoint) error
	UpdateMeetingPoint(ctx context.Context, mp *MeetingPoint) error
	DeleteMeetingPoint(ctx context.Context, id string) error
	GetAnalytics(ctx context.Context) ([]MeetingPointAnalytics, error)
}

type PackageScan struct {
	ID        string `json:"id"`
	OrderID   string `json:"order_id"`
	ScanType  string `json:"scan_type"`
	ScannedBy string `json:"scanned_by"`
	// IdempotencyKey is supplied by the transport layer and is never exposed
	// as part of the public scan representation.
	IdempotencyKey string  `json:"-"`
	ScannedByRole  string  `json:"-"`
	Latitude       float64 `json:"latitude"`
	Longitude      float64 `json:"longitude"`
	WarehouseID    *string `json:"warehouse_id,omitempty"`
	PhotoURL       *string `json:"photo_url,omitempty"`
	BagNumber      *string `json:"bag_number,omitempty"`
	// HandoffToken binds this scan to a one-time verification token for
	// cross-courier / cross-app handoff proof (FOOD-2026-010 contactless PoD).
	HandoffToken string `json:"handoff_token,omitempty"`
	// ContactlessProof: for pickup/self-pickup, non-signature PoD (photo/pin/qr).
	ContactlessProof *ProofScanEvidence `json:"contactless_proof,omitempty"`
	RecordedAt       time.Time          `json:"recorded_at"`
}

// ProofScanEvidence holds optional proof fields supplied alongside a scan.
type ProofScanEvidence struct {
	ScanType  string  `json:"scan_type,omitempty"` // delivery | pickup
	Signature *string `json:"signature,omitempty"`
	PhotoURL  *string `json:"photo_url,omitempty"`
	PIN       *string `json:"pin,omitempty"`
}

type ConsolidationBag struct {
	ID                     string    `json:"id"`
	BagNumber              string    `json:"bag_number"`
	VehiclePlate           *string   `json:"vehicle_plate,omitempty"`
	FlightNumber           *string   `json:"flight_number,omitempty"`
	OriginWarehouseID      *string   `json:"origin_warehouse_id,omitempty"`
	DestinationWarehouseID *string   `json:"destination_warehouse_id,omitempty"`
	Status                 string    `json:"status"` // 'sealed', 'opened'
	CreatedBy              string    `json:"created_by"`
	CreatedAt              time.Time `json:"created_at"`
	UpdatedAt              time.Time `json:"updated_at"`
}
