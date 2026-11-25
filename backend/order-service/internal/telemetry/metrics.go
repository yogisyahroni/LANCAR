package telemetry

import (
	"fmt"
	"io"
	"net/http"
	"sync/atomic"
)

// Metrics exposes the counters the load test needs to prove the quote cache
// works. Hand-rolled on purpose: the rest of this service has no Prometheus
// client dependency and the exposition format is a handful of lines.
type Metrics struct {
	quoteCacheHits      atomic.Int64
	quoteCacheMisses    atomic.Int64
	quoteCacheCoalesced atomic.Int64
	quoteCacheErrors    atomic.Int64
	quoteCacheWarms     atomic.Int64
}

var defaultMetrics = &Metrics{}

func Default() *Metrics { return defaultMetrics }

func (m *Metrics) RecordQuoteCacheHit()       { m.quoteCacheHits.Add(1) }
func (m *Metrics) RecordQuoteCacheMiss()      { m.quoteCacheMisses.Add(1) }
func (m *Metrics) RecordQuoteCacheCoalesced() { m.quoteCacheCoalesced.Add(1) }
func (m *Metrics) RecordQuoteCacheError()     { m.quoteCacheErrors.Add(1) }
func (m *Metrics) RecordQuoteCacheWarm()      { m.quoteCacheWarms.Add(1) }

func (m *Metrics) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		_, _ = io.WriteString(w, m.render())
	})
}

func (m *Metrics) render() string {
	hits := m.quoteCacheHits.Load()
	misses := m.quoteCacheMisses.Load()
	hitRatio := 0.0
	if total := hits + misses; total > 0 {
		hitRatio = float64(hits) / float64(total)
	}

	buf := make([]byte, 0, 1024)
	appendSeries := func(name, help, seriesType, value string) {
		buf = append(buf, fmt.Sprintf("# HELP %s %s\n# TYPE %s %s\n%s %s\n",
			name, help, name, seriesType, name, value)...)
	}
	appendSeries("tembus_order_quote_cache_hits_total", "Quote requests answered from the Redis quote cache.", "counter", fmt.Sprint(hits))
	appendSeries("tembus_order_quote_cache_misses_total", "Quote requests that had to be priced from scratch.", "counter", fmt.Sprint(misses))
	appendSeries("tembus_order_quote_cache_coalesced_total", "Quote requests that waited for a concurrent computation instead of duplicating it.", "counter", fmt.Sprint(m.quoteCacheCoalesced.Load()))
	appendSeries("tembus_order_quote_cache_errors_total", "Quote cache read/write failures. Requests still succeed.", "counter", fmt.Sprint(m.quoteCacheErrors.Load()))
	appendSeries("tembus_order_quote_cache_warms_total", "Quotes pre-computed by the corridor warmer.", "counter", fmt.Sprint(m.quoteCacheWarms.Load()))
	appendSeries("tembus_order_quote_cache_hit_ratio", "Hits divided by hits plus misses since process start.", "gauge", fmt.Sprintf("%.4f", hitRatio))
	return string(buf)
}
