package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"tembus/order-service/internal/domain"
)

// PARITY-2026-003: planner diuji tanpa database. Fake repository mencatat
// batch yang dibuat dan anggota yang dilepas, sehingga invarian (kapasitas,
// arah, SLA, alokasi biaya, isolasi pembatalan, kill switch) dapat dibuktikan.

type fakeConfigRepo struct {
	values map[string]string
}

func (f *fakeConfigRepo) GetConfig(context.Context, string) (*domain.SystemConfig, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeConfigRepo) GetFloatConfig(_ context.Context, key string, fallback float64) float64 {
	return fallback
}

func (f *fakeConfigRepo) GetIntConfig(_ context.Context, key string, fallback int) int {
	return fallback
}

func (f *fakeConfigRepo) GetStringConfig(_ context.Context, key, fallback string) string {
	if v, ok := f.values[key]; ok {
		return v
	}
	return fallback
}

type fakeBatchRepo struct {
	candidates []*domain.DeliveryBatchOrderSnapshot
	releasable []*domain.DeliveryBatchOrderRef
	plans      []*domain.DeliveryBatchPlan
	released   []string
	createErr  error
}

func (f *fakeBatchRepo) ListDeliveryBatchCandidates(context.Context, int) ([]*domain.DeliveryBatchOrderSnapshot, error) {
	return f.candidates, nil
}

func (f *fakeBatchRepo) CreateDeliveryBatch(_ context.Context, plan *domain.DeliveryBatchPlan) (string, error) {
	if f.createErr != nil {
		return "", f.createErr
	}
	f.plans = append(f.plans, plan)
	return "batch-" + plan.Members[0].OrderID, nil
}

func (f *fakeBatchRepo) ListReleasableDeliveryBatchOrders(context.Context) ([]*domain.DeliveryBatchOrderRef, error) {
	return f.releasable, nil
}

func (f *fakeBatchRepo) ReconcileDeliveryBatchOrder(_ context.Context, batchID, orderID string) error {
	f.released = append(f.released, batchID+"/"+orderID)
	return nil
}

type fakeSLAResolver struct {
	maxMinutes map[string]int
}

func (f *fakeSLAResolver) GetConfig(_ context.Context, model string, _ int) (*domain.SLAConfig, error) {
	if m, ok := f.maxMinutes[model]; ok {
		return &domain.SLAConfig{Model: model, LegNumber: 1, MaxMinutes: m}, nil
	}
	return nil, errors.New("no sla config")
}

func snapshot(id, model, subType, city string, lat, lng, dropLat, dropLng float64, weight, volume float64, cost int64, age time.Duration) *domain.DeliveryBatchOrderSnapshot {
	return &domain.DeliveryBatchOrderSnapshot{
		OrderID:          id,
		Model:            model,
		ServiceSubType:   subType,
		PickupCity:       city,
		MarketKey:        domain.OrderMarketKey(city, "IDR"),
		Currency:         "IDR",
		PickupLat:        lat,
		PickupLng:        lng,
		DropoffLat:       dropLat,
		DropoffLng:       dropLng,
		WeightKG:         weight,
		VolumeM3:         volume,
		CourierCostMinor: cost,
		CreatedAt:        time.Now().Add(-age),
	}
}

func newTestPlanner(repo domain.DeliveryBatchRepository, cfg map[string]string) *BatchPlanner {
	p := NewBatchPlanner(repo, &fakeConfigRepo{values: cfg}, &fakeSLAResolver{})
	p.now = func() time.Time { return time.Now() }
	return p
}

