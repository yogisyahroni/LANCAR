package service

import (
	"context"
	"errors"
	"sync"
	"testing"

	"tembus/order-service/internal/domain"
)

// acceptRepoStub emulates the row-lock contract of TransitionOrderBatch in
// memory: the first accept wins, later ones observe the accepted order and
// return a non-applied result. Real row-lock atomicity is proven against
// PostgreSQL in the repository integration test.
type acceptRepoStub struct {
	domain.OrderRepository

	mu            sync.Mutex
	orders        map[string]*domain.Order
	versions      map[string]int64
	failOrderID   string
	batchCalls    int
	transitionIDs []string
}

func newAcceptRepoStub(orders ...*domain.Order) *acceptRepoStub {
	stub := &acceptRepoStub{
		orders:   make(map[string]*domain.Order, len(orders)),
		versions: make(map[string]int64, len(orders)),
	}
	for _, o := range orders {
		copied := *o
		stub.orders[o.ID] = &copied
		stub.versions[o.ID] = 1
	}
	return stub
}

func (s *acceptRepoStub) GetByID(_ context.Context, id string) (*domain.Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	order, ok := s.orders[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	copied := *order
	return &copied, nil
}

func (s *acceptRepoStub) GetByBatchID(_ context.Context, batchID string) ([]*domain.Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var result []*domain.Order
	for _, order := range s.orders {
		if order.BatchID != nil && *order.BatchID == batchID {
			copied := *order
			result = append(result, &copied)
		}
	}
	return result, nil
}

func (s *acceptRepoStub) TransitionOrder(ctx context.Context, request domain.OrderTransitionRequest) (domain.OrderTransitionResult, error) {
	results, err := s.TransitionOrderBatch(ctx, []domain.OrderTransitionRequest{request})
	if err != nil {
		return domain.OrderTransitionResult{}, err
	}
	return results[0], nil
}

func (s *acceptRepoStub) TransitionOrderBatch(_ context.Context, requests []domain.OrderTransitionRequest) ([]domain.OrderTransitionResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.batchCalls++
	for _, request := range requests {
		if request.OrderID == s.failOrderID {
			return nil, errors.New("injected batch failure")
		}
	}

	results := make([]domain.OrderTransitionResult, 0, len(requests))
	for _, request := range requests {
		order, ok := s.orders[request.OrderID]
		if !ok {
			return nil, domain.ErrNotFound
		}
		result := domain.OrderTransitionResult{
			OrderID:        order.ID,
			PreviousStatus: order.Status,
			Status:         order.Status,
			StateVersion:   s.versions[order.ID],
		}
		if order.Status == request.TargetStatus {
			results = append(results, result)
			continue
		}
		if order.Status != domain.StatusSearching && order.Status != domain.StatusFailedDelivery {
			return nil, &domain.InvalidOrderTransitionError{Current: order.Status, Target: request.TargetStatus, Actor: request.Actor}
		}
		order.Status = request.TargetStatus
		if request.CourierID != "" {
			courierID := request.CourierID
			order.CourierID = &courierID
		}
		s.versions[order.ID]++
		result.Applied = true
		result.Status = order.Status
		result.StateVersion = s.versions[order.ID]
		s.transitionIDs = append(s.transitionIDs, request.IdempotencyKey)
		results = append(results, result)
	}
	return results, nil
}

type acceptEventRepoStub struct {
	domain.OrderEventRepository
	mu     sync.Mutex
	events []domain.OrderEvent
}

func (s *acceptEventRepoStub) SaveEvent(_ context.Context, event domain.OrderEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, event)
	return nil
}

func (s *acceptEventRepoStub) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.events)
}

type acceptEventBusStub struct {
	domain.EventBus
}

func (s *acceptEventBusStub) Publish(context.Context, string, interface{}) error { return nil }

func (s *acceptEventBusStub) Subscribe(context.Context, string) (<-chan string, error) {
	return nil, nil
}

