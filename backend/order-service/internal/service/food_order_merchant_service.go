package service

import (
	"context"
	"fmt"
	"log"
	"tembus/order-service/internal/domain"
	"time"
)

func (f *foodOrderService) AcceptByMerchant(ctx context.Context, orderID string, merchantID string) error {
	s := f.core

	if s.foodRepo == nil {
		return fmt.Errorf("food repository not wired")
	}
	o, err := s.foodRepo.GetFoodOrderForMerchant(ctx, orderID, merchantID)
	if err != nil {
		return err
	}
	if o.Status != domain.StatusPendingMerchant {
		return fmt.Errorf("order %s tidak dalam status pending_merchant (status: %s)", orderID, o.Status)
	}
	prep := 15
	if o.PrepTimeMinutes != nil && *o.PrepTimeMinutes > 0 {
		prep = *o.PrepTimeMinutes
	}
	transactional := false
	if transitionRepo, ok := s.foodRepo.(domain.OrderTransitionRepository); ok {
		result, transitionErr := transitionRepo.TransitionOrder(ctx, domain.OrderTransitionRequest{
			OrderID:            orderID,
			ActorID:            merchantID,
			Actor:              domain.OrderActorMerchant,
			TargetStatus:       domain.StatusPreparing,
			IdempotencyKey:     "merchant-accept:" + orderID + ":" + merchantID,
			EventMessage:       "Merchant menerima pesanan — makanan disiapkan",
			PreparationMinutes: prep,
		})
		if transitionErr != nil {
			return transitionErr
		}
		if result.Replayed {
			return nil
		}
		transactional = true
	} else if err := s.foodRepo.AcceptFoodOrder(ctx, orderID, prep); err != nil {
		return err
	}
	if transactional {
		if s.eventBus != nil {
			_ = s.eventBus.Publish(ctx, "order.updates", domain.OrderEvent{OrderID: orderID, UserID: o.CustomerID, Status: domain.StatusPreparing, Message: "Merchant menerima pesanan — makanan disiapkan", CreatedAt: time.Now().UTC()})
		}
	} else {
		s.publishOrderEvent(ctx, orderID, domain.StatusPreparing, "Merchant menerima pesanan — makanan disiapkan")
	}

	// FB-124: notif customer bahwa merchant menerima pesanannya.
	// Wajib masuk inbox juga supaya C-041/UI tracking konsisten.
	// ChannelPush dipakai agar delivery async tetap jalan, tetapi record
	// in-app sudah tersimpan via notification service.
	if s.notificationSvc != nil {
		if errNotif := s.notificationSvc.Send(ctx, domain.NotificationRequest{
			UserID:  o.CustomerID,
			Title:   "Merchant menerima pesananmu",
			Message: "Merchant menerima pesananmu — makanan sedang disiapkan",
			Channel: domain.ChannelPush,
			Data: map[string]string{
				"type":     "merchant_accepted",
				"order_id": orderID,
				"order_no": o.OrderNumber,
			},
		}); errNotif != nil {
			log.Printf("[OrderService] FB-124 notif merchant_accepted gagal order %s: %v", orderID, errNotif)
		}
	}
	return nil
}

func (f *foodOrderService) RejectByMerchant(ctx context.Context, orderID string, merchantID string, reason string) error {
	s := f.core

	if s.foodRepo == nil {
		return fmt.Errorf("food repository not wired")
	}
	o, err := s.foodRepo.GetFoodOrderForMerchant(ctx, orderID, merchantID)
	if err != nil {
		return err
	}
	if o.Status != domain.StatusPendingMerchant {
		return fmt.Errorf("order %s tidak dalam status pending_merchant (status: %s)", orderID, o.Status)
	}
	transactional := false
	if transitionRepo, ok := s.foodRepo.(domain.OrderTransitionRepository); ok {
		result, transitionErr := transitionRepo.TransitionOrder(ctx, domain.OrderTransitionRequest{
			OrderID:        orderID,
			ActorID:        merchantID,
			Actor:          domain.OrderActorMerchant,
			TargetStatus:   domain.StatusCancelled,
			Reason:         reason,
			IdempotencyKey: "merchant-reject:" + orderID + ":" + merchantID,
			EventMessage:   "Pesanan ditolak merchant: " + reason,
		})
		if transitionErr != nil {
			return transitionErr
		}
		if result.Replayed {
			return nil
		}
		transactional = true
	} else if err := s.foodRepo.RejectFoodOrder(ctx, orderID, reason); err != nil {
		return err
	}
	if transactional {
		if s.eventBus != nil {
			_ = s.eventBus.Publish(ctx, "order.updates", domain.OrderEvent{OrderID: orderID, UserID: o.CustomerID, Status: domain.StatusCancelled, Message: "Pesanan ditolak merchant: " + reason, CreatedAt: time.Now().UTC()})
		}
	} else {
		s.publishOrderEvent(ctx, orderID, domain.StatusCancelled, "Pesanan ditolak merchant: "+reason)
	}

	// FB-081: merchant menolak = kesalahan merchant → refund penuh
	// FB-082: fee di-charge ke merchant (customer refund 100%, platform tidak rugi)
	s.triggerRefundOnCancel(ctx, orderID, "Pesanan ditolak merchant: "+reason, domain.StatusPendingMerchant, "merchant")
	return nil
}
