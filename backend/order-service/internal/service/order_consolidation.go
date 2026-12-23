package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"tembus/order-service/internal/domain"
	"time"

	"github.com/google/uuid"
)

// Auto-generated split of orderServiceImpl methods (god-file refactor).
func (s *orderServiceImpl) ListEvents(ctx context.Context, userID string, since time.Time) ([]domain.OrderEvent, error) {
	events, err := s.eventRepo.ListEventsByUserID(ctx, userID, since)
	if err != nil {
		return nil, err
	}
	for i := range events {
		if events[i].Version == 0 && !events[i].CreatedAt.IsZero() {
			events[i].Version = uint64(events[i].CreatedAt.UnixNano())
		}
		if events[i].Version < 1 {
			events[i].Version = 1
		}
	}
	return events, nil
}

func (s *orderServiceImpl) ScanPackage(ctx context.Context, scannedBy string, scan *domain.PackageScan) error {
	order, err := s.orderRepo.GetByID(ctx, scan.OrderID)
	if err != nil {
		return err
	}
	if order == nil {
		return errors.New("order not found")
	}
	// ePOD proof has to bind to a place. Before this check the scanner could mark
	// pickup or delivered from anywhere, which left "paket tidak sampai" disputes
	// with proof that proves nothing. Only pickup/delivered assert physical
	// presence at the parcel's own coordinates; hub scans are excluded because
	// their coordinates belong to a warehouse, not the customer address.
	if podGeofenceScans[scan.ScanType] {
		targetLat, targetLng, targetLabel, hasTarget := podGeofenceTarget(order, scan.ScanType)
		mode := s.podGeofenceMode(ctx)
		if mode != podGeofenceModeOff {
			radiusM := s.podGeofenceRadius(ctx, order)
			hasScannerFix := scan.Latitude != 0 || scan.Longitude != 0
			violation := ""
			switch {
			case !hasScannerFix:
				// Missing coordinates cannot prove presence at the parcel.
				violation = fmt.Sprintf("scan %s tanpa koordinat kurir (titik %s)", scan.ScanType, targetLabel)
			case !hasTarget:
				// The order carries no target point; nothing to measure against.
				violation = ""
			case haversineKM(scan.Latitude, scan.Longitude, targetLat, targetLng)*1000 > float64(radiusM):
				distanceM := haversineKM(scan.Latitude, scan.Longitude, targetLat, targetLng) * 1000
				violation = fmt.Sprintf("jarak kurir ke titik %s %.0f m melebihi batas %d m", targetLabel, distanceM, radiusM)
			}
			if violation != "" {
				if mode == podGeofenceModeEnforce {
					return fmt.Errorf("%s; selesaikan scan di lokasi yang benar", violation)
				}
				logPodGeofenceViolation(order, scan, violation)
			}
		}
	}
	if scan.HandoffToken != "" {
		if s.handoffSvc == nil {
			return errors.New("handoff verification is not available")
		}
		// PostgreSQL's transition boundary consumes the token in the same
		// transaction as the picked_up/delivered state and proof. The legacy
		// path keeps the old standalone consume for lightweight test repos.
		if _, atomic := s.orderRepo.(domain.OrderTransitionRepository); !atomic {
			stage := domain.HandoffStageDelivery
			if scan.ScanType == "pickup" {
				stage = domain.HandoffStagePickup
			}
			if err := s.handoffSvc.Consume(ctx, scan.HandoffToken, order.ID, scannedBy, stage); err != nil {
				return fmt.Errorf("handoff verification failed: %w", err)
			}
		}
	}

	var targetStatus domain.OrderStatus
	switch scan.ScanType {
	case "pickup":
		category := domain.CanonicalServiceCategoryFor(order)
		onDemandPickup := category != nil && *category == domain.CanonicalPackageOnDemand
		if onDemandPickup && order.Status != domain.StatusPickupArrived {
			return fmt.Errorf("pickup arrival confirmation required before package verification (current status %s)", order.Status)
		}
		if !onDemandPickup && order.Status != domain.StatusAccepted && order.Status != domain.StatusPickingUp {
			return fmt.Errorf("invalid state transition: cannot perform pickup on order in status %s", order.Status)
		}
		targetStatus = domain.StatusPickedUp
	case "inbound_origin":
		if order.Status != domain.StatusPickedUp {
			return fmt.Errorf("invalid state transition: cannot inbound to origin hub on order in status %s", order.Status)
		}
		targetStatus = domain.StatusInboundOrigin
	case "outbound_origin":
		if order.Status != domain.StatusInboundOrigin {
			return fmt.Errorf("invalid state transition: cannot outbound from origin hub on order in status %s", order.Status)
		}
		if scan.BagNumber != nil && *scan.BagNumber != "" {
			bag, err := s.orderRepo.GetConsolidationBag(ctx, *scan.BagNumber)
			if err != nil {
				return fmt.Errorf("failed to check consolidation bag: %w", err)
			}
			if bag == nil {
				return fmt.Errorf("consolidation bag %s not found. Please create and seal it first before bagging packages.", *scan.BagNumber)
			}
			if bag.Status != "sealed" {
				return fmt.Errorf("consolidation bag %s is not sealed (current status: %s). Only sealed bags can accept outbound package consolidation.", *scan.BagNumber, bag.Status)
			}
		}
		targetStatus = domain.StatusOutboundOrigin
	case "inbound_destination":
		if order.Status != domain.StatusOutboundOrigin {
			return fmt.Errorf("invalid state transition: cannot inbound to destination hub on order in status %s", order.Status)
		}
		// Retrieve package scans to find if this order was consolidated in a bag during outbound_origin
		scans, err := s.orderRepo.GetScansForOrder(ctx, order.ID)
		if err != nil {
			return fmt.Errorf("failed to retrieve package scans: %w", err)
		}
		var assocBagNumber *string
		for i := len(scans) - 1; i >= 0; i-- {
			if scans[i].ScanType == "outbound_origin" && scans[i].BagNumber != nil && *scans[i].BagNumber != "" {
				assocBagNumber = scans[i].BagNumber
				break
			}
		}
		if assocBagNumber != nil {
			bag, err := s.orderRepo.GetConsolidationBag(ctx, *assocBagNumber)
			if err != nil {
				return fmt.Errorf("failed to verify consolidation bag: %w", err)
			}
			if bag != nil && bag.Status == "sealed" {
				return fmt.Errorf("cannot inbound package. Consolidation bag %s must be unbagged (Bag Out) at destination first.", *assocBagNumber)
			}
		}
		targetStatus = domain.StatusInboundDestination
	case "outbound_destination":
		if order.Status != domain.StatusInboundDestination {
			return fmt.Errorf("invalid state transition: cannot outbound from destination hub on order in status %s", order.Status)
		}
		targetStatus = domain.StatusOutboundDestination
	case "out_for_delivery":
		if order.Status != domain.StatusOutboundDestination {
			return fmt.Errorf("invalid state transition: cannot dispatch for delivery on order in status %s", order.Status)
		}
		targetStatus = domain.StatusDelivering
	case "delivered":
		if order.Status != domain.StatusDelivering && order.Status != domain.StatusFailedDelivery {
			return fmt.Errorf("invalid state transition: cannot deliver order in status %s", order.Status)
		}
		targetStatus = domain.StatusDelivered
	// S2-OS-03: Failed delivery flow — courier reports "penerima tidak ada"
	// atau tolak terima. Transisi dari delivering (on-demand) atau
	// outbound_destination (regular). Admin/resolver kemudian bisa
	// trigger return_to_sender atau reschedule.
	case "failed_delivery":
		if order.Status != domain.StatusDelivering && order.Status != domain.StatusOutboundDestination {
			return fmt.Errorf("invalid state transition: cannot fail delivery on order in status %s", order.Status)
		}
		targetStatus = domain.StatusFailedDelivery
	case "return_to_sender":
		if order.Status != domain.StatusFailedDelivery {
			return fmt.Errorf("invalid state transition: can only return to sender from failed_delivery status, current: %s", order.Status)
		}
		targetStatus = domain.StatusReturnToSender
	default:
		return fmt.Errorf("unknown scan type: %s", scan.ScanType)
	}

	// Production PostgreSQL repositories expose a transactional transition
	// boundary. Keep the legacy sequence below only for lightweight test
	// repositories that do not implement that capability.
	if _, ok := s.orderRepo.(domain.OrderTransitionRepository); ok {
		return s.scanPackageThroughBoundary(ctx, order, scannedBy, scan, targetStatus)
	}

	// 1. Update order status in DB
	err = s.orderRepo.UpdateStatus(ctx, order.ID, targetStatus)
	if err != nil {
		return fmt.Errorf("failed to update order status: %w", err)
	}

	// 2. Save scan log
	scan.ScannedBy = scannedBy
	err = s.orderRepo.SaveScan(ctx, scan)
	if err != nil {
		return fmt.Errorf("failed to save scan record: %w", err)
	}

	// 3. FIN-003 & FIN-005: Create Ledger Journal if Delivered (Revenue Recognition)
	if targetStatus == domain.StatusDelivered {
		order.ApplyMoneyContract()
		// Calculate courier earnings based on order BasePrice + Volumetric + Dynamic
		grossTariff := order.BasePriceMinor + order.VolumetricSurchargeMinor + order.DynamicPriceMinor

		// 80% to courier (example, should be from config but we'll use standard model)
		// For simplicity we just use 80% of grossTariff for courier payable
		currency := order.Currency
		if currency == "" {
			currency = "IDR"
		}
		grossMoney, moneyErr := domain.NewMoney(currency, grossTariff)
		if moneyErr != nil {
			return fmt.Errorf("validate order delivery currency: %w", moneyErr)
		}
		if grossMoney.MinorUnit != order.CurrencyMinorUnit {
			return fmt.Errorf("order delivery currency minor unit mismatch: got %d, want %d", order.CurrencyMinorUnit, grossMoney.MinorUnit)
		}
		courierMoney, moneyErr := grossMoney.MultiplyPercent(80)
		if moneyErr != nil {
			return fmt.Errorf("calculate courier payable: %w", moneyErr)
		}
		courierPayable := courierMoney.AmountMinor
		currencyMinorUnit := order.CurrencyMinorUnit

		journal := &domain.LedgerJournal{
			JournalType:       "order_delivered",
			ReferenceType:     "order",
			ReferenceID:       order.ID,
			IdempotencyKey:    fmt.Sprintf("LEDGER-DELIVERED-%s", order.ID),
			Reason:            "Revenue recognition and courier payout accrual on delivery",
			Metadata:          map[string]any{"courier_id": order.CourierID},
			CreatedBy:         scannedBy,
			ActorRole:         "courier",
			Currency:          currency,
			CurrencyMinorUnit: currencyMinorUnit,
		}
		// FB-088: catat batch_id di metadata untuk rekonsiliasi earnings
		// (order batch food: payout tetap per-order saat tiap delivery —
		// pickup di-share 1 trip, tanpa double-count).
		if order.BatchID != nil {
			journal.Metadata["batch_id"] = *order.BatchID
		}

		entries := []domain.LedgerEntry{
			// Revenue Recognition (Realized)
			{AccountName: "unearned_revenue", Currency: currency, CurrencyMinorUnit: currencyMinorUnit, DebitMinor: grossTariff, DebitIDR: legacyLedgerIDR(currency, grossTariff)},
			{AccountName: "delivery_revenue", Currency: currency, CurrencyMinorUnit: currencyMinorUnit, CreditMinor: grossTariff, CreditIDR: legacyLedgerIDR(currency, grossTariff)},

			// Courier Payable Accrual
			{AccountName: "courier_payout_expense", Currency: currency, CurrencyMinorUnit: currencyMinorUnit, DebitMinor: courierPayable, DebitIDR: legacyLedgerIDR(currency, courierPayable)},
			{AccountName: "courier_payable", Currency: currency, CurrencyMinorUnit: currencyMinorUnit, CreditMinor: courierPayable, CreditIDR: legacyLedgerIDR(currency, courierPayable)},
		}

		// If promo applied (we assume TotalPriceMinor < grossTariff indicates promo)
		promoDiscount := grossTariff - order.TotalPriceMinor
		if promoDiscount > 0 {
			entries = append(entries, domain.LedgerEntry{AccountName: "promo_subsidy_expense", Currency: currency, CurrencyMinorUnit: currencyMinorUnit, DebitMinor: promoDiscount, DebitIDR: legacyLedgerIDR(currency, promoDiscount)})
			entries = append(entries, domain.LedgerEntry{AccountName: "unearned_revenue", Currency: currency, CurrencyMinorUnit: currencyMinorUnit, CreditMinor: promoDiscount, CreditIDR: legacyLedgerIDR(currency, promoDiscount)})
		}

		if err = s.ledgerRepo.CreateJournalWithEntries(ctx, journal, entries); err != nil {
			return fmt.Errorf("failed to write ledger for delivery: %w", err)
		}
	}

	// FOOD-BIKE-067: Merchant settlement escrow untuk order food on-demand
	// (merchant_id terisi, tanpa payment link). Non-fatal: jika settlement
	// gagal dibuat, scan delivered tetap sukses — settlement bisa diproses
	// manual/reconcile. Idempotent via "settle-order-<orderID>".
	if targetStatus == domain.StatusDelivered && order.MerchantID != nil && s.settlementSvc != nil {
		if err := s.settlementSvc.HandleFoodOrderDelivered(ctx, order.ID); err != nil {
			log.Printf("[settlement] FOOD-BIKE-067 failed untuk order %s: %v", order.ID, err)
		}
	}

	// FOOD-BIKE-068: Tambah poin "tutup poin" saat order delivered dengan
	// courier terassign. Non-fatal — kegagalan hanya dilog.
	if targetStatus == domain.StatusDelivered && order.CourierID != nil && s.pointsSvc != nil {
		courierUserID, errUser := uuid.Parse(*order.CourierID)
		orderUUID, errOrder := uuid.Parse(order.ID)
		if errUser == nil && errOrder == nil {
			if err := s.pointsSvc.AddPoints(ctx, courierUserID, orderUUID); err != nil {
				log.Printf("[points] FOOD-BIKE-068 failed untuk order %s: %v", order.ID, err)
			}
		}
	}

	// FB-124: Push progress ke customer + merchant pada transisi food.
	// pickup (accepted → picked_up): customer tahu pesanan diambil driver,
	// merchant dapat konfirmasi serah terima. delivered: keduanya di-notif.
	// Fire-and-forget — gagal kirim hanya di-log, tidak menggagalkan scan.
	if order.MerchantID != nil && s.pushSvc != nil {
		if targetStatus == domain.StatusPickedUp {
			if errPush := s.pushSvc.NotifyCustomerPickedUp(ctx, order.ID, "Pesananmu sudah diambil driver dan sedang dalam perjalanan"); errPush != nil {
				log.Printf("[OrderService] FB-124 push picked_up customer gagal order %s: %v", order.ID, errPush)
			}
			if errPush := s.pushSvc.NotifyMerchantPickedUp(ctx, order.ID, "Pesanan sudah diambil driver — terima kasih!"); errPush != nil {
				log.Printf("[OrderService] FB-124 push picked_up merchant gagal order %s: %v", order.ID, errPush)
			}
		}
		if targetStatus == domain.StatusDelivered {
			if errPush := s.pushSvc.NotifyCustomerDelivered(ctx, order.ID, "Pesananmu sudah diantar — selamat menikmati!"); errPush != nil {
				log.Printf("[OrderService] FB-124 push delivered customer gagal order %s: %v", order.ID, errPush)
			}
			if errPush := s.pushSvc.NotifyMerchantDelivered(ctx, order.ID, "Pesanan sudah diantar ke customer"); errPush != nil {
				log.Printf("[OrderService] FB-124 push delivered merchant gagal order %s: %v", order.ID, errPush)
			}
		}
	}

	// 4. Save order event
	eventMsg := fmt.Sprintf("Package scan recorded: %s", scan.ScanType)
	if scan.ScanType == "delivered" {
		eventMsg = "Package delivered successfully. ePOD recorded."
	}
	if scan.ScanType == "failed_delivery" {
		eventMsg = "Delivery attempt failed. Recipient unavailable or refused package."
	}
	if scan.ScanType == "return_to_sender" {
		eventMsg = "Package is being returned to sender."
	}
	event := domain.OrderEvent{
		OrderID:   order.ID,
		UserID:    order.CustomerID,
		Status:    targetStatus,
		Message:   eventMsg,
		CreatedAt: time.Now(),
	}
	saveOrderEvent(ctx, s.eventRepo, event)
	publishOrderEventBus(ctx, s.eventBus, "order.updates", event)

	// 4. Notify customer
	title := "Package Scan Event"
	msg := fmt.Sprintf("Your package is currently in state: %s", scan.ScanType)
	switch scan.ScanType {
	case "pickup":
		title = "Package Picked Up!"
		msg = "Your courier has picked up the package."
	case "inbound_origin":
		title = "Arrived at Origin Hub"
		msg = "Your package has arrived at the origin sorting center."
	case "outbound_origin":
		title = "Departed Origin Hub"
		msg = "Your package is on its way to the destination city."
	case "inbound_destination":
		title = "Arrived at Destination Hub"
		msg = "Your package has arrived at the destination city sorting center."
	case "outbound_destination":
		title = "Sorting Complete"
		msg = "Your package is ready to be dispatched for local delivery."
	case "out_for_delivery":
		title = "Out for Delivery!"
		msg = "The courier is on their way to deliver your package today."
	case "delivered":
		title = "Delivered Successfully!"
		msg = "Your package has been delivered. Thank you for using TEMBUS!"
	case "failed_delivery":
		title = "Delivery Attempt Failed"
		msg = "Courier was unable to complete delivery. Our team will contact you for next steps."
	case "return_to_sender":
		title = "Package Returning to Sender"
		msg = "Your package is being returned to the pickup location. Contact support if you need assistance."
	}

	_ = s.notificationSvc.Send(ctx, domain.NotificationRequest{
		UserID:  order.CustomerID,
		Title:   title,
		Message: msg,
		Channel: domain.ChannelPush,
		Data: map[string]string{
			"order_id":  order.ID,
			"scan_type": scan.ScanType,
			"type":      "package_scan",
		},
	})

	return nil
}

