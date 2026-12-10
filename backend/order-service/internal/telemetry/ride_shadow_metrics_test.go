package telemetry

import (
	"strings"
	"testing"
)

func TestShadowMetricsAreExposed(t *testing.T) {
	m := &Metrics{slaBreaches: map[string]int64{}}
	out := m.render()

	for _, name := range []string{
		"tembus_order_ride_shadow_records_total",
		"tembus_order_ride_shadow_failures_total",
		"tembus_order_ride_shadow_mismatches_total",
		"tembus_order_ride_shadow_mismatch_ratio",
		"tembus_order_ride_shadow_payout_delta_abs_idr_total",
	} {
		if !strings.Contains(out, name) {
			t.Fatalf("metric %s is missing from the exposition output", name)
		}
	}
}

func TestShadowMismatchCountsAndAccumulatesAbsoluteDelta(t *testing.T) {
	m := &Metrics{slaBreaches: map[string]int64{}}
	m.RecordShadowRecord()
	m.RecordShadowRecord()
	m.RecordShadowMismatch(-1500)
	m.RecordShadowMismatch(500)

	out := m.render()
	if !strings.Contains(out, "tembus_order_ride_shadow_records_total 2") {
		t.Fatalf("expected 2 records written:\n%s", out)
	}
	if !strings.Contains(out, "tembus_order_ride_shadow_mismatches_total 2") {
		t.Fatalf("expected 2 mismatches:\n%s", out)
	}
	// Absolute value: a negative delta must not reduce the accumulated total.
	if !strings.Contains(out, "tembus_order_ride_shadow_payout_delta_abs_idr_total 2000") {
		t.Fatalf("expected absolute delta total 2000:\n%s", out)
	}
	if !strings.Contains(out, "tembus_order_ride_shadow_mismatch_ratio 1.0000") {
		t.Fatalf("expected ratio 1.0000 when every record mismatched:\n%s", out)
	}
}

func TestShadowMismatchRatioIsZeroWithoutRecords(t *testing.T) {
	m := &Metrics{slaBreaches: map[string]int64{}}
	out := m.render()
	// Division by zero here would draw a NaN or disappear from the series,
	// which is how a dashboard silently stops reporting.
	if !strings.Contains(out, "tembus_order_ride_shadow_mismatch_ratio 0.0000") {
		t.Fatalf("expected a zero ratio with no records:\n%s", out)
	}
}
