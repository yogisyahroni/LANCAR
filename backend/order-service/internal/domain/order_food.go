package domain

import (
	"context"
	"time"
)

// Auto-generated split of domain/order.go (god-file refactor).

type FoodOrderItemRequest struct {
	MenuID   string `json:"menu_item_id" validate:"required"`
	Quantity int    `json:"quantity" validate:"required,min=1,max=99"`
	Notes    string `json:"notes,omitempty"`
	// FB-108: pilihan varian (opsional). Harga delta dihitung server-side
	// dari menu_item_variant_options — client TIDAK kirim harga.
	Variants []FoodOrderItemVariantRequest `json:"variants,omitempty"`
	// PARITY-2026-008: preferensi substitusi untuk vertical grocery. Wajib
	// diisi (true/false) pada order grocery; nil ditolak server.
	AllowSubstitute *bool `json:"allow_substitute,omitempty"`
}

type FoodOrderItemVariantRequest struct {
	VariantID string `json:"variant_id" validate:"required"`
	OptionID  string `json:"option_id" validate:"required"`
}

// FOOD-2026-010: Customer Pickup/self-pickup — delivery method constants.
const (
	DeliveryMethodDelivery = "delivery"
	DeliveryMethodPickup   = "pickup"
)

type CreateFoodOrderRequest struct {
	// FOOD-2026-010: Customer Pickup/self-pickup — "pickup" = self-pickup (tanpa courier).
	// Default "delivery" untuk backward kompatibel.
	DeliveryMethod    string                 `json:"delivery_method,omitempty" validate:"omitempty,oneof=delivery pickup"`
	MerchantID        string                 `json:"merchant_id" validate:"required"`
	Items             []FoodOrderItemRequest `json:"items" validate:"required,min=1,dive"`
	DropoffAddress    string                 `json:"dropoff_address" validate:"required"`
	DropoffCity       string                 `json:"dropoff_city,omitempty"`
	DropoffZipCode    string                 `json:"dropoff_zip_code,omitempty"`
	Market            string                 `json:"market,omitempty"`
	Currency          string                 `json:"currency,omitempty"`
	CurrencyMinorUnit int                    `json:"currency_minor_unit,omitempty"`
	DropoffLat        float64                `json:"dropoff_lat" validate:"required"`
	DropoffLng        float64                `json:"dropoff_lng" validate:"required"`
	ReceiverName      string                 `json:"receiver_name,omitempty"`
	ReceiverPhone     string                 `json:"receiver_phone,omitempty"`
	IsScheduled       bool                   `json:"is_scheduled"`
	// FB-123: waktu mulai diproses (aktivasi → pending_merchant). Wajib diisi
	// kalau IsScheduled. Same-day only, minimal now+30 menit, dalam jam
	// operasional merchant.
	ScheduledAt *time.Time `json:"scheduled_at,omitempty"`

	// FB-121: catatan keseluruhan order (mis. "pisahin sambal semua").
	OrderNotes string `json:"order_notes,omitempty"`

	// FB-089: antar tanpa kontak fisik (foto lokasi dropoff, POD tetap wajib).
	Contactless bool `json:"contactless,omitempty"`

	// FOOD-2026-016: cutlery preference — "yes", "no", "default".
	// "no" = merchant tidak masukkan percuturan; dilabel di order.
	Cutlery string `json:"cutlery,omitempty" validate:"omitempty,oneof=yes no default"`

	// FOOD-2026-016: catatan khusus untuk kurir (bawa ke lantai, tetangi pintu, dll).
	DeliveryNote string `json:"delivery_note,omitempty"`

	// FOOD-2026-016: gift mode — sembunyikan ringkasan harga & slip dari penerima.
	GiftMode bool `json:"gift_mode,omitempty"`

	// FOOD-2026-016: privacy — "standard", "contactless", "doorstep".
	// Bagaimana kurir menyerahkan pesanan (untuk kontak minim).
	ReceiverPrivacy string `json:"receiver_privacy,omitempty" validate:"omitempty,oneof=standard contactless doorstep"`
	// FOOD-2026-020: checkout from a server-managed shared cart.
	GroupOrderID string `json:"group_order_id,omitempty"`

	// FB-078: kode voucher diskon (opsional). Divalidasi + dihitung server-side.
	VoucherCode           string `json:"voucher_code,omitempty"`
	QuoteID               string `json:"quote_id,omitempty"`
	QuoteInputFingerprint string `json:"quote_input_fingerprint,omitempty"`
}

