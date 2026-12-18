package telemetry

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestMetricsRenderExposesCountersAndHitRatio(t *testing.T) {
	metrics := &Metrics{}
	metrics.RecordQuoteCacheHit()
	metrics.RecordQuoteCacheHit()
	metrics.RecordQuoteCacheMiss()
	metrics.RecordQuoteCacheCoalesced()
	metrics.RecordQuoteCacheWarm()
	metrics.RecordDispatchAvailabilityError()
	metrics.RecordDispatchAvailabilityMissingState()
	metrics.RecordDispatchAvailabilityMissingState()

	recorder := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(recorder, httptest.NewRequest("GET", "/metrics", nil))

	if recorder.Code != 200 {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
	body := recorder.Body.String()
	expected := []string{
		`tembus_order_quote_cache_hits_total 2`,
		`tembus_order_quote_cache_misses_total 1`,
		`tembus_order_quote_cache_coalesced_total 1`,
		`tembus_order_quote_cache_warms_total 1`,
		`tembus_order_quote_cache_hit_ratio 0.6667`,
		`tembus_order_dispatch_availability_errors_total 1`,
		`tembus_order_dispatch_availability_missing_state_total 2`,
		`# TYPE tembus_order_quote_cache_hits_total counter`,
	}
	for _, line := range expected {
		if !strings.Contains(body, line) {
			t.Errorf("metrics body missing %q\n%s", line, body)
		}
	}
}

func TestMetricsRenderExposesRideOperationsSignals(t *testing.T) {
	metrics := &Metrics{}
	metrics.RecordRideNoCourierFound()
	metrics.RecordBoardingPINInvalid()
	metrics.RecordBoardingPINInvalid()
	metrics.RecordBoardingPINLocked()
	metrics.SetPromoBudget(1_000_000, 850_000)

	recorder := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(recorder, httptest.NewRequest("GET", "/metrics", nil))
	body := recorder.Body.String()

	expected := []string{
		`tembus_order_ride_no_courier_found_total 1`,
		`tembus_order_ride_boarding_pin_invalid_total 2`,
		`tembus_order_ride_boarding_pin_locked_total 1`,
		`tembus_order_ride_promo_budget_idr 1000000`,
		`tembus_order_ride_promo_budget_used_idr 850000`,
		`tembus_order_ride_promo_budget_utilization_ratio 0.8500`,
		`# TYPE tembus_order_ride_no_courier_found_total counter`,
		`# TYPE tembus_order_ride_promo_budget_utilization_ratio gauge`,
	}
	for _, line := range expected {
		if !strings.Contains(body, line) {
			t.Errorf("metrics body missing %q\n%s", line, body)
		}
	}
}

func TestMetricsPromoUtilizationWithoutBudgetReadsFullyUsed(t *testing.T) {
	metrics := &Metrics{}
	metrics.SetPromoBudget(0, 0)

	recorder := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(recorder, httptest.NewRequest("GET", "/metrics", nil))
	if !strings.Contains(recorder.Body.String(), `tembus_order_ride_promo_budget_utilization_ratio 1.0000`) {
		t.Errorf("expected unallocated budget to read as fully used:\n%s", recorder.Body.String())
	}
}

// RH-016 butir 2: subsidi yang ditahan harus terlihat dari dashboard, bukan
// hanya dari grep log dispatcher. Sebelum ini satu-satunya jejaknya adalah
// log.Printf di ride_dispatch_service.go, sehingga operator tidak bisa
// menjawab "berapa yang ditahan hari ini" tanpa masuk ke mesin.
func TestMetricsRenderExposesRideIncentiveHolds(t *testing.T) {
	metrics := &Metrics{}
	metrics.RecordRideIncentiveHold([]string{"short_trip_repeat", "pickup_incentive_harvest"}, 7_000)
	metrics.RecordRideIncentiveHold([]string{"short_trip_repeat"}, 2_500)

	recorder := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(recorder, httptest.NewRequest("GET", "/metrics", nil))
	body := recorder.Body.String()

	expected := []string{
		`tembus_order_ride_incentive_holds_total 2`,
		`tembus_order_ride_incentive_held_idr_total 9500`,
		`# TYPE tembus_order_ride_incentive_holds_total counter`,
		// Per sinyal, supaya terlihat pola mana yang memicu hold — angka
		// agregat saja tidak memberi tahu apakah hold berasal dari GPS atau
		// dari pengulangan trip pendek.
		`tembus_order_ride_incentive_hold_signals_total{signal="short_trip_repeat"} 2`,
		`tembus_order_ride_incentive_hold_signals_total{signal="pickup_incentive_harvest"} 1`,
	}
	for _, line := range expected {
		if !strings.Contains(body, line) {
			t.Errorf("metrics body missing %q\n%s", line, body)
		}
	}
}

// Hold tanpa nominal (mis. sinyal tanpa subsidi yang bisa ditahan) tidak boleh
// menambah penghitung rupiah, karena angka itu dipakai sebagai nilai eksposur.
func TestMetricsIncentiveHoldWithoutAmountCountsNoRupiah(t *testing.T) {
	metrics := &Metrics{}
	metrics.RecordRideIncentiveHold([]string{"gps_spoofed"}, 0)

	recorder := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(recorder, httptest.NewRequest("GET", "/metrics", nil))
	body := recorder.Body.String()

	if !strings.Contains(body, `tembus_order_ride_incentive_holds_total 1`) {
		t.Errorf("hold tanpa nominal harus tetap terhitung sebagai hold:\n%s", body)
	}
	if !strings.Contains(body, `tembus_order_ride_incentive_held_idr_total 0`) {
		t.Errorf("hold tanpa nominal tidak boleh menambah nilai rupiah:\n%s", body)
	}
}

func TestMetricsRenderExposesSLAOnTimeSnapshot(t *testing.T) {
	metrics := &Metrics{}
	metrics.SetSLASnapshot([]SLASample{
		{ZoneID: "zone-a", CourierID: "c1", Completed: 4, OnTime: 3},
		{ZoneID: "zone-a", CourierID: "c2", Completed: 2, OnTime: 0},
	}, time.Unix(1_700_000_000, 0))
	metrics.RecordSLABreach("zone-a")

	recorder := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(recorder, httptest.NewRequest("GET", "/metrics", nil))
	body := recorder.Body.String()

	expected := []string{
		`tembus_sla_completed_legs{zone_id="zone-a",courier_id="c1"} 4`,
		`tembus_sla_on_time_legs{zone_id="zone-a",courier_id="c1"} 3`,
		`tembus_sla_compliance_ratio{zone_id="zone-a",courier_id="c1"} 0.7500`,
		`tembus_sla_compliance_ratio{zone_id="zone-a",courier_id="c2"} 0.0000`,
		`tembus_sla_breaches_total{zone_id="zone-a"} 1`,
		`tembus_sla_last_refresh_timestamp_seconds 1700000000`,
	}
	for _, line := range expected {
		if !strings.Contains(body, line) {
			t.Errorf("metrics body missing %q\n%s", line, body)
		}
	}
}