type acceptNotificationStub struct {
	domain.NotificationService
}

func (s *acceptNotificationStub) Send(context.Context, domain.NotificationRequest) error { return nil }

func newAcceptTestService(repo domain.OrderRepository) (*orderServiceImpl, *acceptEventRepoStub) {
	events := &acceptEventRepoStub{}
	svc := &orderServiceImpl{
		orderServiceRepoDeps: orderServiceRepoDeps{orderRepo: repo, eventRepo: events},
		orderServicePlatformDeps: orderServicePlatformDeps{
			eventBus:        &acceptEventBusStub{},
			notificationSvc: &acceptNotificationStub{},
		},
	}
	return svc, events
}

func TestAcceptOrderWinnerRetryIsIdempotent(t *testing.T) {
	winner := "courier-winner"
	repo := newAcceptRepoStub(&domain.Order{ID: "order-1", CustomerID: "customer-1", Status: domain.StatusAccepted, CourierID: &winner})
	svc, events := newAcceptTestService(repo)

	if err := svc.AcceptOrder(context.Background(), "order-1", winner); err != nil {
		t.Fatalf("winner retry should succeed, got %v", err)
	}
	if repo.batchCalls != 0 {
		t.Fatalf("winner retry must not write another transition, batch calls=%d", repo.batchCalls)
	}
	if events.count() != 0 {
		t.Fatalf("winner retry must not emit duplicate events, got %d", events.count())
	}
}

func TestAcceptOrderConcurrentCouriersExactlyOneWins(t *testing.T) {
	repo := newAcceptRepoStub(&domain.Order{ID: "order-1", CustomerID: "customer-1", Status: domain.StatusSearching})
	svc, events := newAcceptTestService(repo)

	const couriers = 6
	var wg sync.WaitGroup
	errs := make([]error, couriers)
	for i := 0; i < couriers; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			errs[index] = svc.AcceptOrder(context.Background(), "order-1", "courier-"+string(rune('a'+index)))
		}(i)
	}
	wg.Wait()

	winners := 0
	for index, err := range errs {
		switch {
		case err == nil:
			winners++
		case errors.Is(err, domain.ErrOrderAlreadyAssigned):
		default:
			t.Fatalf("courier %d got unexpected error: %v", index, err)
		}
	}
	if winners != 1 {
		t.Fatalf("expected exactly one winner, got %d", winners)
	}

	order, err := repo.GetByID(context.Background(), "order-1")
	if err != nil {
		t.Fatalf("read order: %v", err)
	}
	if order.Status != domain.StatusAccepted || order.CourierID == nil {
		t.Fatalf("order must end accepted with a courier, got status=%s courier=%v", order.Status, order.CourierID)
	}
	if repo.versions["order-1"] != 2 {
		t.Fatalf("expected exactly one state_version increment, got %d", repo.versions["order-1"])
	}
	if events.count() != 1 {
		t.Fatalf("expected one accept event, got %d", events.count())
	}
}

func TestAcceptOrderBatchFailurePropagatesAndStaysAtomic(t *testing.T) {
	batchID := "batch-1"
	repo := newAcceptRepoStub(
		&domain.Order{ID: "order-1", CustomerID: "customer-1", Status: domain.StatusSearching, BatchID: &batchID},
		&domain.Order{ID: "order-2", CustomerID: "customer-2", Status: domain.StatusSearching, BatchID: &batchID},
	)
	repo.failOrderID = "order-2"
	svc, events := newAcceptTestService(repo)

	err := svc.AcceptOrder(context.Background(), "order-1", "courier-1")
	if err == nil {
		t.Fatal("mid-batch failure must propagate to the caller")
	}
	if events.count() != 0 {
		t.Fatalf("failed batch must not publish accept events, got %d", events.count())
	}
	for _, id := range []string{"order-1", "order-2"} {
		order, readErr := repo.GetByID(context.Background(), id)
		if readErr != nil {
			t.Fatalf("read %s: %v", id, readErr)
		}
		if order.Status != domain.StatusSearching || order.CourierID != nil {
			t.Fatalf("%s must stay untouched, got status=%s courier=%v", id, order.Status, order.CourierID)
		}
	}
}

