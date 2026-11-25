package consumer

import (
	"fmt"
	"time"
)

// LagThresholdSeconds is the max acceptable event lag before it counts as a
// warning on the metrics endpoint.
const LagThresholdSeconds = 60.0

// EventLagSeconds computes the age of an event (now - occurredAt). Future
// timestamps from clock skew are clamped to zero rather than reported negative.
func EventLagSeconds(occurredAt string, now time.Time) (float64, error) {
	t, err := time.Parse(time.RFC3339, occurredAt)
	if err != nil {
		return 0, fmt.Errorf("invalid occurred_at: %w", err)
	}
	lag := now.Sub(t).Seconds()
	if lag < 0 {
		lag = 0
	}
	return lag, nil
}
