package worker

import (
	"context"
	"log"
	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/telemetry"
	"time"
)

type OrderMonitorWorker struct {
	orderRepo domain.OrderRepository
	orderSvc  domain.OrderService
	timeout   time.Duration
}

func NewOrderMonitorWorker(repo domain.OrderRepository, svc domain.OrderService, timeout time.Duration) *OrderMonitorWorker {
	return &OrderMonitorWorker{
		orderRepo: repo,
		orderSvc:  svc,
		timeout:   timeout,
	}
}

func (w *OrderMonitorWorker) Start(ctx context.Context) {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	log.Printf("Order monitor worker started (cancel timeout: %v)", w.timeout)

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.sweep(ctx)
		}
	}
}

// sweep runs one pass of the monitor. Split from Start so the timeout policy is
// testable without waiting for the one-minute ticker.
func (w *OrderMonitorWorker) sweep(ctx context.Context) {
	// 1. Auto-cancel expired 'pending_payment' orders
	count, err := w.orderRepo.CancelExpiredOrders(ctx, w.timeout)
	if err != nil {
		log.Printf("Order monitor (cancel) error: %v", err)
	} else if count > 0 {
		log.Printf("Order monitor: cancelled %d expired orders", count)
	}

	// 2. Expire searching orders using the timeout stored on their delivery
	// service product. The repository only uses this duration as a legacy
	// fallback when a service row is missing its DB configuration.
	pendingOrders, err := w.orderRepo.GetPendingAssignmentOrders(ctx, 0)
	if err != nil {
		log.Printf("Order monitor (cancel stuck dispatching) error: %v", err)
		return
	}
	for _, o := range pendingOrders {
		// A ride that never found a driver ends in cancelled_no_driver, the
		// terminal state the ride machine and customer app know. Writing
		// no_courier_found would be rejected by the ride transition graph.
		target := domain.StatusNoCourierFound
		if domain.IsRideOrder(o) {
			target = domain.StatusCancelledNoDriver
		}
		log.Printf("🚨 [ADMIN_ALERT] Order %s (ID: %s) exceeded its configured provider search timeout. Setting to %s.", o.OrderNumber, o.ID, target)
		if err := w.orderSvc.UpdateStatus(ctx, o.ID, target); err != nil {
			log.Printf("Failed to update stuck order %s: %v", o.ID, err)
		} else if target == domain.StatusCancelledNoDriver {
			telemetry.Default().RecordRideNoCourierFound()
		}
	}
}
