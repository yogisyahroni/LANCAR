package quality

import (
	"encoding/json"
	"testing"
	"time"
)

func TestVolumeMonitorSeedsBaselineWithoutAnomaly(t *testing.T) {
	m := NewVolumeMonitor(time.Minute, 50)
	m.Record("order.completed")
	report := m.Tick()

	if !report.Passed {
		t.Fatalf("first window must seed the baseline, got failures %+v", report.Failures)
	}
	if report.Counts["order.completed"] != 1 {
		t.Fatalf("expected one counted event, got %v", report.Counts)
	}
	if report.Checks != 0 {
		t.Fatalf("first window must not run checks, got %d", report.Checks)
	}
}

func TestVolumeMonitorFlagsSpikeAndDrop(t *testing.T) {
	m := NewVolumeMonitor(time.Minute, 50)
	m.Record("order.completed")
	m.Tick() // baseline: 1

	for i := 0; i < 4; i++ {
		m.Record("order.completed")
	}
	spike := m.Tick()
	if spike.Passed || len(spike.Failures) != 1 {
		t.Fatalf("expected one spike anomaly, got passed=%v failures=%+v", spike.Passed, spike.Failures)
	}

	drop := m.Tick() // no events in this window while the baseline is 4
	if drop.Passed || len(drop.Failures) != 1 {
		t.Fatalf("expected one drop-to-zero anomaly, got passed=%v failures=%+v", drop.Passed, drop.Failures)
	}
	if drop.Anomalies != 2 || drop.Checks != 2 {
		t.Fatalf("expected cumulative 2 checks / 2 anomalies, got %d / %d", drop.Checks, drop.Anomalies)
	}
}

func TestVolumeMonitorReportSerializes(t *testing.T) {
	m := NewVolumeMonitor(time.Minute, 50)
	m.Record("payment.captured")
	report := m.Tick()
	payload, err := json.Marshal(report)
	if err != nil {
		t.Fatalf("marshal report: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("unmarshal report: %v", err)
	}
	for _, key := range []string{"generated_at", "window_seconds", "threshold_pct", "counts", "checks_total", "anomalies_total", "passed"} {
		if _, ok := decoded[key]; !ok {
			t.Fatalf("report JSON is missing %q: %s", key, payload)
		}
	}
}