type FoodQuoteItem struct {
	MenuItemID string                 `json:"menu_item_id"`
	ItemName   string                 `json:"item_name"`
	UnitPrice  int64                  `json:"unit_price_idr"`
	Quantity   int                    `json:"quantity"`
	Subtotal   int64                  `json:"subtotal_idr"`
	Variants   []FoodOrderItemVariant `json:"variants,omitempty"`
}

type FoodQuoteResponse struct {
	QuoteID           string          `json:"quote_id"`
	InputFingerprint  string          `json:"input_fingerprint"`
	SnapshotHash      string          `json:"snapshot_hash"`
	MerchantID        string          `json:"merchant_id"`
	Currency          string          `json:"currency"`
	CurrencyMinorUnit int             `json:"currency_minor_unit"`
	Items             []FoodQuoteItem `json:"items"`
	SubtotalIDR       int64           `json:"subtotal_idr"`
	MinOrderIDR       int64           `json:"min_order_idr,omitempty"`
	DeliveryFeeIDR    int64           `json:"delivery_fee_idr"`
	PlatformFeeIDR    int64           `json:"platform_fee_idr"`
	TaxIDR            int64           `json:"tax_idr"`
	DiscountIDR       int64           `json:"discount_idr"`
	// MerchantPromoDiscountIDR is funded by the merchant and is snapshotted
	// with the quote so settlement does not depend on a later promo edit.
	MerchantPromoDiscountIDR int64   `json:"merchant_promo_discount_idr,omitempty"`
	MembershipSubsidyIDR     int64   `json:"membership_subsidy_idr,omitempty"`
	TotalPriceIDR            int64   `json:"total_price_idr"`
	TotalPriceMinor          int64   `json:"total_price_minor"`
	DistanceKM               float64 `json:"distance_km"`
	DynamicPriceIDR          int64   `json:"dynamic_price_idr,omitempty"`
	SurgeFeeIDR              int64   `json:"surge_fee_idr,omitempty"`
	SurgeMultiplier          float64 `json:"surge_multiplier,omitempty"`
	ETAMinutes               int     `json:"eta_minutes"`
	ETASource                string  `json:"eta_source"`
	// ETA components are explicit so unavailable provider signals are not
	// silently folded into a fabricated client-side number.
	PrepMinutes                    int               `json:"prep_minutes"`
	PickupTravelMinutes            int               `json:"pickup_travel_minutes"`
	TrafficMinutes                 *int              `json:"traffic_minutes"`
	BatchingMinutes                *int              `json:"batching_minutes"`
	SupplyStatus                   string            `json:"supply_status"`
	Confidence                     string            `json:"confidence"`
	PricingRuleVersion             string            `json:"pricing_rule_version"`
	Market                         string            `json:"market,omitempty"`
	ExperimentID                   string            `json:"experiment_id,omitempty"`
	ExperimentVariant              string            `json:"experiment_variant,omitempty"`
	ExperimentAssignmentKey        string            `json:"experiment_assignment_key,omitempty"`
	ExperimentPricingRuleVersion   string            `json:"experiment_pricing_rule_version,omitempty"`
	ExperimentQuoteWindowExpiresAt *time.Time        `json:"experiment_quote_window_expires_at,omitempty"`
	PricingBreakdown               *PricingBreakdown `json:"pricing_breakdown,omitempty"`
	ExpiresAt                      time.Time         `json:"expires_at"`
}

