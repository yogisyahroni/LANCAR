package main

import (
	"context"
	"log"
	"net/http"
	"time"

	httpSwagger "github.com/swaggo/http-swagger"
	"tembus/order-service/internal/handler"
	"tembus/order-service/internal/middleware"
	"tembus/order-service/internal/telemetry"

	_ "github.com/lib/pq"
	_ "tembus/order-service/internal/handler/docs"
)

// RH-030: roles that may read and change the ride price configuration. The
// read set includes the roles that need to see a price to do their job (support
// and finance), while publishing a price stays with the roles that own the
// economics. These lists are the authorisation contract for /api/v1/admin/ride.
var rideAdminReadRoles = []string{"super_admin", "admin", "ops_admin", "finance_admin", "finance", "cs_agent"}
var rideAdminWriteRoles = []string{"super_admin", "ops_admin", "finance_admin"}

// RH-009 butir 1: rute admin yang menggerakkan uang didaftarkan hanya dengan
// AuthMiddleware, tanpa pemeriksaan peran — sehingga token customer atau kurir
// yang sah cukup untuk memicunya. Ini kelas cacat yang sama dengan yang sudah
// dicatat pada /api/v1/admin/ride (RH-030); rute di bawah hanya tertinggal.
//
// Daftar peran mengikuti kosakata admin-service untuk rute uangnya
// (super_admin, ops_admin, finance_admin, finance) agar operator yang berwenang
// di sana tidak ikut terkunci di sini.
var adminMoneyRoles = []string{"super_admin", "admin", "finance_admin", "finance", "ops_admin"}

// Peran yang boleh mengakses permukaan admin operasional (analitik, template
// komunikasi, meeting point, skor kurir). Ini mencerminkan guard dasar
// admin-service (admin.routes.ts: requireRole(...) untuk seluruh /admin), dengan
// tambahan admin agar peran lama tetap berfungsi.
var adminOperatorRoles = []string{"super_admin", "admin", "ops_admin", "finance_admin", "finance", "cs_agent", "zone_manager"}

// phaseRoutes mirrors the matching span of the original straight-line main.
func (a *app) phaseRoutes() {
	// Routes
	a.mux = http.NewServeMux()
	a.transactionLoadShedder = middleware.NewTransactionLoadShedderFromEnv()

	// Infrastructure Routes
	a.mux.HandleFunc("/health", handler.HealthHandler)
	a.mux.HandleFunc("/ready", handler.ReadinessHandlerFunc(a.db))
	a.mux.Handle("/metrics", telemetry.Default().Handler())

	// Swagger Documentation (Secure in Production)
	a.mux.Handle("/swagger/", httpSwagger.WrapHandler)

	// WebSocket Route
	a.mux.HandleFunc("/ws", middleware.AuthMiddleware(a.wsHandler.ServeHTTP))

	// Blok route dipindah ke phase_routes_*.go supaya berkas ini kembali di bawah
	// anggaran baris. Isinya dipindah apa adanya: urutan pemanggilan di bawah sama
	// dengan urutan registrasi sebelumnya, dan gerbang tiap rute tidak berubah.
	a.phasePublicRoutes()
	a.phaseOrderRoutes()
	a.phaseCourierRoutes()
	a.phaseInternalRoutes()
	a.phaseTrackingRoutes()
	a.phaseFinanceRoutes()

	// Rute admin dipindah ke phase_routes_admin.go supaya berkas ini kembali di
	// bawah anggaran baris. Isi dan gerbangnya tidak berubah.
	a.phaseAdminRoutes()

	// Background job for SOS Timeout
	go func() {
		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()
		ctx := context.Background()
		for range ticker.C {
			if err := a.sosSvc.CloseStaleIncidents(ctx); err != nil {
				log.Printf("Error closing stale SOS incidents: %v", err)
			}
		}
	}()
}
