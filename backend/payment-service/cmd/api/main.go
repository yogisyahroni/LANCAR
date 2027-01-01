package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"tembus/payment-service/internal/domain"
	"tembus/payment-service/internal/featureflags"
	"tembus/payment-service/internal/handler"
	_ "tembus/payment-service/internal/handler/docs"
	"tembus/payment-service/internal/middleware"
	"tembus/payment-service/internal/provider"
	bnplsim "tembus/payment-service/internal/provider/bnpl"
	"tembus/payment-service/internal/repository"
	"tembus/payment-service/internal/service"
	"tembus/pkg/logger"
	"tembus/pkg/sentry"

	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
	httpSwagger "github.com/swaggo/http-swagger"
)

// @title TEMBUS Payment Service API
// @version 1.0
// @description API for Wallet, Payout, and Payment Reconciliation.
// @host localhost:8084
// @BasePath /api/v1
// @securityDefinitions.apikey Bearer
// @in header
// @name Authorization

func isProductionRuntime() bool {
	return strings.EqualFold(os.Getenv("ENVIRONMENT"), "production") ||
		strings.EqualFold(os.Getenv("NODE_ENV"), "production")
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
	requireStrongSecret("INTERNAL_PAYMENT_API_KEY", 32)
	if strings.EqualFold(os.Getenv("MIDTRANS_ENV"), "production") {
		requireStrongSecret("MIDTRANS_SERVER_KEY", 16)
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("ACTIVE_PAYMENT_PROVIDER")), "doku") ||
		strings.TrimSpace(os.Getenv("DOKU_CLIENT_ID")) != "" {
		validateProductionDoku()
	}
}

func validateProductionDoku() {
	if !strings.EqualFold(strings.TrimSpace(os.Getenv("DOKU_ENV")), "production") {
		log.Fatal("DOKU_ENV must be production in production")
	}
	requireStrongSecret("DOKU_CLIENT_ID", 8)
	requireStrongSecret("DOKU_SECRET_KEY", 16)
	requireProductionURL("DOKU_BASE_URL")
	requireProductionURL("DOKU_NOTIFICATION_URL")
	if containsWeakMarker(os.Getenv("DOKU_BASE_URL"), []string{"sandbox"}) {
		log.Fatal("DOKU_BASE_URL must not use the sandbox host in production")
	}
	clientID := strings.TrimSpace(os.Getenv("DOKU_CLIENT_ID"))
	if sandboxClient := strings.TrimSpace(os.Getenv("DOKU_SANDBOX_CLIENT_ID")); sandboxClient != "" && sandboxClient == clientID {
		log.Fatal("DOKU_CLIENT_ID must not reuse the sandbox client id in production")
	}
	secret := strings.TrimSpace(os.Getenv("DOKU_SECRET_KEY"))
	if sandboxSecret := strings.TrimSpace(os.Getenv("DOKU_SANDBOX_SECRET_KEY")); sandboxSecret != "" && sandboxSecret == secret {
		log.Fatal("DOKU_SECRET_KEY must not reuse the sandbox secret in production")
	}
}

