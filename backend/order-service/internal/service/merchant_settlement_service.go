package service

import (
	"context"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"tembus/order-service/internal/domain"
	"time"
)

// merchantSettlementService mengimplementasikan domain.MerchantSettlementService.
// Ini adalah service inti untuk escrow penyimpanan dan pelepasan dana merchant.
type merchantSettlementService struct {
	repo            domain.MerchantSettlementRepository
	configRepo      domain.ConfigRepository
	notificationSvc domain.NotificationService
	awbClient       domain.AWBClient
	ledgerRepo      domain.FinanceLedgerRepository
	cancelFeeRepo   domain.MerchantCancellationFeeRepository // FB-082: potong piutang fee saat settlement dibuat
	gatewayURL      string
	internalAPIKey  string
	httpClient      *http.Client
}

// NewMerchantSettlementService membuat instance settlement service.
func NewMerchantSettlementService(
	repo domain.MerchantSettlementRepository,
	configRepo domain.ConfigRepository,
	notificationSvc domain.NotificationService,
	awbClient domain.AWBClient,
	ledgerRepo domain.FinanceLedgerRepository,
	cancelFeeRepo domain.MerchantCancellationFeeRepository,
) domain.MerchantSettlementService {
	gatewayURL := os.Getenv("INTEGRATION_GATEWAY_URL")
	if gatewayURL == "" {
		gatewayURL = "http://integration-gateway:8085"
	}
	return &merchantSettlementService{
		repo:            repo,
		configRepo:      configRepo,
		notificationSvc: notificationSvc,
		awbClient:       awbClient,
		ledgerRepo:      ledgerRepo,
		cancelFeeRepo:   cancelFeeRepo,
		gatewayURL:      gatewayURL,
		internalAPIKey:  os.Getenv("INTERNAL_API_KEY"),
		httpClient:      &http.Client{Timeout: 15 * time.Second},
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// HandleDeliveryConfirmed dipanggil ketika integration-gateway menerima
// webhook DELIVERED dari 3PL (JNE/J&T/SiCepat) dan memforward ke kita.
// ─────────────────────────────────────────────────────────────────────────────
func (s *merchantSettlementService) HandleDeliveryConfirmed(ctx context.Context, req domain.DeliveryConfirmedRequest) error {
	// 1. Cari order berdasarkan AWB number
	order, err := s.repo.GetOrderByAWB(ctx, req.AWBNumber)
	if err != nil {
		return fmt.Errorf("HandleDeliveryConfirmed: lookup order by AWB %q failed: %w", req.AWBNumber, err)
	}
	if order == nil {
		// AWB tidak ditemukan di sistem — mungkin order On-Demand (bukan 3PL)
		// atau AWB belum diinput. Log dan skip tanpa error.
		slog.WarnContext(ctx, "merchant_settlement: AWB not found in orders table, skipping",
			"awb_number", req.AWBNumber, "provider", req.Provider)
		return nil
	}

	// 2. Cari payment_link yang terkait dengan order ini
	paymentLink, err := s.repo.GetPaymentLinkByOrderID(ctx, order.ID)
	if err != nil {
		return fmt.Errorf("HandleDeliveryConfirmed: lookup payment_link for order %q failed: %w", order.ID, err)
	}
	if paymentLink == nil {
		// Order ini bukan dari payment link (bisa dari order normal/on-demand)
		slog.InfoContext(ctx, "merchant_settlement: order has no associated payment link, skipping",
			"order_id", order.ID)
		// Update delivery_confirmed_at tetap dilakukan, dan kegagalannya TIDAK
		// ditelan.
		//
		// Order ini mungkin tidak punya settlement, tetapi timestamp konfirmasi
		// delivery adalah bukti operasional yang dipakai jalur lain (POD, sengketa,
		// rekonsiliasi). Mengembalikan nil ketika penyimpanan gagal membuat
		// pemanggil mengira POD sudah tercatat, padahal tidak.
		if err := s.repo.UpdateOrderDeliveryConfirmed(ctx, order.ID, req.ConfirmedAt, req.PodURL); err != nil {
			return fmt.Errorf("HandleDeliveryConfirmed: catat delivery_confirmed_at order %q: %w", order.ID, err)
		}
		return nil
	}

	// 2026 Three-Way Reconciliation Check: Pastikan payment link berstatus PAID dan order tidak batal/refund
	if strings.ToUpper(string(paymentLink.Status)) != "PAID" {
		slog.WarnContext(ctx, "merchant_settlement: payment link is not PAID (possible refund/cancel collision), skipping escrow creation",
			"payment_link_id", paymentLink.ID, "status", paymentLink.Status)
		return nil
	}
	if strings.ToUpper(string(order.Status)) == "CANCELLED" || strings.ToUpper(string(order.Status)) == "REFUNDED" {
		slog.WarnContext(ctx, "merchant_settlement: order is CANCELLED/REFUNDED, blocking escrow settlement creation",
			"order_id", order.ID, "order_status", order.Status)
		return nil
	}

	// 3. Idempotency check: satu payment link hanya boleh satu settlement
	idempotencyKey := fmt.Sprintf("settle-%s", paymentLink.ID)
	existing, err := s.repo.GetByIdempotencyKey(ctx, idempotencyKey)
	if err != nil {
		return fmt.Errorf("HandleDeliveryConfirmed: idempotency check failed: %w", err)
	}
	if existing != nil {
		// Settlement sudah dibuat sebelumnya — webhook duplikat, skip dengan aman
		slog.InfoContext(ctx, "merchant_settlement: idempotent skip, settlement already exists",
			"idempotency_key", idempotencyKey, "settlement_id", existing.ID, "status", existing.Status)
		return nil
	}

	// 4. Hitung holding_release_at
	holdingDays := s.configRepo.GetIntConfig(ctx, "merchant_settlement_holding_days", 1)
	holdingReleaseAt := time.Now().Add(time.Duration(holdingDays) * 24 * time.Hour)

	if paymentLink.MerchantFeeAmount < 0 || paymentLink.ItemPrice < 0 {
		return fmt.Errorf("HandleDeliveryConfirmed: invalid negative amount (fee: %d, price: %d) — potential integer underflow attack blocked", paymentLink.MerchantFeeAmount, paymentLink.ItemPrice)
	}

	// 5. Hitung Disbursement Fee & Net Payout
	disbursementFeeIDR := int64(s.configRepo.GetIntConfig(ctx, "merchant_disbursement_fee_idr", 4000))

	netPayoutIDR := paymentLink.ItemPrice - paymentLink.MerchantFeeAmount - disbursementFeeIDR
	if netPayoutIDR < 0 {
		return fmt.Errorf("HandleDeliveryConfirmed: invalid net payout amount (price: %d, fee: %d, disburse_fee: %d) — payout cannot be negative", paymentLink.ItemPrice, paymentLink.MerchantFeeAmount, disbursementFeeIDR)
	}
	// 6. Buat settlement record (status = HOLDING)
	now := req.ConfirmedAt
	settlementID := uuid.New()
	merchantUUID, err := uuid.Parse(paymentLink.MerchantID)
	if err != nil {
		return fmt.Errorf("HandleDeliveryConfirmed: invalid merchant_id %q: %w", paymentLink.MerchantID, err)
	}
	_, _ = uuid.Parse(order.ID)

	// 6b. FB-082: potong piutang cancellation fee merchant (order food batal
	// karena kesalahan merchant) dari payout parcel ini.
	deductedFees, feeErr := s.deductOutstandingCancellationFees(ctx, paymentLink.MerchantID, &netPayoutIDR, settlementID, order.ID)
	if feeErr != nil {
		slog.WarnContext(ctx, "merchant_settlement: gagal potong cancellation fees (lanjut tanpa potongan)",
			"merchant_id", paymentLink.MerchantID, "error", feeErr)
	}

	settlement := &domain.MerchantSettlement{
		ID:                 settlementID,
		PaymentLinkID:      paymentLink.ID,
		MerchantID:         paymentLink.MerchantID,
		OrderID:            order.ID,
		GrossItemPriceIDR:  paymentLink.ItemPrice,
		MerchantFeeIDR:     paymentLink.MerchantFeeAmount,
		DisbursementFeeIDR: disbursementFeeIDR,
		NetPayoutIDR:       netPayoutIDR,
		Status:             domain.SettlementStatusHolding,
		IdempotencyKey:     idempotencyKey,
		PODConfirmedAt:     &now,
		HoldingReleaseAt:   &holdingReleaseAt,
		RetryCount:         0,
		Metadata: map[string]any{
			"awb_number":                    req.AWBNumber,
			"provider":                      req.Provider,
			"pod_url":                       req.PodURL,
			"holding_days":                  holdingDays,
			"merchant_id":                   merchantUUID.String(),
			"cancellation_fee_deducted_idr": deductedFees,
		},
	}

	if err := s.repo.Create(ctx, settlement); err != nil {
		if errors.Is(err, domain.ErrMerchantSettlementAlreadyExists) {
			slog.InfoContext(ctx, "merchant_settlement: concurrent duplicate skipped", "order_id", order.ID)
			return nil
		}
		return fmt.Errorf("HandleDeliveryConfirmed: failed to create settlement: %w", err)
	}

	if s.ledgerRepo != nil {
		journal := &domain.LedgerJournal{
			ID:             uuid.New(),
			JournalType:    "SETTLEMENT",
			ReferenceType:  "MERCHANT_SETTLEMENT_HOLDING",
			ReferenceID:    settlement.ID.String(),
			IdempotencyKey: fmt.Sprintf("SETTLEMENT-HOLDING-%s", settlement.ID.String()),
			Reason:         fmt.Sprintf("Merchant Settlement Escrow Holding for AWB %s", req.AWBNumber),
			CreatedBy:      "SYSTEM",
			ActorRole:      "SYSTEM",
			CreatedAt:      now,
		}
		entries := []domain.LedgerEntry{
			{AccountName: "1101 - Cash / Bank", DebitIDR: paymentLink.ItemPrice, CreditIDR: 0},
			{AccountName: "2102 - Merchant Compensation Payable", DebitIDR: 0, CreditIDR: netPayoutIDR},
			{AccountName: "4101 - Shipping Revenue", DebitIDR: 0, CreditIDR: paymentLink.MerchantFeeAmount},
			{AccountName: "4102 - Platform Admin Fee", DebitIDR: 0, CreditIDR: disbursementFeeIDR},
		}
		if _, err := s.ledgerRepo.CreateJournalReturningID(ctx, journal, entries); err != nil {
			slog.WarnContext(ctx, "merchant_settlement: failed to post ledger journal for holding", "error", err)
		}
	}

	// 7. Update order: delivery_confirmed_at, delivery_pod_url, status = delivered
	if updateErr := s.repo.UpdateOrderDeliveryConfirmed(ctx, order.ID, req.ConfirmedAt, req.PodURL); updateErr != nil {
		// Non-fatal: settlement sudah tersimpan, order update bisa diretry
		slog.WarnContext(ctx, "merchant_settlement: order delivery confirm update failed (non-fatal)",
			"order_id", order.ID, "error", updateErr)
	}

	// 8. Notifikasi ke merchant: dana akan dicairkan dalam X hari
	go func() {
		notifCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		msg := fmt.Sprintf(
			"✅ *Pesanan Terkirim!*\n\nBarang pesanan melalui link pembayaran Anda telah dikonfirmasi terkirim ke pembeli.\n\n💰 *Dana Rp %s akan dicairkan ke rekening Anda dalam %d hari kerja.*\n\n📦 AWB: %s (%s)",
			formatIDR(netPayoutIDR), holdingDays, req.AWBNumber, req.Provider,
		)
		_ = s.notificationSvc.Send(notifCtx, domain.NotificationRequest{
			UserID:  merchantUUID.String(),
			Title:   "Dana Segera Cair!",
			Message: msg,
			Channel: domain.ChannelPush,
			Data: map[string]string{
				"type":            "merchant_settlement_pending",
				"settlement_id":   settlementID.String(),
				"payment_link_id": paymentLink.ID,
			},
		})
	}()

	slog.InfoContext(ctx, "merchant_settlement: settlement created",
		"settlement_id", settlementID,
		"payment_link_id", paymentLink.ID,
		"merchant_id", paymentLink.MerchantID,
		"net_payout_idr", netPayoutIDR,
		"holding_release_at", holdingReleaseAt)

	return nil
}
