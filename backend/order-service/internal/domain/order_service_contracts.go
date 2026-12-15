package domain

import (
	"context"
	"time"
)

// OrderService is the composed facade the HTTP layer and workers depend on.
// The methods are grouped by responsibility below so the contract stays
// readable; the composite still has exactly the same method set, so handlers,
// workers and test doubles keep working unchanged.
type OrderService interface {
	OrderCoreService
	OrderCourierService
	OrderFoodServiceContract
	OrderWarehouseService
	OrderServiceWiring
}

// OrderCoreService covers the generic life cycle of any vertical: create,
// read, list, status transition and order events.
type OrderCoreService interface {
	CreateOrder(ctx context.Context, userID string, req CreateOrderRequest) (*Order, error)
	CreateInternalAggregatorOrder(ctx context.Context, userID string, req CreateOrderRequest) (*Order, error)
	CreateBulkOrder(ctx context.Context, userID string, req CreateBulkOrderRequest) ([]*Order, string, error)
	GetOrder(ctx context.Context, orderID string) (*Order, error)
	ListOrders(ctx context.Context, userID string, filter map[string]interface{}) ([]*Order, error)
	UpdateStatus(ctx context.Context, orderID string, status OrderStatus) error
	// GetCourierIDByUserID — AUDIT-FIX m5: cari courier_profiles.id milik
	// user (JWT) — dipakai handler untuk validasi kepemilikan order sebelum
	// kurir mengubah status (sebelumnya kurir mana pun bisa ubah order mana
	// pun, termasuk cancel order yang tidak di-assign ke dia).
	GetCourierIDByUserID(ctx context.Context, userID string) (string, error)
	UpdateDimensions(ctx context.Context, orderID string, length, width, height, weight *float64) error
	ListEvents(ctx context.Context, userID string, since time.Time) ([]OrderEvent, error)
}

// OrderCourierService covers dispatch, matching and courier-facing behaviour.
type OrderCourierService interface {
	AcceptOrder(ctx context.Context, orderID string, courierID string) error
	FindAndAssignCourier(ctx context.Context, orderID string) error
	StartMatching(ctx context.Context, orderID string) error
	RetryMatching(ctx context.Context, orderID string) error
	// SubmitRating menerima penilaian 1-5 bintang dari customer terhadap kurir.
	// Validasi: order harus berstatus delivered, dan belum pernah di-rating.
	SubmitRating(ctx context.Context, customerID string, orderID string, req SubmitRatingRequest) error
	// SubmitPassengerRating menerima penilaian driver terhadap penumpang pada
	// ride yang sudah completed (F1). Satu penilaian per driver per order.
	SubmitPassengerRating(ctx context.Context, driverUserID string, orderID string, req SubmitPassengerRatingRequest) error
	GetCourierPerformanceStats(ctx context.Context, courierID string) (*CourierPerformanceStats, error)
}

