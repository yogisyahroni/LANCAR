package service

import (
	"context"
	"time"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/domain/queue"
	"tembus/order-service/internal/featureflags"
)

// RideVehicleAccessibilityReader membaca kemampuan aksesibilitas yang sudah
// dinyatakan pemilik kendaraan di katalog (L14), dikunci per courier.
//
// Antarmuka terpisah, bukan metode baru pada domain.AvailabilityRepository:
// menambah metode di sana akan memutus setiap fake yang sudah ada di paket ini
// dan di handler, padahal ketersediaan dan kemampuan kendaraan adalah dua
// tanggung jawab berbeda.
type RideVehicleAccessibilityReader interface {
	DeclaredAccessibilityForCouriers(ctx context.Context, courierIDs []string) (map[string][]string, error)
}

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
	// bookedPassengerRepo menyimpan data penumpang untuk ride yang dipesan orang
	// lain (F6). Operasi idempoten pada order_id.
	bookedPassengerRepo domain.RideBookedPassengerRepository
	// bookerVerification membaca bukti verifikasi telepon PEMESAN (F6). Tanpa
	// ini gerbang pemesanan bagi orang lain tidak punya bukti apa pun, dan
	// gerbang tanpa bukti hanya dua pilihan buruk: selalu terbuka (tidak
	// melindungi) atau selalu tertutup (mematikan fitur).
	bookerVerification BookedForOtherVerificationReader
	// ridePricingRepo membaca konfigurasi harga ride, termasuk harga blok tunggu
	// (F5). Tanpa ini order tidak dapat menagih kontrak tunggu di muka, dan
	// auto-cancel pada akhirnya tidak punya uang untuk dibagi.
	ridePricingRepo domain.RidePricingRepository
	// rideAudioRepo menyimpan sesi rekaman audio, consent dua pihak, dan
	// ciphertext (F8). Fitur tetap di belakang flag OFF; repository ini tidak
	// membaca flag.
	rideAudioRepo domain.RideAudioRepository
	// rideAccessibility membaca kemampuan aksesibilitas kendaraan yang
	// disatakan pemiliknya di katalog (L14). Opsional saat wiring: tanpa ini
	// dispatch berjalan seperti sebelumnya, dan kebutuhan penumpang tetap
	// dicatat tetapi tidak dipakai menyaring — lihat komentar di setter.
	rideAccessibility RideVehicleAccessibilityReader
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
	// bookedPassengerNotifier memberi tahu penumpang bahwa ada trip atas namanya
	// (F6). Opsional saat wiring: tanpa ini order tetap jalan, tetapi penumpang
	// tidak diberi tahu — dan itu dicatat sebagai peringatan, bukan disembunyikan.
	bookedPassengerNotifier domain.RideBookedPassengerNotifier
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

// SetFoodMembershipRepository wires the food membership store.
func (s *orderServiceImpl) SetFoodMembershipRepository(mr domain.FoodMembershipRepository) {
	s.membershipRepo = mr
}

// SetBookedPassengerRepository injects the ride book-for-other store (F6).
//
// Tanpa repository ini, pesanan untuk orang lain ditolak alih-alih diterima lalu
// disimpan tanpa jejak: driver yang tiba tanpa nama penumpang adalah risiko yang
// fitur ini ada untuk mencegah.
func (s *orderServiceImpl) SetBookedPassengerRepository(r domain.RideBookedPassengerRepository) {
	s.bookedPassengerRepo = r
}

// SetRideBookedPassengerNotifier injects the passenger notice path (F6).
//
// Opsional: tanpa notifier, order tetap dibuat dan hal itu dicatat. Pendapat lain
// — menolak order karena notifikasi belum terpasang — akan mematikan fitur yang
// sudah benar hanya karena satu kanal belum siap.
func (s *orderServiceImpl) SetRideBookedPassengerNotifier(n domain.RideBookedPassengerNotifier) {
	s.bookedPassengerNotifier = n
}

// SetRidePricingRepository injects the ride pricing configuration reader (F5).
//
// Kontrak tunggu dibayar di muka, jadi harganya harus dibaca saat order dibuat.
// Tanpa pembaca ini, pilihan blok tunggu ditolak alih-alih diterima tanpa harga:
// menerimanya dengan nominal nol berarti driver dijanjikan dibayar untuk menunggu
// dari uang yang tidak pernah ditagih.
func (s *orderServiceImpl) SetRidePricingRepository(r domain.RidePricingRepository) {
	s.ridePricingRepo = r
}

// SetRideAudioRepository injects the ride audio recording store (F8).
//
// Tanpa penyimpanan ini fitur sengaja tetap mati: menerima consent atau audio
// tanpa tempat menyimpannya berarti pengguna memberi izin pada sesuatu yang
// tidak pernah terjadi.
func (s *orderServiceImpl) SetRideAudioRepository(r domain.RideAudioRepository) {
	s.rideAudioRepo = r
}

// BookedForOtherVerificationReader membaca bukti verifikasi telepon pemesan.
//
// Antarmuka sempit dan didefinisikan di sini (bukan di repository) supaya service
// tidak bergantung pada implementasi penyimpanan, dan supaya test dapat
// menyuntikkan bukti palsu tanpa database.
type BookedForOtherVerificationReader interface {
	BookerPhoneVerifiedAt(ctx context.Context, userID string) (time.Time, error)
}

// SetBookerVerificationReader memasang pembaca bukti verifikasi pemesan (F6).
//
// Tanpa pembaca ini gerbang pemesanan bagi orang lain sengaja tetap MATI: gerbang
// yang menyala tanpa sumber bukti akan menolak semua pemesanan, dan itu bukan
// perlindungan.
func (s *orderServiceImpl) SetBookerVerificationReader(r BookedForOtherVerificationReader) {
	s.bookerVerification = r
}

// SetAvailabilityRepository injects the operational capability and state
// source used by matching. Redis remains the fast proximity index; this
// repository is the authoritative eligibility check before an offer is sent.
func (s *orderServiceImpl) SetAvailabilityRepository(ar domain.AvailabilityRepository) {
	s.availabilityRepo = ar
}

// SetRideVehicleAccessibilityReader menyambungkan kemampuan aksesibilitas
// kendaraan ke jalur dispatch (L14).
//
// Opsional saat wiring, dan itu disengaja: tanpa reader ini dispatch berjalan
// seperti sebelumnya, bukan mati. Yang TIDAK boleh terjadi adalah menyaring
// berdasarkan daftar kosong palsu — karena itu kegagalan pembacaan di dalam
// filter diperlakukan gagal-tertutup, sedangkan reader yang memang tidak
// dipasang berarti fitur ini belum diaktifkan di lingkungan tersebut.
func (s *orderServiceImpl) SetRideVehicleAccessibilityReader(r RideVehicleAccessibilityReader) {
	s.rideAccessibility = r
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
