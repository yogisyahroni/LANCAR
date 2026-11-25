package telemetry

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMetricsExposition(t *testing.T) {
	m := NewMetrics()
	m.EventConsumed()
	m.EventConsumed()
	m.EventRejected()
	m.EventDuplicate()
	m.ObserveLag(42.5, 60)

	rec := httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))

	body := rec.Body.String()
	for _, want := range []string{
		"tembus_datalake_events_consumed_total 2",
		"tembus_datalake_events_rejected_total 1",
		"tembus_datalake_events_duplicate_total 1",
		"tembus_datalake_event_lag_seconds 42.5",
		"tembus_datalake_event_lag_warnings_total 0",
		"# TYPE tembus_datalake_events_consumed_total counter",
		"# TYPE tembus_datalake_event_lag_seconds gauge",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("exposition missing %q in:\n%s", want, body)
		}
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Fatalf("unexpected content type %q", ct)
	}
}

func TestLagWarningCountsOnlyAboveThreshold(t *testing.T) {
	m := NewMetrics()
	m.ObserveLag(59.9, 60)
	m.ObserveLag(60.1, 60)
	// A negative lag is clamped, never counted as a warning.
	m.ObserveLag(-5, 60)

	rec := httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	body := rec.Body.String()

	if !strings.Contains(body, "tembus_datalake_event_lag_warnings_total 1") {
		t.Fatalf("expected exactly one lag warning in:\n%s", body)
	}
	if !strings.Contains(body, "tembus_datalake_event_lag_seconds 0\n") {
		t.Fatalf("expected clamped lag gauge of 0 in:\n%s", body)
	}
}