type FoodOrderItem struct {
	ID         string `json:"id"`
	OrderID    string `json:"order_id"`
	MenuItemID string `json:"menu_item_id"`
	ItemName   string `json:"item_name"`
	ItemPrice  int64  `json:"item_price"`
	Quantity   int    `json:"quantity"`
	Notes      string `json:"notes,omitempty"`
	Subtotal   int64  `json:"subtotal"`
	// FB-108: snapshot pilihan varian (nama + price_delta beku saat order).
	Variants []FoodOrderItemVariant `json:"variants,omitempty"`
}

type FoodOrderItemVariant struct {
	VariantID   string `json:"variant_id"`
	OptionID    string `json:"option_id"`
	VariantName string `json:"variant_name"`
	OptionName  string `json:"option_name"`
	PriceDelta  int64  `json:"price_delta"`
}

type FoodMerchantInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// PARITY-2026-008: catalog vertical — food (default) atau grocery.
	Vertical             string     `json:"vertical"`
	Address              string     `json:"address"`
	IsOpen               bool       `json:"is_open"`
	AutoAcceptOrders     bool       `json:"auto_accept_orders"`
	OperatingState       string     `json:"operating_state"`
	OperatingStateReason *string    `json:"operating_state_reason,omitempty"`
	OperatingStateUntil  *time.Time `json:"operating_state_until,omitempty"`
	OperatingTimezone    string     `json:"operating_timezone"`
	VerificationStatus   string     `json:"verification_status"`
	// MERCH-2026-008: policy overlay blocks new checkout/discovery while
	// active orders remain on the canonical fulfillment state machine.
	EnforcementActive           bool    `json:"enforcement_active"`
	Lat                         float64 `json:"lat"`
	Lng                         float64 `json:"lng"`
	JamBuka                     *string `json:"jam_buka,omitempty"`
	JamTutup                    *string `json:"jam_tutup,omitempty"`
	LastOrderMinutesBeforeClose int     `json:"last_order_minutes_before_close"`
	// FB-107: pause sementara — merchant tidak terima order baru selama
	// PausedUntil > NOW(). NULL = tidak pause.
	PausedUntil *time.Time `json:"paused_until,omitempty"`
	// FOOD-2026-011: busy accepts orders but adds prep time until expiry.
	BusyUntil            *time.Time `json:"busy_until,omitempty"`
	BusyExtraPrepMinutes int        `json:"busy_extra_prep_minutes"`
	// FB-109: minimum subtotal order (IDR). 0 = tanpa minimum.
	MinOrderIDR int64 `json:"min_order_idr"`
	// FOOD-BIKE-055: metrik browse merchant
	DistanceKM          *float64   `json:"distance_km,omitempty"`
	AvgRating           *float64   `json:"avg_rating,omitempty"`
	RatingCount         int        `json:"rating_count"`
	PopularityCount     int        `json:"popularity_count,omitempty"`
	IsFavorite          bool       `json:"is_favorite"`
	LastOrderedAt       *time.Time `json:"last_ordered_at,omitempty"`
	IsSponsored         bool       `json:"is_sponsored"`
	AdLabel             string     `json:"ad_label,omitempty"`
	SponsoredCampaignID string     `json:"sponsored_campaign_id,omitempty"`
	// SourceType is an explicit provenance contract for discovery consumers.
	// It is never used as an organic ranking signal.
	SourceType      string `json:"source_type"`
	AdDeliveryToken string `json:"ad_delivery_token,omitempty"`
	// ADR 003 (2026-08-10): status halal merchant untuk label + filter
	// customer — halal_certified | non_halal | unknown.
	HalalStatus string `json:"halal_status"`
	// MERCH-2026-009: public profile media owned by the merchant app and
	// consumed by the customer merchant detail page.
	BannerURL string             `json:"banner_url,omitempty"`
	LogoURL   string             `json:"logo_url,omitempty"`
	MenuItems []FoodMenuItemInfo `json:"menu_items,omitempty"`
}

