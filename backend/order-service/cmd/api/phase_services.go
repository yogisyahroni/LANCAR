package main

import (
	"log"
	"os"
	"strings"

	"context"
	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/experiment"
	"tembus/order-service/internal/handler"
	"tembus/order-service/internal/infrastructure"
	"tembus/order-service/internal/infrastructure/mlclient"
	notificationinfra "tembus/order-service/internal/infrastructure/notification"
	"tembus/order-service/internal/repository"
	"tembus/order-service/internal/service"
	"tembus/order-service/internal/worker"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
	_ "tembus/order-service/internal/handler/docs"
)

// phaseServices mirrors the matching span of the original straight-line main.
func (a *app) phaseServices() {
	a.notificationSvc = service.NewNotificationService(a.notifRepo, a.tq)
	a.communicationDeliveryWorker = worker.NewCommunicationDeliveryWorker(a.communicationRepo, notificationinfra.NewHTTPDeliveryProvider(a.notifRepo), os.Getenv("HOSTNAME"))
	go a.communicationDeliveryWorker.Start(context.Background())
	a.antiFakeRepo = repository.NewPostgresAntiFakeGPSRepo(sqlx.NewDb(a.db, "postgres"))
	a.antiFakeSvc = service.NewAntiFakeGPSService(a.antiFakeRepo, a.eb)
	// a.redisRepo is the live proximity index writer: ingest puts
	// courier_profiles.id + coordinates into the Redis GEO set that
	// order_matching_assign_service reads through FindNearbyCouriers.
	a.trackingSvc = service.NewTrackingService(a.trackingRepo, a.pgRepo, a.pgRepo, a.eb, a.datalakePub, a.antiFakeSvc, a.redisRepo)
	a.sosSvc = service.NewSosService(a.sosRepo, a.notificationSvc, a.configRepo)

	// Services
	a.ledgerRepo = repository.NewPostgresLedgerRepository(a.db)
	a.taxRepo = repository.NewPostgresTaxRepository(sqlx.NewDb(a.db, "postgres"), sqlx.NewDb(a.readDB, "postgres"))
	a.taxSvc = service.NewTaxService(a.taxRepo, a.configRepo)
	a.pricingSvc = service.NewPricingService(a.pgRepo, a.mapsRepo, a.redisRepo, a.flagReader, a.configRepo, a.ridePricingRepo, a.rideVehicleRepo)
	a.meetingPointSvc = service.NewMeetingPointService(a.pgRepo, a.mapsRepo, a.redisRepo)

	// PERF-2026-003: keep the busiest corridors warm. Off unless configured.
	if corridors := service.ParseWarmCorridors(os.Getenv("QUOTE_CACHE_WARM_CORRIDORS")); len(corridors) > 0 {
		interval := time.Duration(envInt("QUOTE_CACHE_WARM_INTERVAL_SECONDS", 60)) * time.Second
		go service.RunQuoteCacheWarmer(context.Background(), a.pricingSvc, corridors, interval)
		log.Printf("[QuoteCacheWarmer] warming %d corridor(s) every %s", len(corridors), interval)
	}
	a.orderSvc = service.NewOrderService(a.pgRepo, a.pgRepo, a.redisRepo, a.pgRepo, a.relayRepo, a.eb, a.tq, a.flagReader, a.notificationSvc, a.configRepo, a.ledgerRepo, a.taxSvc)
	a.orderSvc.SetMapsRepository(a.mapsRepo)
	a.orderSvc.SetRiskService(service.NewMarketplaceRiskService(a.configRepo, repository.NewPostgresRiskRepository(a.db), nil, nil))
	a.experimentSvc = experiment.NewService(experiment.NewRepository(a.db), os.Getenv("EXPERIMENT_ASSIGNMENT_SECRET"))
	if canonicalPublisher, ok := a.datalakePub.(domain.CanonicalEventPublisher); ok {
		if configurable, ok := a.orderSvc.(interface {
			SetCanonicalEventPublisher(domain.CanonicalEventPublisher)
		}); ok {
			configurable.SetCanonicalEventPublisher(canonicalPublisher)
		}
	}
	// PARITY-2026-001: the ETA model is served through the gateway. Absence of
	// ML_SERVICE_URL keeps the deterministic dispatch rules authoritative.
	if mlURL := strings.TrimSpace(os.Getenv("ML_SERVICE_URL")); mlURL != "" {
		if configurable, ok := a.orderSvc.(interface{ SetDispatchModel(domain.DispatchModel) }); ok {
			configurable.SetDispatchModel(mlclient.NewETADispatchModel(mlURL))
			log.Printf("[MarketplaceIntelligence] eta model wired url=%s", mlURL)
		}
	}
	a.handoffSvc = service.NewHandoffService(a.pgRepo, a.pgRepo)
	if configurable, ok := a.orderSvc.(interface{ SetHandoffService(domain.HandoffService) }); ok {
		configurable.SetHandoffService(a.handoffSvc)
	}
	a.paymentSvc = service.NewPaymentService(a.paymentRepo, a.pgRepo, a.paymentGw, a.configRepo, a.taxSvc)
	a.payoutSvc = service.NewPayoutService(a.payoutRepo, a.payoutGw, a.relayRepo, a.taxRepo, a.configRepo, a.ledgerRepo)
	// Food delivery (FOOD-BIKE-073): inject food repository untuk CreateFoodOrder
	a.foodRepo = repository.NewFoodRepository(a.db, a.readDB, a.configRepo)
	a.orderSvc.SetFoodRepository(a.foodRepo)
	a.foodGroupRepo = repository.NewFoodGroupRepository(a.db)
	a.foodGroupSvc = service.NewFoodGroupService(a.foodGroupRepo, a.foodRepo)
	a.foodMembershipRepo = repository.NewFoodMembershipRepository(a.db)
	a.foodMembershipSvc = service.NewFoodMembershipService(a.foodMembershipRepo)
	a.foodSponsoredRepo = repository.NewFoodSponsoredRepository(a.db)
	a.foodSponsoredSvc = service.NewFoodSponsoredService(a.foodSponsoredRepo)
	a.foodBundleRepo = repository.NewFoodBundleRepository(a.db)
	a.foodBundleSvc = service.NewFoodBundleService(a.foodBundleRepo, a.pgRepo, a.foodRepo)
	if configurable, ok := a.orderSvc.(interface {
		SetFoodMembershipRepository(domain.FoodMembershipRepository)
	}); ok {
		configurable.SetFoodMembershipRepository(a.foodMembershipRepo)
	}
	// PARITY-2026-009: reservasi meja dine-in. Slot dan status tetap milik
	// order-service supaya merchant-service tidak menduplikasi aturannya.
	a.reservationRepo = repository.NewReservationRepository(a.db)
	if configurable, ok := a.orderSvc.(interface {
		SetReservationRepository(domain.ReservationRepository)
	}); ok {
		configurable.SetReservationRepository(a.reservationRepo)
	}
	a.reservationSvc, a.ok = a.orderSvc.(domain.ReservationService)
	if !a.ok {
		log.Fatalf("[Dining] order service does not implement domain.ReservationService")
	}
	// FB-082: piutang cancellation fee merchant (dipotong dari settlement berikutnya)
	a.merchantCancelFeeRepo = repository.NewMerchantCancellationFeeRepository(a.db, a.readDB)
	// FB-080: refund partial per item butuh foodRepo (snapshot food_order_items)
	// FB-082: cancelFeeRepo utk piutang cancellation fee merchant
	a.refundSvc = service.NewRefundService(a.refundRepo, a.pgRepo, a.paymentRepo, a.refundGw, a.redisRepo, a.ledgerRepo, a.foodRepo, a.merchantCancelFeeRepo)
	a.orderSvc.SetRefundService(a.refundSvc)
	// AUDIT-FIX (C2/M4): payment webhook butuh refund + food repo untuk
	// menolak resurrection order cancelled & auto-cancel scheduled lewat jadwal.
	a.paymentSvc.SetRefundService(a.refundSvc)
	a.paymentSvc.SetFoodRepository(a.foodRepo)
	a.slaSvc = service.NewSLAService(a.slaRepo, a.notificationSvc, a.payoutRepo)
	a.insuranceSvc = service.NewInsuranceService(a.insuranceRepo, a.notificationSvc, a.configRepo)
	a.orderSvc.SetInsuranceService(a.insuranceSvc)
	// Santunan kematian: besaran dibaca dari config (incident_death_benefit_idr),
	// bukan konstanta kode, karena ia menjadi dasar bukti penyerahan, cashflow,
	// dan manajemen risiko.
	a.incidentBenefitRepo = repository.NewIncidentBenefitRepository(a.writeDB)
	a.incidentBenefitSvc = service.NewIncidentBenefitService(a.incidentBenefitRepo, a.configRepo)
	// Jalur insiden: tanpa ini, aturan santunan tidak punya insiden nyata untuk
	// dioperasikan dan tabel safety_incidents tidak bisa ditulis aplikasi.
	a.safetyIncidentRepo = repository.NewSafetyIncidentRepository(a.writeDB)
	a.safetyIncidentSvc = service.NewSafetyIncidentService(a.safetyIncidentRepo, a.incidentBenefitSvc)
	a.courierScoreSvc = service.NewCourierScoreService(a.relayRepo)
	a.analyticsSvc = service.NewAnalyticsService(a.analyticsRepo)
	a.awbClient = infrastructure.NewIntegrationGatewayClient(a.configRepo)
	a.carrierHandoffRepo = repository.NewCarrierHandoffRepository(a.db)
	a.carrierHandoffSvc = service.NewCarrierHandoffService(a.carrierHandoffRepo, a.awbClient, a.pgRepo, a.configRepo)
	a.paymentLinkSvc = service.NewPaymentLinkService(
		a.paymentLinkRepo,
		a.pricingSvc,
		a.orderSvc,
		a.pgRepo, // orderRepo — untuk UpdateOrderAWB
		a.paymentGw,
		a.notificationSvc,
		a.awbClient, // awbClient — HTTP ke integration-gateway
		a.carrierHandoffSvc,
		a.configRepo,
	)
	a.chatSvc = service.NewChatService(a.chatRepo, a.eb)
	a.resiSvc = service.NewResiService(a.pgRepo, a.resiTemplateRepo)
	a.productCatalogRepo = repository.NewProductCatalogRepository(a.db)
	a.productCatalogSvc = service.NewProductCatalogService(a.productCatalogRepo, a.configRepo)
	a.merchantSettlementRepo = repository.NewMerchantSettlementRepository(a.db)
	a.merchantSettlementSvc = service.NewMerchantSettlementService(
		a.merchantSettlementRepo,
		a.configRepo,
		a.notificationSvc,
		infrastructure.NewIntegrationGatewayClient(a.configRepo),
		a.ledgerRepo,
		a.merchantCancelFeeRepo,
	)
	// FOOD-BIKE-067: order-service ScanPackage perlu akses settlement service
	// untuk order food delivered (escrow tanpa payment link).
	a.orderSvc.SetMerchantSettlementService(a.merchantSettlementSvc)
	// FOOD-BIKE-025/027/068: driver incentive (penalty anti-ghosting + tutup poin)
	a.driverIncentiveRepo = repository.NewDriverIncentiveRepository(a.db, a.readDB)
	a.penaltySvc = service.NewDriverPenaltyService(a.driverIncentiveRepo, a.configRepo)
	a.pointsSvc = service.NewDriverPointsService(a.driverIncentiveRepo, a.configRepo)
	a.orderSvc.SetDriverIncentiveServices(a.pointsSvc, a.penaltySvc)
	// FOOD-BIKE-064: push FCM — register device token + notif merchant order masuk
	a.deviceTokenRepo = repository.NewDeviceTokenRepository(a.db, a.readDB)
	a.pushSvc = service.NewPushService(a.deviceTokenRepo, a.pgRepo, a.notifRepo)
	a.paymentSvc.SetPushService(a.pushSvc)
	a.paymentSvc.SetNotificationService(a.notificationSvc)
	a.deviceTokenHandler = handler.NewDeviceTokenHandler(a.deviceTokenRepo)
	a.aggregatorFinanceRepo = repository.NewAggregatorFinanceRepository(a.db)
	a.aggregatorFinanceSvc = service.NewAggregatorFinanceService(a.aggregatorFinanceRepo, a.ledgerRepo)
	a.carrierEventRepo = repository.NewCarrierEventRepository(a.db)
	a.carrierEventSvc = service.NewCarrierEventServiceWithDependencies(a.carrierEventRepo, a.pgRepo, a.pgRepo, a.carrierHandoffSvc, a.aggregatorFinanceSvc)

}
