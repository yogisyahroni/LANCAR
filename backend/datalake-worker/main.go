package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/LANCAR/datalake-worker/internal/consumer"
	"github.com/LANCAR/datalake-worker/internal/quality"
	"github.com/LANCAR/datalake-worker/internal/sink"
	"github.com/LANCAR/datalake-worker/internal/telemetry"
	"github.com/joho/godotenv"
)

func main() {
	// Load .env if exists (for local development)
	_ = godotenv.Load()

	log.Println("Starting Datalake Worker...")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Initialize RabbitMQ Consumer
	rabbitURL := os.Getenv("RABBITMQ_URL")
	if rabbitURL == "" {
		rabbitURL = "amqp://guest:guest@localhost:5672/"
	}

	gpsConsumer, err := consumer.NewGPSConsumer(rabbitURL)
	if err != nil {
		log.Fatalf("Failed to initialize GPS consumer: %v", err)
	}
	defer gpsConsumer.Close()

	eventSpool, err := sink.NewEventSpool(os.Getenv("CANONICAL_EVENT_SPOOL_DIR"))
	if err != nil {
		log.Fatalf("Failed to initialize canonical event spool: %v", err)
	}
	metrics := telemetry.NewMetrics()
	qualityWindow := envDurationSeconds("QUALITY_WINDOW_SECONDS", 300)
	monitor := quality.NewVolumeMonitor(qualityWindow, envFloat("QUALITY_ANOMALY_THRESHOLD_PCT", 50))
	canonicalEventConsumer, err := consumer.NewCanonicalEventConsumer(rabbitURL, eventSpool, metrics, monitor)
	if err != nil {
		log.Fatalf("Failed to initialize canonical event consumer: %v", err)
	}
	defer canonicalEventConsumer.Close()

	metricsAddr := os.Getenv("METRICS_ADDR")
	if metricsAddr == "" {
		metricsAddr = ":9090"
	}
	metricsServer := &http.Server{Addr: metricsAddr, Handler: metrics.Handler(), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := metricsServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("Metrics server error: %v", err)
		}
	}()
	defer func() { _ = metricsServer.Close() }()
	log.Printf("Metrics listening on %s/metrics", metricsAddr)

	// Scheduled data quality: closes a volume window per tick, publishes the
	// outcome as metrics, and drops a JSON report artifact.
	reportDir := os.Getenv("QUALITY_REPORT_DIR")
	if reportDir == "" {
		reportDir = "/var/lib/lancar/quality"
	}
	go func() {
		ticker := time.NewTicker(qualityWindow)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				report := monitor.Tick()
				metrics.ObserveQuality(report.Checks, report.Anomalies)
				if !report.Passed {
					log.Printf("data quality anomaly: %d failure(s): %v", len(report.Failures), report.Failures)
				}
				if err := writeQualityReport(reportDir, report); err != nil {
					log.Printf("data quality report write failed: %v", err)
				}
			}
		}
	}()

	// Start consuming
	go func() {
		if err := gpsConsumer.Start(ctx); err != nil {
			log.Printf("GPS consumer error: %v", err)
		}
	}()
	go func() {
		if err := canonicalEventConsumer.Start(ctx); err != nil {
			log.Printf("Canonical event consumer error: %v", err)
		}
	}()

	log.Println("Datalake worker is running. Press Ctrl+C to exit.")

	// Wait for interrupt signal
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	<-sigChan

	log.Println("Shutting down worker...")
	cancel()
	log.Println("Worker stopped safely.")
}

// trigger security scan

func envDurationSeconds(name string, fallback int) time.Duration {
	value, err := strconv.Atoi(os.Getenv(name))
	if err != nil || value <= 0 {
		value = fallback
	}
	return time.Duration(value) * time.Second
}

func envFloat(name string, fallback float64) float64 {
	value, err := strconv.ParseFloat(os.Getenv(name), 64)
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

// writeQualityReport keeps one file per UTC day so the artifact is dateable
// without accumulating a file per tick.
func writeQualityReport(dir string, report quality.VolumeReport) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	payload, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	name := fmt.Sprintf("quality-report-%s.json", report.GeneratedAt.Format("2006-01-02"))
	return os.WriteFile(filepath.Join(dir, name), append(payload, '\n'), 0o644)
}
