package service_test

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"testing"

	_ "github.com/lib/pq"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/repository"
	"tembus/order-service/internal/service"
	"tembus/pkg/actors"
)

// Skenario level 2: dua driver menekan terima untuk order ride yang sama pada
// saat yang sama. Hanya satu yang boleh menang; yang kalah mendapat konflik,
// bukan accept kedua. Dijalankan di PostgreSQL nyata dengan row lock dan
// indeks idempotensi produksi.

// raceScenarioRepo membaca order langsung dari tabel tanpa join merchant atau
// PostGIS, dan menahan dua pembacaan pertama sampai keduanya selesai membaca
// status 'searching'. Itu membuat balapan deterministik tanpa sleep.
type raceScenarioRepo struct {
	domain.OrderRepository
	transition domain.OrderTransitionRepository
	db         *sql.DB

	mu           sync.Mutex
	initialReads int
	release      chan struct{}
}

func (r *raceScenarioRepo) GetByID(ctx context.Context, id string) (*domain.Order, error) {
	order, err := r.load(ctx, id)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	if r.initialReads < 2 {
		r.initialReads++
		if r.initialReads == 2 {
			close(r.release)
		}
		r.mu.Unlock()
		<-r.release
		return order, nil
	}
	r.mu.Unlock()
	return order, nil
}

func (r *raceScenarioRepo) TransitionOrder(ctx context.Context, req domain.OrderTransitionRequest) (domain.OrderTransitionResult, error) {
	return r.transition.TransitionOrder(ctx, req)
}

func (r *raceScenarioRepo) TransitionOrderBatch(ctx context.Context, requests []domain.OrderTransitionRequest) ([]domain.OrderTransitionResult, error) {
	return r.transition.TransitionOrderBatch(ctx, requests)
}

func (r *raceScenarioRepo) load(ctx context.Context, id string) (*domain.Order, error) {
	var o domain.Order
	var status string
	var batchID, courierID sql.NullString
	err := r.db.QueryRowContext(ctx, `
		SELECT o.id::text, o.customer_id::text, o.status, COALESCE(o.service_category, ''),
		       COALESCE(o.model, ''), COALESCE(o.service_sub_type, ''), o.batch_id::text,
		       (SELECT ol.courier_id::text FROM order_legs ol
		         WHERE ol.order_id = o.id AND ol.leg_number = 1)
		  FROM orders o WHERE o.id = $1`, id).
		Scan(&o.ID, &o.CustomerID, &status, &o.ServiceCategory, &o.Model, &o.ServiceSubType, &batchID, &courierID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	o.Status = domain.OrderStatus(status)
	if batchID.Valid {
		value := batchID.String
		o.BatchID = &value
	}
	if courierID.Valid {
		value := courierID.String
		o.CourierID = &value
	}
	return &o, nil
}

type raceScenarioEvents struct {
	domain.OrderEventRepository
	mu   sync.Mutex
	sent []domain.OrderEvent
}

func (f *raceScenarioEvents) SaveEvent(_ context.Context, event domain.OrderEvent) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, event)
	return nil
}

type raceScenarioBus struct {
	domain.EventBus
	mu        sync.Mutex
	published int
}

func (f *raceScenarioBus) Publish(context.Context, string, interface{}) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.published++
	return nil
}

type raceScenarioNotify struct {
	domain.NotificationService
	mu   sync.Mutex
	sent []domain.NotificationRequest
}

func (f *raceScenarioNotify) Send(_ context.Context, req domain.NotificationRequest) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, req)
	return nil
}

