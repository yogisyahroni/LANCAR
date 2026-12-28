package main

import (
	"net/http"
	"os"
	"strings"

	"tembus/order-service/internal/middleware"
)

// phaseInternalRoutes memegang blok route yang dipindah apa adanya dari phase_routes.go.
// Urutan di dalamnya adalah urutan registrasi mux dan tidak boleh diubah.
func (a *app) phaseInternalRoutes() {
	// Internal Orchestration Routes (Should be IP-whitelisted or internally routed)
	a.mux.HandleFunc("/api/v1/internal/orders/matching", a.orderHandler.InternalStartMatching)
	a.mux.HandleFunc("/api/v1/internal/orders/retry-matching", a.orderHandler.InternalRetryMatching)
	// Merchant cancellation must cross the canonical order boundary so courier
	// assignment, refund policy, inventory release, and audit stay atomic.
	a.mux.HandleFunc("/api/v1/internal/orders/merchant-cancel", a.orderHandler.InternalMerchantCancel)
	// PARITY-2026-009: merchant-service memanggil route dining internal ini
	// dengan X-Internal-Api-Key; aturan bisnis tetap milik order-service.
	a.mux.HandleFunc("GET /api/v1/internal/dining/tables", middleware.BaseChain(a.reservationHandler.InternalListTables))
	a.mux.HandleFunc("POST /api/v1/internal/dining/tables", middleware.BaseChain(a.reservationHandler.InternalCreateTable))
	a.mux.HandleFunc("PATCH /api/v1/internal/dining/tables/{id}", middleware.BaseChain(a.reservationHandler.InternalUpdateTable))
	a.mux.HandleFunc("GET /api/v1/internal/dining/availability", middleware.BaseChain(a.reservationHandler.InternalAvailability))
	a.mux.HandleFunc("GET /api/v1/internal/dining/reservations", middleware.BaseChain(a.reservationHandler.InternalListReservations))
	a.mux.HandleFunc("POST /api/v1/internal/dining/reservations/{id}/no-show", middleware.BaseChain(a.reservationHandler.InternalMarkNoShow))

	// Rating Endpoints
	a.mux.HandleFunc("/api/v1/customer/orders/", middleware.BaseChain(middleware.AuthMiddleware(func(w http.ResponseWriter, r *http.Request) {
		// Manual routing for /api/v1/customer/orders/{id}/rating
		if strings.HasSuffix(r.URL.Path, "/rating") && r.Method == http.MethodPost {
			middleware.RequireIdempotencyKey(a.writeDB, "rating.courier.create", a.orderHandler.SubmitCourierRating).ServeHTTP(w, r)
			return
		}
		// FOOD-BIKE-059/060: rating makanan merchant, terpisah dari driver
		if strings.HasSuffix(r.URL.Path, "/merchant-rating") && r.Method == http.MethodPost {
			middleware.RequireIdempotencyKey(a.writeDB, "rating.merchant.create", a.orderHandler.SubmitMerchantRating).ServeHTTP(w, r)
			return
		}
		// If other /orders/ routes exist, handle them here...
		http.Error(w, "Not found", http.StatusNotFound)
	})))
	a.mux.HandleFunc("/api/v1/customer/rating-reminders", middleware.BaseChain(middleware.AuthMiddleware(a.orderHandler.GetRatingReminders)))

	a.mux.HandleFunc("/api/v1/internal/refunds/process", func(w http.ResponseWriter, r *http.Request) {
		if !middleware.RequireInternalAPIKey(r, os.Getenv("INTERNAL_API_KEY"), r.Header.Get("X-Internal-Api-Key"), "refund.process") {
			return
		}
		a.refundHandler.CreateRefund(w, r)
	})
	a.mux.HandleFunc("/api/v1/internal/refunds/items", func(w http.ResponseWriter, r *http.Request) {
		if !middleware.RequireInternalAPIKey(r, os.Getenv("INTERNAL_API_KEY"), r.Header.Get("X-Internal-Api-Key"), "refund.items") {
			return
		}
		a.refundHandler.CreateItemRefund(w, r)
	})
	a.mux.HandleFunc("/api/v1/internal/refunds/reconcile", a.refundHandler.ReconcileRefund)
	// FB-084: notif push customer saat merchant reject (dipanggil merchant-service)
	a.mux.HandleFunc("/api/v1/internal/push/order-cancelled", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			a.pushHandler.NotifyCustomerOrderCancelled(w, r)
		}
	})
	// FB-087: notif push customer saat merchant ubah item order (dipanggil merchant-service)
	a.mux.HandleFunc("/api/v1/internal/push/order-updated", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			a.pushHandler.NotifyCustomerOrderUpdated(w, r)
		}
	})
	// FB-124: notifikasi in-app + push saat merchant menerima order (dipanggil merchant-service)
	a.mux.HandleFunc("/api/v1/internal/notifications/merchant-accepted", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			a.notificationHandler.NotifyCustomerMerchantAccepted(w, r)
		}
	})
	// PART V: canonical semantic communication event and provider-neutral
	// delivery receipts. Producers submit an event/template reference; this
	// service owns idempotency and the notification inbox projection.
	// WP-10: metode ditegakkan di lapisan rute; pemanggil: admin-service
	// support-case-notification-worker.ts (POST).
	a.mux.HandleFunc("/api/v1/internal/communications/events", middleware.RequireMethod(http.MethodPost, a.communicationHandler.CreateEvent))
	a.mux.HandleFunc("/api/v1/internal/communications/deliveries/{id}/receipt", a.communicationHandler.Receipt)
	a.mux.HandleFunc("/api/v1/internal/communications/deliveries/{id}/replay", a.communicationHandler.ReplayDelivery)
	a.mux.HandleFunc("/api/v1/communications/preferences", middleware.BaseChain(middleware.AuthMiddleware(a.communicationHandler.Preference)))
}