func main() {
	// Load environment variables
	_ = godotenv.Load("../../.env")
	validateProductionSecrets()

	// LAUNCH-1+2: Logger & Sentry
	logger.Info("Starting payment-service", "environment", os.Getenv("ENVIRONMENT"))
	sentry.Init()
	defer sentry.Flush()

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("DATABASE_URL is not set")
	}

	// Database Connection
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		log.Fatal("Could not connect to database:", err)
	}
	defer func() { _ = db.Close() }()

	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(time.Minute * 5)

	if err := db.Ping(); err != nil {
		log.Fatal("Database is unreachable:", err)
	}
	middleware.LogJSON("info", "database connection established", map[string]interface{}{})

	// Feature Flag Reader
	flagReader := featureflags.NewFlagReader(db)

	// Wire Layers
	repo := repository.NewPostgresWalletRepository(db, db) // Using same DB for R/W in this simple setup
	ledgerRepo := repository.NewPostgresLedgerRepository(db)
	svc := service.NewWalletService(repo, ledgerRepo, repo.(domain.SettingsRepository), db, flagReader)
	h := handler.NewWalletHandler(svc)
	paymentIntentRepo := repository.NewPostgresPaymentIntentRepository(db)
	providerRegistry, err := provider.NewEnvRegistry()
	if err != nil {
		if isProductionRuntime() {
			log.Fatal("Payment provider configuration is invalid:", err)
		}
		// Without credentials no provider can be selected or verified, so the
		// webhook route rejects every callback instead of trusting one.
		log.Printf("payment providers unavailable, webhooks will be rejected: %v", err)
		providerRegistry = provider.NewRegistry()
	}
	go service.NewPaymentIntentExpiryWorker(paymentIntentRepo).Run(context.Background())
	wh := handler.NewWebhookHandler(svc, providerRegistry, paymentIntentRepo)
	paymentIntentHandler := handler.NewPaymentIntentHandler(paymentIntentRepo)
	paymentMethodCatalogHandler := handler.NewPaymentMethodCatalogHandler(db)
	chargebackHandler := handler.NewChargebackHandler(db)
	refundEventHandler := handler.NewRefundEventHandler(db)
	balanceRepo := repository.NewPostgresBalanceRepository(db)
	balanceHandler := handler.NewBalanceHandler(balanceRepo)
	reconciliationStore := repository.NewPostgresReconciliationStore(db)
	reconciliationHandler := handler.NewReconciliationHandler(service.NewReconciliationService(reconciliationStore))

	// BNPL: the local ledger stays the only money source of truth; the partner
	// adapter is swappable and defaults to the simulator until a real financing
	// partner is contracted.
	bnplRepo := repository.NewPostgresBnplRepository(db, db)
	var bnplPartner domain.BnplPartner = bnplsim.NewSimulator()
	if partnerName := strings.TrimSpace(os.Getenv("BNPL_PARTNER")); partnerName != "" && !strings.EqualFold(partnerName, "simulator") {
		if isProductionRuntime() {
			log.Fatal("BNPL_PARTNER is not a configured adapter:", partnerName)
		}
		log.Printf("unknown BNPL_PARTNER %q, falling back to simulator", partnerName)
	}
	bnplService := service.NewBnplService(bnplRepo, ledgerRepo, bnplPartner)
	bnplHandler := handler.NewBnplHandler(bnplService)

	// Router
	mux := http.NewServeMux()

	// API v1 — Wallet Endpoints
	// Metode ditegakkan di lapisan rute: mux.HandleFunc menerima metode apa pun
	// dan BaseChain tidak memeriksanya, sehingga GET ke rute mutasi sebelumnya
	// masuk sampai ke logika uang (lihat middleware.RequireMethod).
	mux.HandleFunc("/api/v1/wallet/balance", middleware.RequireMethod(http.MethodGet, middleware.BaseChain(h.GetBalance)))
	mux.HandleFunc("/api/v1/wallet/topup", middleware.RequireMethod(http.MethodPost, middleware.BaseChain(h.TopUp)))
	mux.HandleFunc("/api/v1/wallet/deposit", middleware.RequireMethod(http.MethodPost, middleware.BaseChain(h.Deposit)))
	mux.HandleFunc("/api/v1/wallet/withdraw", middleware.RequireMethod(http.MethodPost, middleware.BaseChain(h.Withdraw)))
	mux.HandleFunc("/api/v1/wallet/refund", middleware.RequireMethod(http.MethodPost, middleware.BaseChain(h.Refund)))
	mux.HandleFunc("/api/v1/payment-intents", middleware.BaseChain(paymentIntentHandler.Create))
	mux.HandleFunc("/api/v1/payment-intents/", middleware.BaseChain(paymentIntentHandler.Get))
	mux.HandleFunc("/api/v1/payment-methods", middleware.BaseChain(paymentMethodCatalogHandler.List))

	// BNPL (paylater): eligibility and customer-facing loan lifecycle.
	mux.HandleFunc("/api/v1/bnpl/eligibility", middleware.BaseChain(bnplHandler.CheckEligibility))
	mux.HandleFunc("/api/v1/bnpl/loans", middleware.BaseChain(bnplHandler.CreateLoan))
	mux.HandleFunc("/api/v1/bnpl/loans/{id}", middleware.BaseChain(bnplHandler.GetLoan))
	mux.HandleFunc("/api/v1/bnpl/loans/{id}/cancel", middleware.BaseChain(bnplHandler.CancelLoan))

	// BNPL internal: merchant disbursement and the dunning clock.
	mux.HandleFunc("/api/internal/bnpl/loans/{id}/disbursements", middleware.BaseChain(bnplHandler.InternalOnly(bnplHandler.Disburse)))
	mux.HandleFunc("/api/internal/bnpl/loans/{id}/installments/{installmentId}/payments", middleware.BaseChain(bnplHandler.InternalOnly(bnplHandler.RepayInstallment)))
	mux.HandleFunc("/api/internal/bnpl/loans/{id}/installments/{installmentId}/overdue", middleware.BaseChain(bnplHandler.InternalOnly(bnplHandler.MarkOverdue)))
	mux.HandleFunc("/api/internal/payment-intents/events", middleware.BaseChain(paymentIntentHandler.ApplyInternalEvent))
	mux.HandleFunc("/api/internal/payment/chargebacks/events", middleware.BaseChain(chargebackHandler.Ingest))
	mux.HandleFunc("/api/internal/payment/refunds/events", middleware.BaseChain(refundEventHandler.Ingest))
	mux.HandleFunc("/api/internal/payment/balances/operations", middleware.BaseChain(balanceHandler.Apply))
	mux.HandleFunc("/api/internal/payment/reconciliation", middleware.BaseChain(reconciliationHandler.Reconcile))
	mux.HandleFunc("/api/internal/wallet/refund", middleware.BaseChain(h.Refund))

	// Internal SOS wallet handlers
	mux.HandleFunc("/api/internal/wallet/sos-penalty", middleware.BaseChain(h.SosPenalty))
	mux.HandleFunc("/api/internal/wallet/sos-reward", middleware.BaseChain(h.SosReward))
	mux.HandleFunc("/api/internal/wallet/hold-deduct", middleware.BaseChain(h.HoldDeduct))
	mux.HandleFunc("/api/internal/wallet/hold-autorefill", middleware.BaseChain(h.HoldAutoRefill))
	mux.HandleFunc("/api/internal/wallet/hold-minimum", middleware.BaseChain(h.SetHoldMinimum))
	mux.HandleFunc("/api/internal/wallet/tip", middleware.BaseChain(h.Tip))
	mux.HandleFunc("/api/internal/wallet/tip/refund", middleware.BaseChain(h.TipRefund)) // FB-083

	// Webhooks
	mux.HandleFunc("/webhooks/{provider}", middleware.RequireMethod(http.MethodPost, middleware.BaseChain(wh.Webhook)))

	// Health Check — probe container memakai GET (Dockerfile:62, compose:908).
	mux.HandleFunc("/health", middleware.RequireMethod(http.MethodGet, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("OK"))
	}))

	// LAUNCH-5: Swagger UI (enabled via SWAGGER_ENABLED=true env, default: non-production only)
	if strings.ToLower(os.Getenv("SWAGGER_ENABLED")) != "false" || !isProductionRuntime() {
		mux.Handle("/swagger/", httpSwagger.WrapHandler)
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8084"
	}

	server := &http.Server{
		Addr:         ":" + port,
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	middleware.LogJSON("info", "server starting", map[string]interface{}{"port": port})
	if err := server.ListenAndServe(); err != nil {
		log.Fatal("Server failed to start:", err)
	}
}