func TestRideAcceptRaceTwoDriversScenario(t *testing.T) {
	s := actors.NewSchema(t, "TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL", rideRaceDDL()...)

	customer := actors.NewActor("customer")
	driverA := actors.NewActor("courier")
	driverB := actors.NewActor("courier")
	orderID := actors.NewUUID()

	s.Exec(`INSERT INTO orders (id, customer_id, status, service_category, model,
		base_price_minor, total_price_minor, base_price_idr, total_price_idr)
		VALUES ($1, $2, 'searching', 'ride_hailing', 'ride', 25000, 25000, 25000, 25000)`,
		orderID, customer.ID)
	s.Exec(`INSERT INTO order_legs (id, order_id, leg_number, status) VALUES ($1, $2, 1, 'pending')`,
		actors.NewUUID(), orderID)

	base := repository.NewPostgresRepository(s.DB, s.DB, nil)
	repo := &raceScenarioRepo{
		OrderRepository: base,
		transition:      base,
		db:              s.DB,
		release:         make(chan struct{}),
	}
	events := &raceScenarioEvents{}
	bus := &raceScenarioBus{}
	notify := &raceScenarioNotify{}
	svc := service.NewOrderService(repo, events, nil, nil, nil, bus, nil, nil, notify, nil, nil, nil)

	type outcome struct {
		courier string
		err     error
	}
	start := make(chan struct{})
	results := make(chan outcome, 2)
	for _, driver := range []actors.Actor{driverA, driverB} {
		go func(courier actors.Actor) {
			<-start
			results <- outcome{courier: courier.ID, err: svc.AcceptOrder(context.Background(), orderID, courier.ID)}
		}(driver)
	}
	close(start)

	var winner, loser string
	for i := 0; i < 2; i++ {
		result := <-results
		switch {
		case result.err == nil:
			if winner != "" {
				t.Fatalf("two couriers won the same ride: %s and %s", winner, result.courier)
			}
			winner = result.courier
		case errors.Is(result.err, domain.ErrOrderAlreadyAssigned):
			if loser != "" {
				t.Fatalf("two couriers received conflict: %s and %s", loser, result.courier)
			}
			loser = result.courier
		default:
			t.Fatalf("courier %s got unexpected error: %v", result.courier, result.err)
		}
	}
	if winner == "" || loser == "" {
		t.Fatalf("want one winner and one loser, got winner=%q loser=%q", winner, loser)
	}

	if got := s.String(`SELECT status FROM orders WHERE id = $1`, orderID); got != "accepted" {
		t.Fatalf("order status = %q, want accepted", got)
	}
	if got := s.Int(`SELECT state_version FROM orders WHERE id = $1`, orderID); got != 2 {
		t.Fatalf("state_version = %d, want 2 (single transition)", got)
	}
	if got := s.String(`SELECT courier_id::text FROM order_legs WHERE order_id = $1 AND leg_number = 1`, orderID); got != winner {
		t.Fatalf("execution leg courier = %q, want winner %q", got, winner)
	}
	if got := s.String(`SELECT status FROM order_legs WHERE order_id = $1 AND leg_number = 1`, orderID); got != "assigned" {
		t.Fatalf("execution leg status = %q, want assigned", got)
	}
	if got := s.Int(`SELECT COUNT(*) FROM order_events WHERE order_id = $1 AND event_type = 'order.transition'`, orderID); got != 1 {
		t.Fatalf("transition events = %d, want 1", got)
	}
	if got := s.String(`SELECT actor_id FROM order_events WHERE order_id = $1 AND event_type = 'order.transition'`, orderID); got != winner {
		t.Fatalf("transition actor = %q, want winner %q", got, winner)
	}
	if got := s.String(`SELECT from_status FROM order_events WHERE order_id = $1 AND event_type = 'order.transition'`, orderID); got != "searching" {
		t.Fatalf("transition from_status = %q, want searching", got)
	}
	if got := s.Int(`SELECT COUNT(*) FROM order_events WHERE idempotency_key = $1`, "courier-accept:"+orderID+":"+loser); got != 0 {
		t.Fatalf("loser has %d idempotency events, want 0", got)
	}
	if len(events.sent) != 1 || bus.published != 1 || len(notify.sent) != 1 {
		t.Fatalf("winner side effects = events:%d bus:%d notify:%d, want 1 each", len(events.sent), bus.published, len(notify.sent))
	}
	if notify.sent[0].UserID != customer.ID {
		t.Fatalf("notification target = %q, want customer %q", notify.sent[0].UserID, customer.ID)
	}

	// Retry oleh pemenang harus idempoten dan tidak menulis event kedua.
	if err := svc.AcceptOrder(context.Background(), orderID, winner); err != nil {
		t.Fatalf("winner retry failed: %v", err)
	}
	if err := svc.AcceptOrder(context.Background(), orderID, loser); !errors.Is(err, domain.ErrOrderAlreadyAssigned) {
		t.Fatalf("loser retry error = %v, want ErrOrderAlreadyAssigned", err)
	}
	if got := s.Int(`SELECT COUNT(*) FROM order_events WHERE order_id = $1`, orderID); got != 1 {
		t.Fatalf("events after retries = %d, want 1", got)
	}
	if len(events.sent) != 1 || bus.published != 1 || len(notify.sent) != 1 {
		t.Fatalf("retries repeated side effects: events:%d bus:%d notify:%d", len(events.sent), bus.published, len(notify.sent))
	}
}
