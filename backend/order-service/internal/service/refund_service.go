package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

type refundService struct {
	refundRepo    domain.RefundRepository
	orderRepo     domain.OrderRepository
	paymentRepo   domain.PaymentRepository
	gateway       domain.RefundGateway
	redisRepo     domain.RedisRepository
	ledgerRepo    domain.FinanceLedgerRepository
	foodRepo      domain.FoodRepository                    // FB-080: snapshot food_order_items utk partial refund
	cancelFeeRepo domain.MerchantCancellationFeeRepository // FB-082: piutang fee merchant
}

func NewRefundService(
	refundRepo domain.RefundRepository,
	orderRepo domain.OrderRepository,
	paymentRepo domain.PaymentRepository,
	gateway domain.RefundGateway,
	redisRepo domain.RedisRepository,
	ledgerRepo domain.FinanceLedgerRepository,
	foodRepo domain.FoodRepository,
	cancelFeeRepo domain.MerchantCancellationFeeRepository,
) domain.RefundService {
	return &refundService{
		refundRepo:    refundRepo,
		orderRepo:     orderRepo,
		paymentRepo:   paymentRepo,
		gateway:       gateway,
		redisRepo:     redisRepo,
		ledgerRepo:    ledgerRepo,
		foodRepo:      foodRepo,
		cancelFeeRepo: cancelFeeRepo,
	}
}

