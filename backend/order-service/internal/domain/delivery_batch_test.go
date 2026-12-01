package domain

import (
	"testing"
	"time"
)

func batchCandidate(id, vertical string, dropLat, dropLng float64, weightKG, volumeM3 float64, cost int64, deadline time.Time) DeliveryBatchCandidate {
	return DeliveryBatchCandidate{
		OrderID:          id,
		Vertical:         vertical,
		MarketKey:        "jakarta pusat",
		Currency:         "IDR",
		PickupLat:        -6.2000,
		PickupLng:        106.8166,
		DropoffLat:       dropLat,
		DropoffLng:       dropLng,
		WeightKG:         weightKG,
		VolumeM3:         volumeM3,
		LegDistanceKM:    1.5,
		SLADeadline:      deadline,
		CourierCostMinor: cost,
	}
}

func TestTryFormDeliveryBatchCrossVertical(t *testing.T) {
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	deadline := now.Add(90 * time.Minute)
	cfg := DefaultDeliveryBatchConfig()

	seed := batchCandidate("order-food", "food_delivery", -6.2000, 106.8300, 1.2, 0.010, 12000, deadline)
	others := []DeliveryBatchCandidate{
		batchCandidate("order-instant", "instant", -6.1950, 106.8320, 2.5, 0.020, 15000, deadline),
		batchCandidate("order-towing", "towing", -6.2030, 106.8290, 0.0, 0.000, 40000, deadline),
	}

	plan, ok := TryFormDeliveryBatch(seed, others, cfg, now)
	if !ok {
		t.Fatalf("expected cross-vertical batch to form")
	}
	if len(plan.Members) != 3 {
		t.Fatalf("expected 3 members, got %d", len(plan.Members))
	}
	verticals := map[string]bool{}
	var allocated int64
	for i, m := range plan.Members {
		verticals[m.Vertical] = true
		allocated += m.CourierCostMinor
		if m.SequenceNo != i+1 {
			t.Fatalf("member %s sequence %d, want %d", m.OrderID, m.SequenceNo, i+1)
		}
	}
	if len(verticals) != 3 {
		t.Fatalf("expected 3 distinct verticals, got %v", verticals)
	}
	if allocated != plan.TotalCourierCostMinor {
		t.Fatalf("allocation sum %d != batch total %d", allocated, plan.TotalCourierCostMinor)
	}
	if plan.TotalCourierCostMinor != 67000 {
		t.Fatalf("batch total %d, want 67000", plan.TotalCourierCostMinor)
	}
	if plan.RouteDistanceKM <= 0 || plan.MaxETAMinutes <= 0 {
		t.Fatalf("route distance/ETA not computed: %v / %v", plan.RouteDistanceKM, plan.MaxETAMinutes)
	}
}

func TestTryFormDeliveryBatchNeedsTwoMembers(t *testing.T) {
	now := time.Now()
	cfg := DefaultDeliveryBatchConfig()
	seed := batchCandidate("solo", "instant", -6.2000, 106.8300, 1, 0.01, 10000, now.Add(time.Hour))

	if plan, ok := TryFormDeliveryBatch(seed, nil, cfg, now); ok || plan != nil {
		t.Fatalf("single order must not form a batch")
	}
}

