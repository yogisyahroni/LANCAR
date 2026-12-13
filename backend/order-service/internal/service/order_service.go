package service

import (
	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/domain/queue"
	"tembus/order-service/internal/featureflags"
)

// orderServiceRepoDeps holds persistence ports. The groups are embedded so
// existing s.<field> access and SetXxx wiring stay valid (OS-REFACTOR-007).
type orderServiceRepoDeps struct {
	orderRepo        domain.OrderRepository
	eventRepo        domain.OrderEventRepository
	redisRepo        domain.RedisRepository
	pricingRepo      domain.PricingRepository
	relayRepo        domain.CourierPerformanceRepository
	availabilityRepo domain.AvailabilityRepository
	configRepo       domain.ConfigRepository
	ledgerRepo       domain.FinanceLedgerRepository
	foodRepo         domain.FoodRepository
	reservationRepo  domain.ReservationRepository
	mapsRepo         domain.MapsRepository
	membershipRepo   domain.FoodMembershipRepository
}

// orderServicePlatformDeps holds transport and platform ports.
type orderServicePlatformDeps struct {
	eventBus           domain.EventBus
	canonicalPublisher domain.CanonicalEventPublisher
	taskQueue          queue.Queue
	flagReader         featureflags.FlagReader
	notificationSvc    domain.NotificationService
	pushSvc            domain.PushService // FB-084: notif push customer saat merchant reject/timeout
	handoffSvc         domain.HandoffService
}

// orderServiceDomainDeps holds sibling domain services wired after construct.
type orderServiceDomainDeps struct {
	refundSvc               domain.RefundService
	reportSvc               domain.ServiceReportService
	taxSvc                  domain.TaxService
	marketplaceIntelligence *MarketplaceIntelligence
	riskService             domain.RiskService
	settlementSvc           domain.MerchantSettlementService
	pointsSvc               domain.DriverPointsService
	penaltySvc              domain.DriverPenaltyService
	voucherSvc              domain.VoucherService
	tipSvc                  domain.TipService // FB-083: refund tip saat order batal
	rideDispatchSvc         domain.RideDispatchService
	insuranceSvc            domain.InsuranceService
}

type orderServiceImpl struct {
	orderServiceRepoDeps
	orderServicePlatformDeps
	orderServiceDomainDeps
}

func (s *orderServiceImpl) SetCanonicalEventPublisher(publisher domain.CanonicalEventPublisher) {
	s.canonicalPublisher = publisher
	if s.marketplaceIntelligence == nil {
		s.marketplaceIntelligence = NewMarketplaceIntelligence(s.configRepo, publisher, nil)
	} else {
		s.marketplaceIntelligence.SetCanonicalEventPublisher(publisher)
	}
	if risk, ok := s.riskService.(*MarketplaceRiskService); ok {
		risk.SetCanonicalEventPublisher(publisher)
	}
}

func NewOrderService(o domain.OrderRepository, er domain.OrderEventRepository, r domain.RedisRepository, p domain.PricingRepository, relayRepo domain.CourierPerformanceRepository, eb domain.EventBus, tq queue.Queue, f featureflags.FlagReader, ns domain.NotificationService, cr domain.ConfigRepository, lr domain.FinanceLedgerRepository, ts domain.TaxService) domain.OrderService {
	return &orderServiceImpl{
		orderServiceRepoDeps: orderServiceRepoDeps{
			orderRepo:   o,
			eventRepo:   er,
			redisRepo:   r,
			pricingRepo: p,
			relayRepo:   relayRepo,
			configRepo:  cr,
			ledgerRepo:  lr,
		},
		orderServicePlatformDeps: orderServicePlatformDeps{
			eventBus:        eb,
			taskQueue:       tq,
			flagReader:      f,
			notificationSvc: ns,
		},
		orderServiceDomainDeps: orderServiceDomainDeps{
			taxSvc:                  ts,
			marketplaceIntelligence: NewMarketplaceIntelligence(cr, nil, nil),
		},
	}
}

func (s *orderServiceImpl) SetRefundService(rs domain.RefundService) {
	s.refundSvc = rs
}

func (s *orderServiceImpl) SetTipService(ts domain.TipService) {
	s.tipSvc = ts
}