const (
	OperatingStateOpen       = "open"
	OperatingStateClosed     = "closed"
	OperatingStateBusy       = "busy"
	OperatingStatePaused     = "paused"
	OperatingStateTempClosed = "temp_closed"
	OperatingStateHoliday    = "holiday"
)

type FoodMenuItemInfo struct {
	ID                string     `json:"id"`
	MerchantID        string     `json:"merchant_id"`
	BranchID          string     `json:"branch_id,omitempty"`
	Name              string     `json:"name"`
	Price             int64      `json:"price"`
	IsAvailable       bool       `json:"is_available"`
	Status            string     `json:"status,omitempty"`
	ScheduleAvailable *bool      `json:"schedule_available,omitempty"`
	PrepTimeMinutes   int        `json:"prep_time_minutes"`
	StockQuantity     *int       `json:"stock_quantity,omitempty"`
	DailySalesLimit   *int       `json:"daily_sales_limit,omitempty"`
	DailySalesCount   int        `json:"daily_sales_count"`
	SalesResetAt      *time.Time `json:"sales_limit_reset_at,omitempty"`
	EnforcementActive bool       `json:"enforcement_active"`
	// FOOD-BIKE-055/056: field UI tambahan
	Kategori  *string  `json:"kategori,omitempty"`
	Foto      *string  `json:"foto,omitempty"`
	Deskripsi *string  `json:"deskripsi,omitempty"`
	Images    []string `json:"images,omitempty"`
	// FB-108: grup varian menu (Ukuran, Level Pedas, Tambahan, ...).
	// Kosong [] = item single-variant (perilaku lama).
	Variants []MenuItemVariant `json:"variants,omitempty"`
	// PARITY-2026-008: atribut fulfillment grocery. NULL untuk item food.
	TemperatureClass string     `json:"temperature_class,omitempty"`
	ExpiresAt        *time.Time `json:"expires_at,omitempty"`
	WeightGrams      *int       `json:"weight_grams,omitempty"`
	// AllowSubstitute menandai merchant mengizinkan item ini diganti varian
	// terdekat bila stok habis.
	AllowSubstitute bool `json:"allow_substitute"`
}

// Temperature classes enforced for grocery items.
const (
	TemperatureAmbient = "ambient"
	TemperatureChilled = "chilled"
	TemperatureFrozen  = "frozen"
)

type MenuItemVariant struct {
	ID         string                  `json:"id"`
	MenuID     string                  `json:"menu_item_id"`
	Nama       string                  `json:"nama"`
	Kind       string                  `json:"kind,omitempty"`
	Status     string                  `json:"status,omitempty"`
	IsRequired bool                    `json:"is_required"`
	MinSelect  int                     `json:"min_select"`
	MaxSelect  int                     `json:"max_select"`
	Options    []MenuItemVariantOption `json:"options"`
}

type MenuItemVariantOption struct {
	ID         string `json:"id"`
	VariantID  string `json:"variant_id"`
	Nama       string `json:"nama"`
	PriceDelta int64  `json:"price_delta"`
	IsDefault  bool   `json:"is_default"`
}

type ReorderCheckItem struct {
	MenuItemID   string                 `json:"menu_item_id"`
	ItemName     string                 `json:"item_name"`
	Quantity     int                    `json:"quantity"`
	Notes        string                 `json:"notes,omitempty"`
	Variants     []FoodOrderItemVariant `json:"variants,omitempty"`
	OldPrice     int64                  `json:"old_price"`
	NewPrice     int64                  `json:"new_price"`
	Available    bool                   `json:"available"`
	PriceChanged bool                   `json:"price_changed"`
}

type ReorderCheckResult struct {
	OrderID      string             `json:"order_id"`
	MerchantID   string             `json:"merchant_id"`
	MerchantName string             `json:"merchant_name"`
	MerchantOpen bool               `json:"merchant_open"`
	Items        []ReorderCheckItem `json:"items"`
	TotalOld     int64              `json:"total_old"`
	TotalNew     int64              `json:"total_new"`
	HasChanges   bool               `json:"has_changes"`
}

