package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
	"time"
)

// Auto-generated split of orderServiceImpl methods (god-file refactor).
func (s *orderServiceImpl) AcceptOrder(ctx context.Context, orderID string, courierID string) error {
	// 1. Check order status
	order, err := s.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return err
	}
	if order == nil {
		return errors.New("order not found")
	}
	// AUD-002: a courier retrying an accept it already won gets an idempotent
	// success instead of ErrOrderAlreadyAssigned.
	if order.Status == domain.StatusAccepted && order.CourierID != nil && *order.CourierID == courierID {
		return nil
	}
	if s.riskService != nil {
		riskDecision, riskErr := s.evaluateRiskCheckpoint(ctx, domain.RiskOperationDispatchAccept, order, courierID, "dispatch-accept:"+order.ID+":"+courierID, []domain.RiskSignal{{
			Category:   domain.RiskSignalHandoff,
			Code:       "handoff.courier_candidate",
			Score:      0,
			Source:     "order-service.dispatch_accept",
			ObservedAt: time.Now().UTC(),
		}})
		if err := riskCheckpointError(riskDecision, riskErr); err != nil {
			return err
		}
	}

	// Only allow acceptance if searching (initial match) or failed_delivery (retry)
	if order.Status != domain.StatusSearching && order.Status != domain.StatusFailedDelivery {
		// AUD-002: a courier that lost the race reads the order already accepted
		// by someone else; that is a conflict, not a generic bad request.
		if order.Status == domain.StatusAccepted {
			return domain.ErrOrderAlreadyAssigned
		}
		return fmt.Errorf("order cannot be accepted in current status: %s", order.Status)
	}

	var batchOrders []*domain.Order
	if order.BatchID != nil {
		batchOrders, err = s.orderRepo.GetByBatchID(ctx, *order.BatchID)
		if err != nil || len(batchOrders) == 0 {
			batchOrders = []*domain.Order{order}
		}
	} else {
		batchOrders = []*domain.Order{order}
	}

	// AUD-002: one transition per order, all committed in a single database
	// transaction. The first accept wins the row lock; the rest see the order
	// already accepted and roll back to ErrOrderAlreadyAssigned.
	ordersByID := make(map[string]*domain.Order, len(batchOrders))
	requests := make([]domain.OrderTransitionRequest, 0, len(batchOrders))
	for _, o := range batchOrders {
		if o.Status != domain.StatusSearching && o.Status != domain.StatusFailedDelivery {
			// AUD-002: a batch accept is all-or-nothing. A member already taken
			// by another courier must conflict, not be skipped and half-accepted.
			if o.Status == domain.StatusAccepted && o.CourierID != nil && *o.CourierID == courierID {
				continue
			}
			if o.Status == domain.StatusAccepted {
				return domain.ErrOrderAlreadyAssigned
			}
			return fmt.Errorf("order cannot be accepted in current status: %s", o.Status)
		}
		ordersByID[o.ID] = o
		requests = append(requests, domain.OrderTransitionRequest{
			OrderID:             o.ID,
			ActorID:             courierID,
			Actor:               domain.OrderActorCourier,
			TargetStatus:        domain.StatusAccepted,
			IdempotencyKey:      "courier-accept:" + o.ID + ":" + courierID,
			EventMessage:        "Courier has accepted your order",
			CourierID:           courierID,
			ClearDispatchExpiry: true,
		})
	}
	if len(requests) == 0 {
		return domain.ErrOrderAlreadyAssigned
	}

	transitionRepo, ok := s.orderRepo.(domain.OrderTransitionRepository)
	if !ok {
		return errors.New("order repository does not support atomic transitions")
	}
	results, err := transitionRepo.TransitionOrderBatch(ctx, requests)
	if err != nil {
		return fmt.Errorf("accept order transition: %w", err)
	}

	accepted := make([]*domain.Order, 0, len(results))
	for _, result := range results {
		if !result.Applied || result.Replayed {
			continue
		}
		if o := ordersByID[result.OrderID]; o != nil {
			accepted = append(accepted, o)
		}
	}
	if len(accepted) == 0 {
		// The batch was accepted concurrently. Only the courier holding the
		// order may treat this as success.
		latest, getErr := s.orderRepo.GetByID(ctx, orderID)
		if getErr == nil && latest != nil && latest.CourierID != nil && *latest.CourierID == courierID {
			return nil
		}
		return domain.ErrOrderAlreadyAssigned
	}

	// 2. Post-commit side effects. Their failure must not undo a committed
	// accept, but must be visible with order and correlation ids.
	correlationID := middleware.GetCorrelationID(ctx)
	for _, o := range accepted {
		event := domain.OrderEvent{
			OrderID:   o.ID,
			UserID:    o.CustomerID,
			Status:    domain.StatusAccepted,
			Message:   "Courier has accepted your order",
			CreatedAt: time.Now(),
		}
		if errEvent := s.eventRepo.SaveEvent(ctx, event); errEvent != nil {
			log.Printf("[OrderService] accept event save failed order_id=%s correlation_id=%s: %v", o.ID, correlationID, errEvent)
		}
		if errPublish := s.eventBus.Publish(ctx, "order.updates", event); errPublish != nil {
			log.Printf("[OrderService] accept event publish failed order_id=%s correlation_id=%s: %v", o.ID, correlationID, errPublish)
		}

		// FB-124: notif customer bahwa driver sudah di-assign (hanya
		// order food — parcel sudah dapat notif "order_accepted" di atas).
		// Fire-and-forget — gagal kirim hanya di-log.
		if o.MerchantID != nil && s.pushSvc != nil {
			if errPush := s.pushSvc.NotifyCustomerDriverAssigned(ctx, o.ID, "Driver ditemukan — sedang menuju merchant"); errPush != nil {
				log.Printf("[OrderService] FB-124 push driver_assigned gagal order_id=%s correlation_id=%s: %v", o.ID, correlationID, errPush)
			}
		}

		// 3. Notify Customer
		if errNotify := s.notificationSvc.Send(ctx, domain.NotificationRequest{
			UserID:  o.CustomerID,
			Title:   "Courier Found!",
			Message: "A courier has accepted your order and is heading to the pickup location.",
			Channel: domain.ChannelPush,
			Data: map[string]string{
				"order_id": o.ID,
				"type":     "order_accepted",
			},
		}); errNotify != nil {
			log.Printf("[OrderService] accept notification failed order_id=%s correlation_id=%s: %v", o.ID, correlationID, errNotify)
		}

		// RH-005: the winner's offer snapshot becomes final and the driver's
		// other chained reservation is released. Post-commit, so a failure here
		// is logged rather than rolling back an accept that already happened.
		if o.ServiceCategory == domain.CanonicalRideHailing {
			if s.rideDispatchSvc != nil {
				s.finalizeRideOffer(ctx, o, courierID, correlationID)
			}
			// RH-021 butir 3: "driver ditemukan" sampai ke perangkat penumpang
			// walau aplikasi sedang di background.
			s.notifyCustomerRideDriverFound(ctx, o, correlationID)
		}
	}

	// FB-088: kalau batch ini adalah food batch → tandai courier di
	// food_batches (forming → assigned). Tidak fatal kalau batch parcel biasa.
	if order.BatchID != nil && s.foodRepo != nil {
		if err := s.foodRepo.UpdateFoodBatchCourier(ctx, *order.BatchID, courierID); err != nil {
			log.Printf("failed to update food batch courier %s: %v", *order.BatchID, err)
		}
	}

	return nil
}

