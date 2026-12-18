package main

import (
	"database/sql"
	"github.com/jmoiron/sqlx"
	redis "github.com/redis/go-redis/v9"
	"net/http"
	"tembus/order-service/internal/domain"
	domainqueue "tembus/order-service/internal/domain/queue"
	"tembus/order-service/internal/experiment"
	"tembus/order-service/internal/featureflags"
	"tembus/order-service/internal/handler"
	"tembus/order-service/internal/infrastructure"
	"tembus/order-service/internal/infrastructure/payment_gateway"
	"tembus/order-service/internal/infrastructure/queue"
	"tembus/order-service/internal/middleware"
	"tembus/order-service/internal/repository"
	"tembus/order-service/internal/service"
	"tembus/order-service/internal/worker"
)

// app carries order-service bootstrap state across phases.
type app struct {
	closers                          []func()
	dbConn                           string
	readDbConn                       string
	db                               *sql.DB
	err                              error
	readDB                           *sql.DB
	writeDB                          *sqlx.DB
	redisURL                         string
	redisOpts                        *redis.Options
	rdb                              *redis.Client
	mapsKey                          string
	configRepo                       *repository.PostgresConfigRepo
	pgRepo                           *repository.PostgresRepo
	redisRepo                        domain.RedisRepository
	mapsRepo                         domain.MapsRepository
	paymentRepo                      *repository.PostgresPaymentRepo
	payoutRepo                       *repository.PostgresPayoutRepo
	refundRepo                       *repository.PostgresRefundRepo
	slaRepo                          *repository.PostgresSLARepo
	insuranceRepo                    domain.InsuranceRepository
	incidentBenefitRepo              domain.IncidentBenefitRepository
	safetyIncidentRepo               domain.SafetyIncidentRepository
	relayRepo                        domain.CourierPerformanceRepository
	analyticsRepo                    repository.AnalyticsRepository
	paymentLinkRepo                  domain.PaymentLinkRepository
	resiTemplateRepo                 domain.ResiTemplateRepository
	midtransConfig                   payment_gateway.MidtransConfig
	paymentGw                        *payment_gateway.MidtransGateway
	payoutGw                         *payment_gateway.UnavailablePayoutGateway
	refundGw                         *payment_gateway.WalletRefundGateway
	flagReader                       featureflags.FlagReader
	eb                               domain.EventBus
	rabbitmqURL                      string
	tq                               domainqueue.Queue
	rabbitQueue                      *queue.RabbitMQQueue
	notifRepo                        *repository.PostgresNotificationRepo
	communicationRepo                *repository.CommunicationRepository
	trackingRepo                     *repository.PostgresTrackingRepo
	sosRepo                          *repository.PostgresSosRepo
	ridePricingRepo                  *repository.PostgresRidePricingRepo
	rideVehicleRepo                  *repository.PostgresRideVehicleRepo
	rideReceiptRepo                  repository.RideReceiptRepository
	rideLedgerSeparationRepo         repository.RideLedgerSeparationRepository
	rideDispatchRepo                 *repository.PostgresRideDispatchRepo
	rideDispatchSvc                  domain.RideDispatchService
	chatRepo                         repository.ChatRepository
	datalakePub                      domain.GPSDatalakePublisher
	notificationSvc                  domain.NotificationService
	communicationDeliveryWorker      *worker.CommunicationDeliveryWorker
	antiFakeRepo                     *repository.PostgresAntiFakeGPSRepo
	antiFakeSvc                      domain.AntiFakeGPSService
	trackingSvc                      domain.TrackingService
	sosSvc                           *service.DefaultSosService
	ledgerRepo                       domain.FinanceLedgerRepository
	taxRepo                          *repository.PostgresTaxRepository
	taxSvc                           domain.TaxService
	pricingSvc                       domain.PricingService
	meetingPointSvc                  domain.MeetingPointService
	orderSvc                         domain.OrderService
	experimentSvc                    *experiment.Service
	handoffSvc                       domain.HandoffService
	paymentSvc                       *service.DefaultPaymentService
	payoutSvc                        domain.PayoutService
	foodRepo                         domain.FoodRepository
	foodGroupRepo                    domain.FoodGroupRepository
	foodGroupSvc                     domain.FoodGroupService
	foodMembershipRepo               domain.FoodMembershipRepository
	foodMembershipSvc                domain.FoodMembershipService
	foodSponsoredRepo                domain.FoodSponsoredRepository
	foodSponsoredSvc                 domain.FoodSponsoredService
	foodBundleRepo                   domain.FoodBundleRepository
	foodBundleSvc                    domain.FoodBundleService
	reservationRepo                  domain.ReservationRepository
	reservationSvc                   domain.ReservationService
	ok                               bool
	merchantCancelFeeRepo            domain.MerchantCancellationFeeRepository
	refundSvc                        domain.RefundService
	slaSvc                           domain.SLAService
	insuranceSvc                     domain.InsuranceService
	incidentBenefitSvc               domain.IncidentBenefitService
	safetyIncidentSvc                domain.SafetyIncidentService
	courierScoreSvc                  domain.CourierScoreService
	analyticsSvc                     service.AnalyticsService
	awbClient                        *infrastructure.IntegrationGatewayClient
	carrierHandoffRepo               domain.CarrierHandoffRepository
	carrierHandoffSvc                domain.CarrierHandoffService
	paymentLinkSvc                   domain.PaymentLinkService
	chatSvc                          service.ChatService
	resiSvc                          service.ResiService
	productCatalogRepo               domain.ProductCatalogRepository
	productCatalogSvc                *service.ProductCatalogService
	merchantSettlementRepo           domain.MerchantSettlementRepository
	merchantSettlementSvc            domain.MerchantSettlementService
	driverIncentiveRepo              domain.DriverIncentiveRepository
	penaltySvc                       domain.DriverPenaltyService
	pointsSvc                        domain.DriverPointsService
	deviceTokenRepo                  domain.DeviceTokenRepository
	pushSvc                          domain.PushService
	deviceTokenHandler               *handler.DeviceTokenHandler
	aggregatorFinanceRepo            domain.AggregatorFinanceRepository
	aggregatorFinanceSvc             domain.AggregatorFinanceService
	carrierEventRepo                 domain.CarrierEventRepository
	carrierEventSvc                  domain.CarrierEventService
	orderHandler                     *handler.OrderHandler
	experimentHandler                *handler.ExperimentHandler
	reservationHandler               *handler.ReservationHandler
	adminHandler                     *handler.AdminHandler
	rideVehicleAdminHandler          *handler.RideVehicleAdminHandler
	ridePricingAdminHandler          *handler.RidePricingAdminHandler
	rideServiceClassesHandler        *handler.RideServiceClassesHandler
	rideReceiptHandler               *handler.RideReceiptHandler
	rideLedgerSeparationHandler      *handler.RideLedgerSeparationHandler
	rideLostItemHandler              *handler.RideLostItemHandler
	ridePassengerRatingHandler       *handler.RidePassengerRatingHandler
	ridePassengerVerificationHandler *handler.RidePassengerVerificationHandler
	rideAudioHandler                 *handler.RideAudioHandler
	rideCancelHandler                *handler.RideCancelHandler
	rideNoShowHandler                *handler.RideNoShowHandler
	rideAbuseAppealHandler           *handler.RideAbuseAppealHandler
	rideIncentiveHoldHandler         *handler.RideIncentiveHoldHandler
	rideDisclosureHandler            *handler.RideDisclosureHandler
	wsHandler                        *handler.WSHandler
	paymentHandler                   *handler.PaymentHandler
	payoutHandler                    *handler.PayoutHandler
	refundHandler                    *handler.RefundHandler
	slaHandler                       *handler.SLAHandler
	trackingHandler                  *handler.TrackingHandler
	aggregatorFinanceHandler         *handler.AggregatorFinanceHandler
	notificationHandler              *handler.NotificationHandler
	communicationHandler             *handler.CommunicationHandler
	insuranceHandler                 *handler.InsuranceHandler
	incidentBenefitHandler           *handler.IncidentBenefitHandler
	safetyIncidentHandler            *handler.SafetyIncidentHandler
	courierScoreHandler              *handler.CourierScoreHandler
	analyticsHandler                 *handler.AnalyticsHandler
	paymentLinkHandler               *handler.PaymentLinkHandler
	carrierHandoffHandler            *handler.CarrierHandoffHandler
	proofHandler                     *handler.HandoffHandler
	chatHandler                      *handler.ChatHandler
	sosHandler                       *handler.SosHandler
	resiHandler                      *handler.ResiHandler
	productCatalogHandler            *handler.ProductCatalogHandler
	deliveryWebhookHandler           *handler.DeliveryWebhookHandler
	trackingPollTargetsHandler       *handler.TrackingPollTargetsHandler
	taxHandler                       *handler.TaxHandler
	tipRepo                          *repository.PostgresTipRepo
	tipSvc                           domain.TipService
	tipHandler                       *handler.TipHandler
	pushHandler                      *handler.PushHandler
	voucherRepo                      *repository.PostgresVoucherRepo
	voucherSvc                       domain.VoucherService
	voucherHandler                   *handler.VoucherHandler
	settlementRepo                   domain.SettlementRepository
	roadsideSettlementSourceRepo     domain.RoadsideSettlementSourceRepository
	availabilityRepo                 domain.AvailabilityRepository
	serviceReportRepo                domain.ServiceReportRepository
	settlementSvc                    domain.SettlementService
	roadsideSettlementSvc            domain.RoadsideSettlementService
	roadsideCollectionRepo           domain.RoadsideCollectionRepository
	roadsideCollectionSvc            domain.RoadsideCollectionService
	availabilitySvc                  domain.AvailabilityService
	vehicleValidator                 domain.VehicleValidator
	serviceReportSvc                 domain.ServiceReportService
	serviceAdjustmentRepo            domain.ServiceAdjustmentRepository
	serviceAdjustmentSvc             domain.ServiceAdjustmentService
	serviceAdjustmentHandler         *handler.ServiceAdjustmentHandler
	roadsideSettlementHandler        *handler.RoadsideSettlementHandler
	roadsideCollectionHandler        *handler.RoadsideCollectionHandler
	roadsideAftercareSvc             domain.RoadsideAftercareService
	roadsideAftercareHandler         *handler.RoadsideAftercareHandler
	roadsideCustomerReportHandler    *handler.RoadsideCustomerReportHandler
	towingClaimRepo                  domain.TowingDamageClaimRepository
	towingClaimSvc                   domain.TowingDamageClaimService
	tambalBanHandler                 *handler.TambalBanHandler
	towingHandler                    *handler.TowingHandler
	towingClaimHandler               *handler.TowingClaimHandler
	surgeWorker                      *worker.SurgeWorker
	monitorWorker                    *worker.OrderMonitorWorker
	paymentLinkWorker                *worker.PaymentLinkWorker
	tierWorker                       *worker.TierEvaluatorWorker
	ratingReminderWorker             *worker.RatingReminderWorker
	slaWorker                        *worker.SLAWorker
	// F5: sapuan kontrak tunggu. Tanpa worker ini, kontrak yang habis tidak
	// pernah dibatalkan dan uang tunggu tetap tertahan.
	waitingContractWorker  *worker.WaitingContractWorker
	foodPrepWorker         *worker.FoodPrepWorker
	foodBatchWorker        *worker.FoodBatchWorker
	deliveryBatchWorker    *worker.DeliveryBatchWorker
	scheduledOrderWorker   *worker.ScheduledOrderWorker
	ghostDetectWorker      *worker.GhostDetectionWorker
	mux                    *http.ServeMux
	transactionLoadShedder *middleware.TransactionLoadShedder
	port                   string
	handler                http.Handler
}
