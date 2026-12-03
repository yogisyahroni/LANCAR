package telemetry

import (
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Metrics exposes the counters the load test needs to prove the quote cache
// works, plus the SLA on-time snapshot published by the SLA worker.
// Hand-rolled on purpose: the rest of this service has no Prometheus client
// dependency and the exposition format is a handful of lines.
type Metrics struct {
	quoteCacheHits      atomic.Int64
	quoteCacheMisses    atomic.Int64
	quoteCacheCoalesced atomic.Int64
	quoteCacheErrors    atomic.Int64
	quoteCacheWarms     atomic.Int64

	dispatchAvailabilityErrors       atomic.Int64
	dispatchAvailabilityMissingState atomic.Int64

	slaMu          sync.RWMutex
	slaSamples     []SLASample
	slaBreaches    map[string]int64
	slaRefreshedAt atomic.Int64
}

// SLASample is one zone/courier on-time bucket published by the SLA worker.
type SLASample struct {
	ZoneID    string
	CourierID string
	Completed int64
	OnTime    int64
}

var defaultMetrics = &Metrics{slaBreaches: map[string]int64{}}

func Default() *Metrics { return defaultMetrics }

func (m *Metrics) RecordQuoteCacheHit()       { m.quoteCacheHits.Add(1) }
func (m *Metrics) RecordQuoteCacheMiss()      { m.quoteCacheMisses.Add(1) }
func (m *Metrics) RecordQuoteCacheCoalesced() { m.quoteCacheCoalesced.Add(1) }
func (m *Metrics) RecordQuoteCacheError()     { m.quoteCacheErrors.Add(1) }
func (m *Metrics) RecordQuoteCacheWarm()      { m.quoteCacheWarms.Add(1) }

// RecordDispatchAvailabilityError counts a courier excluded from dispatch
// because the availability state read failed. Dispatch is fail-closed.
func (m *Metrics) RecordDispatchAvailabilityError() { m.dispatchAvailabilityErrors.Add(1) }

// RecordDispatchAvailabilityMissingState counts a courier excluded from
// dispatch because it has no availability state row (never declared presence).
func (m *Metrics) RecordDispatchAvailabilityMissingState() { m.dispatchAvailabilityMissingState.Add(1) }

// RecordSLABreach counts a breach that was just persisted, labelled by zone.
func (m *Metrics) RecordSLABreach(zoneID string) {
	if zoneID == "" {
		zoneID = "unknown"
	}
	m.slaMu.Lock()
	if m.slaBreaches == nil {
		m.slaBreaches = map[string]int64{}
	}
	m.slaBreaches[zoneID]++
	m.slaMu.Unlock()
}

// SetSLASnapshot replaces the per zone/courier on-time buckets. Replacing
// (not accumulating) keeps a courier that stops delivering from holding a
// stale ratio forever.
func (m *Metrics) SetSLASnapshot(samples []SLASample, refreshedAt time.Time) {
	m.slaMu.Lock()
	m.slaSamples = samples
	m.slaMu.Unlock()
	m.slaRefreshedAt.Store(refreshedAt.Unix())
}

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

	buf := make([]byte, 0, 2048)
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
	appendSeries("tembus_order_dispatch_availability_errors_total", "Dispatch candidate exclusions caused by an availability state read failure (fail-closed).", "counter", fmt.Sprint(m.dispatchAvailabilityErrors.Load()))
	appendSeries("tembus_order_dispatch_availability_missing_state_total", "Dispatch candidate exclusions because the courier has no availability state row (fail-closed).", "counter", fmt.Sprint(m.dispatchAvailabilityMissingState.Load()))

	m.slaMu.RLock()
	samples := append([]SLASample(nil), m.slaSamples...)
	breaches := make(map[string]int64, len(m.slaBreaches))
	for zone, count := range m.slaBreaches {
		breaches[zone] = count
	}
	m.slaMu.RUnlock()

	buf = append(buf, "# HELP tembus_sla_completed_legs Delivered legs with an SLA deadline completed inside the rolling window.\n# TYPE tembus_sla_completed_legs gauge\n"...)
	buf = append(buf, "# HELP tembus_sla_on_time_legs Delivered legs completed at or before their SLA deadline in the rolling window.\n# TYPE tembus_sla_on_time_legs gauge\n"...)
	buf = append(buf, "# HELP tembus_sla_compliance_ratio On-time legs divided by completed legs in the rolling window.\n# TYPE tembus_sla_compliance_ratio gauge\n"...)
	for _, s := range samples {
		labels := fmt.Sprintf(`{zone_id="%s",courier_id="%s"}`,
			escapeLabelValue(s.ZoneID), escapeLabelValue(s.CourierID))
		buf = append(buf, fmt.Sprintf("tembus_sla_completed_legs%s %d\n", labels, s.Completed)...)
		buf = append(buf, fmt.Sprintf("tembus_sla_on_time_legs%s %d\n", labels, s.OnTime)...)
		ratio := 0.0
		if s.Completed > 0 {
			ratio = float64(s.OnTime) / float64(s.Completed)
		}
		buf = append(buf, fmt.Sprintf("tembus_sla_compliance_ratio%s %.4f\n", labels, ratio)...)
	}

	buf = append(buf, "# HELP tembus_sla_breaches_total SLA breaches persisted since process start.\n# TYPE tembus_sla_breaches_total counter\n"...)
	zones := make([]string, 0, len(breaches))
	for zone := range breaches {
		zones = append(zones, zone)
	}
	sort.Strings(zones)
	for _, zone := range zones {
		buf = append(buf, fmt.Sprintf("tembus_sla_breaches_total{zone_id=\"%s\"} %d\n",
			escapeLabelValue(zone), breaches[zone])...)
	}

	appendSeries("tembus_sla_last_refresh_timestamp_seconds",
		"Unix time of the last successful SLA on-time snapshot refresh.", "gauge",
		fmt.Sprint(m.slaRefreshedAt.Load()))

	return string(buf)
}

func escapeLabelValue(v string) string {
	v = strings.ReplaceAll(v, `\`, `\\`)
	v = strings.ReplaceAll(v, `"`, `\"`)
	return strings.ReplaceAll(v, "\n", `\n`)
}