func (s *refundService) CalculateAndTriggerRefund(ctx context.Context, orderID uuid.UUID, cancelReason string, opts domain.RefundOptions) (*domain.RefundRecord, error) {
	// CEL-NEW #4: Prevent TOCTOU / Double Refund Admin Click via Distributed Lock
	lockKey := fmt.Sprintf("refund_lock:%s", orderID.String())
	acquired, err := s.redisRepo.AcquireLock(ctx, lockKey, 30*time.Second)
	if err != nil {
		return nil, fmt.Errorf("failed to acquire refund lock: %w", err)
	}
	if !acquired {
		return nil, fmt.Errorf("refund process is already running for order %s", orderID.String())
	}
	defer func() {
		releaseLockLogged(ctx, s.redisRepo, lockKey)
	}()

	// Get order details
	order, err := s.orderRepo.GetByID(ctx, orderID.String())
	if err != nil {
		return nil, fmt.Errorf("failed to get order: %w", err)
	}

	// Status asal: prefer dari opts (cancel flow), fallback ke status DB
	// kalau bukan cancelled (manual admin trigger).
	statusAtCancel := opts.OriginalStatus
	if statusAtCancel == "" || statusAtCancel == domain.StatusCancelled {
		statusAtCancel = order.Status
	}
	courierAssigned := order.CourierID != nil && *order.CourierID != ""

	// ECON-2026-007: one versioned decision is the source of truth for
	// eligibility, state/time proxy, and operational cost incurred.
	decision := cancellationDecision(order, statusAtCancel, courierAssigned)
	refundRatio := decision.RefundRatio
	withholdServiceFee := decision.WithholdServiceFee

	if refundRatio == 0.0 {
		log.Printf("No refund applicable for order %s at status %s", orderID, statusAtCancel)
		return nil, nil // No refund
	}

	// Get Payment
	payment, err := s.paymentRepo.GetByOrderID(ctx, orderID.String())
	if err != nil {
		return nil, fmt.Errorf("failed to get payment: %w", err)
	}
	if payment.Status != domain.PaymentStatusPaid {
		log.Printf("Payment for order %s is not paid (%s), no refund needed", orderID, payment.Status)
		return nil, nil // Payment not settled, maybe just cancel the payment instead
	}
	order.ApplyMoneyContract()
	payment.ApplyMoneyContract()
	legacyAmount := func(amount int64) int64 {
		if payment.Currency == "IDR" {
			return amount
		}
		return 0
	}
	refundNumerator := decision.RefundRatioNumerator
	refundDenominator := decision.RefundRatioDenominator
	if refundDenominator == 0 {
		return nil, fmt.Errorf("cancellation policy has no exact refund ratio")
	}

	// C1-AUDIT-FIX: idempotensi refund — kalau refund aktif (pending/processed)
	// sudah ada untuk order ini, jangan buat duplikat. (Jaring pengaman DB:
	// partial unique index idx_refunds_single_active_per_order.)
	existing, errExists := s.refundRepo.GetRefundsByOrder(ctx, orderID)
	if errExists != nil {
		return nil, fmt.Errorf("failed to check existing refunds: %w", errExists)
	}
	for _, r := range existing {
		// UAT-AN-070 fix: failed ikut diblokir — refund yang gagal ke gateway
		// TIDAK boleh bikin record baru (risiko double payout saat retry).
		// Retry harus lewat record yang sama (worker update failed→pending),
		// bukan create baru. Jaring DB: partial unique index diperluas.
		if r.Status == domain.RefundStatusPending || r.Status == domain.RefundStatusProcessed || r.Status == domain.RefundStatusFailed {
			log.Printf("Refund already exists for order %s (status %s) — skip duplicate", orderID, r.Status)
			return &r, nil
		}
	}

	refundAmountMinor, err := domain.ScaleAmount(payment.AmountMinor, refundNumerator, refundDenominator)
	if err != nil {
		return nil, fmt.Errorf("calculate refund amount: %w", err)
	}
	platformFeeReversalMinor, err := domain.ScaleAmount(order.PlatformFeeMinor, refundNumerator, refundDenominator)
	if err != nil {
		return nil, fmt.Errorf("calculate platform fee reversal: %w", err)
	}
	if withholdServiceFee {
		// FB-079: biaya layanan (platform fee) ditahan sebagai cancellation fee,
		// sisanya (makanan + ongkir) direfund ke customer.
		refundAmountMinor -= order.PlatformFeeMinor
		platformFeeReversalMinor = 0
	}
	if refundAmountMinor < 0 {
		refundAmountMinor = 0
	}
	if opts.ChargeCancellationFeeTo == "merchant" {
		// FB-082: kesalahan merchant (reject/timeout) — customer refund 100%,
		// fee TIDAK direversal (platform tidak rugi): menjadi piutang merchant
		// yang dipotong dari settlement berikutnya.
		refundAmountMinor = payment.AmountMinor
		platformFeeReversalMinor = 0
	}
	if refundAmountMinor <= 0 {
		return nil, nil
	}
	// Ratio aktual dihitung ulang agar RefundPercentage / TaxReversal konsisten
	// dengan jumlah yang benar-benar direfund (fee case ≠ ratio 100%).
	refundPercentage64, err := domain.ScaleAmount(100, refundAmountMinor, payment.AmountMinor)
	if err != nil {
		return nil, fmt.Errorf("calculate refund percentage: %w", err)
	}
	taxReversalMinor, err := domain.ScaleAmount(order.PPNMinor, refundAmountMinor, payment.AmountMinor)
	if err != nil {
		return nil, fmt.Errorf("calculate tax reversal: %w", err)
	}
	cancellationFeeMinor := payment.AmountMinor - refundAmountMinor
	if cancellationFeeMinor < 0 {
		cancellationFeeMinor = 0
	}
	refundAmount := int(legacyAmount(refundAmountMinor))
	platformFeeReversal := legacyAmount(platformFeeReversalMinor)
	taxReversal := legacyAmount(taxReversalMinor)
	cancellationFeeIDR := legacyAmount(cancellationFeeMinor)
	refundPercentage := int(refundPercentage64)
	feeBreakdown, _ := json.Marshal(map[string]any{
		"currency":             payment.Currency,
		"payment_amount_minor": payment.AmountMinor,
		"refund_amount_minor":  refundAmountMinor,
		"service_fee_minor":    cancellationFeeMinor,
		"fee_reason":           decision.FeeReason,
		"original_status":      statusAtCancel,
		"courier_assigned":     courierAssigned,
		"market":               cancellationMarket(order.PricingSnapshot),
	})

	now := time.Now()
	refundID := uuid.New()

	// FB-082: kesalahan merchant → catat piutang cancellation fee (dipotong
	// dari settlement merchant berikutnya). Idempotent via UNIQUE(order_id).
	if opts.ChargeCancellationFeeTo == "merchant" && payment.Currency == "IDR" && s.cancelFeeRepo != nil && order.MerchantID != nil && order.PlatformFeeMinor > 0 {
		fee := &domain.MerchantCancellationFee{
			ID:         uuid.New(),
			MerchantID: *order.MerchantID,
			OrderID:    order.ID,
			AmountIDR:  order.PlatformFeeMinor,
			Reason:     cancelReason,
			Status:     domain.CancellationFeePending,
			CreatedAt:  now,
		}
		if feeErr := s.cancelFeeRepo.Create(ctx, fee); feeErr != nil {
			log.Printf("Warning: gagal catat merchant cancellation fee utk order %s: %v", orderID, feeErr)
		}
	}

	var journalIDPtr *uuid.UUID
	if s.ledgerRepo != nil {
		retainedAmount := payment.AmountMinor - refundAmountMinor
		entries := []domain.LedgerEntry{
			{ID: uuid.New(), AccountName: "escrow_holding", Currency: payment.Currency, CurrencyMinorUnit: payment.CurrencyMinorUnit, DebitMinor: payment.AmountMinor, DebitIDR: legacyAmount(payment.AmountMinor), CreatedAt: now},
			{ID: uuid.New(), AccountName: "customer_refund_payable", Currency: payment.Currency, CurrencyMinorUnit: payment.CurrencyMinorUnit, CreditMinor: refundAmountMinor, CreditIDR: legacyAmount(refundAmountMinor), CreatedAt: now},
		}
		if retainedAmount > 0 {
			entries = append(entries, domain.LedgerEntry{
				ID:                uuid.New(),
				AccountName:       "cancellation_fee_revenue",
				DebitIDR:          0,
				Currency:          payment.Currency,
				CurrencyMinorUnit: payment.CurrencyMinorUnit,
				CreditMinor:       retainedAmount,
				CreditIDR:         legacyAmount(retainedAmount),
				CreatedAt:         now,
			})
		}
		if opts.ChargeCancellationFeeTo == "merchant" {
			// Double-entry seimbang: piutang dari merchant (debit) = fee,
			// pendapatan platform (credit) = fee. Balance tetap terjaga.
			entries = append(entries,
				domain.LedgerEntry{ID: uuid.New(), AccountName: "merchant_cancellation_fee_receivable", Currency: payment.Currency, CurrencyMinorUnit: payment.CurrencyMinorUnit, DebitMinor: order.PlatformFeeMinor, DebitIDR: legacyAmount(order.PlatformFeeMinor), CreatedAt: now},
				domain.LedgerEntry{ID: uuid.New(), AccountName: "platform_fee_revenue", Currency: payment.Currency, CurrencyMinorUnit: payment.CurrencyMinorUnit, CreditMinor: order.PlatformFeeMinor, CreditIDR: legacyAmount(order.PlatformFeeMinor), CreatedAt: now},
			)
		}

		journal := &domain.LedgerJournal{
			ID:             uuid.New(),
			JournalType:    "order_refund",
			ReferenceType:  "order",
			ReferenceID:    orderID.String(),
			IdempotencyKey: fmt.Sprintf("REFUND-JRN-%s", refundID.String()),
			Reason:         cancelReason,
			Metadata: map[string]any{
				"refund_id":                   refundID.String(),
				"refund_percentage":           refundPercentage,
				"tax_reversal_idr":            taxReversal,
				"fee_reversal_idr":            platformFeeReversal,
				"charge_cancellation_fee_to":  opts.ChargeCancellationFeeTo,
				"cancellation_policy_version": decision.PolicyVersion,
				"cancellation_fee_idr":        cancellationFeeIDR,
				"cancellation_fee_breakdown":  json.RawMessage(feeBreakdown),
				"currency":                    payment.Currency,
				"refund_amount_minor":         refundAmountMinor,
			},
			CreatedBy:         "system",
			ActorRole:         "system",
			Currency:          payment.Currency,
			CurrencyMinorUnit: payment.CurrencyMinorUnit,
			CreatedAt:         now,
		}

		jid, errLedger := s.ledgerRepo.CreateJournalReturningID(ctx, journal, entries)
		if errLedger != nil {
			log.Printf("Warning: failed to record ledger journal for refund %s: %v", refundID, errLedger)
		} else if jid != uuid.Nil {
			journalIDPtr = &jid
		}
	}

	record := &domain.RefundRecord{
		ID:                        refundID,
		OrderID:                   orderID,
		UserID:                    &order.CustomerID,
		PaymentID:                 &payment.ID,
		Currency:                  payment.Currency,
		CurrencyMinorUnit:         payment.CurrencyMinorUnit,
		AmountMinor:               refundAmountMinor,
		AmountIDR:                 refundAmount,
		Reason:                    cancelReason,
		Status:                    domain.RefundStatusPending,
		RefundPercentage:          refundPercentage,
		TaxReversalIDR:            taxReversal,
		TaxReversalMinor:          taxReversalMinor,
		PlatformFeeReversalIDR:    platformFeeReversal,
		PlatformFeeReversalMinor:  platformFeeReversalMinor,
		CancellationPolicyVersion: decision.PolicyVersion,
		CancellationFeeIDR:        cancellationFeeIDR,
		CancellationFeeMinor:      cancellationFeeMinor,
		CancellationFeeBreakdown:  feeBreakdown,
		TaxRuleVersion:            order.TaxRuleVersion,
		TaxJurisdiction:           order.TaxJurisdiction,
		LedgerJournalID:           journalIDPtr,
		CreatedAt:                 now,
		UpdatedAt:                 now,
	}

	err = s.refundRepo.CreateRefund(ctx, record)
	if err != nil {
		return nil, fmt.Errorf("failed to create refund record: %w", err)
	}

	// Proses segera. Kegagalannya TIDAK boleh ditelan.
	//
	// Refund sudah tercatat pada titik ini, dan catatan itu tidak dibatalkan bila
	// pemrosesan gagal: menghapusnya justru menghilangkan bukti uang yang sudah
	// dijanjikan ke penumpang. Yang tidak boleh terjadi adalah gagal diam-diam —
	// refund yang tetap 'pending' tanpa ada yang tahu harus diproses ulang.
	if processErr := s.ProcessPendingRefunds(ctx); processErr != nil {
		slog.Error("refund_processing_failed_after_create",
			"refund_id", record.ID.String(),
			"order_id", record.OrderID.String(),
			"error", processErr)
	}
	return record, nil
}

