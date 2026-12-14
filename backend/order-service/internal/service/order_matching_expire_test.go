package service

import (
	"context"
	"testing"

	"tembus/order-service/internal/domain"
)

// RH-024: the end of a search window must pick the terminal status per
// vertical. A ride ends in cancelled_no_driver (the ride machine has no
// searching→no_courier_found edge); every other vertical keeps
// no_courier_found and its generic "No Courier Found" notification.

type expireRepoStub struct {
	domain.OrderRepository
	domain.OrderTransitionRepository
	orders      map[string]*domain.Order
	transitions []domain.OrderTransitionRequest
}

func (s *expireRepoStub) GetByID(_ context.Context, id string) (*domain.Order, error) {
	return s.orders[id], nil
}

func (s *expireRepoStub) TransitionOrder(_ context.Context, request domain.OrderTransitionRequest) (domain.OrderTransitionResult, error) {
	s.transitions = append(s.transitions, request)
	before := domain.StatusSearching
	if o := s.orders[request.OrderID]; o != nil {
		before = o.Status
	}
	return domain.OrderTransitionResult{
		Applied:        true,
		OrderID:        request.OrderID,
		PreviousStatus: before,
		Status:         request.TargetStatus,
	}, nil
}

func (s *expireRepoStub) TransitionOrderBatch(context.Context, []domain.OrderTransitionRequest) ([]domain.OrderTransitionResult, error) {
	return nil, nil
}

type expireNotifyRecorder struct {
	domain.NotificationService
	sent []domain.NotificationRequest
}

func (r *expireNotifyRecorder) Send(_ context.Context, req domain.NotificationRequest) error {
	r.sent = append(r.sent, req)
	return nil
}

func newExpireSvc(orders ...*domain.Order) (*orderServiceImpl, *expireRepoStub, *expireNotifyRecorder) {
	repo := &expireRepoStub{orders: map[string]*domain.Order{}}
	for _, o := range orders {
		repo.orders[o.ID] = o
	}
	notify := &expireNotifyRecorder{}
	return &orderServiceImpl{
		orderServiceRepoDeps:     orderServiceRepoDeps{orderRepo: repo},
		orderServicePlatformDeps: orderServicePlatformDeps{notificationSvc: notify},
	}, repo, notify
}

func TestExpireUnmatchedSearchOrders_UsesRideTerminalStatusAndSkipsGenericCourierNotice(t *testing.T) {
	ride := &domain.Order{ID: "ride-1", OrderNumber: "R-1", CustomerID: "customer-ride", ServiceCategory: domain.CanonicalRideHailing, Status: domain.StatusSearching}
	parcel := &domain.Order{ID: "parcel-1", OrderNumber: "P-1", CustomerID: "customer-parcel", ServiceCategory: domain.CanonicalPackageOnDemand, Status: domain.StatusSearching}
	svc, repo, notify := newExpireSvc(ride, parcel)

	svc.expireUnmatchedSearchOrders(context.Background(), ride, []*domain.Order{ride, parcel})

	targets := map[string]domain.OrderStatus{}
	for _, tr := range repo.transitions {
		targets[tr.OrderID] = tr.TargetStatus
	}
	if got := targets[ride.ID]; got != domain.StatusCancelledNoDriver {
		t.Fatalf("ride target = %q, want %q", got, domain.StatusCancelledNoDriver)
	}
	if got := targets[parcel.ID]; got != domain.StatusNoCourierFound {
		t.Fatalf("parcel target = %q, want %q", got, domain.StatusNoCourierFound)
	}
	if len(notify.sent) != 0 {
		t.Fatalf("ride search window must not send the generic courier notice, got %+v", notify.sent)
	}
}

func TestExpireUnmatchedSearchOrders_ParcelSearchWindowKeepsGenericNotice(t *testing.T) {
	parcel := &domain.Order{ID: "parcel-1", OrderNumber: "P-1", CustomerID: "customer-parcel", ServiceCategory: domain.CanonicalPackageOnDemand, Status: domain.StatusSearching}
	svc, repo, notify := newExpireSvc(parcel)

	svc.expireUnmatchedSearchOrders(context.Background(), parcel, []*domain.Order{parcel})

	if len(repo.transitions) != 1 || repo.transitions[0].TargetStatus != domain.StatusNoCourierFound {
		t.Fatalf("parcel transitions = %+v, want one no_courier_found", repo.transitions)
	}
	if len(notify.sent) != 1 || notify.sent[0].Data["type"] != "no_courier" || notify.sent[0].UserID != parcel.CustomerID {
		t.Fatalf("parcel must keep the generic no-courier notice, got %+v", notify.sent)
	}
}