// FormBatches membentuk satu trip lintas vertical: order food dan order
// tambal ban dari market yang sama berbagi satu pickup, dan alokasi biaya per
// order sama dengan total header.
func TestBatchPlannerFormsCrossVerticalTrip(t *testing.T) {
	repo := &fakeBatchRepo{candidates: []*domain.DeliveryBatchOrderSnapshot{
		snapshot("o-food", "p2p", "food_delivery", "Jakarta Pusat", -6.18, 106.82, -6.19, 106.83, 2, 0.01, 12000, 2*time.Minute),
		snapshot("o-ban", "tambal_ban_motor", "", "Jakarta Pusat", -6.18, 106.82, -6.185, 106.825, 3, 0.02, 15000, 3*time.Minute),
		snapshot("o-solo", "tembus_instant", "", "Bandung", -6.90, 107.60, -6.91, 107.61, 1, 0.01, 9000, 1*time.Minute),
	}}

	formed, err := newTestPlanner(repo, nil).FormBatches(context.Background())
	if err != nil {
		t.Fatalf("FormBatches: %v", err)
	}
	if formed != 1 || len(repo.plans) != 1 {
		t.Fatalf("want 1 batch, got formed=%d plans=%d", formed, len(repo.plans))
	}

	plan := repo.plans[0]
	if len(plan.Members) != 2 {
		t.Fatalf("want 2 members, got %d", len(plan.Members))
	}
	verticals := map[string]bool{}
	var sum int64
	for _, m := range plan.Members {
		verticals[m.Vertical] = true
		sum += m.CourierCostMinor
		if m.SequenceNo <= 0 {
			t.Fatalf("member %s has no sequence", m.OrderID)
		}
	}
	if !verticals["food_delivery"] || !verticals["tambal_ban"] {
		t.Fatalf("want cross-vertical members, got %v", verticals)
	}
	if sum != plan.TotalCourierCostMinor {
		t.Fatalf("cost allocation %d != header total %d", sum, plan.TotalCourierCostMinor)
	}
	if plan.RouteDistanceKM <= 0 {
		t.Fatalf("want positive route distance, got %v", plan.RouteDistanceKM)
	}
	for _, m := range plan.Members {
		if m.OrderID == "o-solo" {
			t.Fatalf("order from another market must not join the trip")
		}
	}
}

func TestBatchPlannerRespectsGlobalKillSwitch(t *testing.T) {
	repo := &fakeBatchRepo{candidates: []*domain.DeliveryBatchOrderSnapshot{
		snapshot("a", "p2p", "food_delivery", "Jakarta Pusat", -6.18, 106.82, -6.19, 106.83, 1, 0.01, 100, time.Minute),
		snapshot("b", "tambal_ban_motor", "", "Jakarta Pusat", -6.18, 106.82, -6.185, 106.825, 1, 0.01, 100, time.Minute),
	}}

	formed, err := newTestPlanner(repo, map[string]string{
		domain.DeliveryBatchConfigKeyEnabled: "false",
	}).FormBatches(context.Background())
	if err != nil {
		t.Fatalf("FormBatches: %v", err)
	}
	if formed != 0 || len(repo.plans) != 0 {
		t.Fatalf("kill switch off must form nothing, got formed=%d", formed)
	}
}

func TestBatchPlannerRespectsPerVerticalKillSwitch(t *testing.T) {
	repo := &fakeBatchRepo{candidates: []*domain.DeliveryBatchOrderSnapshot{
		snapshot("a", "p2p", "food_delivery", "Jakarta Pusat", -6.18, 106.82, -6.19, 106.83, 1, 0.01, 100, time.Minute),
		snapshot("b", "tambal_ban_motor", "", "Jakarta Pusat", -6.18, 106.82, -6.185, 106.825, 1, 0.01, 100, time.Minute),
		snapshot("c", "tambal_ban_motor", "", "Jakarta Pusat", -6.18, 106.82, -6.184, 106.824, 1, 0.01, 100, time.Minute),
	}}

	formed, err := newTestPlanner(repo, map[string]string{
		domain.DeliveryBatchConfigKeyDisabledVerticals: "food_delivery",
	}).FormBatches(context.Background())
	if err != nil {
		t.Fatalf("FormBatches: %v", err)
	}
	if formed != 1 {
		t.Fatalf("want the tambal_ban pair to still batch, got formed=%d", formed)
	}
	for _, p := range repo.plans {
		for _, m := range p.Members {
			if m.Vertical == "food_delivery" {
				t.Fatalf("food_delivery is disabled but still batched")
			}
		}
	}
}

func TestBatchPlannerRespectsPerMarketKillSwitch(t *testing.T) {
	repo := &fakeBatchRepo{candidates: []*domain.DeliveryBatchOrderSnapshot{
		snapshot("a", "p2p", "", "Jakarta Pusat", -6.18, 106.82, -6.19, 106.83, 1, 0.01, 100, time.Minute),
		snapshot("b", "p2p", "", "Jakarta Pusat", -6.18, 106.82, -6.185, 106.825, 1, 0.01, 100, time.Minute),
	}}

	formed, err := newTestPlanner(repo, map[string]string{
		domain.DeliveryBatchConfigKeyDisabledMarkets: "JAKARTA PUSAT",
	}).FormBatches(context.Background())
	if err != nil {
		t.Fatalf("FormBatches: %v", err)
	}
	if formed != 0 {
		t.Fatalf("disabled market must not batch, got formed=%d", formed)
	}
}

