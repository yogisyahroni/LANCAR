package main

import (
	"net/http"

	"tembus/order-service/internal/middleware"
)

// Rute admin dipisah dari phase_routes.go supaya berkas itu kembali di bawah
// anggaran baris (650). Isinya dipindah apa adanya, tanpa mengubah satu pun
// gerbang: setiap rute tetap memakai middleware yang sama seperti sebelumnya.
func (a *app) phaseAdminRoutes() {
	// Admin Routes (Protected by Auth and Admin Role)
	a.mux.HandleFunc("/api/v1/admin/payouts/trigger", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireRoles(adminMoneyRoles...)(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			a.payoutHandler.TriggerBatchPayout(w, r)
		}
	}))))
	a.mux.HandleFunc("/api/v1/admin/refunds/process", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireRoles(adminMoneyRoles...)(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			a.refundHandler.CreateRefund(w, r)
		}
	}))))
	a.mux.HandleFunc("/api/v1/admin/notifications/templates", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireRoles(adminOperatorRoles...)(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			a.notificationHandler.ManageTemplates(w, r)
		}
	}))))
	a.mux.HandleFunc("/api/v1/admin/communications/templates", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireRoles(adminOperatorRoles...)(a.communicationHandler.Templates))))
	a.mux.HandleFunc("/api/v1/admin/communications/templates/protected-draft", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireRoles(adminOperatorRoles...)(a.communicationHandler.CreateProtectedDraft))))
	a.mux.HandleFunc("/api/v1/admin/communications/templates/approve", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireRoles(adminOperatorRoles...)(a.communicationHandler.ApproveTemplate))))
	// Metode ditegakkan di lapisan rute (WP-10); lihat docs/bug-sweep/ORDER-METHOD-GUARDS.md.
	a.mux.HandleFunc("/api/v1/admin/communications/delivery-health", middleware.RequireMethod(http.MethodGet, middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireRoles(adminOperatorRoles...)(a.communicationHandler.DeliveryHealth)))))
	a.mux.HandleFunc("/api/v1/admin/sla/dashboard", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireRoles(adminOperatorRoles...)(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			a.slaHandler.GetDashboard(w, r)
		}
	}))))
	a.mux.HandleFunc("/api/v1/admin/meeting-points", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireRoles(adminOperatorRoles...)(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			a.adminHandler.CreateMeetingPoint(w, r)
		} else if r.Method == http.MethodGet {
			a.adminHandler.GetMeetingPointAnalytics(w, r)
		}
	}))))
	a.mux.HandleFunc("/api/v1/admin/meeting-points/", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireRoles(adminOperatorRoles...)(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			a.adminHandler.UpdateMeetingPoint(w, r)
		} else if r.Method == http.MethodDelete {
			a.adminHandler.DeleteMeetingPoint(w, r)
		}
	}))))
	a.mux.HandleFunc("/api/v1/admin/pricing/config", middleware.BaseChain(middleware.AuthMiddleware(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			a.adminHandler.GetPricingConfig(w, r)
		} else if r.Method == http.MethodPut {
			// Mengubah konfigurasi harga menggerakkan uang, jadi hanya peran
			// pemilik ekonomi yang boleh. Membaca tetap terbuka bagi peran yang
			// perlu melihat harga untuk bekerja — itulah beda Get dan Update.
			middleware.RequireRoles(adminMoneyRoles...)(a.adminHandler.UpdatePricingConfig)(w, r)
		}
	})))
	a.mux.HandleFunc("/api/v1/admin/pricing/simulate", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireRoles(adminOperatorRoles...)(a.adminHandler.SimulatePrice))))

	// RH-002: katalog kendaraan ride dan verifikasi kelas layanan tanpa deploy.
	// RH-030: seluruh permukaan /api/v1/admin/ride digerbangi peran, bukan hanya
	// autentikasi. Sebelum ini token kurir/customer yang sah cukup untuk memanggil
	// endpoint admin (AC2 paket 08 menuntut penolakan untuk pengguna tanpa izin).
	rideAdminRead := middleware.RequireRoles(rideAdminReadRoles...)
	rideAdminWrite := middleware.RequireRoles(rideAdminWriteRoles...)
	a.mux.HandleFunc("GET /api/v1/admin/ride/vehicle-catalog", middleware.BaseChain(middleware.AuthMiddleware(rideAdminRead(a.rideVehicleAdminHandler.ListCatalogModels))))
	a.mux.HandleFunc("POST /api/v1/admin/ride/vehicle-catalog", middleware.BaseChain(middleware.AuthMiddleware(rideAdminWrite(middleware.RequireIdempotencyKey(a.writeDB, "ride.vehicle_catalog.create", a.rideVehicleAdminHandler.CreateCatalogModel)))))
	a.mux.HandleFunc("POST /api/v1/admin/ride/vehicles/{id}/service-class", middleware.BaseChain(middleware.AuthMiddleware(rideAdminWrite(middleware.RequireIdempotencyKey(a.writeDB, "ride.vehicle.class.override", a.rideVehicleAdminHandler.OverrideServiceClass)))))
	a.mux.HandleFunc("POST /api/v1/admin/ride/vehicles/{id}/verification", middleware.BaseChain(middleware.AuthMiddleware(rideAdminWrite(middleware.RequireIdempotencyKey(a.writeDB, "ride.vehicle.verification", a.rideVehicleAdminHandler.SetVerificationStatus)))))

	// RH-030: konfigurasi tarif, komisi, dan anggaran promo ride yang ber-versi.
	// Write memakai idempotency key agar klik ganda tidak menerbitkan dua versi
	// harga yang berbeda.
	a.mux.HandleFunc("GET /api/v1/admin/ride/pricing", middleware.BaseChain(middleware.AuthMiddleware(rideAdminRead(a.ridePricingAdminHandler.GetConfig))))
	a.mux.HandleFunc("PUT /api/v1/admin/ride/pricing", middleware.BaseChain(middleware.AuthMiddleware(rideAdminWrite(middleware.RequireIdempotencyKey(a.writeDB, "ride.pricing.publish", a.ridePricingAdminHandler.PublishPolicy)))))
	a.mux.HandleFunc("PUT /api/v1/admin/ride/tariff-bands", middleware.BaseChain(middleware.AuthMiddleware(rideAdminWrite(middleware.RequireIdempotencyKey(a.writeDB, "ride.tariff_band.upsert", a.ridePricingAdminHandler.UpsertTariffBand)))))
	a.mux.HandleFunc("PUT /api/v1/admin/ride/promo-budget", middleware.BaseChain(middleware.AuthMiddleware(rideAdminWrite(middleware.RequireIdempotencyKey(a.writeDB, "ride.promo_budget.set", a.ridePricingAdminHandler.SetPromoBudget)))))

	// F8: rekaman audio keselamatan hanya boleh diputar setelah ditautkan ke
	// insiden, dan hanya oleh peran admin. Setiap pemutaran menulis audit log;
	// penautan sendiri memakai idempotency key supaya klik ganda tidak menautkan
	// dua kali ke insiden berbeda.
	a.mux.HandleFunc("POST /api/v1/admin/ride/orders/{id}/audio/incident", middleware.BaseChain(middleware.AuthMiddleware(rideAdminWrite(middleware.RequireIdempotencyKey(a.writeDB, "ride.audio.incident", a.rideAudioHandler.AttachIncident)))))
	a.mux.HandleFunc("GET /api/v1/admin/ride/orders/{id}/audio/playback", middleware.BaseChain(middleware.AuthMiddleware(rideAdminRead(middleware.LimitByIP(a.rdb)(a.rideAudioHandler.Playback)))))
	// L4 / Perpres 27/2026 Pasal 13: the accounting separation export. Read-only and
	// behind the admin read roles, because it aggregates revenue across every
	// vertical and exists to be submitted to a ministry rather than shown to a user.
	a.mux.HandleFunc("GET /api/v1/admin/ride/ledger-separation", middleware.BaseChain(middleware.AuthMiddleware(rideAdminRead(a.rideLedgerSeparationHandler.GetSeparationReport))))

	// Analytics Routes
	a.mux.HandleFunc("/api/v1/admin/analytics/dashboard", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireRoles(adminOperatorRoles...)(a.analyticsHandler.GetDashboardMetrics))))
	a.mux.HandleFunc("/api/v1/admin/analytics/reports", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireRoles(adminOperatorRoles...)(a.analyticsHandler.GetReport))))
	a.mux.HandleFunc("/api/v1/admin/analytics/refresh", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireRoles(adminOperatorRoles...)(a.analyticsHandler.RefreshData))))
}
