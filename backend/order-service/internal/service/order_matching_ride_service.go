package service

import (
	"context"
	"log"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
)

// prepareRideOfferSnapshot records the server-priced offer for one driver
// before the notification goes out. The snapshot is the only authoritative
// record of the locked fare, distance and commission, so a failure to store it
// is logged with the order and correlation ids instead of silently degrading.
func (s *orderServiceImpl) prepareRideOfferSnapshot(ctx context.Context, order *domain.Order, courierID string, offerSeq int) {
	driverID, err := uuid.Parse(courierID)
	if err != nil {
		log.Printf("[RideDispatch] courier id %q is not a uuid; no offer snapshot for order %s (correlation_id=%s): %v", courierID, order.ID, middleware.GetCorrelationID(ctx), err)
		return
	}
	if _, err := s.rideDispatchSvc.BuildOfferSnapshot(ctx, order, driverID, offerSeq); err != nil {
		log.Printf("[RideDispatch] offer snapshot failed order_id=%s driver_id=%s correlation_id=%s: %v", order.ID, courierID, middleware.GetCorrelationID(ctx), err)
	}
}

// finalizeRideOffer makes the winner's snapshot final and releases the driver's
// other chained reservation, because one driver may only hold one trip. It runs
// after the accept transaction commits, so its failure cannot undo the accept.
func (s *orderServiceImpl) finalizeRideOffer(ctx context.Context, order *domain.Order, courierID, correlationID string) {
	// courierID comes from the JWT (users.id), while offer snapshots and chained
	// reservations are keyed by courier_profiles.id. Resolve it or the UPDATE
	// matches zero rows and the snapshot never becomes final.
	profileID, err := s.orderRepo.GetCourierIDByUserID(ctx, courierID)
	if err != nil {
		log.Printf("[RideDispatch] resolve courier profile failed user_id=%s order_id=%s correlation_id=%s: %v", courierID, order.ID, correlationID, err)
		return
	}
	if profileID == "" {
		log.Printf("[RideDispatch] no courier profile for user_id=%s; cannot finalize offer order_id=%s correlation_id=%s", courierID, order.ID, correlationID)
		return
	}
	driverID, err := uuid.Parse(profileID)
	if err != nil {
		log.Printf("[RideDispatch] courier profile id %q is not a uuid; cannot finalize offer for order %s (correlation_id=%s): %v", profileID, order.ID, correlationID, err)
		return
	}
	orderID, err := uuid.Parse(order.ID)
	if err != nil {
		log.Printf("[RideDispatch] order id %q is not a uuid; cannot finalize offer (correlation_id=%s): %v", order.ID, correlationID, err)
		return
	}
	if _, err := s.rideDispatchSvc.FinalizeOfferSnapshot(ctx, orderID, driverID); err != nil {
		log.Printf("[RideDispatch] finalize offer failed order_id=%s driver_id=%s correlation_id=%s: %v", order.ID, courierID, correlationID, err)
	}
	if _, err := s.rideDispatchSvc.ReleaseChainedReservations(ctx, driverID, orderID, "accepted_other_order"); err != nil {
		log.Printf("[RideDispatch] release chained reservation failed order_id=%s driver_id=%s correlation_id=%s: %v", order.ID, courierID, correlationID, err)
	}
}

// ============================================================
// RH-021 butir 3 (paket 04) — wiring push FCM event ride.
//
// Push bersifat pelengkap realtime: klien tetap membaca status dari server.
// Semua kegagalan hanya di-log supaya transisi status yang sudah commit tidak
// pernah di-rollback oleh masalah pengiriman notifikasi.
// ============================================================

// ridePush mengembalikan kemampuan push ride bila implementasi push yang
// dipasang mendukungnya (interface dipisah agar vertikal lain tidak terpengaruh).
func (s *orderServiceImpl) ridePush() domain.RidePushNotifier {
	if s.pushSvc == nil {
		return nil
	}
	notifier, ok := s.pushSvc.(domain.RidePushNotifier)
	if !ok {
		return nil
	}
	return notifier
}

// notifyDriverRideOffer mengirim tawaran ride ke satu driver.
func (s *orderServiceImpl) notifyDriverRideOffer(ctx context.Context, order *domain.Order, courierID, correlationID string, data map[string]string) {
	notifier := s.ridePush()
	if notifier == nil || order == nil {
		return
	}
	if err := notifier.NotifyDriverRideOffer(ctx, order, courierID, data); err != nil {
		log.Printf("[RidePush] ride_offer gagal order_id=%s courier_id=%s correlation_id=%s: %v", order.ID, courierID, correlationID, err)
	}
}

// notifyCustomerRideDriverFound dipanggil setelah driver menerima order.
func (s *orderServiceImpl) notifyCustomerRideDriverFound(ctx context.Context, order *domain.Order, correlationID string) {
	notifier := s.ridePush()
	if notifier == nil || order == nil {
		return
	}
	if err := notifier.NotifyCustomerRideDriverFound(ctx, order.ID); err != nil {
		log.Printf("[RidePush] ride_driver_found gagal order_id=%s correlation_id=%s: %v", order.ID, correlationID, err)
	}
}

// notifyCustomerRideStatus memetakan status ride ke event push customer.
// Status ride lain (searching, accepted, no_driver mencari ulang) tidak
// menghasilkan push tambahan agar klien tidak dibanjiri.
func (s *orderServiceImpl) notifyCustomerRideStatus(ctx context.Context, order *domain.Order, status domain.OrderStatus, reason, correlationID string) {
	notifier := s.ridePush()
	if notifier == nil || order == nil {
		return
	}
	if order.ServiceCategory != domain.CanonicalRideHailing {
		return
	}

	var err error
	var event string
	switch status {
	case domain.StatusDriverArrived:
		event = "ride_driver_arrived"
		err = notifier.NotifyCustomerRideDriverArrived(ctx, order.ID)
	case domain.StatusOnTrip:
		event = "ride_trip_started"
		err = notifier.NotifyCustomerRideTripStarted(ctx, order.ID)
	case domain.StatusCompleted:
		event = "ride_completed"
		err = notifier.NotifyCustomerRideCompleted(ctx, order.ID)
	case domain.StatusCancelled,
		domain.StatusCancelledByCustomer,
		domain.StatusCancelledByDriver,
		domain.StatusCancelledNoDriver:
		event = "ride_cancelled"
		err = notifier.NotifyCustomerRideCancelled(ctx, order.ID, reason)
	default:
		return
	}
	if err != nil {
		log.Printf("[RidePush] %s gagal order_id=%s correlation_id=%s: %v", event, order.ID, correlationID, err)
	}
}
