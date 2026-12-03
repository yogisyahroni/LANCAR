package main

import (
	"database/sql"
	"log"
	"os"
	"strconv"
	"strings"

	"time"

	_ "github.com/lib/pq"
	_ "tembus/order-service/internal/handler/docs"
)

func isProductionRuntime() bool {
	return strings.EqualFold(os.Getenv("ENVIRONMENT"), "production") ||
		strings.EqualFold(os.Getenv("NODE_ENV"), "production")
}

func envInt(name string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		log.Printf("[config] %s=%q is not a number, using %d", name, raw, fallback)
		return fallback
	}
	return value
}

// applyPoolLimits bounds the client-side pool. database/sql defaults to
// unlimited open connections, which lets a burst open more sessions than
// pgbouncer's server pool (default_pool_size) and queues inside pgbouncer
// instead of in the caller. Values stay env-tunable so the ceiling can be
// raised without a rebuild; see docs/pool-tuning-2026.md for the measurements.
func applyPoolLimits(db *sql.DB, maxEnv string, maxFallback int) {
	maxOpen := envInt(maxEnv, maxFallback)
	if maxOpen <= 0 {
		maxOpen = maxFallback
	}
	idle := envInt("PG_POOL_IDLE_MAX", 5)
	if idle <= 0 || idle > maxOpen {
		idle = maxOpen
	}
	lifetime := time.Duration(envInt("PG_POOL_LIFETIME_SECONDS", 300)) * time.Second

	db.SetMaxOpenConns(maxOpen)
	db.SetMaxIdleConns(idle)
	db.SetConnMaxLifetime(lifetime)
	log.Printf("[db] pool %s=%d idle=%d lifetime=%s", maxEnv, maxOpen, idle, lifetime)
}

func containsWeakMarker(value string, markers []string) bool {
	normalizedValue := strings.ToLower(value)
	for _, marker := range markers {
		if strings.Contains(normalizedValue, marker) {
			return true
		}
	}
	return false
}

func requireStrongSecret(name string, minLength int) {
	value := strings.TrimSpace(os.Getenv(name))
	weakMarkers := []string{
		"changeme",
		"change_me",
		"placeholder",
		"example",
		"your-secret-key",
		"your_secret",
		"tembus_secret_key_change_me",
	}

	if value == "" {
		log.Fatalf("%s is required in production", name)
	}
	if len(value) < minLength {
		log.Fatalf("%s must be at least %d characters in production", name, minLength)
	}
	if containsWeakMarker(value, weakMarkers) {
		log.Fatalf("%s contains a weak placeholder marker", name)
	}
}

func requireProductionURL(name string) {
	value := strings.TrimSpace(os.Getenv(name))
	weakMarkers := []string{
		"localhost",
		"127.0.0.1",
		"0.0.0.0",
		"guest:guest",
		"password_url_encoded",
		"password_raw",
		"redis_password_url_encoded",
		"rabbitmq_password_url_encoded",
		"changeme",
		"change_me",
		"placeholder",
		"example",
	}

	if value == "" {
		log.Fatalf("%s is required in production", name)
	}
	if containsWeakMarker(value, weakMarkers) {
		log.Fatalf("%s must not point to localhost, guest credentials, or placeholder values in production", name)
	}
}

func validateProductionSecrets() {
	if !isProductionRuntime() {
		return
	}

	requireProductionURL("DATABASE_URL")
	requireProductionURL("READ_DATABASE_URL")
	requireProductionURL("REDIS_URL")
	requireProductionURL("RABBITMQ_URL")
	requireStrongSecret("JWT_SECRET", 32)
	requireStrongSecret("INTERNAL_API_KEY", 32)

	if strings.EqualFold(os.Getenv("MIDTRANS_ENV"), "production") {
		requireStrongSecret("MIDTRANS_SERVER_KEY", 16)
	}
}
