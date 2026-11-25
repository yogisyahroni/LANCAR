package telemetry

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMetricsRenderExposesCountersAndHitRatio(t *testing.T) {
	metrics := &Metrics{}
	metrics.RecordQuoteCacheHit()
	metrics.RecordQuoteCacheHit()
	metrics.RecordQuoteCacheMiss()
	metrics.RecordQuoteCacheCoalesced()
	metrics.RecordQuoteCacheWarm()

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
		`# TYPE tembus_order_quote_cache_hits_total counter`,
	}
	for _, line := range expected {
		if !strings.Contains(body, line) {
			t.Errorf("metrics body missing %q\n%s", line, body)
		}
	}
}