func (s *refundService) ProcessPendingRefunds(ctx context.Context) error {
	// Klaim baris lebih dulu. Tanpa klaim, dua pemanggil melihat himpunan pending
	// yang sama dan keduanya memindahkan uang untuk refund yang sama.
	claimed, err := s.refundRepo.ClaimPendingRefunds(ctx, 50)
	if err != nil {
		return fmt.Errorf("failed to claim pending refunds: %w", err)
	}

	var processErr error
	for _, r := range claimed {
		// Get payment to find the gateway ref to refund if available
		payment, err := s.paymentRepo.GetByOrderID(ctx, r.OrderID.String())
		if err != nil {
			log.Printf("Skipping refund %s, payment not found: %v", r.ID, err)
			// Belum ada uang berpindah: kembalikan ke pending agar dicoba lagi,
			// bukan tertahan selamanya dalam status processing.
			s.requeueRefund(ctx, r.ID, "payment not found")
			continue
		}
		paymentRef := ""
		if payment.ProviderReference != nil {
			paymentRef = *payment.ProviderReference
		}
		amountMinor := r.AmountMinor
		if amountMinor == 0 {
			amountMinor = int64(r.AmountIDR)
		}
		currency := r.Currency
		if currency == "" {
			currency = payment.Currency
		}
		money, moneyErr := domain.NewMoney(currency, amountMinor)
		if moneyErr != nil {
			log.Printf("Skipping refund %s, invalid money context: %v", r.ID, moneyErr)
			s.requeueRefund(ctx, r.ID, "invalid money context")
			continue
		}

		// Reference ke provider memakai REFUND ID, bukan order ID.
		//
		// Inilah yang membuat idempotensi bermakna: satu order bisa punya beberapa
		// refund (mis. sebagian item, lalu sisanya). Memakai order ID membuat
		// provider menganggap refund kedua sebagai replay refund pertama, sehingga
		// uangnya tidak pernah berpindah. Sebaliknya, mengulang refund yang SAMA
		// tetap memakai reference yang sama dan tetap dikreditkan sekali.
		refundRef := r.ID.String()

		var ref string
		var gatewayErr error
		if moneyGateway, ok := s.gateway.(domain.MoneyRefundGateway); ok {
			ref, gatewayErr = moneyGateway.ProcessRefundMoney(ctx, refundRef, paymentRef, money, r.Reason)
		} else if money.Currency == "IDR" {
			ref, gatewayErr = s.gateway.ProcessRefund(ctx, refundRef, paymentRef, int(money.AmountMinor), r.Reason)
		} else {
			gatewayErr = fmt.Errorf("refund provider is not currency-aware for %s", money.Currency)
		}

		status := domain.RefundStatusProcessed
		var errReason *string
		if gatewayErr != nil {
			status = domain.RefundStatusFailed
			reason := gatewayErr.Error()
			errReason = &reason
			log.Printf("Failed to process refund %s: %v", r.ID, gatewayErr)
		}

		// Kegagalan mencatat status TIDAK boleh ditelan.
		//
		// Pada titik ini uang mungkin sudah berpindah. Kalau status gagal dicatat,
		// refund tetap 'processing' dan tidak akan pernah diproses lagi — uang
		// penumpang hilang tanpa jejak. Karena itu kegagalan dicatat dengan
		// konteks lengkap dan diteruskan ke pemanggil agar bisa dicoba ulang.
		if updateErr := s.refundRepo.UpdateRefundStatus(ctx, r.ID, status, &ref, errReason); updateErr != nil {
			slog.Error("refund_status_update_failed",
				"refund_id", r.ID.String(),
				"order_id", r.OrderID.String(),
				"intended_status", string(status),
				"gateway_ref", ref,
				"money_moved", gatewayErr == nil,
				"error", updateErr)
			if processErr == nil {
				processErr = fmt.Errorf("refund %s diproses tetapi status gagal dicatat: %w", r.ID, updateErr)
			}
			continue
		}
	}

	return processErr
}

