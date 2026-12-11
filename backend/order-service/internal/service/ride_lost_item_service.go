package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"tembus/order-service/internal/domain"
)

// RH-017 (paket 10) scope item 4: the application layer for a lost-item report.
//
// The builder in ride_lost_item.go owns what a stored case may contain, and the
// repository owns how it is written. Neither of them may decide who is allowed
// to file a report or which rides qualify, so those two rules live here:
//
//   - only the passenger who placed the order may file against it. Filing is a
//     customer action; support staff read cases through the admin queue, which
//     already has its own role gate, so there is no admin bypass here.
//   - the ride must have ended. An item cannot have been left behind on a trip
//     that is still running, and a report filed mid-trip would race the driver
//     who still has the chance to hand the item back.
//
// Both dependencies are narrow consumer-side interfaces rather than the full
// domain.OrderRepository: the read-only lookup and the single insert are all
// this path needs, and a narrow seam is what lets the rule be tested without a
// database.

// RideLostItemOrderReader is the read-only order lookup this path performs.
// domain.OrderRepository satisfies it.
type RideLostItemOrderReader interface {
	GetByID(ctx context.Context, id string) (*domain.Order, error)
}

// RideLostItemDriverNotifier tells the driver that a case was opened against
// their completed trip.
//
// It is a separate interface, asserted at runtime, rather than a method on
// domain.PushService for the same reason domain.RidePushNotifier is: PushService
// is a vertical contract already used by food/parcel, and adding a method to it
// would force every existing fake and implementation to change for no benefit.
// A push implementation that does not support this event keeps compiling and
// simply loses the notification.
//
// The payload deliberately carries no contact detail: the driver learns that an
// item was reported and reaches the passenger through the masked chat/call
// channel, never through a raw phone number.
type RideLostItemDriverNotifier interface {
	NotifyDriverLostItemCase(ctx context.Context, order *domain.Order, courierID, disputeID string) error
}

var (
	// ErrRideLostItemOrderNotFound means the order id does not resolve.
	ErrRideLostItemOrderNotFound = errors.New("ride lost item: order not found")
	// ErrRideLostItemNotOwner means the caller did not place this order.
	ErrRideLostItemNotOwner = errors.New("ride lost item: caller does not own this order")
	// ErrRideLostItemRideNotFinished means the ride has not ended yet.
	ErrRideLostItemRideNotFinished = errors.New("ride lost item: the ride has not finished")
)

// RideLostItemService files a lost-item report against a finished ride.
type RideLostItemService struct {
	orders         RideLostItemOrderReader
	lostItem       domain.RideLostItemRepository
	driverNotifier RideLostItemDriverNotifier
}

func NewRideLostItemService(orders RideLostItemOrderReader, lostItem domain.RideLostItemRepository) *RideLostItemService {
	return &RideLostItemService{orders: orders, lostItem: lostItem}
}

// SetDriverNotifier wires the driver notification. It is optional: a deployment
// whose push implementation does not support the event leaves it unset and the
// report still succeeds.
func (s *RideLostItemService) SetDriverNotifier(notifier RideLostItemDriverNotifier) {
	s.driverNotifier = notifier
}

// ReportLostItem authorises the request, builds the case and persists it.
//
// The reporter identity is taken from the authenticated caller rather than from
// the request body, so a caller cannot open a case in someone else's name. The
// returned string is the new dispute id.
func (s *RideLostItemService) ReportLostItem(ctx context.Context, orderID, userID string, report domain.RideLostItemReport) (string, error) {
	order, err := s.orders.GetByID(ctx, orderID)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrRideLostItemOrderNotFound, err)
	}
	if order == nil {
		return "", ErrRideLostItemOrderNotFound
	}

	ownership := domain.OwnershipOf(order)
	if !ownership.IsCustomerOwner(userID) {
		return "", ErrRideLostItemNotOwner
	}

	switch order.Status {
	case domain.StatusCompleted, domain.StatusCancelled:
		// A lost item is only plausible once the trip has ended.
	default:
		return "", ErrRideLostItemRideNotFinished
	}

	// Force the identifying fields from the authenticated context and the path,
	// so the body cannot choose whose order this is.
	report.OrderID = order.ID
	report.OpenedBy = userID

	caseRow, err := NewRideLostItemCase(report)
	if err != nil {
		return "", err
	}

	disputeID, err := s.lostItem.CreateRideLostItemCase(ctx, caseRow)
	if err != nil {
		return "", err
	}

	// Notify only after the case is stored, and never fail the report on a push
	// error: the operator queue already has the case, and turning a transient
	// FCM failure into a 500 would tell the passenger their report was lost when
	// it was not.
	s.notifyDriver(ctx, order, disputeID)

	return disputeID, nil
}

// notifyDriver is best-effort. It skips quietly when there is no courier on the
// order (a ride cancelled before assignment) or no notifier wired.
func (s *RideLostItemService) notifyDriver(ctx context.Context, order *domain.Order, disputeID string) {
	if s.driverNotifier == nil || order == nil || order.CourierID == nil || *order.CourierID == "" {
		return
	}
	if err := s.driverNotifier.NotifyDriverLostItemCase(ctx, order, *order.CourierID, disputeID); err != nil {
		slog.Warn("ride_lost_item_driver_notify_failed",
			"order_id", order.ID,
			"dispute_id", disputeID,
			"error", err,
		)
	}
}
