package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
	"tembus/integration-gateway/internal/authz"
	"tembus/integration-gateway/internal/domain"
	"tembus/integration-gateway/internal/handler"
	"tembus/integration-gateway/internal/provider"
	posrepository "tembus/integration-gateway/internal/repository"
	trackingworker "tembus/integration-gateway/internal/worker"
)

func main() {
	// Load environment variables
	err := godotenv.Load("../../.env")
	if err != nil {
		log.Println("No .env file found, using system environment variables")
	}

	// ─────────────────────────────────────────────
	// Provider Setup
	// ─────────────────────────────────────────────
	otpProv, err := provider.NewOTPProvider("")
	if err != nil {
		log.Fatalf("[integration-gateway] failed to init OTP Provider: %v", err)
	}
	log.Println("[integration-gateway] OTP provider initialized successfully")

	mapsProv, err := provider.NewMapsProvider("")
	if err != nil {
		log.Fatalf("[integration-gateway] failed to init Maps Provider: %v", err)
	}
	log.Println("[integration-gateway] Maps provider initialized successfully")

	jneProv := provider.NewJNEProvider()
	jntProv := provider.NewJNTProvider()
	webhookRegistry := provider.NewWebhookAdapterRegistry()
	jneWebhook, _ := webhookRegistry.Get("jne")
	jntWebhook, _ := webhookRegistry.Get("jnt")
	logisticsRegistry := provider.NewLogisticsProviderRegistry()
	logisticsRegistry.Register(domain.ProviderRegistration{
		Descriptor: domain.ProviderDescriptor{
			Code: "jne", Name: "JNE Express",
			Capabilities: []domain.LogisticsCapability{domain.CapabilityTariff, domain.CapabilityShipment, domain.CapabilityTracking, domain.CapabilityWebhook},
		},
		Tariff: jneProv, Shipment: jneProv, Tracking: jneProv, Webhook: jneWebhook,
	})
	logisticsRegistry.Register(domain.ProviderRegistration{
		Descriptor: domain.ProviderDescriptor{
			Code: "jnt", Name: "J&T Express",
			Capabilities: []domain.LogisticsCapability{domain.CapabilityTariff, domain.CapabilityShipment, domain.CapabilityTracking, domain.CapabilityWebhook},
		},
		Tariff: jntProv, Shipment: jntProv, Tracking: jntProv, Webhook: jntWebhook,
	})
	if err := logisticsRegistry.Validate(); err != nil {
		log.Fatalf("[integration-gateway] invalid logistics provider registry: %v", err)
	}
	log.Println("[integration-gateway] Logistics 3PL providers initialized successfully")

	posProviderCode := os.Getenv("POS_PROVIDER_CODE")
	if posProviderCode == "" {
		posProviderCode = "generic-pos"
	}
	posProviderName := os.Getenv("POS_PROVIDER_NAME")
	if posProviderName == "" {
		posProviderName = "Generic POS/KDS"
	}
	posAdapter := provider.NewHTTPPOSAdapter(posProviderCode, posProviderName,
		os.Getenv("POS_PROVIDER_URL"), os.Getenv("POS_PROVIDER_API_KEY"))
	posRegistry := provider.NewPOSProviderRegistry()
	posRegistry.Register(domain.POSProviderRegistration{
		Descriptor: domain.POSProviderDescriptor{
			Code: posProviderCode, Name: posProviderName,
			Capabilities: []domain.POSCapability{
				domain.POSCapabilityOrderReceipt,
				domain.POSCapabilityCatalogSync,
				domain.POSCapabilityInventorySync,
				domain.POSCapabilityHealth,
			},
		},
		Order: posAdapter, Catalog: posAdapter, Inventory: posAdapter, Health: posAdapter,
	})
	if err := posRegistry.Validate(); err != nil {
		log.Fatalf("[integration-gateway] invalid POS provider registry: %v", err)
	}
	var posRepo domain.POSRepository
	var posDB *sql.DB
	if databaseURL := os.Getenv("DATABASE_URL"); databaseURL != "" {
		posDB, err = sql.Open("postgres", databaseURL)
		if err != nil {
			log.Printf("[integration-gateway] POS state database unavailable: %v", err)
		} else if err = posDB.Ping(); err != nil {
			log.Printf("[integration-gateway] POS state database ping failed: %v", err)
			_ = posDB.Close()
			posDB = nil
		} else {
			posRepo = posrepository.NewPostgresPOSRepository(posDB)
			log.Println("[integration-gateway] POS delivery state initialized")
		}
	} else {
		log.Println("[integration-gateway] DATABASE_URL is not configured; POS delivery endpoints will fail closed")
	}
	if posDB != nil {
		defer posDB.Close()
	}

	// ─────────────────────────────────────────────
	// Handlers & Router Setup
	// ─────────────────────────────────────────────
	mux := http.NewServeMux()

	// Middleware for Internal API Key (authentication between microservices).
	//
	// Gagal-tertutup: kunci yang tidak dikonfigurasi menolak melayani rute
	// internal, bukan membukanya. Lihat internal/authz untuk alasannya dan untuk
	// test yang mengunci perilakunya.
	internalKey := os.Getenv("INTERNAL_API_KEY")
	authMiddleware := func(next http.Handler) http.Handler {
		return authz.InternalKeyMiddleware(internalKey, next)
	}

	otpHandler := handler.NewOTPHandler(otpProv)
	paymentHandler := handler.NewPaymentHandler()
	mapsHandler := handler.NewMapsHandler(mapsProv)
	logisticsHandler := handler.NewLogisticsHandler(logisticsRegistry)
	posHandler := handler.NewPOSHandler(posRegistry, posRepo)
	trackingWebhookHandler := handler.NewTrackingWebhookHandler()

	// Routes
	mux.Handle("/api/internal/otp/send-wa", authMiddleware(http.HandlerFunc(otpHandler.SendWA)))
	mux.Handle("/api/internal/otp/send-sms", authMiddleware(http.HandlerFunc(otpHandler.SendSMS)))

	mux.Handle("/api/internal/payment/invoice", authMiddleware(http.HandlerFunc(paymentHandler.CreateInvoice)))
	mux.Handle("/api/internal/payment/disburse", authMiddleware(http.HandlerFunc(paymentHandler.CreateDisbursement)))
	mux.Handle("/api/internal/payment/disburse/", authMiddleware(http.HandlerFunc(paymentHandler.QueryDisbursement)))

	mux.Handle("/api/internal/maps/distance-matrix", authMiddleware(http.HandlerFunc(mapsHandler.GetDistanceMatrix)))
	mux.Handle("/api/internal/maps/optimize-waypoints", authMiddleware(http.HandlerFunc(mapsHandler.OptimizeWaypoints)))
	mux.Handle("/api/internal/maps/providers", authMiddleware(http.HandlerFunc(mapsHandler.ProviderDiagnostics)))

	mux.Handle("/api/internal/logistics/create-order", authMiddleware(http.HandlerFunc(logisticsHandler.CreateOrder)))
	mux.Handle("/api/internal/logistics/tariff", authMiddleware(http.HandlerFunc(logisticsHandler.CheckTariff)))
	mux.Handle("/api/internal/logistics/providers", authMiddleware(http.HandlerFunc(logisticsHandler.ListProviders)))

	// POS/KDS integration boundary. The gateway owns delivery/reconciliation
	// state; order-service remains the only authority that accepts a customer
	// order into preparing.
	mux.Handle("/api/internal/pos/orders", authMiddleware(http.HandlerFunc(posHandler.ReceiveOrder)))
	mux.Handle("/api/internal/pos/catalog", authMiddleware(http.HandlerFunc(posHandler.SyncCatalog)))
	mux.Handle("/api/internal/pos/inventory", authMiddleware(http.HandlerFunc(posHandler.SyncInventory)))
	mux.Handle("/api/internal/pos/health", authMiddleware(http.HandlerFunc(posHandler.Health)))
	mux.Handle("/api/internal/pos/reconciliation", authMiddleware(http.HandlerFunc(posHandler.Reconciliation)))

	// Webhook dari 3PL eksternal (verifikasi signature di dalam handler)
	mux.HandleFunc("/api/v1/logistics/webhook", trackingWebhookHandler.HandleProviderWebhook)
	mux.HandleFunc("/api/v1/logistics/webhook/", trackingWebhookHandler.HandleProviderWebhook)

	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		// net/http ResponseWriter.Write mengembalikan (int, error). Keduanya
		// dibuang eksplisit: health probe tidak punya jalur pemulihan, dan
		// pengabaian yang terlihat lebih jujur daripada galat yang hilang.
		_, _ = w.Write([]byte("OK"))
	})
	mux.HandleFunc("/ready", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		ready := logisticsRegistry.Validate() == nil
		if !ready {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ready": ready, "providers": logisticsRegistry.Diagnostics(),
		})
	})

	// ─────────────────────────────────────────────
	// Server Start
	// ─────────────────────────────────────────────
	port := os.Getenv("INTEGRATION_GATEWAY_PORT")
	if port == "" {
		port = "8085"
	}

	srv := &http.Server{
		Addr:         ":" + port,
		Handler:      mux,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Graceful shutdown channel
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)

	go func() {
		log.Printf("[integration-gateway] Server listening on port %s", port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[integration-gateway] listen err: %v", err)
		}
	}()

	// Pull is the fallback for providers without webhook capability. For
	// webhook-capable providers it is opt-in reconciliation, never the primary
	// event source. Targets are loaded from persisted order-service rows.
	orderServiceURL := os.Getenv("ORDER_SERVICE_URL")
	if orderServiceURL == "" {
		orderServiceURL = "http://order-service:8083"
	}
	pollInterval := 5 * time.Minute
	if seconds, err := strconv.Atoi(os.Getenv("TRACKING_POLL_INTERVAL_SECONDS")); err == nil && seconds > 0 {
		pollInterval = time.Duration(seconds) * time.Second
	}
	reconcileWebhooks := os.Getenv("TRACKING_RECONCILIATION_ENABLED") == "true"
	trackingPollWorker := trackingworker.NewTrackingPollWorker(
		trackingworker.NewHTTPTrackingPollSource(orderServiceURL, os.Getenv("INTERNAL_API_KEY")),
		trackingworker.NewHTTPTrackingEventSink(orderServiceURL, os.Getenv("INTERNAL_API_KEY")),
		logisticsRegistry,
		pollInterval,
		reconcileWebhooks,
	)
	workerCtx, workerCancel := context.WithCancel(context.Background())
	go trackingPollWorker.Run(workerCtx)

	<-quit
	log.Println("[integration-gateway] Shutting down gracefully...")
	workerCancel()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("[integration-gateway] Server forced to shutdown: %v", err)
	}

	log.Println("[integration-gateway] Exited properly")
}
