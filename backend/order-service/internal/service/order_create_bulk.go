package service

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"log"
	"strings"
	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/domain/queue"
	"tembus/order-service/pkg/utils"
	"time"
)

func (s *orderServiceImpl) CreateBulkOrder(ctx context.Context, userID string, req domain.CreateBulkOrderRequest) ([]*domain.Order, string, error) {
	if len(req.Destinations) < 2 {
		return nil, "", fmt.Errorf("bulk order requires at least 2 destinations")
	}

	batchID := uuid.New().String()
	var createdOrders []*domain.Order

	for i, dest := range req.Destinations {
		// 1. Get cached estimate
		estimate, err := s.redisRepo.GetEstimate(ctx, dest.EstimateID)
		if err != nil {
			return nil, "", fmt.Errorf("invalid estimate for destination %d: %w", i+1, err)
		}
		if estimate.ExpiresAt.IsZero() || !estimate.ExpiresAt.After(time.Now()) {
			return nil, "", &domain.RequoteRequiredError{
				Reason:  fmt.Sprintf("quote tujuan %d sudah kedaluwarsa", i+1),
				QuoteID: estimate.QuoteIDOrEstimateID(),
			}
		}
		if err := validateDynamicPricingQuote(ctx, s.redisRepo, s.pricingRepo, s.configRepo, estimate); err != nil {
			return nil, "", fmt.Errorf("destination %d: %w", i+1, err)
		}

		if req.IsScheduled {
			scheduledEnabled, _ := s.flagReader.IsFeatureFlagEnabled(ctx, "scheduled_delivery", false)
			if !scheduledEnabled {
				return nil, "", fmt.Errorf("Feature Scheduled Delivery is disabled")
			}
		}

		// Only allow specific models for bulk order
		if estimate.Model != "tembus_sameday" && estimate.Model != "tembus_mobil" {
			return nil, "", fmt.Errorf("bulk order only supported for TEMBUS Sameday and TEMBUS Mobil")
		}

		// 2. Check Feature Flag
		flag, err := s.flagReader.GetFlag(ctx, estimate.Model)
		if err != nil || flag == nil || !flag.IsEnabled {
			return nil, "", &domain.ModelUnavailableError{
				Model:     estimate.Model,
				MessageID: "MODEL_UNAVAILABLE",
				UserMsg:   "The selected delivery model is no longer available",
			}
		}

		// Generate Order Number (TMBS + 6 Alphanumeric)
		orderNum := fmt.Sprintf("TMBS%s", strings.ToUpper(uuid.New().String()[:6]))
		handoverToken := uuid.New().String()
		qrURL, _ := utils.GenerateQRCodeDataURI(handoverToken, 256)

		requirePaymentFlag, err := s.flagReader.GetFlag(ctx, "require_payment_gateway")
		requirePayment := true
		if err == nil && requirePaymentFlag != nil {
			requirePayment = requirePaymentFlag.IsEnabled
		}

		initialStatus := domain.StatusPendingPayment
		if !requirePayment {
			initialStatus = domain.StatusPendingAssignment
		}

		seq := i + 1
		order := &domain.Order{
			ID:                     uuid.New().String(),
			OrderNumber:            orderNum,
			CustomerID:             userID,
			Model:                  estimate.Model,
			Status:                 initialStatus,
			PickupAddress:          estimate.PickupAddress,
			PickupLat:              estimate.PickupLat,
			PickupLng:              estimate.PickupLng,
			DropoffAddress:         estimate.DropoffAddress,
			DropoffLat:             estimate.DropoffLat,
			DropoffLng:             estimate.DropoffLng,
			Length:                 estimate.Length,
			Width:                  estimate.Width,
			Height:                 estimate.Height,
			Weight:                 estimate.Weight,
			ItemDescription:        dest.ItemDescription,
			ItemImageURL:           dest.ItemImageURL,
			DistanceKM:             estimate.DistanceKM,
			IncludedDistanceKM:     estimate.IncludedDistanceKM,
			DistanceFeeIDR:         estimate.DistanceFeeIDR,
			BasePriceIDR:           estimate.BasePriceIDR,
			VolumetricWeightKG:     estimate.VolumetricWeightKG,
			VolumetricSurchargeIDR: estimate.VolumetricSurchargeIDR,
			DynamicPriceIDR:        estimate.DynamicPriceIDR,
			SurgeFeeIDR:            estimate.SurgeFeeIDR,
			DiscountIDR:            estimate.DiscountIDR,
			PromoCode:              estimate.PromoCode,
			PromoSponsor:           estimate.PromoSponsor,
			SurgeMultiplier:        estimate.SurgeMultiplier,
			WeatherMultiplier:      estimate.WeatherMultiplier,
			TrafficMultiplier:      estimate.TrafficMultiplier,
			TotalPriceIDR:          estimate.TotalPriceIDR,
			PlatformFeeIDR:         estimate.PlatformFeeIDR,
			PlatformFeePct:         estimate.PlatformFeePct,
			PromoSubsidyIDR:        estimate.PromoSubsidyIDR,
			// FK tax_rules — set default PPN_11 (valid) supaya insert tidak
			// melanggar orders_tax_rule_code_fkey (empty string ≠ NULL).
			TaxRuleCode:   "PPN_11",
			HandoverToken: handoverToken,
			QRCodeURL:     qrURL,
			BatchID:       &batchID,
			SequenceNo:    &seq,
			CreatedAt:     time.Now(),
			UpdatedAt:     time.Now(),
			QuoteID:       dest.EstimateID,
			CorrelationID: uuid.New().String(),
		}
		if snapBytes, errSnap := json.Marshal(estimate); errSnap == nil {
			order.PricingSnapshot = string(snapBytes)
		}

		if err := s.orderRepo.Create(ctx, order); err != nil {
			return nil, "", fmt.Errorf("failed to save order for destination %d: %w", i+1, err)
		}

		event := domain.OrderEvent{
			OrderID:   order.ID,
			UserID:    order.CustomerID,
			Status:    order.Status,
			Message:   "Bulk Order created, awaiting payment",
			CreatedAt: time.Now(),
		}
		saveOrderEvent(ctx, s.eventRepo, event)
		publishOrderEventBus(ctx, s.eventBus, "order.updates", event)

		if s.taskQueue != nil {
			_ = s.taskQueue.Push(ctx, queue.Task{
				Type: "order.created",
				Payload: map[string]interface{}{
					"order_id": order.ID,
					"user_id":  order.CustomerID,
				},
			})
		}

		if !requirePayment {
			if err := s.StartMatching(ctx, order.ID); err != nil {
				log.Printf("Failed to start matching for bulk order %s: %v", order.ID, err)
			} else {
				order.Status = domain.StatusSearching
			}
		}

		createdOrders = append(createdOrders, order)
	}

	return createdOrders, batchID, nil
}
