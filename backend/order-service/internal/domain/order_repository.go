package domain

import (
	"context"
	"time"
)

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
