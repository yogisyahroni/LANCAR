package worker

import (
	"testing"
	"time"
)

// The interval contract is config honesty: a good value is honored, garbage
// falls back to the nightly default visibly, and nothing starts at zero.
func TestLegReconciliationWorkerIntervalFromEnv(t *testing.T) {
	cases := []struct {
		name string
		env  string
		want time.Duration
	}{
		{"unset falls back to nightly", "", 24 * time.Hour},
		{"explicit six hours", "6h", 6 * time.Hour},
		{"garbage falls back to nightly", "soon", 24 * time.Hour},
		{"zero falls back to nightly", "0s", 24 * time.Hour},
		{"negative falls back to nightly", "-5m", 24 * time.Hour},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("LEG_RECONCILIATION_INTERVAL", tc.env)
			w := NewLegReconciliationWorker(nil)
			if w.interval != tc.want {
				t.Fatalf("interval = %s, want %s", w.interval, tc.want)
			}
		})
	}
}