func TestTryFormDeliveryBatchRespectsCapacity(t *testing.T) {
	now := time.Now()
	deadline := now.Add(2 * time.Hour)

	t.Run("max orders", func(t *testing.T) {
		cfg := DefaultDeliveryBatchConfig()
		cfg.MaxOrders = 2
		seed := batchCandidate("a", "instant", -6.2000, 106.8300, 1, 0.01, 10000, deadline)
		others := []DeliveryBatchCandidate{
			batchCandidate("b", "instant", -6.1995, 106.8305, 1, 0.01, 10000, deadline),
			batchCandidate("c", "instant", -6.1990, 106.8310, 1, 0.01, 10000, deadline),
		}
		plan, ok := TryFormDeliveryBatch(seed, others, cfg, now)
		if !ok || len(plan.Members) != 2 {
			t.Fatalf("expected exactly 2 members, got ok=%v plan=%+v", ok, plan)
		}
	})

	t.Run("weight", func(t *testing.T) {
		cfg := DefaultDeliveryBatchConfig()
		cfg.MaxWeightKG = 10
		seed := batchCandidate("a", "instant", -6.2000, 106.8300, 6, 0.01, 10000, deadline)
		others := []DeliveryBatchCandidate{
			batchCandidate("b", "instant", -6.1995, 106.8305, 6, 0.01, 10000, deadline),
		}
		if _, ok := TryFormDeliveryBatch(seed, others, cfg, now); ok {
			t.Fatalf("overweight combination must be rejected")
		}
	})

	t.Run("volume", func(t *testing.T) {
		cfg := DefaultDeliveryBatchConfig()
		cfg.MaxVolumeM3 = 0.02
		seed := batchCandidate("a", "instant", -6.2000, 106.8300, 1, 0.015, 10000, deadline)
		others := []DeliveryBatchCandidate{
			batchCandidate("b", "instant", -6.1995, 106.8305, 1, 0.015, 10000, deadline),
		}
		if _, ok := TryFormDeliveryBatch(seed, others, cfg, now); ok {
			t.Fatalf("over-volume combination must be rejected")
		}
	})

	t.Run("stops", func(t *testing.T) {
		cfg := DefaultDeliveryBatchConfig()
		cfg.MaxStops = 2
		seed := batchCandidate("a", "instant", -6.2000, 106.8300, 1, 0.01, 10000, deadline)
		others := []DeliveryBatchCandidate{
			batchCandidate("b", "instant", -6.1995, 106.8305, 1, 0.01, 10000, deadline),
			batchCandidate("c", "instant", -6.1990, 106.8310, 1, 0.01, 10000, deadline),
		}
		plan, ok := TryFormDeliveryBatch(seed, others, cfg, now)
		if !ok || len(plan.Members) != 2 || plan.StopCount != 2 {
			t.Fatalf("expected 2 members and 2 stops, got ok=%v %+v", ok, plan)
		}
	})
}

func TestTryFormDeliveryBatchRejectsOppositeDirection(t *testing.T) {
	now := time.Now()
	deadline := now.Add(2 * time.Hour)
	cfg := DefaultDeliveryBatchConfig()

	seed := batchCandidate("east", "instant", -6.2000, 106.8300, 1, 0.01, 10000, deadline)
	others := []DeliveryBatchCandidate{
		batchCandidate("west", "instant", -6.2000, 106.8000, 1, 0.01, 10000, deadline),
	}

	if _, ok := TryFormDeliveryBatch(seed, others, cfg, now); ok {
		t.Fatalf("dropoff in the opposite direction must be rejected")
	}
}

func TestTryFormDeliveryBatchRejectsSLAViolation(t *testing.T) {
	now := time.Now()
	cfg := DefaultDeliveryBatchConfig()

	seed := batchCandidate("ok", "instant", -6.2000, 106.8300, 1, 0.01, 10000, now.Add(2*time.Hour))
	others := []DeliveryBatchCandidate{
		batchCandidate("late", "instant", -6.1995, 106.8305, 1, 0.01, 10000, now.Add(1*time.Minute)),
	}

	if _, ok := TryFormDeliveryBatch(seed, others, cfg, now); ok {
		t.Fatalf("member whose SLA cannot be met must be rejected")
	}
}

func TestTryFormDeliveryBatchRespectsKillSwitch(t *testing.T) {
	now := time.Now()
	deadline := now.Add(time.Hour)
	cfg := DefaultDeliveryBatchConfig()
	cfg.Enabled = false

	seed := batchCandidate("a", "instant", -6.2000, 106.8300, 1, 0.01, 10000, deadline)
	others := []DeliveryBatchCandidate{batchCandidate("b", "instant", -6.1995, 106.8305, 1, 0.01, 10000, deadline)}

	if _, ok := TryFormDeliveryBatch(seed, others, cfg, now); ok {
		t.Fatalf("disabled batching must not form a batch")
	}
}

func TestTryFormDeliveryBatchRejectsMixedMarketAndCurrency(t *testing.T) {
	now := time.Now()
	deadline := now.Add(time.Hour)
	cfg := DefaultDeliveryBatchConfig()

	seed := batchCandidate("a", "instant", -6.2000, 106.8300, 1, 0.01, 10000, deadline)
	otherMarket := batchCandidate("b", "instant", -6.1995, 106.8305, 1, 0.01, 10000, deadline)
	otherMarket.MarketKey = "bandung"
	otherCurrency := batchCandidate("c", "instant", -6.1990, 106.8310, 1, 0.01, 10000, deadline)
	otherCurrency.Currency = "USD"

	if _, ok := TryFormDeliveryBatch(seed, []DeliveryBatchCandidate{otherMarket, otherCurrency}, cfg, now); ok {
		t.Fatalf("batch must stay inside one market and one currency")
	}
}

