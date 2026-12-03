package service

import (
	"context"
	"github.com/google/uuid"
	"log"
	"tembus/order-service/internal/domain"
)

func (s *orderServiceImpl) CreateFoodOrder(ctx context.Context, userID string, req domain.CreateFoodOrderRequest) (*domain.Order, error) {
	return (&foodOrderService{core: s}).CreateFoodOrder(ctx, userID, req)
}

func (s *orderServiceImpl) AcceptByMerchant(ctx context.Context, orderID string, merchantID string) error {
	return (&foodOrderService{core: s}).AcceptByMerchant(ctx, orderID, merchantID)
}

func (s *orderServiceImpl) RejectByMerchant(ctx context.Context, orderID string, merchantID string, reason string) error {
	return (&foodOrderService{core: s}).RejectByMerchant(ctx, orderID, merchantID, reason)
}

func (s *orderServiceImpl) ProcessFoodPrepTransitions(ctx context.Context) error {
	return (&foodOrderService{core: s}).ProcessFoodPrepTransitions(ctx)
}

func (s *orderServiceImpl) ProcessScheduledOrderActivation(ctx context.Context) error {
	return (&foodOrderService{core: s}).ProcessScheduledOrderActivation(ctx)
}

func (s *orderServiceImpl) PairFoodBatches(ctx context.Context) error {
	return (&foodOrderService{core: s}).PairFoodBatches(ctx)
}

func (s *orderServiceImpl) triggerRefundOnCancel(ctx context.Context, orderID string, reason string, originalStatus domain.OrderStatus, chargeFeeTo string) {
	s.releaseFoodInventoryIfUnpicked(ctx, orderID, originalStatus)
	if s.refundSvc == nil {
		return
	}
	oid, errParse := uuid.Parse(orderID)
	if errParse != nil {
		log.Printf("[OrderService] triggerRefundOnCancel: invalid order id %s", orderID)
		return
	}
	if _, errRefund := s.refundSvc.CalculateAndTriggerRefund(ctx, oid, reason, domain.RefundOptions{OriginalStatus: originalStatus, ChargeCancellationFeeTo: chargeFeeTo}); errRefund != nil {
		log.Printf("[OrderService] triggerRefundOnCancel: gagal refund order %s: %v", orderID, errRefund)
	}
	// FB-083: refund tip juga (kalau ada) — fire-and-forget
	if s.tipSvc != nil {
		if errTip := s.tipSvc.RefundTipByOrder(ctx, oid); errTip != nil {
			log.Printf("[OrderService] triggerRefundOnCancel: gagal refund tip order %s: %v", orderID, errTip)
		}
	}
	// FB-084: notif push customer — order batal karena kesalahan merchant
	// (reject / timeout respon). Fire-and-forget.
	if s.pushSvc != nil {
		if errPush := s.pushSvc.NotifyCustomerOrderCancelled(ctx, orderID, reason); errPush != nil {
			log.Printf("[OrderService] triggerRefundOnCancel: gagal push notif customer order %s: %v", orderID, errPush)
		}
	}
}

func (s *orderServiceImpl) releaseFoodInventoryIfUnpicked(ctx context.Context, orderID string, previousStatus domain.OrderStatus) {
	if s.foodRepo == nil || previousStatus == domain.StatusPickedUp || previousStatus == domain.StatusDelivering ||
		previousStatus == domain.StatusDelivered || previousStatus == domain.StatusFailedDelivery || previousStatus == domain.StatusReturnToSender {
		return
	}
	repo, ok := s.foodRepo.(domain.FoodInventoryRepository)
	if !ok {
		return
	}
	if err := repo.ReleaseFoodInventory(ctx, orderID); err != nil {
		log.Printf("[OrderService] release food inventory failed for order %s: %v", orderID, err)
	}
}
