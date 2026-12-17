package service

import (
	"context"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"log"
	"tembus/order-service/internal/domain"
	"time"
)

func (s *orderServiceImpl) StartMatching(ctx context.Context, orderID string) error {
	log.Printf("[OrderService] Triggering automated matching for order: %s", orderID)
	if s.relayRepo == nil {
		return errors.New("matching relay repository is not configured")
	}
	parsedOrderID, err := uuid.Parse(orderID)
	if err != nil {
		return fmt.Errorf("invalid order id for matching: %w", err)
	}
	locked, err := s.relayRepo.AcquireMatchLock(ctx, parsedOrderID, 2*time.Minute)
	if err != nil {
		return fmt.Errorf("failed to acquire matching lock: %w", err)
	}
	if !locked {
		// Another payment callback or retry already owns the transition. The
		// operation is idempotent; do not launch a second matching goroutine.
		return nil
	}
	defer func() { releaseMatchLockLogged(ctx, s.relayRepo, parsedOrderID) }()

	// 1. Get current order state
	order, err := s.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return err
	}
	if order == nil {
		return fmt.Errorf("order %s not found", orderID)
	}
	if s.riskService != nil {
		riskDecision, riskErr := s.evaluateRiskCheckpoint(ctx, domain.RiskOperationDispatchAccept, order, order.CustomerID, "dispatch-start:"+order.ID, nil)
		if err := riskCheckpointError(riskDecision, riskErr); err != nil {
			return err
		}
	}

	// 2. Validate state (should be pending_assignment after payment confirmation).
	// Repeated callbacks are safe: an order already searching/assigned has
	// already crossed this transition and must not spawn another matcher.
	if order.Status == domain.StatusSearching || order.Status == domain.StatusAssigned || order.Status == domain.StatusAccepted {
		return nil
	}
	if order.Status != domain.StatusPendingAssignment && order.Status != domain.StatusPending {
		return fmt.Errorf("order cannot start matching from status: %s", order.Status)
	}

	// 3. Update status to 'searching'
	if err := s.orderRepo.UpdateStatus(ctx, orderID, domain.StatusSearching); err != nil {
		return fmt.Errorf("failed to update status to searching: %w", err)
	}

	// 4. Record event
	event := domain.OrderEvent{
		OrderID:   orderID,
		UserID:    order.CustomerID,
		Status:    domain.StatusSearching,
		Message:   "Payment confirmed. Searching for nearest courier...",
		CreatedAt: time.Now(),
	}
	saveOrderEvent(ctx, s.eventRepo, event)
	publishOrderEventBus(ctx, s.eventBus, "order.updates", event)

	// 5. Trigger finding logic asynchronously to not block the internal API caller
	go func() {
		// Use a background context for the async job
		bgCtx := context.Background()
		if err := s.FindAndAssignCourier(bgCtx, orderID); err != nil {
			log.Printf("[OrderService] Async matching failed for %s: %v", orderID, err)
		}
	}()

	return nil
}

func (s *orderServiceImpl) RetryMatching(ctx context.Context, orderID string) error {
	log.Printf("[OrderService] Retrying automated matching for order: %s", orderID)

	order, err := s.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return err
	}
	if order == nil {
		return fmt.Errorf("order %s not found", orderID)
	}

	if order.Status != domain.StatusNoCourierFound && order.Status != domain.StatusSearching {
		return fmt.Errorf("order cannot be retried from status: %s", order.Status)
	}

	return s.StartMatching(ctx, orderID)
}