// Order yang tidak layak (mis. sudah lewat SLA milik modelnya) dilewati tanpa
// membatalkan anggota lain yang sah.
func TestBatchPlannerSkipsStaleOrderWithoutDroppingMembers(t *testing.T) {
	repo := &fakeBatchRepo{candidates: []*domain.DeliveryBatchOrderSnapshot{
		snapshot("fresh-a", "p2p", "", "Jakarta Pusat", -6.18, 106.82, -6.19, 106.83, 1, 0.01, 100, time.Minute),
		snapshot("fresh-b", "p2p", "", "Jakarta Pusat", -6.18, 106.82, -6.185, 106.825, 1, 0.01, 100, time.Minute),
		snapshot("stale", "p2p", "", "Jakarta Pusat", -6.18, 106.82, -6.184, 106.824, 1, 0.01, 100, 5*time.Hour),
	}}

	planner := NewBatchPlanner(repo, &fakeConfigRepo{values: map[string]string{}}, &fakeSLAResolver{
		maxMinutes: map[string]int{"p2p": 45},
	})
	if formed, err := planner.FormBatches(context.Background()); err != nil || formed != 1 {
		t.Fatalf("want 1 batch skipping the stale order, got formed=%d err=%v", formed, err)
	}
	for _, m := range repo.plans[0].Members {
		if m.OrderID == "stale" {
			t.Fatalf("stale order must not join a trip")
		}
	}
}

// CreateDeliveryBatch gagal (order sudah diambil worker lain) tidak boleh
// menandai order tersebut sebagai terpakai.
func TestBatchPlannerLeavesOrdersUnclaimedOnCreateFailure(t *testing.T) {
	repo := &fakeBatchRepo{
		createErr: errors.New("order is no longer batchable"),
		candidates: []*domain.DeliveryBatchOrderSnapshot{
			snapshot("a", "p2p", "", "Jakarta Pusat", -6.18, 106.82, -6.19, 106.83, 1, 0.01, 100, time.Minute),
			snapshot("b", "p2p", "", "Jakarta Pusat", -6.18, 106.82, -6.185, 106.825, 1, 0.01, 100, time.Minute),
		},
	}
	if formed, err := newTestPlanner(repo, nil).FormBatches(context.Background()); err != nil || formed != 0 {
		t.Fatalf("want 0 formed on create failure, got %d err=%v", formed, err)
	}
}

// Satu order batal melepas anggotanya saja; anggota lain tetap di batch.
func TestBatchPlannerReconcileReleasesOnlyAffectedOrder(t *testing.T) {
	repo := &fakeBatchRepo{releasable: []*domain.DeliveryBatchOrderRef{
		{BatchID: "batch-1", OrderID: "b"},
	}}

	released, err := newTestPlanner(repo, nil).ReconcileBatches(context.Background())
	if err != nil {
		t.Fatalf("ReconcileBatches: %v", err)
	}
	if released != 1 || len(repo.released) != 1 || repo.released[0] != "batch-1/b" {
		t.Fatalf("want only batch-1/b released, got %v", repo.released)
	}
}

// Capacity adalah batas server-side: order ke-5 tidak ikut walau market sama.
func TestBatchPlannerEnforcesMaxOrders(t *testing.T) {
	candidates := make([]*domain.DeliveryBatchOrderSnapshot, 0, 5)
	for i := 0; i < 5; i++ {
		id := string(rune('a' + i))
		candidates = append(candidates, snapshot(id, "p2p", "", "Jakarta Pusat", -6.18, 106.82, -6.1850, 106.8250, 1, 0.01, 100, time.Minute))
	}
	repo := &fakeBatchRepo{candidates: candidates}

	if _, err := newTestPlanner(repo, nil).FormBatches(context.Background()); err != nil {
		t.Fatalf("FormBatches: %v", err)
	}
	if len(repo.plans) != 1 {
		t.Fatalf("want 1 batch, got %d", len(repo.plans))
	}
	if got := len(repo.plans[0].Members); got != 4 {
		t.Fatalf("want MaxOrders=4 members, got %d", got)
	}
}
