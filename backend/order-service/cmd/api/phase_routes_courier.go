package main

import (
	"net/http"

	"tembus/order-service/internal/middleware"
)

// phaseCourierRoutes memegang blok route yang dipindah apa adanya dari phase_routes.go.
// Urutan di dalamnya adalah urutan registrasi mux dan tidak boleh diubah.
func (a *app) phaseCourierRoutes() {
	// Courier Workflow Routes
	a.mux.HandleFunc("/api/v1/couriers/orders/accept", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "courier.order.accept", a.orderHandler.AcceptOrder))))
	a.mux.HandleFunc("/api/v1/orders/status", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "courier.status.update", middleware.LimitByIP(a.rdb)(a.orderHandler.UpdateStatus)))))
	a.mux.HandleFunc("/api/v1/orders/scan", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "courier.proof.scan", a.orderHandler.ScanPackage))))
	a.mux.HandleFunc("/api/v1/orders/handoff/tokens", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "courier.handoff.issue", a.proofHandler.IssueProofToken))))
	a.mux.HandleFunc("/api/v1/orders/handoff/tokens/consume", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "courier.handoff.consume", a.proofHandler.VerifyProofToken))))
	a.mux.HandleFunc("/api/v1/orders/scans", middleware.BaseChain(middleware.AuthMiddleware(a.orderHandler.GetPackageScans)))
	a.mux.HandleFunc("/api/v1/orders/bags", middleware.BaseChain(middleware.AuthMiddleware(a.orderHandler.CreateConsolidationBag)))
	a.mux.HandleFunc("/api/v1/orders/bags/open", middleware.BaseChain(middleware.AuthMiddleware(a.orderHandler.OpenConsolidationBag)))
	a.mux.HandleFunc("/api/v1/orders/bags/detail", middleware.BaseChain(middleware.AuthMiddleware(a.orderHandler.GetConsolidationBag)))
	a.mux.HandleFunc("/api/v1/orders/scan/auto-detect", middleware.BaseChain(middleware.AuthMiddleware(a.orderHandler.AutoDetectScanType)))

	// CORE-2026-006: Proof/PIN/QR/signature chain-of-custody.
	a.mux.HandleFunc("/api/v1/orders/{id}/proof/token", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "courier.proof.token", a.proofHandler.IssueProofToken))))
	a.mux.HandleFunc("/api/v1/orders/{id}/proof/verify", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "courier.proof.verify", a.proofHandler.VerifyProofToken))))
	a.mux.HandleFunc("/api/v1/proofs/requirements", middleware.BaseChain(middleware.AuthMiddleware(a.proofHandler.GetProofRequirements)))
	// RH-011 AC3 (paket 05): aksi SOS adalah tulis kritis. Tanpa idempotency
	// key, tap ganda pada koneksi buruk membuat dua insiden CRITICAL dan dua
	// panggilan helper. Scope dipisah per aksi supaya trigger dan accept tidak
	// saling memutar ulang respons.
	// Kelima aksi SOS adalah aksi kurir di lapangan. Sampai 2026-12-27 rantainya
	// hanya AuthMiddleware, sehingga pemegang token mana pun — customer atau
	// merchant — dapat memicu insiden atau mengaku sebagai penolong pada insiden
	// orang lain. RequireRoles diletakkan DI DALAM RequireIdempotencyKey supaya
	// permintaan yang ditolak peran tidak lebih dulu menulis baris idempotency.
	// Admin tidak ikut: permukaan insiden admin sudah ada dan ber-RBAC di
	// /api/v1/admin/incidents.
	a.mux.HandleFunc("/api/v1/couriers/sos/trigger", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "courier.sos.trigger", middleware.RequireRoles("courier")(a.sosHandler.TriggerSOS)))))
	a.mux.HandleFunc("/api/v1/couriers/sos/accept", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "courier.sos.accept", middleware.RequireRoles("courier")(a.sosHandler.AcceptSOS)))))
	a.mux.HandleFunc("/api/v1/couriers/sos/arrive", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "courier.sos.arrive", middleware.RequireRoles("courier")(a.sosHandler.ArriveAtSOS)))))
	a.mux.HandleFunc("/api/v1/couriers/sos/report", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "courier.sos.report", middleware.RequireRoles("courier")(a.sosHandler.SubmitHelperReport)))))
	a.mux.HandleFunc("/api/v1/couriers/sos/tamper", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "courier.sos.tamper", middleware.RequireRoles("courier")(a.sosHandler.ReportTamper)))))
	a.mux.HandleFunc("/api/v1/device-tokens", middleware.BaseChain(middleware.AuthMiddleware(a.deviceTokenHandler.Register)))
	a.mux.HandleFunc("/api/v1/device-tokens/unregister", middleware.BaseChain(middleware.AuthMiddleware(a.deviceTokenHandler.Unregister)))

	// Tambal Ban & Towing Routes
	// WP-10: metode ditegakkan di lapisan rute (sumber metode: docs/bug-sweep/ORDER-METHOD-GUARDS.md).
	a.mux.HandleFunc("/api/v1/customer/nearby-couriers", middleware.RequireMethod(http.MethodGet, middleware.BaseChain(middleware.AuthMiddleware(a.tambalBanHandler.GetNearbyCouriers))))
	// UI/UX tambal ban: home + detail teknisi + search (design Stitch → implementasi end-to-end)
	a.mux.HandleFunc("/api/v1/customer/tambal-ban/home", middleware.RequireMethod(http.MethodGet, middleware.BaseChain(middleware.AuthMiddleware(a.tambalBanHandler.GetTambalBanHome))))
	a.mux.HandleFunc("/api/v1/customer/couriers/", middleware.RequireMethod(http.MethodGet, middleware.BaseChain(middleware.AuthMiddleware(a.tambalBanHandler.GetCourierDetail))))
	a.mux.HandleFunc("/api/v1/customer/tambal-ban/search", middleware.RequireMethod(http.MethodGet, middleware.BaseChain(middleware.AuthMiddleware(a.tambalBanHandler.SearchTambalBanCouriers))))
	a.mux.HandleFunc("/api/v1/order/settlement", middleware.BaseChain(middleware.AuthMiddleware(a.roadsideSettlementHandler.Calculate)))
	a.mux.HandleFunc("/api/v1/admin/roadside/settlements/finalize", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireRoles(adminMoneyRoles...)(middleware.RequireIdempotencyKey(a.writeDB, "roadside.settlement.finalize", a.roadsideSettlementHandler.Finalize)))))
	a.mux.HandleFunc("/api/v1/customer/roadside/adjustments/collect", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "roadside.adjustment.collect", a.roadsideCollectionHandler.Start))))
	a.mux.HandleFunc("/api/v1/customer/roadside/final-report", middleware.BaseChain(middleware.AuthMiddleware(a.roadsideCustomerReportHandler.GetTambalBanFinalReport)))
	a.mux.HandleFunc("/api/v1/customer/roadside/claims", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "roadside.claim.submit", a.roadsideAftercareHandler.SubmitClaim))))
	a.mux.HandleFunc("/api/v1/customer/roadside/ratings", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "roadside.rating.submit", a.roadsideAftercareHandler.SubmitRating))))
	a.mux.HandleFunc("/api/v1/courier/availability-state", middleware.BaseChain(middleware.AuthMiddleware(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			a.tambalBanHandler.UpdateAvailabilityState(w, r)
		} else if r.Method == http.MethodGet {
			a.tambalBanHandler.GetAvailabilityState(w, r)
		} else {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	})))

	// FOOD-BIKE-029: driver set radius jangkauan food delivery (dropdown 1-20 km)
	a.mux.HandleFunc("/api/v1/courier/radius", middleware.RequireMethod(http.MethodPut, middleware.BaseChain(middleware.AuthMiddleware(a.tambalBanHandler.UpdateRadius))))

	a.mux.HandleFunc("/api/v1/customer/service-report/tambal-ban", middleware.BaseChain(middleware.AuthMiddleware(a.tambalBanHandler.GetCustomerTambalBanReport)))
	a.mux.HandleFunc("/api/v1/customer/service-report/towing", middleware.BaseChain(middleware.AuthMiddleware(a.roadsideCustomerReportHandler.GetTowingReport)))
	a.mux.HandleFunc("/api/v1/courier/service-report/tambal-ban", middleware.RequireMethod(http.MethodPost, middleware.BaseChain(middleware.AuthMiddleware(a.tambalBanHandler.CreateTambalBanReport))))
	// TIRE-2026-003: structured on-site adjustment. Proposal/decision are protected twice:
	// shared HTTP idempotency plus domain-level idempotency persisted with the adjustment transaction.
	a.mux.HandleFunc("/api/v1/courier/service-adjustments", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "service_adjustment.propose", a.serviceAdjustmentHandler.Propose))))
	a.mux.HandleFunc("/api/v1/customer/service-adjustments", middleware.BaseChain(middleware.AuthMiddleware(a.serviceAdjustmentHandler.ListForOrder)))
	a.mux.HandleFunc("/api/v1/customer/service-adjustments/decision", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "service_adjustment.decision", a.serviceAdjustmentHandler.Decide))))
	a.mux.HandleFunc("/api/v1/courier/service-report/towing", middleware.RequireMethod(http.MethodPost, middleware.BaseChain(middleware.AuthMiddleware(a.towingHandler.CreateTowingReport))))
	a.mux.HandleFunc("/api/v1/courier/towing/damage-claims", middleware.BaseChain(middleware.AuthMiddleware(a.towingClaimHandler.SubmitClaim)))
	a.mux.HandleFunc("/api/v1/admin/towing/damage-claims/{id}/decision", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireRoles(adminMoneyRoles...)(a.towingClaimHandler.DecideClaim))))
	a.mux.HandleFunc("/api/v1/admin/towing/damage-claims/{id}/reconcile", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireRoles(adminMoneyRoles...)(a.towingClaimHandler.ReconcileCompensation))))

	// Santunan kematian insiden. Tiga rute, semuanya peran keuangan karena
	// memindahkan uang: melihat santunan satu insiden, menandai dana dicairkan,
	// dan menandai sudah diterima (wajib bukti).
	a.mux.HandleFunc("/api/v1/admin/incidents/{id}/benefits", middleware.RequireMethod(http.MethodGet, middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireRoles(adminMoneyRoles...)(a.incidentBenefitHandler.ListByIncident)))))
	a.mux.HandleFunc("/api/v1/admin/incidents/benefits/{id}/disburse", middleware.RequireMethod(http.MethodPost, middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireRoles(adminMoneyRoles...)(a.incidentBenefitHandler.MarkDisbursed)))))
	a.mux.HandleFunc("/api/v1/admin/incidents/benefits/{id}/receive", middleware.RequireMethod(http.MethodPost, middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireRoles(adminMoneyRoles...)(a.incidentBenefitHandler.MarkReceived)))))

	// Pelaporan insiden keselamatan. Operasional, bukan perpindahan uang: peran
	// ops/cs boleh mencatat insiden. Santunan yang lahir dari insiden tetap
	// dicairkan lewat rute benefit di atas yang dijaga peran keuangan.
	a.mux.HandleFunc("POST /api/v1/admin/incidents", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireRoles(adminOperatorRoles...)(a.safetyIncidentHandler.Report))))
	// Daftar insiden: tanpa ini admin harus tahu UUID untuk melihat santunannya,
	// sehingga fiturnya hanya bisa dipakai orang yang sudah tahu jawabannya.
	a.mux.HandleFunc("GET /api/v1/admin/incidents", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireRoles(adminOperatorRoles...)(a.safetyIncidentHandler.List))))
	// Ubah status insiden (acknowledge, escalate, resolve, dismiss, reopen).
	// Operasional, bukan uang: peran yang sama dengan pelaporan.
	a.mux.HandleFunc("PATCH /api/v1/admin/incidents/{id}/state", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireRoles(adminOperatorRoles...)(a.safetyIncidentHandler.Transition))))
}
