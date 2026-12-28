package main

import (
	"net/http"

	"tembus/order-service/internal/middleware"
)

// phaseTrackingRoutes memegang blok route yang dipindah apa adanya dari phase_routes.go.
// Urutan di dalamnya adalah urutan registrasi mux dan tidak boleh diubah.
func (a *app) phaseTrackingRoutes() {
	// Tracking Routes
	a.mux.HandleFunc("/api/v1/tracking/location", middleware.BaseChain(middleware.AuthMiddleware(a.trackingHandler.UpdateLocation)))
	a.mux.HandleFunc("/api/v1/tracking/sync", middleware.BaseChain(middleware.AuthMiddleware(a.trackingHandler.SyncLocations)))
	a.mux.HandleFunc("/api/v1/tracking", middleware.BaseChain(middleware.AuthMiddleware(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			a.trackingHandler.GetTracking(w, r)
		}
	})))

	// Notification Routes
	a.mux.HandleFunc("/api/v1/notifications", middleware.BaseChain(middleware.AuthMiddleware(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			a.notificationHandler.GetInbox(w, r)
		}
	})))
	a.mux.HandleFunc("/api/v1/notifications/read", middleware.BaseChain(middleware.AuthMiddleware(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPatch {
			a.notificationHandler.MarkAsRead(w, r)
		}
	})))
	a.mux.HandleFunc("/api/v1/notifications/preferences", middleware.BaseChain(middleware.AuthMiddleware(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			a.notificationHandler.GetMerchantPreferences(w, r)
			return
		}
		a.notificationHandler.UpdateMerchantPreferences(w, r)
	})))
	// Tax Routes
	a.mux.HandleFunc("POST /api/v1/tax/efaktur/export", middleware.BaseChain(middleware.AuthMiddleware(middleware.RoleCheck(middleware.RoleAdmin, middleware.RoleFinance)(a.taxHandler.GenerateEFakturExport))))
	a.mux.HandleFunc("GET /api/v1/tax/efaktur/download", middleware.BaseChain(middleware.AuthMiddleware(middleware.RoleCheck(middleware.RoleAdmin, middleware.RoleFinance)(a.taxHandler.DownloadEFaktur))))
	a.mux.HandleFunc("PUT /api/v1/tax/efaktur/status", middleware.BaseChain(middleware.AuthMiddleware(middleware.RoleCheck(middleware.RoleAdmin, middleware.RoleFinance)(a.taxHandler.UpdateEFakturStatus))))

	// Insurance & Relay Score Routes
	a.mux.HandleFunc("/api/v1/insurance/enroll-bpjs", middleware.BaseChain(middleware.AuthMiddleware(a.insuranceHandler.EnrollBPJSTK))) // Insurance & Relay Score Routes
	a.mux.HandleFunc("/api/v1/insurance/orders/", middleware.BaseChain(middleware.AuthMiddleware(a.insuranceHandler.HandleOrderClaim)))
	a.mux.HandleFunc("GET /api/v1/admin/couriers/performance", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireRoles(adminOperatorRoles...)(a.courierScoreHandler.ListCourierPerformance))))
	a.mux.HandleFunc("PUT /api/v1/admin/couriers/{id}/tier", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireRoles(adminOperatorRoles...)(a.courierScoreHandler.AdminOverrideTier))))
	// LEG-2026-001 decision 5: the authoritative path says what the score is.
	a.mux.HandleFunc("PUT /api/v1/admin/courier-score/override", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireRoles(adminOperatorRoles...)(a.courierScoreHandler.AdminOverrideScore))))
	// Deprecated path alias for one release window; logs every hit so the
	// remaining callers are visible before the alias is removed.
	a.mux.HandleFunc("PUT /api/v1/admin/relay-score/override", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireRoles(adminOperatorRoles...)(a.courierScoreHandler.AdminOverrideScoreDeprecatedPath))))
}
