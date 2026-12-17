package main

import (
	"log"
	"net/http"
	"os"
	"strings"

	"context"
	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/handler"
	"tembus/order-service/internal/middleware"
	"tembus/order-service/internal/telemetry"
	"time"

	_ "github.com/lib/pq"
	httpSwagger "github.com/swaggo/http-swagger"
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

	// Public Routes
	a.mux.HandleFunc("/api/v1/pricing/estimate", middleware.LimitByIP(a.rdb)(middleware.BaseChain(
		middleware.ValidateBody(domain.PricingEstimateRequest{})(a.orderHandler.Estimate),
	)))
	// RH-022/023 (paket 06): customer ride class selector — active service
	// classes with per-zone availability, public and rate-limited like the
	// pricing estimate surface.
	a.mux.HandleFunc("GET /api/v1/ride/service-classes", middleware.LimitByIP(a.rdb)(middleware.BaseChain(
		a.rideServiceClassesHandler.ListAvailable,
	)))
	// RH-017 (paket 10) scope item 4: report an item left in the vehicle. Behind
	// auth because the reporter is the authenticated passenger rather than a body
	// field, and rate-limited because it writes a row into the operator queue.
	a.mux.HandleFunc("POST /api/v1/ride/orders/{id}/lost-item",
		middleware.BaseChain(middleware.AuthMiddleware(middleware.LimitByIP(a.rdb)(a.rideLostItemHandler.Report))))
	// F1: driver rates the passenger once the ride is completed. Idempotent by
	// header, authenticated because the driver comes from the session, and the
	// service refuses a driver who was not assigned to the ride.
	a.mux.HandleFunc("POST /api/v1/courier/orders/{id}/passenger-rating",
		middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "rating.passenger.create", middleware.LimitByIP(a.rdb)(a.ridePassengerRatingHandler.Submit)))))
	// F7: badge verifikasi penumpang, order-scoped dan hanya untuk kurir yang
	// ditugaskan pada perjalanan itu. GET, jadi tanpa idempotency key, tetapi
	// tetap di belakang auth dan rate-limited karena klien bisa mem-poll.
	a.mux.HandleFunc("GET /api/v1/courier/orders/{id}/passenger-verification",
		middleware.BaseChain(middleware.AuthMiddleware(middleware.LimitByIP(a.rdb)(a.ridePassengerVerificationHandler.Get))))
	// F8: persetujuan rekaman audio keselamatan. Percakapan punya dua pihak, jadi
	// masing-masing pihak menandatangani sendiri; peran yang disebut di body
	// diperiksa terhadap order di service, bukan dipercaya dari token saja.
	a.mux.HandleFunc("POST /api/v1/ride/orders/{id}/audio/consent",
		middleware.BaseChain(middleware.AuthMiddleware(middleware.LimitByIP(a.rdb)(a.rideAudioHandler.Consent))))
	// F8: status rekaman per order, sumber indikator on-screen di kedua aplikasi.
	// GET tanpa idempotency key, tetapi tetap di belakang auth dan rate-limited
	// karena kedua klien bisa mem-poll selama perjalanan.
	a.mux.HandleFunc("GET /api/v1/ride/orders/{id}/audio",
		middleware.BaseChain(middleware.AuthMiddleware(middleware.LimitByIP(a.rdb)(a.rideAudioHandler.Status))))
	// F8: kurir memulai sesi rekaman. Idempoten by header agar klik ganda pada
	// tombol rekam tidak menghasilkan dua sesi; service tetap menolak sesi kedua
	// untuk order yang sama dengan 409.
	a.mux.HandleFunc("POST /api/v1/courier/orders/{id}/audio/start",
		middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "ride.audio.start", middleware.LimitByIP(a.rdb)(a.rideAudioHandler.Start)))))
	// F8: unggah potongan rekaman. Body mentah, bukan JSON atau multipart, dan
	// sengaja tanpa idempotency key: kunci idempoten menyimpan body respons,
	// sedangkan di sini yang menjamin idempotensi adalah hash audio di repositori.
	a.mux.HandleFunc("POST /api/v1/courier/orders/{id}/audio",
		middleware.BaseChain(middleware.AuthMiddleware(middleware.LimitByIP(a.rdb)(a.rideAudioHandler.Upload))))
	// L6 / Perpres 27/2026 Pasal 11 ayat (2): the itemised receipt for a settled
	// ride. Behind auth like every other ride read, and rate-limited because it is
	// a per-order document a client may poll. It answers 409 rather than 404 for a
	// ride that has not settled: the order exists, there is simply no agreed money
	// to itemise yet.
	a.mux.HandleFunc("GET /api/v1/ride/orders/{id}/receipt",
		middleware.BaseChain(middleware.AuthMiddleware(middleware.LimitByIP(a.rdb)(a.rideReceiptHandler.GetRideReceipt))))
	// RH-017 (paket 10) scope item 1: passenger ride cancellation. This is the
	// only path that reaches the after-free-window branch, because the generic
	// /orders/status endpoint cannot cancel a ride in `accepted`. Behind auth for
	// the same reason: the passenger is the authenticated caller, never a body
	// field, and the rule is evaluated before any status write.
	a.mux.HandleFunc("POST /api/v1/ride/orders/{id}/cancel",
		middleware.BaseChain(middleware.AuthMiddleware(middleware.LimitByIP(a.rdb)(a.rideCancelHandler.Cancel))))
	// RH-017 (paket 10) scope item 1: the driver asks whether the passenger is a
	// no-show. Behind auth because the caller is the assigned courier from the
	// token, never a body field, and rate-limited like every other ride read.
	a.mux.HandleFunc("POST /api/v1/ride/orders/{id}/no-show",
		middleware.BaseChain(middleware.AuthMiddleware(middleware.LimitByIP(a.rdb)(a.rideNoShowHandler.Check))))
	// RH-017 (paket 10) scope item 2: the abuse ladder and the appeal against it.
	// The subject comes from the token, never the body, so one account cannot ask
	// the queue to evaluate another. The appeal path is keyed by escalation id and
	// scoped to the caller, which is why a foreign id answers 404 rather than
	// confirming that it exists.
	a.mux.HandleFunc("POST /api/v1/ride/abuse/escalations",
		middleware.BaseChain(middleware.AuthMiddleware(middleware.LimitByIP(a.rdb)(a.rideAbuseAppealHandler.Escalate))))
	a.mux.HandleFunc("POST /api/v1/ride/abuse/escalations/{id}/appeal",
		middleware.BaseChain(middleware.AuthMiddleware(middleware.LimitByIP(a.rdb)(a.rideAbuseAppealHandler.Appeal))))
	// RH-017 (paket 10) scope item 2, adjudication: without this an appeal stays
	// SUBMITTED forever and the subject never learns the outcome. Behind auth and
	// the staff-only rule in the handler, because a subject deciding their own
	// appeal would make the queue theatre.
	a.mux.HandleFunc("POST /api/v1/ride/abuse/appeals/{id}/review",
		middleware.BaseChain(middleware.AuthMiddleware(middleware.LimitByIP(a.rdb)(a.rideAbuseAppealHandler.Review))))
	// RH-017: the queue the reviewer reads before deciding anything. Until this
	// route existed, adjudication was reachable only by somebody who already knew an
	// appeal id, so an unanswered appeal produced no signal anywhere. The literal
	// "pending" segment cannot collide with {id}/review because the mux matches on
	// method and path shape, and the staff rule is enforced in the handler.
	a.mux.HandleFunc("GET /api/v1/ride/abuse/appeals/pending",
		middleware.BaseChain(middleware.AuthMiddleware(middleware.LimitByIP(a.rdb)(a.rideAbuseAppealHandler.Pending))))
	// L11 / Pasal 4(2) huruf j: the driver reads how automated decisions work
	// BEFORE one lands on them. A reason code shown only after a penalty has been
	// applied explains the penalty, not the system. Behind auth for the same reason
	// as the appeal queue: a catalog of enforcement rules is not served to strangers.
	a.mux.HandleFunc("GET /api/v1/ride/driver/algorithm-explanations",
		middleware.BaseChain(middleware.AuthMiddleware(middleware.LimitByIP(a.rdb)(a.rideDisclosureHandler.ListExplanations))))
	a.mux.HandleFunc("/api/resi/render/{awb}", middleware.LimitByIP(a.rdb)(middleware.BaseChain(a.resiHandler.RenderResi)))

	// Protected Routes (Wrapped in Auth + Base Middleware)
	a.mux.HandleFunc("/api/v1/orders", middleware.BaseChain(middleware.AuthMiddleware(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			// Apply rate limit to order creation
			middleware.RequireIdempotencyKey(a.writeDB, "order.create", middleware.LimitOrderCreation(a.rdb)(middleware.ValidateBody(domain.CreateOrderRequest{})(a.orderHandler.CreateOrder))).ServeHTTP(w, r)
		} else if r.Method == http.MethodGet {
			// Apply global IP rate limit to order listing to prevent enumeration
			middleware.LimitByIP(a.rdb)(a.orderHandler.ListOrders).ServeHTTP(w, r)
		} else {
			middleware.WriteError(w, http.StatusMethodNotAllowed, "ERR_METHOD_NOT_ALLOWED", "Method not allowed", middleware.GetCorrelationID(r.Context()))
		}
	})))

	// Food delivery (FOOD-BIKE-074): POST /api/v1/orders/food
	a.mux.HandleFunc("/api/v1/orders/food/quote", middleware.BaseChain(middleware.AuthMiddleware(
		middleware.LimitByIP(a.rdb)(middleware.ValidateBody(domain.CreateFoodOrderRequest{})(a.orderHandler.QuoteFoodOrder)),
	)))
	a.mux.HandleFunc("/api/v1/orders/food", middleware.BaseChain(middleware.AuthMiddleware(
		middleware.RequireIdempotencyKey(a.writeDB, "food_order.create", middleware.LimitOrderCreation(a.rdb)(middleware.ValidateBody(domain.CreateFoodOrderRequest{})(a.orderHandler.CreateFoodOrder))),
	)))

	// GLOB-2026-008: server-authoritative experiment assignment and explicit
	// exposure. Treatment exposure is durable in the transactional outbox.
	a.mux.HandleFunc("/api/v1/experiments/{key}/assignment", middleware.BaseChain(middleware.AuthMiddleware(middleware.LimitByIP(a.rdb)(a.experimentHandler.Assign))))
	a.mux.HandleFunc("/api/v1/experiments/{key}/exposure", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "experiment.exposure", middleware.LimitByIP(a.rdb)(a.experimentHandler.RecordExposure)))))

	// Food delivery — browse merchant (FOOD-BIKE-055/056)
	a.mux.HandleFunc("/api/v1/food/merchants", middleware.BaseChain(middleware.AuthMiddleware(a.orderHandler.ListFoodMerchants)))
	a.mux.HandleFunc("/api/v1/food/merchants/{id}", middleware.BaseChain(middleware.AuthMiddleware(a.orderHandler.GetFoodMerchantDetail)))

	// FOOD-2026-020: server-authoritative shared cart / optional split.
	a.mux.HandleFunc("/api/v1/food/groups", middleware.BaseChain(middleware.AuthMiddleware(a.orderHandler.CreateFoodGroup)))
	a.mux.HandleFunc("/api/v1/food/groups/{group_id}", middleware.BaseChain(middleware.AuthMiddleware(a.orderHandler.GetFoodGroup)))
	a.mux.HandleFunc("/api/v1/food/groups/{group_id}/members", middleware.BaseChain(middleware.AuthMiddleware(a.orderHandler.JoinFoodGroup)))
	a.mux.HandleFunc("/api/v1/food/groups/{group_id}/members/me", middleware.BaseChain(middleware.AuthMiddleware(a.orderHandler.LeaveFoodGroup)))
	a.mux.HandleFunc("/api/v1/food/groups/{group_id}/cart", middleware.BaseChain(middleware.AuthMiddleware(a.orderHandler.AddFoodGroupCartItem)))
	a.mux.HandleFunc("/api/v1/food/groups/{group_id}/cart/{item_id}", middleware.BaseChain(middleware.AuthMiddleware(a.orderHandler.RemoveFoodGroupCartItem)))
	a.mux.HandleFunc("/api/v1/food/groups/{group_id}/close", middleware.BaseChain(middleware.AuthMiddleware(a.orderHandler.CloseFoodGroup)))

	// FOOD-2026-021: entitlement and free-delivery membership.
	a.mux.HandleFunc("/api/v1/food/membership/plans", middleware.BaseChain(middleware.AuthMiddleware(a.orderHandler.ListFoodMembershipPlans)))
	a.mux.HandleFunc("/api/v1/food/membership", middleware.BaseChain(middleware.AuthMiddleware(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			a.orderHandler.GetFoodMembership(w, r)
			return
		}
		if r.Method == http.MethodPost {
			a.orderHandler.SubscribeFoodMembership(w, r)
			return
		}
		middleware.WriteError(w, http.StatusMethodNotAllowed, "ERR_METHOD_NOT_ALLOWED", "Method not allowed", middleware.GetCorrelationID(r.Context()))
	})))
	// Payment-service callback; handler enforces X-Internal-Api-Key and
	// X-Idempotency-Key before changing the canonical Food entitlement.
	a.mux.HandleFunc("/api/v1/internal/food/membership/", middleware.BaseChain(a.orderHandler.ApplyFoodMembershipPaymentEvent))
	a.mux.HandleFunc("/api/v1/food/merchants/{merchant_id}/sponsored-event", middleware.BaseChain(middleware.AuthMiddleware(a.orderHandler.RecordFoodSponsoredEvent)))

	// FOOD-2026-024: bundle of independent per-merchant food orders.
	a.mux.HandleFunc("/api/v1/food/bundles", middleware.BaseChain(middleware.AuthMiddleware(a.orderHandler.CreateFoodBundle)))
	a.mux.HandleFunc("/api/v1/food/bundles/{bundle_id}", middleware.BaseChain(middleware.AuthMiddleware(a.orderHandler.GetFoodBundle)))
	a.mux.HandleFunc("/api/v1/food/bundles/{bundle_id}/orders/{order_id}", middleware.BaseChain(middleware.AuthMiddleware(a.orderHandler.AttachFoodBundleOrder)))
	a.mux.HandleFunc("/api/v1/food/bundles/{bundle_id}/finalize", middleware.BaseChain(middleware.AuthMiddleware(a.orderHandler.FinalizeFoodBundle)))

	// FOOD-BIKE-070: Favorite Merchants (C3) — POST add, DELETE remove, GET list, GET check
	a.mux.HandleFunc("/api/v1/food/favorites/{id}", middleware.BaseChain(middleware.AuthMiddleware(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			a.orderHandler.AddFavoriteMerchant(w, r)
		case http.MethodDelete:
			a.orderHandler.RemoveFavoriteMerchant(w, r)
		default:
			middleware.WriteError(w, http.StatusMethodNotAllowed, "ERR_METHOD_NOT_ALLOWED", "Method not allowed", middleware.GetCorrelationID(r.Context()))
		}
	})))
	a.mux.HandleFunc("/api/v1/food/favorites", middleware.BaseChain(middleware.AuthMiddleware(a.orderHandler.ListFavoriteMerchants)))
	a.mux.HandleFunc("/api/v1/food/favorites/check/{id}", middleware.BaseChain(middleware.AuthMiddleware(a.orderHandler.CheckIsFavoriteMerchant)))

	// PARITY-2026-009: reservasi meja dine-in. Slot, kapasitas, jendela
	// pembatalan dan no-show ditegakkan domain.ReservationService.
	a.mux.HandleFunc("GET /api/v1/dining/availability", middleware.BaseChain(middleware.AuthMiddleware(a.reservationHandler.Availability)))
	a.mux.HandleFunc("POST /api/v1/dining/reservations", middleware.BaseChain(middleware.AuthMiddleware(a.reservationHandler.CreateReservation)))
	a.mux.HandleFunc("GET /api/v1/dining/reservations", middleware.BaseChain(middleware.AuthMiddleware(a.reservationHandler.ListMyReservations)))
	a.mux.HandleFunc("POST /api/v1/dining/reservations/{id}/cancel", middleware.BaseChain(middleware.AuthMiddleware(a.reservationHandler.CancelReservation)))
	a.mux.HandleFunc("POST /api/v1/dining/reservations/{id}/order", middleware.BaseChain(middleware.AuthMiddleware(a.reservationHandler.CreateDineInOrder)))

	// FOOD-2026-007: item unavailable + substitution flow
	a.mux.HandleFunc("/api/v1/food/orders/{order_id}/item-unavailable", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "food.item_unavailable", a.orderHandler.ReportFoodItemUnavailable))))
	a.mux.HandleFunc("/api/v1/food/orders/{order_id}/substitution", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "food.substitution.propose", a.orderHandler.ProposeFoodSubstitution))))
	a.mux.HandleFunc("/api/v1/internal/food/orders/{order_id}/substitution", middleware.BaseChain(middleware.RequireIdempotencyKey(a.writeDB, "food.substitution.propose.internal", a.orderHandler.ProposeFoodSubstitutionInternal)))
	a.mux.HandleFunc("/api/v1/food/orders/{order_id}/substitutions", middleware.BaseChain(middleware.AuthMiddleware(a.orderHandler.GetPendingSubstitutionProposals)))
	a.mux.HandleFunc("/api/v1/food/substitutions/{proposal_id}/decision", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "food.substitution.decision", a.orderHandler.DecideFoodSubstitution))))

	a.mux.HandleFunc("/api/v1/orders/detail", middleware.BaseChain(middleware.AuthMiddleware(middleware.LimitByIP(a.rdb)(a.orderHandler.GetOrder))))
	a.mux.HandleFunc("/api/v1/orders/reorder-info", middleware.BaseChain(middleware.AuthMiddleware(middleware.LimitByIP(a.rdb)(a.orderHandler.ReorderCheck))))
	a.mux.HandleFunc("/api/v1/orders/bulk", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "order.bulk_create", middleware.LimitOrderCreation(a.rdb)(middleware.ValidateBody(domain.CreateBulkOrderRequest{})(a.orderHandler.CreateBulkOrder))))))
	a.mux.HandleFunc("/api/v1/orders/poll", middleware.BaseChain(middleware.AuthMiddleware(middleware.LimitByIP(a.rdb)(a.orderHandler.PollOrderUpdates))))
	a.mux.HandleFunc("/api/v1/orders/retry-matching", middleware.BaseChain(middleware.AuthMiddleware(middleware.LimitByIP(a.rdb)(a.orderHandler.RetryMatching))))
	a.mux.HandleFunc("/api/v1/meeting-points/suggest", middleware.BaseChain(middleware.AuthMiddleware(a.orderHandler.SuggestMeetingPoints)))

	// Chat Endpoints
	a.mux.HandleFunc("/api/v1/orders/{id}/chats", middleware.BaseChain(middleware.AuthMiddleware(middleware.LimitByIP(a.rdb)(a.chatHandler.HandleChats))))
	a.mux.HandleFunc("/api/v1/orders/{id}/conversation", middleware.BaseChain(middleware.AuthMiddleware(middleware.LimitByIP(a.rdb)(a.chatHandler.HandleChats))))
	a.mux.HandleFunc("/api/v1/orders/{id}/conversation/read", middleware.BaseChain(middleware.AuthMiddleware(middleware.LimitByIP(a.rdb)(a.chatHandler.HandleChats))))
	a.mux.HandleFunc("/api/v1/orders/{id}/chats/report", middleware.BaseChain(middleware.AuthMiddleware(middleware.LimitByIP(a.rdb)(a.chatHandler.ReportChat))))

	// FB-077: Tips driver — semua service (parcel/tambal/towing/food)
	a.mux.HandleFunc("/api/v1/orders/{id}/tips", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "tip.create", middleware.LimitByIP(a.rdb)(a.tipHandler.CreateTip)))))
	a.mux.HandleFunc("/api/v1/orders/{id}/tip", middleware.BaseChain(middleware.AuthMiddleware(a.tipHandler.GetTipByOrder)))
	a.mux.HandleFunc("/api/v1/couriers/tips", middleware.BaseChain(middleware.AuthMiddleware(a.tipHandler.ListCourierTips)))
	a.mux.HandleFunc("/api/v1/couriers/tips/summary", middleware.BaseChain(middleware.AuthMiddleware(a.tipHandler.GetCourierTipSummary)))
	// FB-078: voucher validate (customer preview)
	a.mux.HandleFunc("/api/v1/vouchers/validate", middleware.BaseChain(middleware.AuthMiddleware(a.voucherHandler.ValidateVoucher)))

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
	a.mux.HandleFunc("/api/v1/couriers/sos/trigger", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "courier.sos.trigger", a.sosHandler.TriggerSOS))))
	a.mux.HandleFunc("/api/v1/couriers/sos/accept", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "courier.sos.accept", a.sosHandler.AcceptSOS))))
	a.mux.HandleFunc("/api/v1/couriers/sos/arrive", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "courier.sos.arrive", a.sosHandler.ArriveAtSOS))))
	a.mux.HandleFunc("/api/v1/couriers/sos/report", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "courier.sos.report", a.sosHandler.SubmitHelperReport))))
	a.mux.HandleFunc("/api/v1/couriers/sos/tamper", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "courier.sos.tamper", a.sosHandler.ReportTamper))))
	a.mux.HandleFunc("/api/v1/device-tokens", middleware.BaseChain(middleware.AuthMiddleware(a.deviceTokenHandler.Register)))
	a.mux.HandleFunc("/api/v1/device-tokens/unregister", middleware.BaseChain(middleware.AuthMiddleware(a.deviceTokenHandler.Unregister)))

	// Tambal Ban & Towing Routes
	a.mux.HandleFunc("/api/v1/customer/nearby-couriers", middleware.BaseChain(middleware.AuthMiddleware(a.tambalBanHandler.GetNearbyCouriers)))
	// UI/UX tambal ban: home + detail teknisi + search (design Stitch → implementasi end-to-end)
	a.mux.HandleFunc("/api/v1/customer/tambal-ban/home", middleware.BaseChain(middleware.AuthMiddleware(a.tambalBanHandler.GetTambalBanHome)))
	a.mux.HandleFunc("/api/v1/customer/couriers/", middleware.BaseChain(middleware.AuthMiddleware(a.tambalBanHandler.GetCourierDetail)))
	a.mux.HandleFunc("/api/v1/customer/tambal-ban/search", middleware.BaseChain(middleware.AuthMiddleware(a.tambalBanHandler.SearchTambalBanCouriers)))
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
	a.mux.HandleFunc("/api/v1/courier/radius", middleware.BaseChain(middleware.AuthMiddleware(a.tambalBanHandler.UpdateRadius)))

	a.mux.HandleFunc("/api/v1/customer/service-report/tambal-ban", middleware.BaseChain(middleware.AuthMiddleware(a.tambalBanHandler.GetCustomerTambalBanReport)))
	a.mux.HandleFunc("/api/v1/customer/service-report/towing", middleware.BaseChain(middleware.AuthMiddleware(a.roadsideCustomerReportHandler.GetTowingReport)))
	a.mux.HandleFunc("/api/v1/courier/service-report/tambal-ban", middleware.BaseChain(middleware.AuthMiddleware(a.tambalBanHandler.CreateTambalBanReport)))
	// TIRE-2026-003: structured on-site adjustment. Proposal/decision are protected twice:
	// shared HTTP idempotency plus domain-level idempotency persisted with the adjustment transaction.
	a.mux.HandleFunc("/api/v1/courier/service-adjustments", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "service_adjustment.propose", a.serviceAdjustmentHandler.Propose))))
	a.mux.HandleFunc("/api/v1/customer/service-adjustments", middleware.BaseChain(middleware.AuthMiddleware(a.serviceAdjustmentHandler.ListForOrder)))
	a.mux.HandleFunc("/api/v1/customer/service-adjustments/decision", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "service_adjustment.decision", a.serviceAdjustmentHandler.Decide))))
	a.mux.HandleFunc("/api/v1/courier/service-report/towing", middleware.BaseChain(middleware.AuthMiddleware(a.towingHandler.CreateTowingReport)))
	a.mux.HandleFunc("/api/v1/courier/towing/damage-claims", middleware.BaseChain(middleware.AuthMiddleware(a.towingClaimHandler.SubmitClaim)))
	a.mux.HandleFunc("/api/v1/admin/towing/damage-claims/{id}/decision", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireRoles(adminMoneyRoles...)(a.towingClaimHandler.DecideClaim))))
	a.mux.HandleFunc("/api/v1/admin/towing/damage-claims/{id}/reconcile", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireRoles(adminMoneyRoles...)(a.towingClaimHandler.ReconcileCompensation))))

	// Santunan kematian insiden. Tiga rute, semuanya peran keuangan karena
	// memindahkan uang: melihat santunan satu insiden, menandai dana dicairkan,
	// dan menandai sudah diterima (wajib bukti).
	a.mux.HandleFunc("/api/v1/admin/incidents/{id}/benefits", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireRoles(adminMoneyRoles...)(a.incidentBenefitHandler.ListByIncident))))
	a.mux.HandleFunc("/api/v1/admin/incidents/benefits/{id}/disburse", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireRoles(adminMoneyRoles...)(a.incidentBenefitHandler.MarkDisbursed))))
	a.mux.HandleFunc("/api/v1/admin/incidents/benefits/{id}/receive", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireRoles(adminMoneyRoles...)(a.incidentBenefitHandler.MarkReceived))))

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
	a.mux.HandleFunc("/api/v1/internal/communications/events", a.communicationHandler.CreateEvent)
	a.mux.HandleFunc("/api/v1/internal/communications/deliveries/{id}/receipt", a.communicationHandler.Receipt)
	a.mux.HandleFunc("/api/v1/internal/communications/deliveries/{id}/replay", a.communicationHandler.ReplayDelivery)
	a.mux.HandleFunc("/api/v1/communications/preferences", middleware.BaseChain(middleware.AuthMiddleware(a.communicationHandler.Preference)))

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
	a.mux.HandleFunc("/api/v1/admin/communications/delivery-health", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireRoles(adminOperatorRoles...)(a.communicationHandler.DeliveryHealth))))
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