// ── FOOD-2026-007: Item unavailable + substitution flow ──────────

// FoodItemUnavailable melaporkan item tidak tersedia di tengah proses.
type FoodItemUnavailable struct {
	ID         string    `json:"id"`
	OrderID    string    `json:"order_id"`
	MenuItemID string    `json:"menu_item_id"`
	Quantity   int       `json:"quantity"`
	Reason     string    `json:"reason"`
	ReportedBy string    `json:"reported_by_role"`
	ReportedAt time.Time `json:"reported_at"`
	Resolved   bool      `json:"resolved"`
}

// FoodSubstitutionProposal: merchant propose ganti item unavailable.
type FoodSubstitutionProposal struct {
	ID                  string     `json:"id"`
	OrderID             string     `json:"order_id"`
	OriginalItemID      string     `json:"original_menu_item_id"`
	OriginalItemName    string     `json:"original_item_name"`
	OriginalPrice       int64      `json:"original_price_idr"`
	ReplacementItemID   string     `json:"replacement_menu_item_id"`
	ReplacementItemName string     `json:"replacement_item_name"`
	ReplacementPrice    int64      `json:"replacement_price_idr"`
	PriceDifferenceIDR  int64      `json:"price_difference_idr"`
	Reason              string     `json:"reason,omitempty"`
	ProposedBy          string     `json:"proposed_by_role"`
	ProposedAt          time.Time  `json:"proposed_at"`
	CustomerDecision    string     `json:"customer_decision"`
	CustomerDecidedAt   *time.Time `json:"customer_decided_at,omitempty"`
}

// FoodSubstitutionAtomicRepository is implemented by the production
// repository so an approved decision updates the proposal and the order item
// subtotal in one database transaction.
type FoodSubstitutionAtomicRepository interface {
	ResolveFoodSubstitutionAndApply(ctx context.Context, proposalID, decision string, orderID, originalItemID string, replacementPrice int64) error
}

type ReportFoodItemUnavailableRequest struct {
	MenuItemID string `json:"menu_item_id" validate:"required"`
	Quantity   int    `json:"quantity" validate:"required,min=1"`
	Reason     string `json:"reason" validate:"required,min=1,max=200"`
}

type ProposeFoodSubstitutionRequest struct {
	OriginalMenuItemID    string `json:"original_menu_item_id" validate:"required"`
	ReplacementMenuItemID string `json:"replacement_menu_item_id" validate:"required"`
	Reason                string `json:"reason,omitempty"`
}

type SubstitutionDecisionRequest struct {
	Decision string `json:"decision" validate:"required,oneof=approved rejected"`
}

