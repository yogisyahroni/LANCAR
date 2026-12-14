package worker

import (
	"context"
	"testing"
	"time"

	"tembus/order-service/internal/domain"
)

type monitorRepoStub struct {
	domain.OrderRepository
	pending []*domain.Order
}

func (s *monitorRepoStub) CancelExpiredOrders(context.Context, time.Duration) (int64, error) {
	return 0, nil
}

func (s *monitorRepoStub) GetPendingAssignmentOrders(context.Context, time.Duration) ([]*domain.Order, error) {
	return s.pending, nil
}

type monitorOrderServiceStub struct {
	domain.OrderService
	statuses map[string]domain.OrderStatus
}

func (s *monitorOrderServiceStub) UpdateStatus(_ context.Context, orderID string, status domain.OrderStatus) error {
	s.statuses[orderID] = status
	return nil
}

// RH-024: a ride that times out must end in cancelled_no_driver, the terminal
// state of the ride machine. no_courier_found is rejected by the ride
// transition graph, so writing it would leave the ride stuck in searching.
func TestOrderMonitorSweep_RideTimeoutEndsAsCancelledNoDriver(t *testing.T) {
	repo := &monitorRepoStub{pending: []*domain.Order{
		{ID: "ride-1", OrderNumber: "R-1", ServiceCategory: domain.CanonicalRideHailing, Status: domain.StatusSearching},
		{ID: "parcel-1", OrderNumber: "P-1", ServiceCategory: domain.CanonicalPackageOnDemand, Status: domain.StatusSearching},
	}}
	svc := &monitorOrderServiceStub{statuses: map[string]domain.OrderStatus{}}

	NewOrderMonitorWorker(repo, svc, time.Minute).sweep(context.Background())

	if got := svc.statuses["ride-1"]; got != domain.StatusCancelledNoDriver {
		t.Fatalf("ride timeout status = %q, want %q", got, domain.StatusCancelledNoDriver)
	}
	if got := svc.statuses["parcel-1"]; got != domain.StatusNoCourierFound {
		t.Fatalf("parcel timeout status = %q, want %q", got, domain.StatusNoCourierFound)
	}
}

// Rows written before the category was normalised carry only the catalog model.
func TestOrderMonitorSweep_RideModelWithoutCategoryStillEndsAsCancelledNoDriver(t *testing.T) {
	repo := &monitorRepoStub{pending: []*domain.Order{
		{ID: "ride-legacy", OrderNumber: "R-2", Model: "can_ride", Status: domain.StatusSearching},
	}}
	svc := &monitorOrderServiceStub{statuses: map[string]domain.OrderStatus{}}

	NewOrderMonitorWorker(repo, svc, time.Minute).sweep(context.Background())

	if got := svc.statuses["ride-legacy"]; got != domain.StatusCancelledNoDriver {
		t.Fatalf("legacy ride timeout status = %q, want %q", got, domain.StatusCancelledNoDriver)
	}
}