// requeueRefund mengembalikan refund ke pending ketika gagal SEBELUM uang
// berpindah. Kegagalan requeue dicatat: refund yang tertahan di processing akan
// diam selamanya, dan itu harus terlihat di log, bukan hilang.
func (s *refundService) requeueRefund(ctx context.Context, id uuid.UUID, reason string) {
	if err := s.refundRepo.RequeueRefund(ctx, id, reason); err != nil {
		slog.Error("refund_requeue_failed", "refund_id", id.String(), "reason", reason, "error", err)
	}
}

// ReconcileRefund proves that an internal refund action reached a provider
// terminal state and has a corresponding append-only ledger journal. An HTTP
// 200 from the create endpoint alone is not sufficient evidence.
func (s *refundService) ReconcileRefund(ctx context.Context, orderID uuid.UUID, refundID uuid.UUID, expectedAmountIDR *int) (*domain.RefundReconciliation, error) {
	refunds, err := s.refundRepo.GetRefundsByOrder(ctx, orderID)
	if err != nil {
		return nil, fmt.Errorf("load refund for reconciliation: %w", err)
	}
	var record *domain.RefundRecord
	for i := range refunds {
		if refunds[i].ID == refundID {
			record = &refunds[i]
			break
		}
	}
	if record == nil {
		return nil, fmt.Errorf("refund %s not found for order %s", refundID, orderID)
	}

	reconciliation := &domain.RefundReconciliation{
		RefundID:                record.ID,
		OrderID:                 record.OrderID,
		Status:                  string(record.Status),
		AmountIDR:               record.AmountIDR,
		LedgerJournalPresent:    record.LedgerJournalID != nil && *record.LedgerJournalID != uuid.Nil,
		GatewayReferencePresent: record.GatewayRef != nil && strings.TrimSpace(*record.GatewayRef) != "",
	}
	if expectedAmountIDR != nil && record.AmountIDR != *expectedAmountIDR {
		reconciliation.Reason = "refund amount does not match the financial action response"
		return reconciliation, nil
	}
	if reconciliation.Status != string(domain.RefundStatusProcessed) && reconciliation.Status != "completed" && reconciliation.Status != "refunded" {
		reconciliation.Reason = "refund has not reached a terminal processed state"
		return reconciliation, nil
	}
	if !reconciliation.LedgerJournalPresent {
		reconciliation.Reason = "refund has no ledger journal"
		return reconciliation, nil
	}
	if !reconciliation.GatewayReferencePresent {
		reconciliation.Reason = "refund has no gateway reference"
		return reconciliation, nil
	}
	reconciliation.Reconciled = true
	return reconciliation, nil
}

