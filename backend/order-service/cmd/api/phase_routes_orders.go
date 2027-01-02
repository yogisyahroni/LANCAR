package main

import (
	"net/http"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
)

// phaseOrderRoutes memegang blok route yang dipindah apa adanya dari phase_routes.go.
// Urutan di dalamnya adalah urutan registrasi mux dan tidak boleh diubah.
func (a *app) phaseOrderRoutes() {

	// Protected Routes (Wrapped in Auth + Base Middleware)
	a.mux.HandleFunc("/api/v1/orders", middleware.BaseChain(middleware.AuthMiddleware(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			// Apply rate limit to order creation
			middleware.RequireIdempotencyKey(a.writeDB, "order.create", middleware.LimitOrderCreation(a.rdb, a.configRepo)(middleware.ValidateBody(domain.CreateOrderRequest{})(a.orderHandler.CreateOrder))).ServeHTTP(w, r)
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
		middleware.RequireIdempotencyKey(a.writeDB, "food_order.create", middleware.LimitOrderCreation(a.rdb, a.configRepo)(middleware.ValidateBody(domain.CreateFoodOrderRequest{})(a.orderHandler.CreateFoodOrder))),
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
	a.mux.HandleFunc("/api/v1/orders/bulk", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "order.bulk_create", middleware.LimitOrderCreation(a.rdb, a.configRepo)(middleware.ValidateBody(domain.CreateBulkOrderRequest{})(a.orderHandler.CreateBulkOrder))))))
	// WP-10: metode ditegakkan di lapisan rute; kontrak OpenAPI handler
	// (internal/handler/docs/swagger.json) mencatat GET untuk /orders/poll.
	a.mux.HandleFunc("/api/v1/orders/poll", middleware.RequireMethod(http.MethodGet, middleware.BaseChain(middleware.AuthMiddleware(middleware.LimitByIP(a.rdb)(a.orderHandler.PollOrderUpdates)))))
	a.mux.HandleFunc("/api/v1/orders/retry-matching", middleware.BaseChain(middleware.AuthMiddleware(middleware.LimitByIP(a.rdb)(a.orderHandler.RetryMatching))))
	a.mux.HandleFunc("/api/v1/meeting-points/suggest", middleware.BaseChain(middleware.AuthMiddleware(a.orderHandler.SuggestMeetingPoints)))

	// Chat Endpoints
	a.mux.HandleFunc("/api/v1/orders/{id}/chats", middleware.BaseChain(middleware.AuthMiddleware(middleware.LimitByIP(a.rdb)(a.chatHandler.HandleChats))))
	a.mux.HandleFunc("/api/v1/orders/{id}/conversation", middleware.BaseChain(middleware.AuthMiddleware(middleware.LimitByIP(a.rdb)(a.chatHandler.HandleChats))))
	a.mux.HandleFunc("/api/v1/orders/{id}/conversation/read", middleware.BaseChain(middleware.AuthMiddleware(middleware.LimitByIP(a.rdb)(a.chatHandler.HandleChats))))
	// WP-10: metode ditegakkan di lapisan rute; kontrak
	// docs/ride-hailing/openapi.yaml:/orders/{id}/chats/report mencatat POST.
	a.mux.HandleFunc("/api/v1/orders/{id}/chats/report", middleware.RequireMethod(http.MethodPost, middleware.BaseChain(middleware.AuthMiddleware(middleware.LimitByIP(a.rdb)(a.chatHandler.ReportChat)))))

	// FB-077: Tips driver — semua service (parcel/tambal/towing/food)
	a.mux.HandleFunc("/api/v1/orders/{id}/tips", middleware.BaseChain(middleware.AuthMiddleware(middleware.RequireIdempotencyKey(a.writeDB, "tip.create", middleware.LimitByIP(a.rdb)(a.tipHandler.CreateTip)))))
	a.mux.HandleFunc("/api/v1/orders/{id}/tip", middleware.BaseChain(middleware.AuthMiddleware(a.tipHandler.GetTipByOrder)))
	a.mux.HandleFunc("/api/v1/couriers/tips", middleware.BaseChain(middleware.AuthMiddleware(a.tipHandler.ListCourierTips)))
	a.mux.HandleFunc("/api/v1/couriers/tips/summary", middleware.BaseChain(middleware.AuthMiddleware(a.tipHandler.GetCourierTipSummary)))
	// FB-078: voucher validate (customer preview)
	a.mux.HandleFunc("/api/v1/vouchers/validate", middleware.BaseChain(middleware.AuthMiddleware(a.voucherHandler.ValidateVoucher)))
}
