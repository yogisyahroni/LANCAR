package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/lib/pq"
	"tembus/notification-service/internal/api"
	"tembus/notification-service/internal/config"
	"tembus/notification-service/internal/repository"
)

// Pilot notification service — RISK-REM-R2 phase 1 (contract + skeleton).
// Contract: internal/api/contract.yaml. Design: docs/RISK_REMEDIATION_PLAN_2026-12-07.md.
func main() {
	if len(os.Args) > 1 && os.Args[1] == "--healthcheck" {
		resp, err := http.Get("http://127.0.0.1:" + config.Port() + "/health")
		if err != nil || resp.StatusCode != 200 {
			os.Exit(1)
		}
		_ = resp.Body.Close()
		return
	}

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("notification-service config invalid: %v", err)
	}

	store, err := repository.NewPostgresStore(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("notification-service db unreachable: %v", err)
	}
	defer func() {
		// Penutupan store mencakup koneksi database dan klien pendukung; bila
		// gagal, resource-nya tertinggal sampai proses mati.
		if closeErr := store.Close(); closeErr != nil {
			log.Printf("close notification store: %v", closeErr)
		}
	}()

	handler := api.New(store, cfg.InternalAPIKey)
	mux := http.NewServeMux()
	handler.Register(mux)

	srv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Graceful shutdown: drain in-flight requests on SIGTERM/SIGINT so deploys
	// and docker stop never cut active connections.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)
	serverErr := make(chan error, 1)
	go func() {
		serverErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		if err != nil && err != http.ErrServerClosed {
			log.Fatalf("notification-service: listen failed: %v", err)
		}
	case s := <-sig:
		log.Printf("notification-service: shutdown signal (%s) received", s)
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			log.Printf("notification-service: shutdown error: %v", err)
		}
	}
	log.Print("notification-service: stopped cleanly")
}
