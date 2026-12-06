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
	driverID, err := uuid.Parse(courierID)
	if err != nil {
		log.Printf("[RideDispatch] courier id %q is not a uuid; cannot finalize offer for order %s (correlation_id=%s): %v", courierID, order.ID, correlationID, err)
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
