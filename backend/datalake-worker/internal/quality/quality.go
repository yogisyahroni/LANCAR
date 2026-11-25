package quality

import (
	"fmt"
	"time"
)

// QualityCheckResult represents the outcome of a single quality check.
type QualityCheckResult struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail,omitempty"`
}

// CheckNotNull verifies that a value is not empty/nil.
func CheckNotNull(field string, value interface{}) QualityCheckResult {
	r := QualityCheckResult{Name: "not_null:" + field}
	switch v := value.(type) {
	case nil:
		r.Detail = "value is nil"
	case string:
		if v == "" {
			r.Detail = "value is empty string"
		} else {
			r.Passed = true
		}
	default:
		r.Passed = true
	}
	if !r.Passed && r.Detail == "" {
		r.Detail = "value is null/empty"
	}
	return r
}

// CheckRange verifies a numeric value is within [min, max].
func CheckRange(field string, value float64, min, max float64) QualityCheckResult {
	r := QualityCheckResult{Name: "range:" + field}
	if value >= min && value <= max {
		r.Passed = true
	} else {
		r.Detail = fmt.Sprintf("value %v outside [%v, %v]", value, min, max)
	}
	return r
}

// CheckFreshness verifies an event timestamp is within maxAge of now.
func CheckFreshness(field string, occurredAt string, now time.Time, maxAge time.Duration) QualityCheckResult {
	r := QualityCheckResult{Name: "freshness:" + field}
	t, err := time.Parse(time.RFC3339, occurredAt)
	if err != nil {
		r.Detail = "invalid timestamp: " + err.Error()
		return r
	}
	age := now.Sub(t)
	if age < 0 {
		age = 0
	}
	if age <= maxAge {
		r.Passed = true
	} else {
		r.Detail = fmt.Sprintf("age %s exceeds max %s", age, maxAge)
	}
	return r
}

// RunChecks runs a list of checks and returns failures.
func RunChecks(checks []QualityCheckResult) []QualityCheckResult {
	var failures []QualityCheckResult
	for _, c := range checks {
		if !c.Passed {
			failures = append(failures, c)
		}
	}
	return failures
}

// CheckAnomaly compares a value against a baseline and flags if deviation exceeds threshold (percent).
func CheckAnomaly(field string, value, baseline float64, thresholdPct float64) QualityCheckResult {
	r := QualityCheckResult{Name: "anomaly:" + field}
	if baseline == 0 {
		r.Detail = "baseline is zero"
		return r
	}
	deviation := (value - baseline) / baseline * 100
	if deviation < 0 {
		deviation = -deviation
	}
	if deviation <= thresholdPct {
		r.Passed = true
	} else {
		r.Detail = fmt.Sprintf("deviation %.1f%% exceeds threshold %.1f%%", deviation, thresholdPct)
	}
	return r
}
