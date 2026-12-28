package main

import (
	"encoding/json"
	"net/http"

	"tembus/integration-gateway/internal/authz"
	"tembus/integration-gateway/internal/domain"
	"tembus/integration-gateway/internal/handler"
	"tembus/integration-gateway/internal/middleware"
)

type routeHandlers struct {
	internalKey       string
	otp               *handler.OTPHandler
	payment           *handler.PaymentHandler
	maps              *handler.MapsHandler
	logistics         *handler.LogisticsHandler
	pos               *handler.POSHandler
	tracking          *handler.TrackingWebhookHandler
	logisticsRegistry domain.LogisticsProviderRegistry
}

func newMux(deps routeHandlers) *http.ServeMux {
	mux := http.NewServeMux()

	// Middleware for Internal API Key (authentication between microservices).
	// Gagal-tertutup: kunci yang tidak dikonfigurasi menolak melayani rute
	// internal, bukan membukanya.
	authMiddleware := func(next http.Handler) http.Handler {
		return authz.InternalKeyMiddleware(deps.internalKey, next)
	}

	// Routes
	mux.Handle("/api/internal/otp/send-wa", authMiddleware(http.HandlerFunc(deps.otp.SendWA)))
	mux.Handle("/api/internal/otp/send-sms", authMiddleware(http.HandlerFunc(deps.otp.SendSMS)))

	mux.Handle("/api/internal/payment/invoice", authMiddleware(middleware.RequireMethod(http.MethodPost, deps.payment.CreateInvoice)))
	mux.Handle("/api/internal/payment/disburse", authMiddleware(middleware.RequireMethod(http.MethodPost, deps.payment.CreateDisbursement)))
	mux.Handle("/api/internal/payment/disburse/", authMiddleware(http.HandlerFunc(deps.payment.QueryDisbursement)))

	mux.Handle("/api/internal/maps/distance-matrix", authMiddleware(middleware.RequireMethod(http.MethodPost, deps.maps.GetDistanceMatrix)))
	mux.Handle("/api/internal/maps/optimize-waypoints", authMiddleware(middleware.RequireMethod(http.MethodPost, deps.maps.OptimizeWaypoints)))
	mux.Handle("/api/internal/maps/providers", authMiddleware(http.HandlerFunc(deps.maps.ProviderDiagnostics)))

	mux.Handle("/api/internal/logistics/create-order", authMiddleware(http.HandlerFunc(deps.logistics.CreateOrder)))
	mux.Handle("/api/internal/logistics/tariff", authMiddleware(http.HandlerFunc(deps.logistics.CheckTariff)))
	mux.Handle("/api/internal/logistics/providers", authMiddleware(http.HandlerFunc(deps.logistics.ListProviders)))

	// POS/KDS integration boundary. The gateway owns delivery/reconciliation
	// state; order-service remains the only authority that accepts a customer
	// order into preparing.
	mux.Handle("/api/internal/pos/orders", authMiddleware(http.HandlerFunc(deps.pos.ReceiveOrder)))
	mux.Handle("/api/internal/pos/catalog", authMiddleware(http.HandlerFunc(deps.pos.SyncCatalog)))
	mux.Handle("/api/internal/pos/inventory", authMiddleware(http.HandlerFunc(deps.pos.SyncInventory)))
	mux.Handle("/api/internal/pos/health", authMiddleware(http.HandlerFunc(deps.pos.Health)))
	mux.Handle("/api/internal/pos/reconciliation", authMiddleware(http.HandlerFunc(deps.pos.Reconciliation)))

	// Webhook dari 3PL eksternal (verifikasi signature di dalam handler)
	mux.HandleFunc("/api/v1/logistics/webhook", deps.tracking.HandleProviderWebhook)
	mux.HandleFunc("/api/v1/logistics/webhook/", deps.tracking.HandleProviderWebhook)

	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("OK"))
	})
	mux.HandleFunc("/ready", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		ready := deps.logisticsRegistry.Validate() == nil
		if !ready {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ready": ready, "providers": deps.logisticsRegistry.Diagnostics(),
		})
	})
	return mux
}
