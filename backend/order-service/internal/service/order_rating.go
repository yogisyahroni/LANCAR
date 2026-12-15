package service

import (
	"context"
	"fmt"
	"tembus/order-service/internal/domain"

	"github.com/google/uuid"
)

// Auto-generated split of orderServiceImpl methods (god-file refactor).
func (s *orderServiceImpl) SubmitRating(ctx context.Context, customerID string, orderID string, req domain.SubmitRatingRequest) error {
	order, err := s.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return domain.ErrNotFound
	}

	// Security: pastikan order milik customer yang sedang login
	if order.CustomerID != customerID {
		return domain.ErrForbidden
	}

	// Validasi status: hanya order yang sudah delivered yang bisa di-rating
	if order.Status != domain.StatusDelivered {
		return fmt.Errorf("rating hanya bisa diberikan untuk order yang sudah terkirim (status: %s)", order.Status)
	}

	// Idempotency: cegah double rating
	if order.CourierRating != nil {
		return domain.ErrConflict
	}

	// Validasi range rating
	if req.Rating < 1.0 || req.Rating > 5.0 {
		return fmt.Errorf("rating harus antara 1 sampai 5 bintang")
	}

	courierID := ""
	if order.CourierID != nil {
		courierID = *order.CourierID
	}
	if courierID == "" {
		return fmt.Errorf("order tidak memiliki data kurir")
	}

	// Simpan rating ke DB, update avg_rating kurir secara atomik
	return s.orderRepo.SaveOrderRating(ctx, orderID, courierID, req.Rating, req.Comment)
}

// SubmitPassengerRating mencatat penilaian driver terhadap penumpang (F1).
//
// Endpoint hanya untuk ride: order parcel/food tidak punya penumpang yang bisa
// dinilai, dan membiarkannya lewat akan mencampur reputasi antar vertikal.
// Penugasan driver dibandingkan langsung dengan order.CourierID karena kolom
// itu diisi dari order_legs.courier_id yang berisi users.id, sama dengan
// identitas driver di JWT (bukan courier_profiles.id).
func (s *orderServiceImpl) SubmitPassengerRating(ctx context.Context, driverUserID string, orderID string, req domain.SubmitPassengerRatingRequest) error {
	order, err := s.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return domain.ErrNotFound
	}
	if !domain.IsRideOrder(order) {
		return domain.ErrNotFound
	}

	// Otorisasi sebelum status: driver yang tidak ditugaskan tidak boleh tahu
	// apakah order sudah selesai atau belum.
	if order.CourierID == nil || *order.CourierID != driverUserID {
		return domain.ErrForbidden
	}

	tags := make([]domain.RidePassengerRatingTag, 0, len(req.Tags))
	for _, tag := range req.Tags {
		tags = append(tags, domain.RidePassengerRatingTag(tag))
	}

	rating, err := domain.ValidateRideRating(domain.RideRatingInput{
		Direction: domain.RideRatingDirection{
			Rater:   domain.RideRaterDriver,
			Ratee:   domain.RideRaterCustomer,
			OrderID: order.ID,
			RaterID: driverUserID,
			RateeID: order.CustomerID,
		},
		Rating:         float64(req.Score),
		Comment:        req.Comment,
		Tags:           tags,
		OrderCompleted: order.Status == domain.StatusCompleted,
	})
	if err != nil {
		return err
	}

	storedTags := make([]string, 0, len(rating.Tags))
	for _, tag := range rating.Tags {
		storedTags = append(storedTags, string(tag))
	}

	return s.orderRepo.SavePassengerRating(ctx, order.ID, driverUserID, order.CustomerID, int(rating.Rating), rating.Comment, storedTags)
}

func (s *orderServiceImpl) SubmitMerchantRating(ctx context.Context, customerID string, orderID string, req domain.SubmitRatingRequest) error {
	order, err := s.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return domain.ErrNotFound
	}

	// Security: pastikan order milik customer yang sedang login
	if order.CustomerID != customerID {
		return domain.ErrForbidden
	}

	// Validasi status: hanya order delivered yang bisa di-rating
	if order.Status != domain.StatusDelivered {
		return fmt.Errorf("rating hanya bisa diberikan untuk order yang sudah terkirim (status: %s)", order.Status)
	}

	// Validasi range rating
	if req.Rating < 1.0 || req.Rating > 5.0 {
		return fmt.Errorf("rating harus antara 1 sampai 5 bintang")
	}

	// Order food harus punya merchant
	if order.MerchantID == nil || *order.MerchantID == "" {
		return fmt.Errorf("order tidak memiliki data merchant")
	}

	return s.orderRepo.SaveMerchantRating(ctx, orderID, *order.MerchantID, customerID, req.Rating, req.Comment)
}

func (s *orderServiceImpl) GetOrdersNeedingRatingReminder(ctx context.Context, customerID string) ([]*domain.Order, error) {
	const maxReminder = 4
	const reminderIntervalHours = 12
	return s.orderRepo.GetDeliveredUnratedOrders(ctx, customerID, maxReminder, reminderIntervalHours)
}

func (s *orderServiceImpl) GetCourierPerformanceStats(ctx context.Context, courierID string) (*domain.CourierPerformanceStats, error) {
	uuidID, err := uuid.Parse(courierID)
	if err != nil {
		return nil, err
	}
	return s.relayRepo.GetCourierPerformanceStats(ctx, uuidID)
}