// providerSearchCatalogCode returns the delivery service catalog code that owns
// dispatch configuration for this order. Ride orders carry the canonical
// category "ride_hailing" in model, while the admin-managed catalog row for
// ride dispatch is keyed "can_ride".
func providerSearchCatalogCode(order *domain.Order) string {
	code := strings.TrimSpace(order.ServiceCode)
	if code == "" {
		code = strings.TrimSpace(order.ServiceSubType)
	}
	if code == "" {
		code = strings.TrimSpace(order.Model)
	}
	if code == string(domain.CanonicalRideHailing) {
		return "can_ride"
	}
	return code
}

func (s *orderServiceImpl) FindAndAssignCourier(ctx context.Context, orderID string) error {
	order, err := s.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return err
	}

	if order.Status != domain.StatusSearching {
		return fmt.Errorf("order is not in searching status: %s", order.Status)
	}

	totalWeight := order.Weight
	packageCount := 1
	var batchOrders []*domain.Order

	if order.BatchID != nil {
		batchOrders, err = s.orderRepo.GetByBatchID(ctx, *order.BatchID)
		if err == nil && len(batchOrders) > 0 {
			packageCount = len(batchOrders)
			totalWeight = 0
			for _, o := range batchOrders {
				totalWeight += o.Weight
			}
		}
	} else {
		batchOrders = []*domain.Order{order}
	}

	// Cascading radius and the maximum discovery window are both owned by the
	// Admin-managed delivery service catalog. Do not silently fall back to a
	// runtime timeout: customer-facing expiry must match the DB configuration.
	if s.pricingRepo == nil {
		return fmt.Errorf("provider search configuration repository is unavailable")
	}
	serviceCode := providerSearchCatalogCode(order)
	serviceProduct, err := s.pricingRepo.GetDeliveryServiceByCode(ctx, serviceCode)
	if err != nil {
		return fmt.Errorf("load provider search configuration for %s: %w", serviceCode, err)
	}
	if serviceProduct == nil || len(serviceProduct.SearchRadiiKM) == 0 || serviceProduct.ProviderSearchTimeoutMinutes <= 0 {
		return fmt.Errorf("provider search configuration is incomplete for %s", serviceCode)
	}
	radii := serviceProduct.SearchRadiiKM
	searchStartedAt := order.CreatedAt
	if searchStartedAt.IsZero() {
		searchStartedAt = time.Now()
	}
	searchDeadline := searchStartedAt.Add(time.Duration(serviceProduct.ProviderSearchTimeoutMinutes) * time.Minute)

	// S2-OS-02: Ganti time.Sleep(30s) blocking dengan polling loop
	// (1 detik interval) + context cancellation. Ini mencegah goroutine
	// stuck dan memberi customer progress visibility.
	const (
		batchOfferTimeout = 15 * time.Second // synced with ON_DEMAND_OFFER_TTL_SECONDS (15s)
		pollInterval      = 1 * time.Second
		batchSize         = 3
	)

	// A ride driver may only hold one trip, so the offer sequence numbers every
	// snapshot this dispatch attempt creates across batches and radii.
	rideOfferSeq := 0

	for _, radius := range radii {
		// Check context cancellation before each radius attempt
		select {
		case <-ctx.Done():
			return fmt.Errorf("matching cancelled: %w", ctx.Err())
		default:
		}
		if !time.Now().Before(searchDeadline) {
			break
		}

		courierIDs, err := s.redisRepo.FindNearbyCouriers(ctx, order.PickupLat, order.PickupLng, radius)
		if err != nil || len(courierIDs) == 0 {
			log.Printf("[Matching] No couriers in %.0fkm radius for order %s", radius, order.OrderNumber)
			continue
		}
		courierIDs = s.filterEligibleDispatchCouriers(ctx, order, courierIDs, radius)
		if len(courierIDs) == 0 {
			log.Printf("[Matching] No capability/availability-eligible couriers in %.0fkm radius for order %s", radius, order.OrderNumber)
			continue
		}

		log.Printf("[Matching] Found %d couriers in %.0fkm radius for order %s",
			len(courierIDs), radius, order.OrderNumber)

		// 1. Score and Sort Couriers
		scoredCouriers := s.scoreCouriers(ctx, courierIDs, order, totalWeight, packageCount)

		// 2. Batch Dispatch: Try top 3 couriers simultaneously
		for i := 0; i < len(scoredCouriers); i += batchSize {
			end := i + batchSize
			if end > len(scoredCouriers) {
				end = len(scoredCouriers)
			}
			batch := scoredCouriers[i:end]

			// Set dispatch expiry for the batch
			batchExpiry := time.Now().Add(batchOfferTimeout)
			if searchDeadline.Before(batchExpiry) {
				batchExpiry = searchDeadline
			}
			expiry := batchExpiry
			for _, o := range batchOrders {
				if err := s.orderRepo.SetDispatchExpiry(ctx, o.ID, expiry); err != nil {
					log.Printf("Failed to set dispatch expiry for order %s: %v", o.ID, err)
				}
			}

			// Notify all couriers in the batch
			for _, sc := range batch {
				if order.ServiceCategory == domain.CanonicalRideHailing {
					if s.rideDispatchSvc != nil {
						rideOfferSeq++
						s.prepareRideOfferSnapshot(ctx, order, sc.ID, rideOfferSeq)
					}
					// RH-021 butir 3: push tawaran ride khusus (type `ride_offer`)
					// dengan data minimum; alamat lengkap tujuan tidak ikut
					// (keputusan 2.22).
					offerData := map[string]string{
						"offer_seq": fmt.Sprintf("%d", rideOfferSeq),
					}
					if decision := sc.Decision; decision.ETA.TotalMinutes > 0 {
						offerData["pickup_eta_minutes"] = fmt.Sprintf("%.0f", decision.ETA.TotalMinutes)
					}
					s.notifyDriverRideOffer(ctx, order, sc.ID, order.CorrelationID, offerData)
				}
				s.notifyCourierOfNewOrder(ctx, sc.ID, order, packageCount, &sc.Decision)
			}

			// ── Polling wait instead of time.Sleep ─────────────────
			// Poll every 1s for courier acceptance or timeout.
			// Context cancellation lets the caller abort early.
			remaining := time.Until(batchExpiry)
			if remaining <= 0 {
				continue
			}
			deadline := time.NewTimer(remaining)
			ticker := time.NewTicker(pollInterval)
			accepted := false

		pollLoop:
			for {
				select {
				case <-ctx.Done():
					ticker.Stop()
					return fmt.Errorf("matching cancelled: %w", ctx.Err())
				case <-deadline.C:
					if !deadline.Stop() {
						select {
						case <-deadline.C:
						default:
						}
					}
					ticker.Stop()
					break pollLoop
				case <-ticker.C:
					updatedOrder, err := s.orderRepo.GetByID(ctx, orderID)
					if err == nil && updatedOrder.Status != domain.StatusSearching {
						// Order was accepted by someone!
						accepted = true
						ticker.Stop()
						break pollLoop
					}
				}
			}

			if accepted {
				return nil
			}

			// Batch expired — continue to next batch if available
		}

		// Small delay before next radius
		select {
		case <-ctx.Done():
			return fmt.Errorf("matching cancelled: %w", ctx.Err())
		case <-time.After(500 * time.Millisecond):
		}
	}

	// If no courier found after all radii and batches
	s.expireUnmatchedSearchOrders(ctx, order, batchOrders)

	return errors.New("no couriers accepted the order within the search window")
}

// expireUnmatchedSearchOrders closes a search window that exhausted every
// radius and batch. Ride orders end in cancelled_no_driver, the terminal state
// of the ride machine, and the boundary sends the ride_cancelled push; every
// other vertical keeps no_courier_found and its generic "No Courier Found"
// notification.
func (s *orderServiceImpl) expireUnmatchedSearchOrders(ctx context.Context, order *domain.Order, batchOrders []*domain.Order) {
	if !domain.IsRideOrder(order) {
		s.notifyCustomerNoCourier(ctx, order)
	}

	for _, o := range batchOrders {
		target := domain.StatusNoCourierFound
		if domain.IsRideOrder(o) {
			target = domain.StatusCancelledNoDriver
		}
		// Write through the service boundary, not the repository, so the state
		// machine, audit event, and push notification stay in one path.
		if err := s.UpdateStatus(ctx, o.ID, target); err != nil {
			// The order stays in searching if this write fails; log so the
			// stuck order is visible instead of silently swallowed.
			log.Printf("[Matching] failed to mark order %s as %s (correlation_id=%s): %v", o.ID, target, middleware.GetCorrelationID(ctx), err)
		}
	}
}
