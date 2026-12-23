package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"log"
	"strings"
	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/domain/queue"
	"tembus/order-service/pkg/utils"
	"time"
)

// Auto-generated split of orderServiceImpl methods (god-file refactor).
func (s *orderServiceImpl) CreateOrder(ctx context.Context, userID string, req domain.CreateOrderRequest) (*domain.Order, error) {
	// ─────────────────────────────────────────────────────────────────────────
	// PATH A: 3PL Aggregator Order (LogisticsProvider != "")
	// Bypass Redis estimate — data comes directly from CreateOrderRequest.
	// ─────────────────────────────────────────────────────────────────────────
	// SECURITY FIX (2026): Prevent Price Manipulation via IDOR/Mass Assignment.
	// Clients calling this public endpoint cannot create 3PL orders directly.
	// 3PL orders MUST go through CreateInternalAggregatorOrder (e.g. from Payment Link flow)
	// where pricing is validated against the provider.
	if req.LogisticsProvider != "" {
		return nil, errors.New("logistics_provider is not allowed for on-demand orders. use payment link for 3PL.")
	}

	// TC-LOG-005: cegah order dengan kategori barang terlarang (gas, chemical,
	// weapon, flammable, explosive). Validasi case-insensitive.
	if err := validateItemCategory(req.Category, req.ItemDescription); err != nil {
		return nil, err
	}

	// ─────────────────────────────────────────────────────────────────────────
	// PATH B: On-Demand Order (original flow)
	// ─────────────────────────────────────────────────────────────────────────

	// 1. Get cached estimate from Redis
	estimate, err := s.redisRepo.GetEstimate(ctx, req.EstimateID)
	if err != nil {
		return nil, domain.ErrInvalidEstimate
	}
	if estimate.ExpiresAt.IsZero() || !estimate.ExpiresAt.After(time.Now()) {
		return nil, &domain.RequoteRequiredError{
			Reason:  "quote sudah kedaluwarsa",
			QuoteID: estimate.QuoteIDOrEstimateID(),
		}
	}
	if estimate.QuoteID != "" && estimate.QuoteID != req.EstimateID {
		return nil, &domain.RequoteRequiredError{
			Reason:  "quote_id tidak cocok dengan quote yang dipilih",
			QuoteID: estimate.QuoteID,
		}
	}
	if req.QuoteInputFingerprint != "" && req.QuoteInputFingerprint != estimate.InputFingerprint {
		return nil, &domain.RequoteRequiredError{
			Reason:       "input pricing berubah sejak quote dibuat",
			QuoteID:      estimate.QuoteIDOrEstimateID(),
			CurrentTotal: estimate.TotalPriceIDR,
		}
	}
	if req.QuoteSnapshotHash != "" && req.QuoteSnapshotHash != estimate.SnapshotHash {
		return nil, &domain.RequoteRequiredError{
			Reason:       "snapshot harga tidak lagi cocok",
			QuoteID:      estimate.QuoteIDOrEstimateID(),
			CurrentTotal: estimate.TotalPriceIDR,
		}
	}

	// A quote minted before the relay models were retired could still sit in
	// Redis. Validate the model the quote carries, not the incoming request body,
	// so a cached retired model cannot become an order even though Estimate now
	// refuses it.
	if err := domain.ValidateRequestedModels([]string{estimate.Model}); err != nil {
		return nil, err
	}
	if err := validateDynamicPricingQuote(ctx, s.redisRepo, s.pricingRepo, s.configRepo, estimate); err != nil {
		return nil, err
	}
	// The kill switch is scoped by the same key the feature flag uses, not by the
	// raw model. Ride arrives as `can_ride` from dispatch while its kill switch is
	// registered under `ride_hailing`; querying the raw model made an operator's
	// rollback switch silently miss exactly those orders. RH-032 AC3 depends on
	// this call actually stopping new ride orders.
	if gated, gateErr := s.flagReader.IsKillSwitchActive(ctx, "new_order_gate", domain.FeatureFlagKeyForModel(estimate.Model), req.MarketCode, req.PickupCity, ""); gateErr != nil {
		return nil, fmt.Errorf("service availability control unavailable: %w", gateErr)
	} else if gated {
		return nil, &domain.ModelUnavailableError{
			Model:     estimate.Model,
			MessageID: "MODEL_UNAVAILABLE",
			UserMsg:   "The selected delivery service is temporarily unavailable for new orders",
		}
	}

	if req.IsScheduled {
		scheduledEnabled, _ := s.flagReader.IsFeatureFlagEnabled(ctx, "scheduled_delivery", false)
		if !scheduledEnabled {
			return nil, fmt.Errorf("Feature Scheduled Delivery is disabled")
		}
	}

	// RH-008: the beta-zone gate. Staged rollout means rides are served in a known
	// area first, so an order whose pickup point falls outside that area is refused
	// with a reason the passenger can act on instead of being accepted and left
	// unassigned. Only ride orders are gated: parcel, food and every other vertical
	// keep working exactly as before, which is why the check sits behind the ride
	// category rather than at the top of the function.
	//
	// The gate is inert when no zones are configured, so a market that has not
	// started its rollout is unaffected.
	if domain.CanonicalServiceCategoryForModel(estimate.Model) == string(domain.CanonicalRideHailing) {
		if err := s.enforceRideBetaZone(ctx, req); err != nil {
			return nil, err
		}
	}

	// 2. Double check Feature Flag for the selected model
	flag, err := s.flagReader.GetFlag(ctx, domain.FeatureFlagKeyForModel(estimate.Model))
	if err != nil || flag == nil || !flag.IsEnabled {
		// GLOB-2026-005: analytics events use the governed RabbitMQ envelope.
		// The raw user id is converted to a pseudonymous actor only when the
		// deployment provides EVENT_ACTOR_PSEUDONYM_KEY; otherwise this remains a
		// system event rather than leaking the identifier.
		if s.canonicalPublisher != nil {
			event := domain.NewCanonicalEvent("model.unavailable.shown", estimate.Model, userID, map[string]interface{}{
				"model":             estimate.Model,
				"route_distance_km": estimate.DistanceKM,
			})
			if err := s.canonicalPublisher.PublishCanonical(ctx, event); err != nil {
				log.Printf("canonical analytics event publish failed: %v", err)
			}
		}

		return nil, &domain.ModelUnavailableError{
			Model:     estimate.Model,
			MessageID: "MODEL_UNAVAILABLE",
			UserMsg:   "The selected delivery model is no longer available",
		}
	}

	// 3. Generate Order Number (TMBS + 6 Alphanumeric)
	orderNum := fmt.Sprintf("TMBS%s", strings.ToUpper(uuid.New().String()[:6]))
	handoverToken := uuid.New().String()

	// 4. Generate QR Code Data URI
	qrURL, err := utils.GenerateQRCodeDataURI(handoverToken, 256)
	if err != nil {
		return nil, fmt.Errorf("failed to generate qr code: %w", err)
	}

	// 5. Check if Payment Gateway is required
	requirePaymentFlag, err := s.flagReader.GetFlag(ctx, "require_payment_gateway")
	requirePayment := true
	if err == nil && requirePaymentFlag != nil {
		requirePayment = requirePaymentFlag.IsEnabled
	}

	initialStatus := domain.StatusPendingPayment
	if !requirePayment {
		initialStatus = domain.StatusPendingAssignment
	}

	// 5.d F5: kontrak tunggu dibeli penumpang di muka.
	//
	// Dihitung di sini, sebelum order dibangun dan sebelum pajak dihitung, karena
	// tagihan dan pajaknya harus melihat angka yang sama. Kalau nominal ditambahkan
	// setelah pajak, penumpang membayar PPN atas angka yang lebih kecil daripada
	// yang ia bayar.
	//
	// Harga TIDAK diambil dari klien. Klien hanya mengirim blok mana yang dipilih;
	// nominalnya dibaca dari konfigurasi ber-versi yang berlaku sekarang, sehingga
	// klien yang mengirim angka sendiri tidak dapat menetapkan harganya.
	var waitingContract domain.RideWaitingContract
	// Versi policy disimpan sebagai ANGKA pada order (kolom waiting_policy_version
	// bertipe bigint) karena itu yang dipakai untuk menelusuri aturan yang berlaku
	// saat pembelian. Label string pada kontrak ("ride-pricing-vN") tetap dipakai
	// di breakdown refund, tempat teks lebih berguna daripada angka.
	var waitingPolicyVersion int64
	// totalWithWaitingIDR adalah tagihan yang akan dibayar penumpang. Nominal blok
	// tunggu TIDAK ditulis ke estimate: estimate milik pemanggil, dan memutasinya
	// membuat tagihan yang sama terlihat berbeda bagi siapa pun yang membacanya
	// setelah fungsi ini selesai.
	totalWithWaitingIDR := estimate.TotalPriceIDR
	// L14 / Pasal 6 huruf g: kebutuhan khusus penumpang hanya berlaku untuk ride,
	// dan hanya boleh berisi kode yang dikenal. Menolak kode tak dikenal di sini
	// mencegah penumpang meminta sesuatu yang tidak bisa dicocokkan kendaraan mana
	// pun lalu menunggu tanpa batas.
	var rideAccessibilityNeeds []string
	if len(req.RideAccessibilityNeeds) > 0 {
		if domain.ResolveCanonicalServiceCategory(estimate.ServiceCategory, estimate.Model) != domain.CanonicalRideHailing {
			return nil, fmt.Errorf("%w: kebutuhan aksesibilitas hanya berlaku untuk ride", domain.ErrRideWaitingContractInvalidInput)
		}
		normalizedNeeds, needsErr := domain.NormalizeRideAccessibilityFeatures(req.RideAccessibilityNeeds)
		if needsErr != nil {
			return nil, needsErr
		}
		rideAccessibilityNeeds = normalizedNeeds
	}

	if req.WaitingBlockMinutes > 0 {
		if domain.ResolveCanonicalServiceCategory(estimate.ServiceCategory, estimate.Model) != domain.CanonicalRideHailing {
			return nil, fmt.Errorf("%w: kontrak tunggu hanya berlaku untuk ride", domain.ErrRideWaitingContractInvalidInput)
		}
		if s.ridePricingRepo == nil {
			// Menolak lebih jujur daripada menerima lalu menagih nol: driver
			// dijanjikan dibayar untuk menunggu dari uang yang tidak pernah ditagih.
			return nil, fmt.Errorf("%w: konfigurasi harga ride belum tersedia", domain.ErrRideWaitingContractInvalidInput)
		}
		policy, policyErr := s.ridePricingRepo.CurrentPolicy(ctx)
		if policyErr != nil {
			return nil, fmt.Errorf("baca konfigurasi kontrak tunggu: %w", policyErr)
		}
		if policy == nil {
			return nil, fmt.Errorf("%w: konfigurasi harga ride belum ada", domain.ErrRideWaitingContractInvalidInput)
		}
		contractPolicy := policy.RideWaitingContractPolicy()
		waitingContract, err = domain.PurchaseRideWaitingContract(
			domain.RideWaitingContractBlock(req.WaitingBlockMinutes), contractPolicy)
		if err != nil {
			return nil, err
		}
		waitingPolicyVersion = policy.Version
		// Nominal masuk ke tagihan yang dibayar penumpang sekarang juga, karena
		// kontrak dibeli di muka.
		totalWithWaitingIDR = estimate.TotalPriceIDR + waitingContract.PrepaidIDR
	}

	// 6. Create Order object
	order := &domain.Order{
		ID:                       uuid.New().String(),
		OrderNumber:              orderNum,
		CustomerID:               userID,
		Model:                    estimate.Model,
		ServiceCategory:          domain.ResolveCanonicalServiceCategory(estimate.ServiceCategory, estimate.Model),
		Status:                   initialStatus,
		PickupAddress:            estimate.PickupAddress,
		PickupLat:                estimate.PickupLat,
		PickupLng:                estimate.PickupLng,
		DropoffAddress:           estimate.DropoffAddress,
		DropoffLat:               estimate.DropoffLat,
		DropoffLng:               estimate.DropoffLng,
		Length:                   estimate.Length,
		Width:                    estimate.Width,
		Height:                   estimate.Height,
		Weight:                   estimate.Weight,
		ItemDescription:          req.ItemDescription,
		ItemCategory:             req.Category,
		ItemImageURL:             req.ItemImageURL,
		DistanceKM:               estimate.DistanceKM,
		IncludedDistanceKM:       estimate.IncludedDistanceKM,
		Currency:                 estimate.Currency,
		CurrencyMinorUnit:        estimate.CurrencyMinorUnit,
		BasePriceMinor:           estimate.BasePriceIDR,
		DistanceFeeMinor:         estimate.DistanceFeeIDR,
		VolumetricSurchargeMinor: estimate.VolumetricSurchargeIDR,
		DynamicPriceMinor:        estimate.DynamicPriceIDR,
		DiscountMinor:            estimate.DiscountIDR,
		PlatformFeeMinor:         estimate.PlatformFeeIDR,
		TotalPriceMinor:          totalWithWaitingIDR,
		DistanceFeeIDR:           estimate.DistanceFeeIDR,
		BasePriceIDR:             estimate.BasePriceIDR,
		VolumetricWeightKG:       estimate.VolumetricWeightKG,
		VolumetricSurchargeIDR:   estimate.VolumetricSurchargeIDR,
		DynamicPriceIDR:          estimate.DynamicPriceIDR,
		SurgeFeeIDR:              estimate.SurgeFeeIDR,
		DiscountIDR:              estimate.DiscountIDR,
		PromoCode:                estimate.PromoCode,
		PromoSponsor:             estimate.PromoSponsor,
		SurgeMultiplier:          estimate.SurgeMultiplier,
		WeatherMultiplier:        estimate.WeatherMultiplier,
		TrafficMultiplier:        estimate.TrafficMultiplier,
		TotalPriceIDR:            totalWithWaitingIDR,
		PlatformFeeIDR:           estimate.PlatformFeeIDR,
		PlatformFeePct:           estimate.PlatformFeePct,
		PromoSubsidyIDR:          estimate.PromoSubsidyIDR,
		ReceiverName:             req.ReceiverName,
		ReceiverPhone:            req.ReceiverPhone,
		HandoverToken:            handoverToken,
		QRCodeURL:                qrURL,
		CreatedAt:                time.Now(),
		UpdatedAt:                time.Now(),
		QuoteID:                  req.EstimateID,
		CorrelationID:            uuid.New().String(),
		// F5: kontrak tunggu yang sudah dibayar di muka ikut tersimpan. Kalau
		// nominal hanya masuk ke tagihan tetapi tidak tercatat di order, struk dan
		// sapuan auto-cancel tidak punya sumber untuk membagi uangnya.
		WaitingBlockMinutes:  waitingContract.BlockMinutes,
		WaitingPrepaidIDR:    waitingContract.PrepaidIDR,
		WaitingPolicyVersion: waitingPolicyVersion,
		// Kebutuhan khusus ikut tersimpan agar kendaraan bisa dicocokkan dan
		// pengemudi tahu sebelum menerima order.
		RideAccessibilityNeeds: rideAccessibilityNeeds,
	}
	if snapBytes, errSnap := json.Marshal(estimate); errSnap == nil {
		order.PricingSnapshot = string(snapBytes)
	}

	// 5.b Calculate Tax Snapshot for On-Demand (isAggregator = false)
	// Pajak dihitung dari total yang benar-benar dibayar penumpang, termasuk blok
	// tunggu. Memakai angka sebelum kontrak berarti PPN dihitung dari nominal yang
	// lebih kecil daripada yang penumpang bayar.
	taxSnapshot, err := s.taxSvc.CalculateOrderTax(ctx, totalWithWaitingIDR, estimate.PlatformFeeIDR, false)
	if err == nil {
		order.TaxRuleCode = taxSnapshot.TaxRuleCode
		order.PPNRateEffectivePct = taxSnapshot.PPNRateEffectivePct
		order.PPNRateStatutoryPct = taxSnapshot.PPNRateStatutoryPct
		order.DPPIDR = taxSnapshot.DPPIDR
		order.PPNIDR = taxSnapshot.PPNIDR
		order.DPPMinor = taxSnapshot.DPPMinor
		order.PPNMinor = taxSnapshot.PPNMinor
		order.TaxRuleVersion = taxSnapshot.TaxRuleVersion
		order.TaxJurisdiction = taxSnapshot.TaxJurisdiction
		order.TaxInvoiceRequired = taxSnapshot.TaxInvoiceRequired
		order.TaxInvoiceStatus = taxSnapshot.TaxInvoiceStatus
	}

	// 5.c FB-078: apply voucher diskon (kalau ada) — zero-trust server-side.
	// Tidak bisa digabung dengan promo lain (estimate.DiscountIDR != 0).
	var voucherUsage *domain.VoucherValidationResult
	if req.VoucherCode != "" && s.voucherSvc != nil {
		if order.DiscountIDR > 0 {
			return nil, fmt.Errorf("voucher tidak bisa digabung dengan promo lain")
		}
		baseIDR := order.DynamicPriceIDR + order.DistanceFeeIDR
		// Validate dulu (tanpa catat usage) — usage dicatat SETELAH order tersimpan.
		vres, verr := s.voucherSvc.Validate(ctx, req.VoucherCode, userID, baseIDR, order.Model)
		if verr != nil {
			return nil, fmt.Errorf("voucher: %w", verr)
		}
		if !vres.Valid {
			return nil, fmt.Errorf("voucher tidak valid: %s", vres.Error)
		}
		discount := vres.DiscountIDR
		if discount > order.TotalPriceIDR {
			discount = order.TotalPriceIDR
		}
		order.DiscountIDR += discount
		order.PromoCode = req.VoucherCode
		order.TotalPriceIDR -= discount
		voucherUsage = vres
	}

	// 5.d F6: pesanan ride untuk orang lain.
	//
	// Divalidasi SEBELUM order disimpan. Kalau data penumpang ditolak setelah
	// order tersimpan, yang tersisa adalah order yatim yang tetap ditagihkan
	// padahal tidak ada yang bisa dijemput driver dengan namanya.
	//
	// Hanya ride yang punya konsep ini. Parcel dan food sudah punya receiver
	// sendiri, dan memaksakan aturan penumpang ke sana akan mengubah perilaku
	// yang tidak diminta.
	var (
		ridePassengerDetails domain.RidePassengerDetails
		bookedForOther       bool
	)
	if domain.CanonicalServiceCategoryForModel(estimate.Model) == string(domain.CanonicalRideHailing) {
		ridePassengerDetails, bookedForOther, err = s.resolveRidePassenger(ctx, userID, req)
		if err != nil {
			return nil, err
		}
	}

	// GLOB-2026-007: evaluate the central risk checkpoint after all
	// server-side quote/voucher validation and before order persistence.
	riskDecision, riskErr := s.evaluateRiskCheckpoint(ctx, domain.RiskOperationOrderCreate, order, userID, "order-create:"+order.ID, nil)
	if err := riskCheckpointError(riskDecision, riskErr); err != nil {
		return nil, err
	}

	// 6. Save to DB
	if err := s.orderRepo.Create(ctx, order); err != nil {
		return nil, fmt.Errorf("failed to save order: %w", err)
	}

	// 6.a2 F6: simpan data penumpang setelah order ada, karena tabel penumpang
	// mereferensikan order_id. Kegagalan di sini membatalkan order: perjalanan
	// tanpa nama penumpang adalah risiko yang fitur ini ada untuk mencegah.
	// Order dibatalkan lewat status, bukan dihapus, supaya jejaknya tetap ada
	// untuk rekonsiliasi.
	if bookedForOther {
		if err := s.persistRidePassenger(ctx, userID, order.ID, ridePassengerDetails); err != nil {
			if cancelErr := s.cancelRideOrderForPassengerFailure(ctx, order.ID); cancelErr != nil {
				log.Printf("F6: gagal membatalkan order %s setelah data penumpang gagal disimpan: %v", order.ID, cancelErr)
			}
			return nil, fmt.Errorf("%w: %v", domain.ErrRideBookForOtherInvalidInput, err)
		}
	}

	// 6.a RH-015: passenger insurance for ride orders, after the order exists.
	s.ensureRidePassengerInsurance(ctx, estimate.Model, order.ID)

	// 6.b Catat pemakaian voucher SETELAH order sukses dibuat — kalau order
	// gagal, voucher tidak hangus (single-use tetap valid utk retry).
	if voucherUsage != nil {
		if oid, errO := uuid.Parse(order.ID); errO == nil {
			if uid, errU := uuid.Parse(order.CustomerID); errU == nil {
				_ = s.voucherSvc.RecordUsage(ctx, voucherUsage.VoucherID, oid, uid, voucherUsage.DiscountIDR)
			}
		}
	}

	// 7. Publish and Persist creation event
	event := domain.OrderEvent{
		OrderID:   order.ID,
		UserID:    order.CustomerID,
		Status:    order.Status,
		Message:   "Order created, awaiting payment",
		CreatedAt: time.Now(),
	}
	saveOrderEvent(ctx, s.eventRepo, event)
	publishOrderEventBus(ctx, s.eventBus, "order.updates", event)

	// 8. Push to persistent task queue
	if s.taskQueue != nil {
		_ = s.taskQueue.Push(ctx, queue.Task{
			Type: "order.created",
			Payload: map[string]interface{}{
				"order_id": order.ID,
				"user_id":  order.CustomerID,
			},
		})
	}

	if !requirePayment {
		if err := s.StartMatching(ctx, order.ID); err != nil {
			log.Printf("Failed to start matching for order %s: %v", order.ID, err)
		} else {
			order.Status = domain.StatusSearching
		}
	}

	return order, nil
}