type FoodRepository interface {
	GetFoodMerchant(ctx context.Context, merchantID string) (*FoodMerchantInfo, error)
	GetFoodMenuItems(ctx context.Context, menuIDs []string) ([]FoodMenuItemInfo, error)
	// GetMenuItemVariants — FB-108: ambil grup varian + opsi untuk menu IDs.
	// Map key = menu_item_id. Item tanpa varian tidak ada di map.
	GetMenuItemVariants(ctx context.Context, menuIDs []string) (map[string][]MenuItemVariant, error)
	CreateFoodOrderWithItems(ctx context.Context, order *Order, items []FoodOrderItem) error
	// GetFoodOrderItems — snapshot item food sebuah order (harga beku saat order,
	// dipakai refund partial per item FB-080).
	GetFoodOrderItems(ctx context.Context, orderID string) ([]FoodOrderItem, error)
	// ── FOOD-BIKE-021/022: transisi status food delivery ──
	// GetFoodOrderForMerchant mengambil order food milik merchant tertentu
	// (validasi ownership sebelum accept/reject).
	GetFoodOrderForMerchant(ctx context.Context, orderID, merchantID string) (*Order, error)
	// AcceptFoodOrder: pending_merchant → preparing, set merchant_accepted_at +
	// food_ready_at = NOW() + prep_time_minutes.
	AcceptFoodOrder(ctx context.Context, orderID string, prepMinutes int) error
	// RejectFoodOrder: pending_merchant → cancelled, set cancellation_reason +
	// cancelled_at (dipanggil merchant menolak ATAU timeout auto-cancel worker).
	RejectFoodOrder(ctx context.Context, orderID, reason string) error
	// GetPreparingFoodOrders: order food berstatus preparing yang siap transisi
	// ke searching (matching driver dimulai 5 menit sebelum food_ready_at).
	GetPreparingFoodOrders(ctx context.Context) ([]*Order, error)
	// GetPendingMerchantFoodOrders: order food pending_merchant yang belum direspon
	// merchant melebihi timeout (FOOD-BIKE-022: 3 menit) → auto-cancel.
	GetPendingMerchantFoodOrders(ctx context.Context, timeout time.Duration) ([]*Order, error)
	// FOOD-BIKE-055: browse merchant terdekat (is_open + approved) + menu
	ListFoodMerchants(ctx context.Context, lat, lng float64, search, halal string, limit int) ([]FoodMerchantInfo, error)
	GetFoodMerchantMenu(ctx context.Context, merchantID string) ([]FoodMenuItemInfo, error)
	// ── FOOD-BIKE-070: Favorite Merchants (C3) ──
	// AddFavoriteMerchant: customer bookmark merchant.
	AddFavoriteMerchant(ctx context.Context, customerID, merchantID string) error
	// RemoveFavoriteMerchant: customer hapus bookmark.
	RemoveFavoriteMerchant(ctx context.Context, customerID, merchantID string) error
	// ListFavoriteMerchants: customer lihat daftar favorite merchant + detail dasar.
	ListFavoriteMerchants(ctx context.Context, customerID string) ([]FoodMerchantInfo, error)
	// CheckIsFavoriteMerchant: cek apakah merchant sudah di-favorite customer.
	CheckIsFavoriteMerchant(ctx context.Context, customerID, merchantID string) (bool, error)
	// ── FB-088: batching driver food ──
	// GetSearchingFoodOrdersForBatch: order food `searching` tanpa batch_id
	// yang siap dipairing (sudah searching ≤ 2 menit, service food_delivery).
	GetSearchingFoodOrdersForBatch(ctx context.Context) ([]*Order, error)
	// FindBatchCandidate: pasangan untuk order tertentu — merchant sama,
	// dropoff ≤ maxRadiusKM, bukan customer yang sama, total max 2 order.
	FindBatchCandidate(ctx context.Context, orderID string, maxRadiusKM float64) (*Order, float64, error)
	// CreateFoodBatch: buat baris food_batches (status forming) + set batch_id
	// kedua order dalam SATU transaksi.
	CreateFoodBatch(ctx context.Context, batch *FoodBatch, orderAID, orderBID string) error
	// GetFoodBatchByOrderID: batch tempat order berada (untuk earnings/audit).
	GetFoodBatchByOrderID(ctx context.Context, orderID string) (*FoodBatch, error)
	// UpdateFoodBatchCourier: status forming/assigned → set courier_id saat
	// courier accept (dipanggil AcceptOrder untuk order batch food).
	UpdateFoodBatchCourier(ctx context.Context, batchID, courierID string) error
	// GetScheduledFoodOrdersDue — FB-123: order status 'scheduled' yang
	// scheduled_at ≤ NOW() + prep_time_minutes + buffer 5 menit → saatnya
	// diaktifkan ke pending_merchant atau auto-cancel (merchant tidak valid).
	GetScheduledFoodOrdersDue(ctx context.Context) ([]ScheduledFoodOrder, error)
	// CancelScheduledFoodOrder — FB-123: auto-cancel order terjadwal saat
	// aktivasi gagal (merchant tidak valid / lewat jam tutup). Guard status.
	CancelScheduledFoodOrder(ctx context.Context, orderID, reason string) error
	// ActivateScheduledFoodOrder — FB-123: transisi scheduled → pending_merchant
	// saat aktivasi (merchant re-validated OK). Guard status.
	ActivateScheduledFoodOrder(ctx context.Context, orderID string) error
	// FOOD-2026-007: item unavailable + substitution
	ReportFoodItemUnavailable(ctx context.Context, req FoodItemUnavailable) error
	CreateFoodSubstitutionProposal(ctx context.Context, req FoodSubstitutionProposal) (*FoodSubstitutionProposal, error)
	GetPendingSubstitutionProposals(ctx context.Context, orderID string) ([]*FoodSubstitutionProposal, error)
	GetSubstitutionProposalByID(ctx context.Context, proposalID string) (*FoodSubstitutionProposal, error)
	ResolveFoodSubstitution(ctx context.Context, proposalID string, decision string) error
	UpdateFoodOrderItemPrice(ctx context.Context, orderID, menuItemID string, newPrice int64) error
}

