package quality

import (
	"sync"
	"time"
)

// VolumeReport is the scheduled quality artifact: one entry per tick with the
// per-event-type counts of the window that just closed.
type VolumeReport struct {
	GeneratedAt   time.Time           `json:"generated_at"`
	WindowSeconds float64             `json:"window_seconds"`
	ThresholdPct  float64             `json:"threshold_pct"`
	Counts        map[string]int64    `json:"counts"`
	Checks        int64               `json:"checks_total"`
	Anomalies     int64               `json:"anomalies_total"`
	Passed        bool                `json:"passed"`
	Failures      []QualityCheckResult `json:"failures,omitempty"`
}

// VolumeMonitor is the production caller of CheckAnomaly. Accepted events bump
// the current window; Tick compares that window with the previous one per event
// type, so a silent drop or a spike is flagged instead of only logged.
//
// shortcut: the baseline is the single previous window, not a rolling median,
// upgrade to a rolling baseline once traffic is seasonal enough to matter.
type VolumeMonitor struct {
	mu           sync.Mutex
	window       time.Duration
	thresholdPct float64
	current      map[string]int64
	baseline     map[string]int64
	seeded       bool
	checks       int64
	anomalies    int64
}

func NewVolumeMonitor(window time.Duration, thresholdPct float64) *VolumeMonitor {
	if window <= 0 {
		window = 5 * time.Minute
	}
	if thresholdPct <= 0 {
		thresholdPct = 50
	}
	return &VolumeMonitor{
		window:       window,
		thresholdPct: thresholdPct,
		current:      map[string]int64{},
		baseline:     map[string]int64{},
	}
}

func (m *VolumeMonitor) Record(eventType string) {
	m.mu.Lock()
	m.current[eventType]++
	m.mu.Unlock()
}

// Tick closes the current window and returns the report for it. The first tick
// only seeds the baseline, because a window with no history is not an anomaly.
func (m *VolumeMonitor) Tick() VolumeReport {
	m.mu.Lock()
	defer m.mu.Unlock()

	counts := make(map[string]int64, len(m.current))
	for k, v := range m.current {
		counts[k] = v
	}
	report := VolumeReport{
		GeneratedAt:   time.Now().UTC(),
		WindowSeconds: m.window.Seconds(),
		ThresholdPct:  m.thresholdPct,
		Counts:        counts,
	}
	m.current = map[string]int64{}

	if !m.seeded {
		m.baseline = counts
		m.seeded = true
		report.Passed = true
		return report
	}

	for eventType, count := range counts {
		if m.baseline[eventType] == 0 {
			continue // no comparable baseline yet
		}
		r := CheckAnomaly(eventType, float64(count), float64(m.baseline[eventType]), m.thresholdPct)
		m.checks++
		if !r.Passed {
			report.Failures = append(report.Failures, r)
		}
	}
	for eventType, base := range m.baseline {
		if _, seen := counts[eventType]; seen {
			continue
		}
		r := CheckAnomaly(eventType, 0, float64(base), m.thresholdPct)
		m.checks++
		if !r.Passed {
			report.Failures = append(report.Failures, r)
		}
	}

	m.anomalies += int64(len(report.Failures))
	m.baseline = counts
	report.Checks = m.checks
	report.Anomalies = m.anomalies
	report.Passed = len(report.Failures) == 0
	return report
}