// enforceRideBetaZone refuses a ride order whose pickup point falls outside the
// configured beta area (RH-008).
//
// The zone list lives in system_configs rather than in code so an operator can
// open a market without a deploy, and an unset value leaves the gate inert — a
// market that has not started its rollout must not refuse anyone.
//
// A malformed zone spec is treated as a hard error instead of "no zones": the
// operator meant to restrict the area, and silently serving the whole city
// because a comma was misplaced is the failure this gate exists to prevent.
func (s *orderServiceImpl) enforceRideBetaZone(ctx context.Context, req domain.CreateOrderRequest) error {
	if s.configRepo == nil {
		return nil
	}
	spec := s.configRepo.GetStringConfig(ctx, domain.RideBetaZoneConfigKey, "")
	gate, err := domain.ParseRideBetaZoneGate(spec)
	if err != nil {
		return fmt.Errorf("ride beta zone configuration is invalid: %w", err)
	}
	if !gate.Enabled() {
		return nil
	}

	decision := gate.Evaluate(req.PickupLat, req.PickupLng)
	if decision.Allowed {
		return nil
	}
	return &domain.RideBetaZoneError{
		Reason:  decision.Reason,
		Message: decision.Message,
	}
}

// ensureRidePassengerInsurance creates the passenger insurance row for a ride
// order (RH-015).
//
// The declared value comes from configuration and defaults to zero, which means
// "product not decided yet": legal has not fixed the premium, the coverage or
// the insurer, so an unset config must not silently insure anyone.
//
// A failure here never fails the order. The ride is the paid product; dropping
// it because the insurance table was unreachable would be worse than an
// uninsured trip the operator can reconcile from the log.
func (s *orderServiceImpl) ensureRidePassengerInsurance(ctx context.Context, model, orderID string) {
	if s.insuranceSvc == nil || s.configRepo == nil {
		return
	}
	if domain.CanonicalServiceCategoryForModel(model) != string(domain.CanonicalRideHailing) {
		return
	}
	declaredValue := s.configRepo.GetIntConfig(ctx, domain.RidePassengerInsuranceDeclaredValueConfigKey, 0)
	if declaredValue <= 0 {
		return
	}
	oid, err := uuid.Parse(orderID)
	if err != nil {
		log.Printf("ride insurance skipped for order %s: %v", orderID, err)
		return
	}
	if _, err := s.insuranceSvc.CreateOrderInsurance(ctx, oid, declaredValue); err != nil {
		log.Printf("ride insurance failed for order %s: %v", orderID, err)
	}
}
