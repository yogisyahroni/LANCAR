package main

import (
	"os"

	"tembus/pkg/logger"
	"tembus/pkg/sentry"

	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
	_ "tembus/order-service/internal/handler/docs"
)

func main() {
	a := &app{}

	// Load environment variables
	_ = godotenv.Load("../../.env", "../../../.env")
	validateProductionSecrets()

	// LAUNCH-1: Structured JSON logging (configured via LOG_LEVEL, LOG_FORMAT, LOG_SERVICE env)
	logger.Info("Starting order-service",
		"environment", os.Getenv("ENVIRONMENT"),
		"log_level", os.Getenv("LOG_LEVEL"),
	)

	// LAUNCH-2: Sentry error tracking (disabled if SENTRY_DSN not set)
	sentry.Init()
	a.closers = append(a.closers, func() { sentry.Flush() })

	a.phaseInfra()
	a.phaseRepositories()
	a.phaseServices()
	a.phaseHandlers()
	a.phaseWorkers()
	a.phaseRoutes()
	a.phaseServe()

	// Closers are the old deferred calls, replayed in reverse registration order.
	for i := len(a.closers) - 1; i >= 0; i-- {
		a.closers[i]()
	}
}
