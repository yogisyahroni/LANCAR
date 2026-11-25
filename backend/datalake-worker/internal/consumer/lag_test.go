package consumer

import (
	"testing"
	"time"
)

func TestEventLagSeconds(t *testing.T) {
	now := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)
	lag, err := EventLagSeconds("2026-11-23T11:59:30Z", now)
	if err != nil {
		t.Fatal(err)
	}
	if lag != 30 {
		t.Fatalf("expected 30, got %v", lag)
	}

	lag, err = EventLagSeconds("2026-11-23T11:59:30.500Z", now)
	if err != nil {
		t.Fatal(err)
	}
	if lag != 29.5 {
		t.Fatalf("expected 29.5 for fractional timestamp, got %v", lag)
	}

	lag, _ = EventLagSeconds("2026-11-23T12:01:00Z", now)
	if lag != 0 {
		t.Fatalf("future timestamp should clamp to 0, got %v", lag)
	}

	if _, err := EventLagSeconds("not-a-date", now); err == nil {
		t.Fatal("expected error for invalid timestamp")
	}
}