// CalculateItemRefund — refund partial per item food (FB-080).
// Refund = Σ(snapshot item_price × qty) dari food_order_items (harga beku
// saat order). Ongkir TIDAK direfund kecuali opts.IncludeDeliveryFee
// (kesalahan driver/platform — sesuai spec: ongkir umumnya tidak direfund).
func (s *refundService) CalculateItemRefund(ctx context.Context, orderID uuid.UUID, items []domain.ItemRefundRequest, opts domain.RefundItemOptions) (*domain.RefundRecord, error) {
	if len(items) == 0 {
		return nil, fmt.Errorf("no items specified for partial refund")
	}

	order, err := s.orderRepo.GetByID(ctx, orderID.String())
	if err != nil {
		return nil, fmt.Errorf("failed to get order: %w", err)
	}

	// A refund record is unique per order while pending/processed/failed. Check
	// it before calculating a partial refund so a retry cannot create a second
	// gateway payout or rely only on a database unique-index error.
	existing, err := s.refundRepo.GetRefundsByOrder(ctx, orderID)
	if err != nil {
		return nil, fmt.Errorf("failed to check existing refunds: %w", err)
	}
	for _, refund := range existing {
		if refund.Status == domain.RefundStatusPending || refund.Status == domain.RefundStatusProcessed || refund.Status == domain.RefundStatusFailed {
			return nil, fmt.Errorf("refund untuk order %s sudah ada (status %s); gunakan record refund yang sama untuk retry", orderID, refund.Status)
		}
	}

	// Payment harus paid — kalau belum settled tidak ada yang bisa direfund.
	payment, err := s.paymentRepo.GetByOrderID(ctx, orderID.String())
	if err != nil {
		return nil, fmt.Errorf("failed to get payment: %w", err)
	}
	if payment.Status != domain.PaymentStatusPaid {
		log.Printf("Payment for order %s is not paid (%s), no partial refund needed", orderID, payment.Status)
		return nil, nil
	}
	order.ApplyMoneyContract()
	payment.ApplyMoneyContract()
	legacyAmount := func(amount int64) int64 {
		if payment.Currency == "IDR" {
			return amount
		}
		return 0
	}

	// Ambil snapshot item order (harga beku saat order dibuat).
	if s.foodRepo == nil {
		return nil, fmt.Errorf("food repo not wired — cannot compute item refund")
	}
	snapshot, err := s.foodRepo.GetFoodOrderItems(ctx, orderID.String())
	if err != nil {
		return nil, fmt.Errorf("failed to get food order items: %w", err)
	}
	if len(snapshot) == 0 {
		return nil, fmt.Errorf("order %s has no food_order_items (bukan order food?)", orderID)
	}

	// Hitung refund = Σ(item_price × qty), validasi qty tidak melebihi pesanan.
	byMenuID := make(map[string]*domain.FoodOrderItem, len(snapshot))
	for i := range snapshot {
		it := &snapshot[i]
		byMenuID[it.MenuItemID] = it
	}

	var refundAmountMinor int64
	var detail []map[string]any
	for _, req := range items {
		it, ok := byMenuID[req.MenuItemID]
		if !ok {
			return nil, fmt.Errorf("menu_item_id %s tidak ada di order %s", req.MenuItemID, orderID)
		}
		if req.Quantity > it.Quantity {
			return nil, fmt.Errorf("quantity refund (%d) melebihi quantity pesanan (%d) untuk %s", req.Quantity, it.Quantity, it.ItemName)
		}
		lineAmount := it.ItemPrice * int64(req.Quantity)
		refundAmountMinor += lineAmount
		detail = append(detail, map[string]any{
			"menu_item_id": req.MenuItemID,
			"item_name":    it.ItemName,
			"quantity":     req.Quantity,
			"unit_price":   it.ItemPrice,
			"subtotal":     lineAmount,
			"reason":       req.Reason,
		})
	}

	if opts.IncludeDeliveryFee {
		// Kesalahan driver/platform → ongkir ikut direfund.
		deliveryFee := order.DistanceFeeMinor + order.DynamicPriceMinor
		refundAmountMinor += deliveryFee
	}

	if refundAmountMinor <= 0 {
		return nil, nil
	}

	// Batasi tidak melebihi total pembayaran.
	if refundAmountMinor > payment.AmountMinor {
		refundAmountMinor = payment.AmountMinor
	}

	now := time.Now()
	refundID := uuid.New()
	refundPercentage64, err := domain.ScaleAmount(100, refundAmountMinor, payment.AmountMinor)
	if err != nil {
		return nil, fmt.Errorf("calculate refund percentage: %w", err)
	}
	refundPercentage := int(refundPercentage64)

	var journalIDPtr *uuid.UUID
	if s.ledgerRepo != nil {
		entries := []domain.LedgerEntry{
			{ID: uuid.New(), AccountName: "escrow_holding", Currency: payment.Currency, CurrencyMinorUnit: payment.CurrencyMinorUnit, DebitMinor: refundAmountMinor, DebitIDR: legacyAmount(refundAmountMinor), CreatedAt: now},
			{ID: uuid.New(), AccountName: "customer_refund_payable", Currency: payment.Currency, CurrencyMinorUnit: payment.CurrencyMinorUnit, CreditMinor: refundAmountMinor, CreditIDR: legacyAmount(refundAmountMinor), CreatedAt: now},
		}
		journal := &domain.LedgerJournal{
			ID:             uuid.New(),
			JournalType:    "item_refund",
			ReferenceType:  "order",
			ReferenceID:    orderID.String(),
			IdempotencyKey: fmt.Sprintf("REFUND-JRN-%s", refundID.String()),
			Reason:         "Partial item refund",
			Metadata: map[string]any{
				"refund_id":           refundID.String(),
				"refund_percentage":   refundPercentage,
				"items":               detail,
				"include_delivery":    opts.IncludeDeliveryFee,
				"currency":            payment.Currency,
				"refund_amount_minor": refundAmountMinor,
				"delivery_fee_minor":  order.DistanceFeeMinor + order.DynamicPriceMinor,
				"platform_fee_minor":  order.PlatformFeeMinor,
			},
			CreatedBy:         "system",
			ActorRole:         "system",
			Currency:          payment.Currency,
			CurrencyMinorUnit: payment.CurrencyMinorUnit,
			CreatedAt:         now,
		}
		jid, errLedger := s.ledgerRepo.CreateJournalReturningID(ctx, journal, entries)
		if errLedger != nil {
			log.Printf("Warning: failed to record ledger journal for item refund %s: %v", refundID, errLedger)
		} else if jid != uuid.Nil {
			journalIDPtr = &jid
		}
	}

	reason := "Refund item tidak sesuai"
	record := &domain.RefundRecord{
		ID:                     refundID,
		OrderID:                orderID,
		Currency:               payment.Currency,
		CurrencyMinorUnit:      payment.CurrencyMinorUnit,
		AmountMinor:            refundAmountMinor,
		AmountIDR:              int(legacyAmount(refundAmountMinor)),
		Reason:                 reason,
		Status:                 domain.RefundStatusPending,
		RefundPercentage:       refundPercentage,
		TaxReversalIDR:         0,
		PlatformFeeReversalIDR: 0,
		TaxRuleVersion:         order.TaxRuleVersion,
		TaxJurisdiction:        order.TaxJurisdiction,
		LedgerJournalID:        journalIDPtr,
		CreatedAt:              now,
		UpdatedAt:              now,
	}

	if err := s.refundRepo.CreateRefund(ctx, record); err != nil {
		return nil, fmt.Errorf("failed to create refund record: %w", err)
	}

	_ = s.ProcessPendingRefunds(ctx)
	return record, nil
}
