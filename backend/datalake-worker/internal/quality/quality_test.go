package quality

import (
	"testing"
	"time"
)

func TestCheckNotNull(t *testing.T) {
	if !CheckNotNull("x", "val").Passed {
		t.Fatal("expected pass")
	}
	if CheckNotNull("x", "").Passed {
		t.Fatal("expected fail")
	}
	if CheckNotNull("x", nil).Passed {
		t.Fatal("expected fail")
	}
}

func TestCheckRange(t *testing.T) {
	if !CheckRange("speed", 50, 0, 120).Passed {
		t.Fatal("expected pass")
	}
	if CheckRange("speed", 200, 0, 120).Passed {
		t.Fatal("expected fail")
	}
}

func TestCheckFreshness(t *testing.T) {
	now := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)
	if !CheckFreshness("ts", "2026-11-23T11:59:30Z", now, time.Minute).Passed {
		t.Fatal("expected pass")
	}
	if CheckFreshness("ts", "2026-11-23T11:00:00Z", now, time.Minute).Passed {
		t.Fatal("expected fail")
	}
}

func TestRunChecks(t *testing.T) {
	checks := []QualityCheckResult{
		CheckNotNull("a", "x"),
		CheckNotNull("b", ""),
	}
	fails := RunChecks(checks)
	if len(fails) != 1 {
		t.Fatalf("expected 1 failure, got %d", len(fails))
	}
}
func TestCheckAnomaly(t *testing.T) {
	if !CheckAnomaly("orders", 100, 100, 20).Passed {
		t.Fatal("expected pass")
	}
	if CheckAnomaly("orders", 200, 100, 20).Passed {
		t.Fatal("expected fail")
	}
}