// OrderFoodServiceContract covers the food vertical: multi-item orders,
// merchant acceptance, prep transitions, substitution and ratings.
type OrderFoodServiceContract interface {
	// CreateFoodOrder membuat order food multi-item (FOOD-BIKE-073).
	// Validasi harga 100% server-side dari merchant_menu_items —
	// client hanya kirim menu_item_id + quantity.
	CreateFoodOrder(ctx context.Context, userID string, req CreateFoodOrderRequest) (*Order, error)
	// FOOD-BIKE-055: browse merchant food terdekat + menu.
	ListFoodMerchants(ctx context.Context, lat, lng float64, search, halal string) ([]FoodMerchantInfo, error)
	GetFoodMerchantDetail(ctx context.Context, merchantID string) (*FoodMerchantInfo, error)
	// FB-084 REORDER: validasi ulang item order food lama (harga + availability)
	// sebelum customer klik "Pesan Lagi". Return snapshot vs harga sekarang.
	CheckReorder(ctx context.Context, orderID string) (*ReorderCheckResult, error)
	// SubmitMerchantRating menilai makanan dari merchant (FOOD-BIKE-059/060),
	// terpisah dari rating driver. Validasi sama: order milik customer & delivered.
	SubmitMerchantRating(ctx context.Context, customerID string, orderID string, req SubmitRatingRequest) error
	// ── FOOD-BIKE-070: Favorite Merchants (C3) ──
	// AddFavoriteMerchant: customer bookmark merchant untuk quick access.
	AddFavoriteMerchant(ctx context.Context, customerID, merchantID string) error
	// RemoveFavoriteMerchant: customer hapus bookmark.
	RemoveFavoriteMerchant(ctx context.Context, customerID, merchantID string) error
	// ListFavoriteMerchants: customer lihat daftar favorite merchant + detail dasar.
	ListFavoriteMerchants(ctx context.Context, customerID string) ([]FoodMerchantInfo, error)
	// CheckIsFavoriteMerchant: cek apakah merchant sudah di-favorite customer.
	CheckIsFavoriteMerchant(ctx context.Context, customerID, merchantID string) (bool, error)
	// ── FOOD-BIKE-021: accept/reject order oleh merchant ──
	// AcceptByMerchant: pending_merchant → preparing (merchant terima).
	// Validasi kepemilikan merchant via foodRepo.GetFoodOrderForMerchant.
	AcceptByMerchant(ctx context.Context, orderID string, merchantID string) error
	// RejectByMerchant: pending_merchant → cancelled dengan reason (merchant tolak).
	RejectByMerchant(ctx context.Context, orderID string, merchantID string, reason string) error
	// ProcessFoodPrepTransitions dipanggil food_prep_worker (FOOD-BIKE-022):
	// 1) preparing yang food_ready_at-5m sudah lewat → searching (mulai matching);
	// 2) pending_merchant yang melewati timeout 3 menit → auto-cancel.
	ProcessFoodPrepTransitions(ctx context.Context) error
	// ProcessScheduledOrderActivation dipanggil scheduled_order_worker (FB-123):
	// order status 'scheduled' yang sudah due → re-validasi merchant →
	// pending_merchant + NotifyMerchantNewOrder, atau auto-cancel + refund 100%.
	ProcessScheduledOrderActivation(ctx context.Context) error
	// PairFoodBatches dipanggil food_batch_worker (FB-088): pasangkan 2 order
	// food `searching` dari merchant sama + dropoff berdekatan → 1 trip courier.
	// GATE SLA: timebox ≤ 2 menit; tanpa pasangan → order jalan solo.
	PairFoodBatches(ctx context.Context) error
	// FOOD-2026-007: item unavailable + substitution flow
	// ReportFoodItemUnavailable — merchant laporkan item tidak tersedia
	// saat sedang mempersiapkan order (status preparing/searching).
	ReportFoodItemUnavailable(ctx context.Context, merchantID, orderID string, req ReportFoodItemUnavailableRequest) error
	// ProposeFoodSubstitution — merchant usulkan pengganti item unavailable.
	ProposeFoodSubstitution(ctx context.Context, merchantID, orderID string, req ProposeFoodSubstitutionRequest) (*FoodSubstitutionProposal, error)
	// GetPendingSubstitutionProposals — customer lihat proposal pending.
	GetPendingSubstitutionProposals(ctx context.Context, customerID, orderID string) ([]*FoodSubstitutionProposal, error)
	// DecideFoodSubstitution — customer approve/reject proposal substitution.
	DecideFoodSubstitution(ctx context.Context, customerID, proposalID string, req SubstitutionDecisionRequest) error
	// GetOrdersNeedingRatingReminder mengambil order delivered milik customer yang
	// belum di-rating, reminder_count < 4, dan sudah 12 jam sejak terakhir diingatkan.
	GetOrdersNeedingRatingReminder(ctx context.Context, customerID string) ([]*Order, error)
}

// OrderWarehouseService covers parcel scanning and consolidation bags.
type OrderWarehouseService interface {
	ScanPackage(ctx context.Context, scannedBy string, scan *PackageScan) error
	GetPackageScans(ctx context.Context, orderID string) ([]*PackageScan, error)
	CreateConsolidationBag(ctx context.Context, createdBy string, bag *ConsolidationBag) error
	OpenConsolidationBag(ctx context.Context, unbaggedBy string, bagNumber string) error
	GetConsolidationBag(ctx context.Context, bagNumber string) (*ConsolidationBag, []*PackageScan, error)
	AutoDetectScanType(ctx context.Context, orderID string, warehouseID string) (string, error)
}

// OrderServiceWiring is the late-bound dependency injection surface used by
// the bootstrap wiring.
type OrderServiceWiring interface {
	SetRefundService(rs RefundService)
	SetServiceReportService(s ServiceReportService)
	// SetFoodRepository inject food repository untuk CreateFoodOrder (FOOD-BIKE-073)
	SetFoodRepository(fr FoodRepository)
	// SetAvailabilityRepository injects capability and availability state for
	// dispatch eligibility checks.
	SetAvailabilityRepository(ar AvailabilityRepository)
	// SetMapsRepository injects the route provider used for non-authoritative
	// dispatch ETA prediction.
	SetMapsRepository(mr MapsRepository)
	// SetRiskService injects the central fraud/risk decision boundary used by
	// transactional checkpoints such as order creation and dispatch acceptance.
	SetRiskService(rs RiskService)
	// SetVoucherService inject voucher service untuk apply voucher (FB-078)
	SetVoucherService(vs VoucherService)
	// SetTipService inject tip service untuk refund tip saat order batal (FB-083)
	SetTipService(ts TipService)
	// SetPushService inject push service untuk notif customer saat merchant
	// reject / timeout (FB-084)
	SetPushService(ps PushService)
	// SetMerchantSettlementService inject settlement service untuk order food
	// yang delivered tanpa payment link (FOOD-BIKE-067).
	SetMerchantSettlementService(mss MerchantSettlementService)
	// SetDriverIncentiveServices inject points + penalty service untuk
	// anti-ghosting & tutup poin (FOOD-BIKE-068).
	SetDriverIncentiveServices(pts DriverPointsService, pen DriverPenaltyService)
	// SetRideDispatchService injects the ride offer snapshot service (RH-005).
	SetRideDispatchService(svc RideDispatchService)
	// SetInsuranceService injects the insurance service that creates passenger
	// insurance for ride orders (RH-015).
	SetInsuranceService(svc InsuranceService)
}
