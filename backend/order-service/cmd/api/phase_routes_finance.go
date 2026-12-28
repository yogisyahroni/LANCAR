package main

import (
	"net/http"
	"strings"

	"tembus/order-service/internal/middleware"
)

// phaseFinanceRoutes memegang blok route yang dipindah apa adanya dari phase_routes.go.
// Urutan di dalamnya adalah urutan registrasi mux dan tidak boleh diubah.
func (a *app) phaseFinanceRoutes() {
	// Courier Payout Routes
	a.mux.HandleFunc("/api/v1/couriers/me/performance", middleware.BaseChain(middleware.AuthMiddleware(a.orderHandler.GetCourierPerformance)))
	// Note: We register both routes to support older clients, but the official one is earnings-ledger
	a.mux.HandleFunc("/api/v1/couriers/me/earnings", middleware.BaseChain(middleware.AuthMiddleware(a.payoutHandler.GetCourierEarnings)))
	a.mux.HandleFunc("/api/v1/courier/earnings-ledger", middleware.BaseChain(middleware.AuthMiddleware(a.payoutHandler.GetCourierEarnings)))

	// Payment Routes
	a.mux.HandleFunc("/api/v1/payments/create", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "payment.create", a.paymentHandler.CreatePayment))))
	a.mux.HandleFunc("/api/v1/payments/", middleware.BaseChain(middleware.AuthMiddleware(a.paymentHandler.GetPaymentStatus))) // for GET /payments/:id

	// Webhook Route (no auth, verify signature inside)
	a.mux.HandleFunc("/api/v1/payments/webhook", middleware.BaseChain(a.paymentHandler.HandleWebhook))

	a.mux.HandleFunc("/api/v1/payment-links", middleware.BaseChain(a.paymentLinkHandler.HandleRequest))
	a.mux.HandleFunc("/api/v1/payment-links/", middleware.BaseChain(a.paymentLinkHandler.HandleRequest))
	a.mux.HandleFunc("/api/v1/payment-links/webhook", middleware.BaseChain(a.paymentLinkHandler.HandleWebhook))
	// Aggregator first-mile handoff: actor-authenticated proof and internal provider acceptance.
	a.mux.HandleFunc("/api/v1/internal/aggregator/handoffs", middleware.BaseChain(middleware.AuthMiddleware(a.carrierHandoffHandler.RecordHandoff)))
	a.mux.HandleFunc("/api/v1/internal/aggregator/handoffs/provider-acceptance", middleware.BaseChain(a.carrierHandoffHandler.ApplyCarrierAcceptance))

	// Internal Delivery & Merchant Settlement Routes
	a.mux.HandleFunc("/api/v1/internal/delivery/webhook", middleware.BaseChain(a.deliveryWebhookHandler.HandleDeliveryEvent))
	a.mux.HandleFunc("/api/v1/internal/delivery/tracking-poll-targets", middleware.BaseChain(a.trackingPollTargetsHandler.Handle))
	a.mux.HandleFunc("/api/v1/internal/merchant-settlements", middleware.BaseChain(a.deliveryWebhookHandler.HandleListSettlements))
	// FB-080: chargeback settlement merchant per order (dipanggil admin-service saat dispute food resolved memihak customer)
	a.mux.HandleFunc("/api/v1/internal/settlements/chargeback", middleware.BaseChain(a.deliveryWebhookHandler.HandleChargeback))
	// Parity: food settlement dipicu admin-service setelah proof delivery sukses
	// (jalur courier mobile) — idempotent, sama dengan ScanPackage Go.
	a.mux.HandleFunc("/api/v1/internal/orders/food-settlement", middleware.BaseChain(a.deliveryWebhookHandler.HandleFoodSettlement))

	// Aggregator Finance Routes (Invoices & Claims)
	a.mux.HandleFunc("/api/v1/internal/aggregator-finance/invoices", middleware.BaseChain(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			a.aggregatorFinanceHandler.ImportInvoice(w, r)
		} else if r.Method == http.MethodGet {
			a.aggregatorFinanceHandler.ListInvoices(w, r)
		}
	}))
	a.mux.HandleFunc("/api/v1/internal/aggregator-finance/invoices/reconcile/", middleware.BaseChain(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			a.aggregatorFinanceHandler.ReconcileInvoice(w, r)
		}
	}))
	a.mux.HandleFunc("/api/v1/internal/aggregator-finance/invoices/approve/", middleware.BaseChain(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			a.aggregatorFinanceHandler.ApproveInvoice(w, r)
		}
	}))
	a.mux.HandleFunc("/api/v1/internal/aggregator-finance/policies", middleware.BaseChain(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			a.aggregatorFinanceHandler.ListPolicies(w, r)
		} else if r.Method == http.MethodPut || r.Method == http.MethodPost {
			a.aggregatorFinanceHandler.UpdatePolicy(w, r)
		}
	}))
	a.mux.HandleFunc("/api/v1/internal/aggregator-finance/claims", middleware.BaseChain(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			a.aggregatorFinanceHandler.SubmitClaim(w, r)
		} else if r.Method == http.MethodGet {
			a.aggregatorFinanceHandler.ListClaims(w, r)
		}
	}))
	a.mux.HandleFunc("/api/v1/internal/aggregator-finance/claims/resolve/", middleware.BaseChain(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			a.aggregatorFinanceHandler.ResolveClaim(w, r)
		}
	}))

	// Product Catalog Routes
	a.mux.HandleFunc("/api/v1/products", middleware.BaseChain(a.productCatalogHandler.HandleProducts))
	a.mux.HandleFunc("/api/v1/products/bulk", middleware.BaseChain(a.productCatalogHandler.HandleBulkUpload))
	a.mux.HandleFunc("/api/v1/products/", middleware.BaseChain(func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/api/v1/products/")
		if id == "" || id == "bulk" {
			http.Error(w, "Not found", http.StatusNotFound)
			return
		}
		a.productCatalogHandler.HandleProductByID(w, r, id)
	}))

	// Logistics Routes
	a.mux.HandleFunc("/api/v1/logistics/tariff", middleware.BaseChain(middleware.AuthMiddleware(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			a.paymentLinkHandler.CheckTariff(w, r)
		} else {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	})))
}
