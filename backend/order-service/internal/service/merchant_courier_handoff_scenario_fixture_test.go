package service_test

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"testing"
	"time"

	"tembus/order-service/internal/domain"
)

// handoffScenarioRepo memuat order food secukupnya untuk ScanPackage dan
// meneruskan transisi ke repository PostgreSQL nyata.
type handoffScenarioRepo struct {
	domain.OrderRepository
	transition domain.OrderTransitionRepository
	db         *sql.DB
}

func (r *handoffScenarioRepo) GetByID(ctx context.Context, id string) (*domain.Order, error) {
	var o domain.Order
	var status, category, model, subType, serviceCode, pricingSnapshot string
	var merchantID, courierID sql.NullString
	err := r.db.QueryRowContext(ctx, `
		SELECT o.id::text, o.customer_id::text, o.status, COALESCE(o.service_category, ''),
		       COALESCE(o.model, ''), COALESCE(o.service_sub_type, ''), COALESCE(o.service_code, ''),
		       o.merchant_id::text,
		       public.ST_Y(o.pickup_location::public.geometry), public.ST_X(o.pickup_location::public.geometry),
		       public.ST_Y(o.dropoff_location::public.geometry), public.ST_X(o.dropoff_location::public.geometry),
		       COALESCE(o.pricing_snapshot::text, ''),
		       (SELECT ol.courier_id::text FROM order_legs ol
		         WHERE ol.order_id = o.id AND ol.leg_number = 1 LIMIT 1)
		  FROM orders o WHERE o.id = $1`, id).
		Scan(&o.ID, &o.CustomerID, &status, &category, &model, &subType, &serviceCode,
			&merchantID, &o.PickupLat, &o.PickupLng, &o.DropoffLat, &o.DropoffLng, &pricingSnapshot, &courierID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	o.Status = domain.OrderStatus(status)
	o.ServiceCategory = domain.CanonicalServiceCategory(category)
	o.Model = model
	o.ServiceSubType = subType
	o.ServiceCode = serviceCode
	o.PricingSnapshot = pricingSnapshot
	if merchantID.Valid {
		value := merchantID.String
		o.MerchantID = &value
	}
	if courierID.Valid {
		value := courierID.String
		o.CourierID = &value
	}
	return &o, nil
}

func (r *handoffScenarioRepo) TransitionOrder(ctx context.Context, req domain.OrderTransitionRequest) (domain.OrderTransitionResult, error) {
	return r.transition.TransitionOrder(ctx, req)
}

func (r *handoffScenarioRepo) TransitionOrderBatch(ctx context.Context, requests []domain.OrderTransitionRequest) ([]domain.OrderTransitionResult, error) {
	return r.transition.TransitionOrderBatch(ctx, requests)
}

// handoffScenarioNotify merekam notifikasi dari beberapa goroutine. Channel
// dipakai untuk menunggu notifikasi async tanpa sleep.
type handoffScenarioNotify struct {
	domain.NotificationService
	mu   sync.Mutex
	sent []domain.NotificationRequest
	ch   chan domain.NotificationRequest
}

func newHandoffScenarioNotify() *handoffScenarioNotify {
	return &handoffScenarioNotify{ch: make(chan domain.NotificationRequest, 32)}
}

func (f *handoffScenarioNotify) Send(_ context.Context, req domain.NotificationRequest) error {
	f.mu.Lock()
	f.sent = append(f.sent, req)
	f.mu.Unlock()
	f.ch <- req
	return nil
}

func (f *handoffScenarioNotify) count(match func(domain.NotificationRequest) bool) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	total := 0
	for _, req := range f.sent {
		if match(req) {
			total++
		}
	}
	return total
}

func (f *handoffScenarioNotify) waitMerchantSettlement(t *testing.T, timeout <-chan time.Time) domain.NotificationRequest {
	t.Helper()
	for {
		select {
		case req := <-f.ch:
			if req.Data["type"] == "merchant_settlement_pending" {
				return req
			}
		case <-timeout:
			t.Fatal("merchant settlement notification not received")
			return domain.NotificationRequest{}
		}
	}
}

// handoffScenarioSettlementRepo menahan kedua pengecekan idempotensi awal
// sampai keduanya melihat belum ada settlement, sehingga dua webhook benar-benar
// berlomba masuk ke Create.
type handoffScenarioSettlementRepo struct {
	domain.MerchantSettlementRepository
	mu       sync.Mutex
	arrivals int
	release  chan struct{}
}

func newHandoffScenarioSettlementRepo(base domain.MerchantSettlementRepository) *handoffScenarioSettlementRepo {
	return &handoffScenarioSettlementRepo{MerchantSettlementRepository: base, release: make(chan struct{})}
}

func (r *handoffScenarioSettlementRepo) GetByIdempotencyKey(ctx context.Context, key string) (*domain.MerchantSettlement, error) {
	existing, err := r.MerchantSettlementRepository.GetByIdempotencyKey(ctx, key)
	if err != nil || existing != nil {
		return existing, err
	}
	r.mu.Lock()
	r.arrivals++
	if r.arrivals == 2 {
		close(r.release)
	}
	r.mu.Unlock()
	select {
	case <-r.release:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return nil, nil
}