type FoodQuoteService interface {
	QuoteFood(ctx context.Context, userID string, req CreateFoodOrderRequest) (*FoodQuoteResponse, error)
}

// FoodDiscoveryOptions is the server-owned browse contract. Sort modes only
// change discovery ordering; sponsored placement remains a separate labelled
// signal and never becomes an organic ranking input.
type FoodDiscoveryOptions struct {
	Search     string
	Halal      string
	Cuisine    string
	Sort       string
	Limit      int
	Offset     int
	CustomerID string
}

const (
	FoodDiscoverySortDistance  = "distance"
	FoodDiscoverySortRating    = "rating"
	FoodDiscoverySortPopular   = "popular"
	FoodDiscoverySortRecent    = "recent"
	FoodDiscoverySortFavorites = "favorites"
)

func IsFoodDiscoverySort(value string) bool {
	switch value {
	case FoodDiscoverySortDistance, FoodDiscoverySortRating, FoodDiscoverySortPopular, FoodDiscoverySortRecent, FoodDiscoverySortFavorites:
		return true
	default:
		return false
	}
}

// FoodDiscoveryRepository is optional for backwards-compatible test doubles
// and older callers. The production repository implements the richer browse
// contract while the legacy FoodRepository method remains available.
type FoodDiscoveryRepository interface {
	ListFoodMerchantsWithOptions(ctx context.Context, lat, lng float64, options FoodDiscoveryOptions) ([]FoodMerchantInfo, error)
}

// FoodMerchantPreviewRepository enriches discovery rows with the small,
// server-owned menu preview needed by compact customer surfaces. It is
// additive so older test doubles and non-Postgres implementations remain
// valid while production can read the canonical merchant catalog in one
// batch query.
type FoodMerchantPreviewRepository interface {
	AttachFoodMerchantMenuPreview(ctx context.Context, merchants []FoodMerchantInfo) error
}

// FoodDiscoveryService is an additive browse contract. Keeping it separate
// avoids breaking existing service test doubles while enabling the richer
// server-ranked discovery query for production implementations.
type FoodDiscoveryService interface {
	ListFoodMerchantsWithOptions(ctx context.Context, userID string, lat, lng float64, options FoodDiscoveryOptions) ([]FoodMerchantInfo, error)
}

type FoodInventoryRepository interface {
	ReleaseFoodInventory(ctx context.Context, orderID string) error
}

type ScheduledFoodOrder struct {
	OrderID         string
	CustomerID      string
	OrderNumber     string
	MerchantID      string
	ScheduledAt     time.Time
	PrepTimeMinutes int
}

type FoodBatch struct {
	ID               string
	MerchantID       string
	CourierID        *string
	Status           string // forming | assigned | in_progress | completed | cancelled
	OrderAID         string
	OrderBID         *string
	DropoffDistanceM int
	MaxETAMinutes    int
	CreatedAt        time.Time
	CompletedAt      *time.Time
	UpdatedAt        time.Time
}
