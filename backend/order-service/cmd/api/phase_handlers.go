package main

import (
	"context"
	"log"
	"os"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/handler"
	"tembus/order-service/internal/infrastructure"
	"tembus/order-service/internal/repository"
	"tembus/order-service/internal/service"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
	_ "tembus/order-service/internal/handler/docs"
)

// phaseHandlers mirrors the matching span of the original straight-line main.
func (a *app) phaseHandlers() {
	// Handlers
	a.orderHandler = handler.NewOrderHandler(a.pricingSvc, a.orderSvc, a.meetingPointSvc)
	a.experimentHandler = handler.NewExperimentHandler(a.experimentSvc)
	a.orderHandler.SetHandoffService(a.handoffSvc)
	if foodQuoteSvc, ok := a.orderSvc.(domain.FoodQuoteService); ok {
		a.orderHandler.SetFoodQuoteService(foodQuoteSvc)
	}
	a.orderHandler.SetFoodGroupService(a.foodGroupSvc)
	a.orderHandler.SetFoodMembershipService(a.foodMembershipSvc)
	a.orderHandler.SetFoodSponsoredService(a.foodSponsoredSvc)
	a.orderHandler.SetFoodBundleService(a.foodBundleSvc)
	a.reservationHandler = handler.NewReservationHandler(a.reservationSvc)
	a.adminHandler = handler.NewAdminHandler(a.meetingPointSvc, a.pricingSvc)
	a.rideVehicleAdminHandler = handler.NewRideVehicleAdminHandler(a.rideVehicleRepo)
	a.ridePricingAdminHandler = handler.NewRidePricingAdminHandler(a.ridePricingRepo, os.Getenv("ENVIRONMENT"))
	a.rideReceiptHandler = handler.NewRideReceiptHandler(a.rideReceiptRepo)
	a.rideLedgerSeparationHandler = handler.NewRideLedgerSeparationHandler(a.rideLedgerSeparationRepo)
	a.rideServiceClassesHandler = handler.NewRideServiceClassesHandler(service.NewRideClassesService(a.rideVehicleRepo, a.ridePricingRepo, a.pgRepo))
	// RH-017 (paket 10) scope item 4: a passenger can report an item left in the
	// vehicle. The order lookup reuses pgRepo; the case is written to the
	// existing disputes table through its own narrow repository.
	//
	// The driver is told through a best-effort push. Not every PushService
	// implementation can reach a courier (fakes and some builds cannot), so the
	// capability is asserted rather than required: the report must succeed even
	// when notification is unavailable.
	rideLostItemSvc := service.NewRideLostItemService(
		a.pgRepo,
		repository.NewRideLostItemRepository(a.db),
	)
	if notifier, ok := a.pushSvc.(service.RideLostItemDriverNotifier); ok {
		rideLostItemSvc.SetDriverNotifier(notifier)
	}
	a.rideLostItemHandler = handler.NewRideLostItemHandler(rideLostItemSvc)
	// F1: driver-to-passenger rating on a completed ride. The service is the
	// composed order facade; the handler only needs the one method.
	a.ridePassengerRatingHandler = handler.NewRidePassengerRatingHandler(a.orderSvc)
	// F8: safety audio recording. The recording surface is exposed through its
	// own narrow interface so the whole ride facade does not have to grow six
	// methods that only this handler calls. The assertion is checked once here;
	// when it fails the handler is still created with the facade and every call
	// reports the feature as unavailable instead of panicking at request time.
	if rideAudioSvc, ok := a.orderSvc.(domain.RideAudioService); ok {
		a.rideAudioHandler = handler.NewRideAudioHandler(rideAudioSvc)
	} else {
		log.Println("[wiring] orderSvc tidak menerapkan domain.RideAudioService: perekaman audio (F8) tidak aktif")
	}
	// F7: badge verifikasi penumpang untuk driver. Bukti telepon dibaca dari
	// kolom users.phone_verified_at lewat pembaca sempit; order dari pgRepo.
	a.ridePassengerVerificationHandler = handler.NewRidePassengerVerificationHandler(
		service.NewRidePassengerVerificationService(a.pgRepo, repository.NewPassengerVerificationRepo(a.readDB)),
	)
	// RH-017 (paket 10) scope item 1: the passenger-facing ride cancellation
	// endpoint. The rule is evaluated inside the handler BEFORE any write, so a
	// refused cancellation leaves the order untouched. The transition is a
	// closure because the concrete service exposes UpdateStatusWithActor only
	// through a runtime assertion — the same pattern parcel_handler.go uses.
	rideCancelChange := func(ctx context.Context, orderID string, status domain.OrderStatus, actorID string, actor domain.OrderActor, reason, idempotencyKey string) error {
		if updater, ok := a.orderSvc.(interface {
			UpdateStatusWithActor(context.Context, string, domain.OrderStatus, string, domain.OrderActor, string, string) error
		}); ok {
			return updater.UpdateStatusWithActor(ctx, orderID, status, actorID, actor, reason, idempotencyKey)
		}
		return a.orderSvc.UpdateStatus(ctx, orderID, status)
	}
	a.rideCancelHandler = handler.NewRideCancelHandler(a.orderSvc, rideCancelChange)
	// RH-017 (paket 10) scope item 1: the driver-facing no-show check reads the
	// same order the cancellation path reads, so it shares the service rather
	// than growing a second read path.
	//
	// It also receives the same transition closure, because a CONFIRMED no-show
	// has to actually close the ride. Without it the endpoint would only report,
	// which is what left the confirmed case without a consequence: the driver
	// waited out the clock and the ride stayed open.
	a.rideNoShowHandler = handler.NewRideNoShowHandler(a.orderSvc, rideCancelChange)
	// RH-017 (paket 10) scope item 2: the abuse ladder and the appeal against it.
	// This is what finally gives domain.EvaluateRideAbuseEscalation a caller —
	// until now it was a tested library, so a REFER_TO_REVIEW verdict never
	// reached a reviewer and an appeal had nothing to contest. The escalation row
	// stores the count and window the rule used, so a reviewer re-derives the
	// outcome instead of trusting a stored flag.
	rideAbuseSvc := service.NewRideAbuseAppealService(
		repository.NewRideAbuseAppealRepository(a.db),
	)
	// The same service serves all three roles: subject-facing evaluation, appeal
	// submission, and adjudication. They share one store and one vocabulary, and
	// splitting them into three objects would let the schemas drift apart.
	a.rideAbuseAppealHandler = handler.NewRideAbuseAppealHandler(rideAbuseSvc, rideAbuseSvc, rideAbuseSvc)
	// RH-016 butir 3: antrean tahanan insentif. Dibaca langsung dari repositori
	// dispatch karena sumbernya snapshot penawaran yang sudah ada; tidak ada
	// service perantara yang menambah lapisan tanpa perilaku.
	a.rideIncentiveHoldHandler = handler.NewRideIncentiveHoldHandler(a.rideDispatchRepo)
	// The reviewer's queue: the appeals still awaiting an answer. Attached through a
	// setter so the constructor above keeps its three arguments and no other call
	// site changes.
	a.rideAbuseAppealHandler.SetQueue(rideAbuseSvc)

	// L11 / Pasal 4(2) huruf j: the driver-facing explanation of automated
	// decisions. Needs no dependency because the catalog is a pure function of the
	// domain rule - if it ever needs a lookup, the explanation has become a
	// decision and that belongs in the domain, not here.
	a.rideDisclosureHandler = handler.NewRideDisclosureHandler()
	a.wsHandler = handler.NewWSHandler(a.eb)
	a.paymentHandler = handler.NewPaymentHandler(a.paymentSvc)
	a.payoutHandler = handler.NewPayoutHandler(a.payoutSvc)
	a.refundHandler = handler.NewRefundHandler(a.refundSvc)
	a.slaHandler = handler.NewSLAHandler(a.slaSvc)
	a.trackingHandler = handler.NewTrackingHandler(a.trackingSvc)
	a.aggregatorFinanceHandler = handler.NewAggregatorFinanceHandler(a.aggregatorFinanceSvc, a.aggregatorFinanceRepo)
	a.notificationHandler = handler.NewNotificationHandler(a.notificationSvc, a.pgRepo, a.notifRepo)
	a.communicationHandler = handler.NewCommunicationHandler(a.communicationRepo, os.Getenv("INTERNAL_API_KEY"))
	// L8: handler pendaftaran jaminan sosial butuh memetakan user id (header
	// gateway) ke courier_profiles.id. GetCourierIDByUserID sudah ada di
	// pgRepo (AUDIT-FIX m5) dan dipakai di sini — bukan mekanisme baru.
	a.insuranceHandler = handler.NewInsuranceHandlerWithCourierLookup(a.insuranceSvc, a.pgRepo)
	a.incidentBenefitHandler = handler.NewIncidentBenefitHandler(a.incidentBenefitSvc)
	a.safetyIncidentHandler = handler.NewSafetyIncidentHandler(a.safetyIncidentSvc)
	a.courierScoreHandler = handler.NewCourierScoreHandler(a.courierScoreSvc)
	a.analyticsHandler = handler.NewAnalyticsHandler(a.analyticsSvc)
	a.paymentLinkHandler = handler.NewPaymentLinkHandler(a.paymentLinkSvc, a.configRepo)
	a.carrierHandoffHandler = handler.NewCarrierHandoffHandler(a.carrierHandoffSvc)
	// CORE-2026-006: Proof/PIN/QR/signature chain-of-custody handler.
	// handoffSvc already wired above; reuse untuk proofHandler.
	a.proofHandler = handler.NewHandoffHandler(a.handoffSvc)
	a.chatHandler = handler.NewChatHandler(a.chatSvc)
	a.sosHandler = handler.NewSosHandler(a.sosSvc)
	a.resiHandler = handler.NewResiHandler(a.resiSvc)
	a.productCatalogHandler = handler.NewProductCatalogHandler(a.productCatalogSvc)
	a.deliveryWebhookHandler = handler.NewDeliveryWebhookHandler(a.merchantSettlementSvc, a.carrierEventSvc)
	a.trackingPollTargetsHandler = handler.NewTrackingPollTargetsHandler(a.pgRepo)
	a.taxHandler = handler.NewTaxHandler(a.taxSvc)
	// FB-077: tips driver — semua service (parcel/tambal/towing/food)
	a.tipRepo = repository.NewPostgresTipRepo(sqlx.NewDb(a.db, "postgres"), sqlx.NewDb(a.readDB, "postgres"))
	a.tipSvc = service.NewTipService(a.tipRepo, a.pgRepo, a.refundGw, a.configRepo)
	a.tipHandler = handler.NewTipHandler(a.tipSvc)
	// FB-083: refund tip otomatis saat order batal
	a.orderSvc.SetTipService(a.tipSvc)
	// FB-084: notif push customer saat merchant reject/timeout
	a.orderSvc.SetPushService(a.pushSvc)
	a.pushHandler = handler.NewPushHandler(a.pushSvc)

	// FB-078: voucher redeem customer — validate/preview + apply di create order
	a.voucherRepo = repository.NewPostgresVoucherRepo(sqlx.NewDb(a.db, "postgres"), sqlx.NewDb(a.readDB, "postgres"))
	a.voucherSvc = service.NewVoucherService(a.voucherRepo)
	a.voucherHandler = handler.NewVoucherHandler(a.voucherSvc)
	a.orderSvc.SetVoucherService(a.voucherSvc)

	// Tambal Ban & Towing Services
	a.settlementRepo = repository.NewSettlementRepository(a.db)
	a.roadsideSettlementSourceRepo = repository.NewRoadsideSettlementSourceRepository(a.db)
	a.availabilityRepo = repository.NewAvailabilityRepository(a.db)
	a.rideDispatchRepo = repository.NewPostgresRideDispatchRepo(sqlx.NewDb(a.db, "postgres"), sqlx.NewDb(a.readDB, "postgres"))
	// a.antiFakeRepo enables the RH-007 incentive gate: a driver with a recent GPS
	// integrity violation keeps the offer but loses the pickup incentive.
	// RH-008: shadow mode is opt-in through its own flag. When the flag is on,
	// every offer also records what dispatch would have paid, into a table that
	// cannot book money. When it is off, no recorder is wired and the dispatch
	// path behaves exactly as it did before this task.
	shadowEnabled, _ := a.flagReader.IsFeatureFlagEnabled(context.Background(), "ride_shadow_mode", false)
	var shadowRecorder domain.ShadowRecorder
	if shadowEnabled {
		shadowRecorder = repository.NewPostgresRideShadowRepository(a.db)
	}
	a.rideDispatchSvc = service.NewRideDispatchServiceWithShadow(a.rideDispatchRepo, a.ridePricingRepo, a.rideVehicleRepo, a.availabilityRepo, a.pgRepo, a.pgRepo, a.antiFakeRepo, shadowRecorder)
	a.serviceReportRepo = repository.NewServiceReportRepository(a.db)
	a.settlementSvc = service.NewSettlementService(a.settlementRepo)
	a.roadsideSettlementSvc = service.NewRoadsideSettlementService(a.roadsideSettlementSourceRepo, a.settlementRepo)
	a.roadsideSettlementSvc.(interface {
		SetTaxPolicy(domain.RoadsideSettlementTaxPolicy)
	}).SetTaxPolicy(service.NewRoadsideSettlementTaxPolicy(a.taxRepo, a.configRepo))
	a.roadsideCollectionRepo = repository.NewRoadsideCollectionRepository(a.db)
	a.roadsideCollectionSvc = service.NewRoadsideCollectionService(a.roadsideCollectionRepo, a.paymentGw, a.taxSvc, a.configRepo)
	a.paymentSvc.SetRoadsideCollectionService(a.roadsideCollectionSvc)
	a.availabilitySvc = service.NewAvailabilityService(a.availabilityRepo)
	a.vehicleValidator = service.NewVehicleValidator(a.availabilityRepo)
	a.serviceReportSvc = service.NewServiceReportService(a.serviceReportRepo)
	a.serviceAdjustmentRepo = repository.NewServiceAdjustmentRepository(a.db)
	a.serviceAdjustmentSvc = service.NewServiceAdjustmentService(a.serviceAdjustmentRepo, a.configRepo)
	a.serviceAdjustmentHandler = handler.NewServiceAdjustmentHandler(a.serviceAdjustmentSvc)
	a.roadsideSettlementHandler = handler.NewRoadsideSettlementHandler(a.roadsideSettlementSvc)
	a.roadsideCollectionHandler = handler.NewRoadsideCollectionHandler(a.roadsideCollectionSvc)
	a.roadsideAftercareSvc = service.NewRoadsideAftercareService(repository.NewRoadsideAftercareRepository(a.db))
	a.roadsideAftercareHandler = handler.NewRoadsideAftercareHandler(a.roadsideAftercareSvc)
	a.roadsideCustomerReportHandler = handler.NewRoadsideCustomerReportHandler(a.serviceReportSvc, a.serviceAdjustmentSvc)
	a.towingClaimRepo = repository.NewTowingDamageClaimRepository(a.db)
	a.towingClaimSvc = service.NewTowingDamageClaimService(a.serviceReportSvc, a.towingClaimRepo)
	a.orderSvc.SetServiceReportService(a.serviceReportSvc)
	a.orderSvc.SetAvailabilityRepository(a.availabilityRepo)
	a.orderSvc.SetRideDispatchService(a.rideDispatchSvc)
	// L14: tanpa wiring ini kemampuan aksesibilitas kendaraan hanya tersimpan
	// di katalog dan tidak pernah dipakai memilih kendaraan, sehingga kebutuhan
	// pengguna kursi roda tercatat tetapi tidak menyaring apa pun.
	if configurable, ok := a.orderSvc.(interface {
		SetRideVehicleAccessibilityReader(service.RideVehicleAccessibilityReader)
	}); ok {
		configurable.SetRideVehicleAccessibilityReader(a.rideVehicleRepo)
	} else {
		log.Println("[wiring] orderSvc tidak menerima SetRideVehicleAccessibilityReader: penyaringan kendaraan menurut kebutuhan aksesibilitas (L14) tidak aktif")
	}
	// F6: memesan ride untuk orang lain. Store dan notifier dipasang di sini
	// karena keduanya hanya berguna bersama jalur pembuatan order; tanpa wiring
	// ini fitur hanya hidup di test dan setiap pesanan untuk orang lain akan
	// ditolak di produksi.
	//
	// a.orderSvc bertipe antarmuka domain.OrderService, jadi setter pada
	// implementasi dipanggil lewat type assertion ke antarmuka kecil — pola yang
	// sama dipakai SetFoodMembershipRepository di phase_services.go.
	bookedPassengerRepo := repository.NewRideBookedPassengerRepository(a.db)
	if configurable, ok := a.orderSvc.(interface {
		SetBookedPassengerRepository(domain.RideBookedPassengerRepository)
	}); ok {
		configurable.SetBookedPassengerRepository(bookedPassengerRepo)
	} else {
		// Assertion yang gagal tanpa suara adalah kegagalan terburuk di wiring:
		// tidak ada error, tidak ada crash, hanya fitur yang diam-diam tidak
		// pernah aktif. Dicatat supaya ketahuan saat implementasi diganti.
		log.Println("[wiring] orderSvc tidak menerima SetBookedPassengerRepository: pemesanan untuk orang lain (F6) tidak aktif")
	}
	if configurable, ok := a.orderSvc.(interface {
		SetRideBookedPassengerNotifier(domain.RideBookedPassengerNotifier)
	}); ok {
		// F6: kanal in-app dipasang di samping FCM.
		//
		// Ini penting karena keduanya punya syarat berbeda: FCM butuh kredensial
		// Firebase dan device terdaftar, sedangkan notification-service tidak butuh
		// kredensial apa pun — ia menyimpan notifikasi dan klien membacanya. Tanpa
		// kanal ini, kabar ke penumpang tertahan oleh syarat yang paling sulit
		// meski jalur yang mudah tersedia.
		inAppNotifier := infrastructure.NewInAppPassengerNotifier(
			infrastructure.NotificationServiceURLFromEnv(),
			infrastructure.NotifierAPIKeyFromEnv(),
		)
		if inAppNotifier == nil {
			log.Println("[wiring] NOTIFICATION_SERVICE_URL kosong: notifikasi penumpang hanya lewat FCM")
		}
		configurable.SetRideBookedPassengerNotifier(service.NewRideBookedPassengerNotifier(
			a.pushSvc,
			bookedPassengerRepo,
			a.pgRepo.GetByID,
			inAppNotifier,
		))
	} else {
		log.Println("[wiring] orderSvc tidak menerima SetRideBookedPassengerNotifier: penumpang tidak akan diberi tahu (F6)")
	}
	// F5: harga blok tunggu dibaca dari konfigurasi ber-versi saat order dibuat,
	// supaya penumpang membayar di muka sebesar tarif yang berlaku, bukan tarif
	// yang tertanam di kode.
	if configurable, ok := a.orderSvc.(interface {
		SetRidePricingRepository(domain.RidePricingRepository)
	}); ok {
		configurable.SetRidePricingRepository(a.ridePricingRepo)
	} else {
		log.Println("[wiring] orderSvc tidak menerima SetRidePricingRepository: kontrak tunggu (F5) tidak dapat ditagih di muka")
	}
	// F8: penyimpanan rekaman audio keselamatan. Repositori yang sama dengan ride
	// lain dipakai lewat antarmuka sempit, supaya domain.OrderRepository tidak
	// ikut membengkak dengan metode yang hanya dipakai satu fitur.
	if configurable, ok := a.orderSvc.(interface {
		SetRideAudioRepository(domain.RideAudioRepository)
	}); ok {
		configurable.SetRideAudioRepository(a.pgRepo)
	} else {
		log.Println("[wiring] orderSvc tidak menerima SetRideAudioRepository: perekaman audio (F8) tidak dapat disimpan")
	}
	// F6: bukti verifikasi pemesan untuk pemesanan bagi orang lain.
	//
	// Tanpa pembaca ini gerbangnya tetap mati, dan itu disengaja: gerbang yang
	// menyala tanpa sumber bukti akan menolak SEMUA pemesanan bagi orang lain.
	// Bukti yang dibaca berasal dari OTP yang sudah tercatat auth-service, bukan
	// dari tabel verifikasi baru.
	if configurable, ok := a.orderSvc.(interface {
		SetBookerVerificationReader(service.BookedForOtherVerificationReader)
	}); ok {
		configurable.SetBookerVerificationReader(repository.NewBookerVerificationRepo(a.db))
	} else {
		log.Println("[wiring] orderSvc tidak menerima SetBookerVerificationReader: gerbang verifikasi pemesan (F6) akan tetap mati")
	}
	a.tambalBanHandler = handler.NewTambalBanHandler(a.settlementSvc, a.availabilitySvc, a.vehicleValidator, a.serviceReportSvc)
	a.towingHandler = handler.NewTowingHandler(a.serviceReportSvc)
	a.towingClaimHandler = handler.NewTowingClaimHandler(a.towingClaimSvc)

}
