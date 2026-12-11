package worker

import (
	"context"
	"log"
	"os"
	"time"

	"tembus/order-service/internal/service"
)

// LEG-2026-001 decision 4.2: nightly reconciliation of the rows the lifecycle
// triggers cannot see. Interval is configurable because a nightly default and
// an ops-during-incident cadence are both legitimate; the sweep is read-only
// so a short interval is safe.
const legReconciliationDefaultInterval = 24 * time.Hour

type LegReconciliationWorker struct {
	svc      *service.LegReconciliationService
	interval time.Duration
	quit     chan struct{}
}

// NewLegReconciliationWorker reads LEG_RECONCILIATION_INTERVAL (Go duration,
// e.g. "24h", "6h30m"); an unset or unparsable value falls back to the
// nightly default, with the fallback logged so the config gap is visible.
func NewLegReconciliationWorker(svc *service.LegReconciliationService) *LegReconciliationWorker {
	interval := legReconciliationDefaultInterval
	if raw := os.Getenv("LEG_RECONCILIATION_INTERVAL"); raw != "" {
		if d, err := time.ParseDuration(raw); err == nil && d > 0 {
			interval = d
		} else {
			log.Printf("[LEG-RECON] WARN invalid LEG_RECONCILIATION_INTERVAL %q, falling back to %s", raw, legReconciliationDefaultInterval)
		}
	}
	return &LegReconciliationWorker{svc: svc, interval: interval, quit: make(chan struct{})}
}

func (w *LegReconciliationWorker) Start() {
	go func() {
		log.Printf("LegReconciliationWorker started, interval %s", w.interval)
		ticker := time.NewTicker(w.interval)
		defer ticker.Stop()
		// Sweep once at boot: dirty legacy data should surface on the first
		// deploy, not a day later.
		w.sweep()
		for {
			select {
			case <-ticker.C:
				w.sweep()
			case <-w.quit:
				log.Println("LegReconciliationWorker stopped")
				return
			}
		}
	}()
}

func (w *LegReconciliationWorker) Stop() {
	close(w.quit)
}

func (w *LegReconciliationWorker) sweep() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if _, err := w.svc.Run(ctx); err != nil {
		log.Printf("[LEG-RECON] ERROR worker sweep failed: %v", err)
	}
}
