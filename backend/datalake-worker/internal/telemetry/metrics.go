// Package telemetry exposes the datalake worker's operational series in the
// Prometheus text format. The worker only publishes a handful of values, so a
// hand-written exposition is smaller than adding a client library.
package telemetry

import (
	"fmt"
	"io"
	"math"
	"net/http"
	"sync/atomic"
)

type Metrics struct {
	consumed  atomic.Int64
	rejected  atomic.Int64
	duplicate atomic.Int64
	lagWarns  atomic.Int64
	lagBits   atomic.Uint64
	qChecks   atomic.Int64
	qAnomaly  atomic.Int64
}

func NewMetrics() *Metrics {
	return &Metrics{}
}

// ObserveLag records the age of the last accepted event and counts the event as
// a lag warning when it exceeded thresholdSeconds.
func (m *Metrics) ObserveLag(seconds, thresholdSeconds float64) {
	if seconds < 0 {
		seconds = 0
	}
	m.lagBits.Store(math.Float64bits(seconds))
	if seconds > thresholdSeconds {
		m.lagWarns.Add(1)
	}
}

func (m *Metrics) EventConsumed()  { m.consumed.Add(1) }
func (m *Metrics) EventRejected()  { m.rejected.Add(1) }
func (m *Metrics) EventDuplicate() { m.duplicate.Add(1) }

// ObserveQuality publishes the cumulative volume-check outcome so an anomaly
// can alert without parsing the quality report artifact.
func (m *Metrics) ObserveQuality(checks, anomalies int64) {
	m.qChecks.Store(checks)
	m.qAnomaly.Store(anomalies)
}

func (m *Metrics) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		_, _ = io.WriteString(w, m.render())
	})
}

func (m *Metrics) render() string {
	lag := math.Float64frombits(m.lagBits.Load())
	var b []byte
	appendSeries := func(name, help, seriesType string, value string) {
		b = append(b, fmt.Sprintf("# HELP %s %s\n", name, help)...)
		b = append(b, fmt.Sprintf("# TYPE %s %s\n", name, seriesType)...)
		b = append(b, fmt.Sprintf("%s %s\n", name, value)...)
	}
	appendSeries("tembus_datalake_events_consumed_total", "Governed canonical events acknowledged to the broker.", "counter", fmt.Sprintf("%d", m.consumed.Load()))
	appendSeries("tembus_datalake_events_rejected_total", "Canonical events rejected by envelope validation.", "counter", fmt.Sprintf("%d", m.rejected.Load()))
	appendSeries("tembus_datalake_events_duplicate_total", "Canonical events suppressed by dedupe identity.", "counter", fmt.Sprintf("%d", m.duplicate.Load()))
	appendSeries("tembus_datalake_event_lag_seconds", "Age of the most recently accepted canonical event.", "gauge", fmt.Sprintf("%g", lag))
	appendSeries("tembus_datalake_event_lag_warnings_total", "Accepted events whose lag exceeded the warning threshold.", "counter", fmt.Sprintf("%d", m.lagWarns.Load()))
	appendSeries("tembus_datalake_quality_checks_total", "Per-event-type volume checks run by the scheduled quality tick.", "counter", fmt.Sprintf("%d", m.qChecks.Load()))
	appendSeries("tembus_datalake_quality_anomalies_total", "Per-event-type volume checks that exceeded the anomaly threshold.", "counter", fmt.Sprintf("%d", m.qAnomaly.Load()))
	return string(b)
}