func (s *orderServiceImpl) scanPackageThroughBoundary(ctx context.Context, order *domain.Order, scannedBy string, scan *domain.PackageScan, targetStatus domain.OrderStatus) error {
	scan.ScannedBy = scannedBy
	key := scan.IdempotencyKey
	if key == "" {
		key = fmt.Sprintf("package-scan:%s:%s:%s", order.ID, scan.ScanType, scannedBy)
	}
	message := fmt.Sprintf("Package scan recorded: %s", scan.ScanType)
	if scan.ScanType == "delivered" {
		message = "Package delivered successfully. ePOD recorded."
	}
	result, err := s.orderRepo.(domain.OrderTransitionRepository).TransitionOrder(ctx, domain.OrderTransitionRequest{
		OrderID:        order.ID,
		ActorID:        scannedBy,
		Actor:          domain.OrderActorCourier,
		TargetStatus:   targetStatus,
		IdempotencyKey: key,
		EventMessage:   message,
		Proof:          scan,
	})
	if err != nil {
		return fmt.Errorf("commit package scan transition: %w", err)
	}
	if result.Replayed || !result.Applied {
		return nil
	}
	scan.ID = result.ProofID
	scan.RecordedAt = time.Now().UTC()

	event := domain.OrderEvent{
		OrderID:   order.ID,
		UserID:    order.CustomerID,
		Status:    targetStatus,
		Message:   message,
		CreatedAt: time.Now().UTC(),
	}
	if s.eventBus != nil {
		publishOrderEventBus(ctx, s.eventBus, "order.updates", event)
	}
	if targetStatus == domain.StatusDelivered && order.MerchantID != nil && s.settlementSvc != nil {
		if err := s.settlementSvc.HandleFoodOrderDelivered(ctx, order.ID); err != nil {
			log.Printf("[settlement] transactional delivery follow-up failed for order %s: %v", order.ID, err)
		}
	}
	if targetStatus == domain.StatusDelivered && order.CourierID != nil && s.pointsSvc != nil {
		courierID, courierErr := uuid.Parse(*order.CourierID)
		orderID, orderErr := uuid.Parse(order.ID)
		if courierErr == nil && orderErr == nil {
			if err := s.pointsSvc.AddPoints(ctx, courierID, orderID); err != nil {
				log.Printf("[points] transactional delivery follow-up failed for order %s: %v", order.ID, err)
			}
		}
	}
	if s.notificationSvc != nil {
		_ = s.notificationSvc.Send(ctx, domain.NotificationRequest{
			UserID:  order.CustomerID,
			Title:   "Package status updated",
			Message: message,
			Channel: domain.ChannelPush,
			Data: map[string]string{
				"order_id":  order.ID,
				"scan_type": scan.ScanType,
				"type":      "package_scan",
			},
		})
	}
	return nil
}