func TestAcceptOrderRejectsTerminalOrder(t *testing.T) {
	repo := newAcceptRepoStub(&domain.Order{ID: "order-1", CustomerID: "customer-1", Status: domain.StatusCancelled})
	svc, _ := newAcceptTestService(repo)

	if err := svc.AcceptOrder(context.Background(), "order-1", "courier-1"); err == nil {
		t.Fatal("cancelled order must not be accepted")
	}
	if repo.batchCalls != 0 {
		t.Fatalf("cancelled order must not reach the transition, batch calls=%d", repo.batchCalls)
	}
}

func TestAcceptOrderAcceptAfterCancelRaceNeverRevivesTerminalState(t *testing.T) {
	repo := newAcceptRepoStub(&domain.Order{ID: "order-1", CustomerID: "customer-1", Status: domain.StatusSearching})
	svc, _ := newAcceptTestService(repo)

	// The accept read the order while it was still searching; the customer
	// cancels before the transition takes the row lock.
	repo.mu.Lock()
	repo.orders["order-1"].Status = domain.StatusCancelled
	repo.mu.Unlock()

	if err := svc.AcceptOrder(context.Background(), "order-1", "courier-1"); err == nil {
		t.Fatal("accept losing the race to cancel must fail")
	}
	order, err := repo.GetByID(context.Background(), "order-1")
	if err != nil {
		t.Fatalf("read order: %v", err)
	}
	if order.Status != domain.StatusCancelled || order.CourierID != nil {
		t.Fatalf("cancelled order must stay terminal, got status=%s courier=%v", order.Status, order.CourierID)
	}
}

func TestAcceptOrderBatchConflictsWhenMemberTakenByOtherCourier(t *testing.T) {
	batchID := "batch-1"
	winner := "courier-winner"
	repo := newAcceptRepoStub(
		&domain.Order{ID: "order-1", CustomerID: "customer-1", Status: domain.StatusSearching, BatchID: &batchID},
		&domain.Order{ID: "order-2", CustomerID: "customer-2", Status: domain.StatusAccepted, CourierID: &winner, BatchID: &batchID},
	)
	svc, events := newAcceptTestService(repo)

	err := svc.AcceptOrder(context.Background(), "order-1", "courier-1")
	if !errors.Is(err, domain.ErrOrderAlreadyAssigned) {
		t.Fatalf("expected ErrOrderAlreadyAssigned, got %v", err)
	}
	if repo.batchCalls != 0 {
		t.Fatalf("conflicting batch must not write, batch calls=%d", repo.batchCalls)
	}
	order, err := repo.GetByID(context.Background(), "order-1")
	if err != nil {
		t.Fatalf("read order-1: %v", err)
	}
	if order.Status != domain.StatusSearching || order.CourierID != nil {
		t.Fatalf("order-1 must stay unaccepted, got status=%s courier=%v", order.Status, order.CourierID)
	}
	if events.count() != 0 {
		t.Fatalf("conflicting batch must not emit events, got %d", events.count())
	}
}

func TestAcceptOrderDifferentCourierOnAcceptedOrderConflicts(t *testing.T) {
	winner := "courier-winner"
	repo := newAcceptRepoStub(&domain.Order{ID: "order-1", CustomerID: "customer-1", Status: domain.StatusAccepted, CourierID: &winner})
	svc, events := newAcceptTestService(repo)

	err := svc.AcceptOrder(context.Background(), "order-1", "courier-other")
	if !errors.Is(err, domain.ErrOrderAlreadyAssigned) {
		t.Fatalf("expected ErrOrderAlreadyAssigned, got %v", err)
	}
	if events.count() != 0 {
		t.Fatalf("conflict must not emit events, got %d", events.count())
	}
}
