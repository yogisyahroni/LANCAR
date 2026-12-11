package service

import (
	"context"
	"errors"
	"fmt"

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
	orders   RideLostItemOrderReader
	lostItem domain.RideLostItemRepository
}

func NewRideLostItemService(orders RideLostItemOrderReader, lostItem domain.RideLostItemRepository) *RideLostItemService {
	return &RideLostItemService{orders: orders, lostItem: lostItem}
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
	return s.lostItem.CreateRideLostItemCase(ctx, caseRow)
}