func TestNormalizeDeliveryBatchConfig(t *testing.T) {
	if _, ok := DefaultDeliveryBatchConfig().Normalize(); !ok {
		t.Fatalf("default config must be valid")
	}
	cases := []DeliveryBatchConfig{
		{MaxOrders: 1, MaxStops: 4, MaxWeightKG: 1, MaxVolumeM3: 1, MaxBearingSpreadDeg: 10, AverageSpeedKMH: 10},
		{MaxOrders: 4, MaxStops: 4, MaxWeightKG: 0, MaxVolumeM3: 1, MaxBearingSpreadDeg: 10, AverageSpeedKMH: 10},
		{MaxOrders: 4, MaxStops: 4, MaxWeightKG: 1, MaxVolumeM3: 0, MaxBearingSpreadDeg: 10, AverageSpeedKMH: 10},
		{MaxOrders: 4, MaxStops: 4, MaxWeightKG: 1, MaxVolumeM3: 1, MaxBearingSpreadDeg: 0, AverageSpeedKMH: 10},
		{MaxOrders: 4, MaxStops: 4, MaxWeightKG: 1, MaxVolumeM3: 1, MaxBearingSpreadDeg: 10, AverageSpeedKMH: 0},
	}
	for i, c := range cases {
		if _, ok := c.Normalize(); ok {
			t.Fatalf("case %d should be invalid: %+v", i, c)
		}
	}
}

func TestBearingSpreadDeg(t *testing.T) {
	if got := bearingSpreadDeg([]float64{85, 95, 100}); got != 15 {
		t.Fatalf("spread %v, want 15", got)
	}
	if got := bearingSpreadDeg([]float64{350, 10}); got != 20 {
		t.Fatalf("wrap-around spread %v, want 20", got)
	}
	if got := bearingSpreadDeg([]float64{90, 270}); got != 180 {
		t.Fatalf("opposite spread %v, want 180", got)
	}
}

func TestDeliveryBatchReleasesCourier(t *testing.T) {
	release := []OrderStatus{StatusCancelled, StatusFailedDelivery, StatusNoCourierFound, StatusReturnToSender}
	for _, s := range release {
		if !DeliveryBatchReleasesCourier(s) {
			t.Fatalf("%s must release the courier", s)
		}
	}
	for _, s := range []OrderStatus{StatusSearching, StatusAssigned, StatusDelivering, StatusDelivered} {
		if DeliveryBatchReleasesCourier(s) {
			t.Fatalf("%s must keep the trip", s)
		}
	}
}

func TestRecomputeDeliveryBatchTotals(t *testing.T) {
	count, weight, volume, cost := RecomputeDeliveryBatchTotals([]DeliveryBatchMemberCost{
		{OrderID: "a", WeightKG: 1.5, VolumeM3: 0.02, CourierCostMinor: 12000},
		{OrderID: "b", WeightKG: 2.5, VolumeM3: 0.03, CourierCostMinor: 15000},
	})
	if count != 2 || weight != 4 || volume != 0.05 || cost != 27000 {
		t.Fatalf("got count=%d weight=%v volume=%v cost=%d", count, weight, volume, cost)
	}

	count, _, _, cost = RecomputeDeliveryBatchTotals([]DeliveryBatchMemberCost{
		{OrderID: "a", WeightKG: 1, CourierCostMinor: 100},
		{OrderID: "b", WeightKG: 1, CourierCostMinor: -1},
	})
	if count != 1 || cost != 100 {
		t.Fatalf("negative allocation must be skipped, got count=%d cost=%d", count, cost)
	}
}

func TestDeliveryBatchVertical(t *testing.T) {
	cases := []struct {
		model, sub, want string
	}{
		{"p2p|food_delivery", "food_delivery", "food_delivery"},
		{"p2p", "", "instant"},
		{"tembus_instant", "", "instant"},
		{"", "food_delivery", "food_delivery"},
		{"p2p|tambal_ban_motor", "tambal_ban_motor", "tambal_ban"},
		{"p2p|towing_motor", "towing_motor", "towing"},
		{"tembus_mobil", "", "tembus_mobil"},
		{"hub_and_spoke", "", "hub_and_spoke"},
		{"", "", "unknown"},
	}
	for _, c := range cases {
		if got := DeliveryBatchVertical(c.model, c.sub); got != c.want {
			t.Fatalf("vertical(%q,%q)=%q, want %q", c.model, c.sub, got, c.want)
		}
	}
}

func TestOrderMarketKey(t *testing.T) {
	if got := OrderMarketKey("Jakarta Pusat", "IDR"); got != "jakarta pusat" {
		t.Fatalf("got %q", got)
	}
	if got := OrderMarketKey("  ", "idr"); got != "currency:IDR" {
		t.Fatalf("got %q", got)
	}
	if got := OrderMarketKey("", ""); got != "unknown" {
		t.Fatalf("got %q", got)
	}
}
