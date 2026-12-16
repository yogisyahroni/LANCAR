package service

import (
	"context"
	"fmt"
	"github.com/google/uuid"
	"strings"
	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/domain/queue"
	"tembus/order-service/pkg/utils"
	"time"
)

func (s *orderServiceImpl) CreateInternalAggregatorOrder(ctx context.Context, userID string, req domain.CreateOrderRequest) (*domain.Order, error) {
	orderNum := fmt.Sprintf("TMBS%s", strings.ToUpper(uuid.New().String()[:6]))
	handoverToken := uuid.New().String()

	qrURL, err := utils.GenerateQRCodeDataURI(handoverToken, 256)
	if err != nil {
		return nil, fmt.Errorf("failed to generate qr code: %w", err)
	}

	order := &domain.Order{
		ID:                   uuid.New().String(),
		OrderNumber:          orderNum,
		CustomerID:           userID,
		Model:                "aggregator", // Model khusus untuk 3PL
		Status:               domain.StatusPendingAssignment,
		PickupAddress:        req.PickupAddress,
		PickupCity:           req.PickupCity,
		PickupZipCode:        req.PickupZipCode,
		PickupLat:            req.PickupLat,
		PickupLng:            req.PickupLng,
		DropoffAddress:       req.DropoffAddress,
		DropoffCity:          req.DropoffCity,
		DropoffZipCode:       req.DropoffZipCode,
		DropoffLat:           req.DropoffLat,
		DropoffLng:           req.DropoffLng,
		Weight:               1.0, // Default untuk paket UMKM
		ItemDescription:      req.ItemDescription,
		ItemImageURL:         req.ItemImageURL,
		LogisticsProvider:    req.LogisticsProvider,
		LogisticsServiceType: req.LogisticsServiceType,
		LogisticsTariffIDR:   req.LogisticsTariffIDR,
		LogisticsNetCostIDR:  req.LogisticsNetCostIDR,
		TotalPriceIDR:        req.LogisticsTariffIDR, // Harga yang dibayar user = tariff user
		ReceiverName:         req.ReceiverName,
		ReceiverPhone:        req.ReceiverPhone,
		HandoverToken:        handoverToken,
		QRCodeURL:            qrURL,
		PlatformFeeIDR:       req.LogisticsTariffIDR - req.LogisticsNetCostIDR,
		CorrelationID:        uuid.New().String(),
		CreatedAt:            time.Now(),
		UpdatedAt:            time.Now(),
	}

	// 5.b Calculate Tax Snapshot for Aggregator 3PL (isAggregator = true)
	taxSnapshot, err := s.taxSvc.CalculateOrderTax(ctx, order.TotalPriceIDR, order.PlatformFeeIDR, true)
	if err == nil {
		order.TaxRuleCode = taxSnapshot.TaxRuleCode
		order.PPNRateEffectivePct = taxSnapshot.PPNRateEffectivePct
		order.PPNRateStatutoryPct = taxSnapshot.PPNRateStatutoryPct
		order.DPPIDR = taxSnapshot.DPPIDR
		order.PPNIDR = taxSnapshot.PPNIDR
		order.TaxInvoiceRequired = taxSnapshot.TaxInvoiceRequired
		order.TaxInvoiceStatus = taxSnapshot.TaxInvoiceStatus
	}

	riskDecision, riskErr := s.evaluateRiskCheckpoint(ctx, domain.RiskOperationOrderCreate, order, userID, "aggregator-order-create:"+order.ID, []domain.RiskSignal{{
		Category:   domain.RiskSignalProvider,
		Code:       "provider.selected",
		Score:      0,
		Source:     "order-service.provider",
		ObservedAt: time.Now().UTC(),
	}})
	if err := riskCheckpointError(riskDecision, riskErr); err != nil {
		return nil, err
	}

	if err := s.orderRepo.Create(ctx, order); err != nil {
		return nil, fmt.Errorf("failed to save aggregator order: %w", err)
	}

	event := domain.OrderEvent{
		OrderID:   order.ID,
		UserID:    order.CustomerID,
		Status:    order.Status,
		Message:   fmt.Sprintf("Order 3PL dibuat via %s", req.LogisticsProvider),
		CreatedAt: time.Now(),
	}
	saveOrderEvent(ctx, s.eventRepo, event)
	publishOrderEventBus(ctx, s.eventBus, "order.updates", event)

	if s.taskQueue != nil {
		_ = s.taskQueue.Push(ctx, queue.Task{
			Type: "order.created",
			Payload: map[string]interface{}{
				"order_id":           order.ID,
				"user_id":            order.CustomerID,
				"logistics_provider": req.LogisticsProvider,
			},
		})
	}

	return order, nil
}
