package service

import (
	"context"
	"fmt"
	"github.com/google/uuid"
	"log/slog"
	"tembus/order-service/internal/domain"
	"time"
)

// ─────────────────────────────────────────────────────────────────────────────
// ManualRelease — override oleh admin untuk bypass holding period.
// ─────────────────────────────────────────────────────────────────────────────
func (s *merchantSettlementService) ManualRelease(ctx context.Context, settlementID uuid.UUID, adminID uuid.UUID) error {
	settlement, err := s.repo.GetByID(ctx, settlementID)
	if err != nil {
		return fmt.Errorf("ManualRelease: GetByID failed: %w", err)
	}
	if settlement == nil {
		return fmt.Errorf("ManualRelease: settlement %s not found", settlementID)
	}
	if settlement.Status != domain.SettlementStatusHolding {
		return fmt.Errorf("ManualRelease: settlement is %s, only HOLDING can be manually released", settlement.Status)
	}

	// Set holding_release_at = NOW() agar cron segera memprosesnya
	releaseNow := time.Now()
	settlement.HoldingReleaseAt = &releaseNow
	settlement.Metadata["manual_release_by"] = adminID.String()
	settlement.Metadata["manual_release_at"] = releaseNow.Format(time.RFC3339)

	if err := s.repo.RequeueForRetry(ctx, settlementID, releaseNow); err != nil {
		return fmt.Errorf("ManualRelease: requeue failed: %w", err)
	}

	slog.InfoContext(ctx, "merchant_settlement: manual release triggered",
		"settlement_id", settlementID, "admin_id", adminID)
	return nil
}

// ─────────────────────────────────────────────────────────────────────────────
// MarkDisputed — admin menandai settlement sebagai sengketa.
// ─────────────────────────────────────────────────────────────────────────────
func (s *merchantSettlementService) MarkDisputed(ctx context.Context, settlementID uuid.UUID, adminID uuid.UUID, reason string) error {
	moved, err := s.repo.AtomicSetStatus(ctx, settlementID, domain.SettlementStatusHolding, domain.SettlementStatusDisputed)
	if err != nil {
		return fmt.Errorf("MarkDisputed: %w", err)
	}
	if !moved {
		return fmt.Errorf("MarkDisputed: settlement %s is not in HOLDING status or already processed", settlementID)
	}
	// Status sudah berpindah secara atomik di atas; yang tersisa adalah mencatat
	// ALASAN sengketa. Kegagalan mencatat alasan bukan alasan mengulang operasi
	// (statusnya sudah DISPUTED, dan mengulang akan gagal karena tidak lagi
	// HOLDING), tetapi juga tidak boleh hilang: tanpa alasan, sengketa ini tidak
	// dapat dipertanggungjawabkan saat diperiksa.
	if err := s.repo.UpdateFailed(ctx, settlementID, fmt.Sprintf("DISPUTED by admin %s: %s", adminID, reason)); err != nil {
		slog.ErrorContext(ctx, "merchant_settlement: DISPUTED tetapi alasan gagal dicatat",
			"settlement_id", settlementID, "admin_id", adminID, "error", err)
		return fmt.Errorf("settlement %s sudah DISPUTED, tetapi alasan sengketa gagal dicatat: %w", settlementID, err)
	}
	slog.InfoContext(ctx, "merchant_settlement: marked DISPUTED", "settlement_id", settlementID, "admin_id", adminID)
	return nil
}

// ChargebackByOrder — FB-080: saat dispute food resolved memihak customer,
// settlement merchant untuk order tsb ditahan (DISPUTED) — dana tidak di-
// disbursement sampai admin memutuskan (chargeback potong payout merchant).
func (s *merchantSettlementService) ChargebackByOrder(ctx context.Context, orderID string, adminID uuid.UUID, reason string) error {
	key := fmt.Sprintf("settle-order-%s", orderID)
	settlement, err := s.repo.GetByIdempotencyKey(ctx, key)
	if err != nil {
		return fmt.Errorf("ChargebackByOrder: lookup settlement for order %s: %w", orderID, err)
	}
	if settlement == nil {
		// Settlement belum dibuat (order belum delivered / bukan food on-demand).
		// No-op — bukan error: admin bisa retry nanti setelah settlement ada.
		slog.InfoContext(ctx, "merchant_settlement: chargeback no-op, settlement not found",
			"order_id", orderID)
		return nil
	}

	moved, err := s.repo.AtomicSetStatus(ctx, settlement.ID, domain.SettlementStatusHolding, domain.SettlementStatusDisputed)
	if err != nil {
		return fmt.Errorf("ChargebackByOrder: mark disputed for order %s: %w", orderID, err)
	}
	if !moved {
		slog.InfoContext(ctx, "merchant_settlement: chargeback no-op, settlement not HOLDING",
			"order_id", orderID, "settlement_id", settlement.ID, "status", settlement.Status)
		return nil
	}

	if err := s.repo.UpdateFailed(ctx, settlement.ID, fmt.Sprintf("CHARGEBACK by admin %s: %s", adminID, reason)); err != nil {
		// Alasan chargeback adalah bukti saat dana merchant dipotong kemudian.
		// Tanpa catatan itu, potongan tidak dapat dijelaskan kepada merchant.
		slog.ErrorContext(ctx, "merchant_settlement: chargeback diterapkan tetapi alasannya gagal dicatat",
			"settlement_id", settlement.ID, "order_id", orderID, "admin_id", adminID, "error", err)
		return fmt.Errorf("settlement %s sudah DISPUTED karena chargeback, tetapi alasan gagal dicatat: %w", settlement.ID, err)
	}
	slog.InfoContext(ctx, "merchant_settlement: chargeback applied (DISPUTED)",
		"order_id", orderID, "settlement_id", settlement.ID, "admin_id", adminID)
	return nil
}