func (s *orderServiceImpl) GetPackageScans(ctx context.Context, orderID string) ([]*domain.PackageScan, error) {
	return s.orderRepo.GetScansForOrder(ctx, orderID)
}

func (s *orderServiceImpl) CreateConsolidationBag(ctx context.Context, createdBy string, bag *domain.ConsolidationBag) error {
	if bag.BagNumber == "" {
		return errors.New("bag number is required")
	}
	bag.Status = "sealed"
	bag.CreatedBy = createdBy
	return s.orderRepo.CreateConsolidationBag(ctx, bag)
}

func (s *orderServiceImpl) OpenConsolidationBag(ctx context.Context, unbaggedBy string, bagNumber string) error {
	bag, err := s.orderRepo.GetConsolidationBag(ctx, bagNumber)
	if err != nil {
		return err
	}
	if bag == nil {
		return fmt.Errorf("consolidation bag %s not found", bagNumber)
	}
	if bag.Status == "opened" {
		return nil // Already unbagged
	}
	return s.orderRepo.UpdateConsolidationBagStatus(ctx, bagNumber, "opened")
}

func (s *orderServiceImpl) GetConsolidationBag(ctx context.Context, bagNumber string) (*domain.ConsolidationBag, []*domain.PackageScan, error) {
	bag, err := s.orderRepo.GetConsolidationBag(ctx, bagNumber)
	if err != nil {
		return nil, nil, err
	}
	if bag == nil {
		return nil, nil, fmt.Errorf("consolidation bag %s not found", bagNumber)
	}
	scans, err := s.orderRepo.GetScansByBagNumber(ctx, bagNumber)
	if err != nil {
		return nil, nil, err
	}
	return bag, scans, nil
}

func (s *orderServiceImpl) AutoDetectScanType(ctx context.Context, orderID string, warehouseID string) (string, error) {
	order, err := s.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return "", err
	}
	if order == nil {
		return "", fmt.Errorf("order %s not found", orderID)
	}

	switch order.Status {
	case domain.StatusPickedUp:
		return "inbound_origin", nil
	case domain.StatusInboundOrigin:
		return "outbound_origin", nil
	case domain.StatusOutboundOrigin:
		return "inbound_destination", nil
	case domain.StatusInboundDestination:
		return "outbound_destination", nil
	case domain.StatusOutboundDestination:
		return "out_for_delivery", nil
	case domain.StatusDelivering:
		return "delivered", nil
	default:
		return string(order.Status), nil
	}
}