func (s *orderServiceImpl) SetPushService(ps domain.PushService) {
	s.pushSvc = ps
}

func (s *orderServiceImpl) SetHandoffService(hs domain.HandoffService) {
	s.handoffSvc = hs
}

// SetMerchantSettlementService inject settlement service (FOOD-BIKE-067).
// Dipanggil dari ScanPackage saat order food delivered tanpa payment link.
func (s *orderServiceImpl) SetMerchantSettlementService(mss domain.MerchantSettlementService) {
	s.settlementSvc = mss
}

// SetDriverIncentiveServices inject points + penalty service (FOOD-BIKE-068).
// Points ditambah saat order food delivered; penalty dipakai anti-ghosting.
func (s *orderServiceImpl) SetDriverIncentiveServices(pts domain.DriverPointsService, pen domain.DriverPenaltyService) {
	s.pointsSvc = pts
	s.penaltySvc = pen
}

func (s *orderServiceImpl) SetServiceReportService(reportSvc domain.ServiceReportService) {
	s.reportSvc = reportSvc
}

// SetFoodRepository — inject food repository (FOOD-BIKE-073).
// Dipanggil dari wiring setelah service di-construct.
func (s *orderServiceImpl) SetFoodRepository(fr domain.FoodRepository) {
	s.foodRepo = fr
}

func (s *orderServiceImpl) SetFoodMembershipRepository(mr domain.FoodMembershipRepository) {
	s.membershipRepo = mr
}

// SetAvailabilityRepository injects the operational capability and state
// source used by matching. Redis remains the fast proximity index; this
// repository is the authoritative eligibility check before an offer is sent.
func (s *orderServiceImpl) SetAvailabilityRepository(ar domain.AvailabilityRepository) {
	s.availabilityRepo = ar
}

// SetMapsRepository injects the existing route provider for ETA prediction.
// A maps outage only degrades the prediction to the deterministic speed rule.
func (s *orderServiceImpl) SetMapsRepository(mr domain.MapsRepository) {
	s.mapsRepo = mr
}

// SetMarketplaceIntelligence allows a controlled model implementation to be
// injected in experiments while keeping the default rule fallback intact.
func (s *orderServiceImpl) SetMarketplaceIntelligence(mi *MarketplaceIntelligence) {
	if mi != nil {
		s.marketplaceIntelligence = mi
	}
}

// SetDispatchModel wires the optional serving model. When it is absent the
// deterministic rule score stays authoritative.
func (s *orderServiceImpl) SetDispatchModel(model domain.DispatchModel) {
	if model == nil {
		return
	}
	if s.marketplaceIntelligence == nil {
		s.marketplaceIntelligence = NewMarketplaceIntelligence(s.configRepo, nil, model)
		return
	}
	s.marketplaceIntelligence.SetModel(model)
}

// SetRiskService injects the canonical risk boundary. The service is
// optional for lightweight legacy tests, but production wiring always sets it.
func (s *orderServiceImpl) SetRiskService(rs domain.RiskService) {
	if rs != nil {
		s.riskService = rs
	}
}

// SetVoucherService — inject voucher service (FB-078).
// Dipanggil dari wiring setelah service di-construct.
func (s *orderServiceImpl) SetVoucherService(vs domain.VoucherService) {
	s.voucherSvc = vs
}

// SetRideDispatchService — inject layanan snapshot tawaran ride (RH-005).
// Dipanggil dari wiring setelah service di-construct.
func (s *orderServiceImpl) SetRideDispatchService(svc domain.RideDispatchService) {
	if svc != nil {
		s.rideDispatchSvc = svc
	}
}

// SetInsuranceService — inject layanan asuransi order (RH-015).
// Dipanggil dari wiring setelah service di-construct.
func (s *orderServiceImpl) SetInsuranceService(svc domain.InsuranceService) {
	if svc != nil {
		s.insuranceSvc = svc
	}
}

// createAggregatorOrder membuat order untuk pengiriman 3PL (JNE/J&T).
// Tidak membutuhkan Redis estimate — semua data diambil langsung dari CreateOrderRequest.
// Status awal: pending_assignment (AWB akan di-generate terpisah oleh payment_link webhook).
