package main

import (
	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
)

// phasePublicRoutes memegang blok route yang dipindah apa adanya dari phase_routes.go.
// Urutan di dalamnya adalah urutan registrasi mux dan tidak boleh diubah.
func (a *app) phasePublicRoutes() {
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
	// RH-016 butir 3: antrean tahanan insentif ride. Metrik sudah menjawab
	// "berapa dan karena sinyal apa", rute ini menjawab "order yang mana".
	// Aturan staf ditegakkan di handler, sama seperti antrean banding di atas —
	// keduanya menyebut nominal uang per pengemudi, jadi keduanya tidak boleh
	// dapat dibaca pengguna biasa meski tokennya sah.
	a.mux.HandleFunc("GET /api/v1/ride/incentive-holds/pending",
		middleware.BaseChain(middleware.AuthMiddleware(middleware.LimitByIP(a.rdb)(a.rideIncentiveHoldHandler.Pending))))
	// L11 / Pasal 4(2) huruf j: the driver reads how automated decisions work
	// BEFORE one lands on them. A reason code shown only after a penalty has been
	// applied explains the penalty, not the system. Behind auth for the same reason
	// as the appeal queue: a catalog of enforcement rules is not served to strangers.
	a.mux.HandleFunc("GET /api/v1/ride/driver/algorithm-explanations",
		middleware.BaseChain(middleware.AuthMiddleware(middleware.LimitByIP(a.rdb)(a.rideDisclosureHandler.ListExplanations))))
	a.mux.HandleFunc("/api/resi/render/{awb}", middleware.LimitByIP(a.rdb)(middleware.BaseChain(a.resiHandler.RenderResi)))
}
