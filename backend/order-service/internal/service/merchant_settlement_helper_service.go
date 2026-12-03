package service

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"log/slog"
	"strings"
	"time"
)

// deductOutstandingCancellationFees — FB-082: potong piutang cancellation fee
// merchant (PENDING) dari net payout settlement yang sedang dibuat.
// Fee dipotong penuh hanya jika payout mencukupi; kalau tidak, sisa fee tetap
// PENDING (carry forward ke settlement berikutnya). Mengembalikan total yang
// berhasil dipotong.
func (s *merchantSettlementService) deductOutstandingCancellationFees(ctx context.Context, merchantID string, netPayout *int64, settlementID uuid.UUID, orderID string) (int64, error) {
	if s.cancelFeeRepo == nil {
		return 0, nil
	}
	fees, err := s.cancelFeeRepo.GetOutstandingByMerchant(ctx, merchantID)
	if err != nil {
		return 0, fmt.Errorf("get outstanding cancellation fees: %w", err)
	}

	var totalDeducted int64
	for _, f := range fees {
		if *netPayout <= 0 {
			break // payout habis — sisa fee carry forward
		}
		if f.AmountIDR <= *netPayout {
			// Claim the fee before changing the payout. GetOutstandingByMerchant
			// is intentionally a read model and may race with another settlement;
			// MarkDeducted's conditional PENDING transition is the ownership gate.
			// A failed claim must not still reduce this settlement's payout.
			if err := s.cancelFeeRepo.MarkDeducted(ctx, f.ID, settlementID); err != nil {
				slog.WarnContext(ctx, "merchant_settlement: gagal mark fee deducted (fee dipotong tp status tetap PENDING)",
					"fee_id", f.ID, "error", err)
				continue
			}
			*netPayout -= f.AmountIDR
			totalDeducted += f.AmountIDR
			slog.InfoContext(ctx, "merchant_settlement: cancellation fee deducted",
				"fee_id", f.ID, "order_id", f.OrderID, "settlement_id", settlementID,
				"amount_idr", f.AmountIDR)
		}
		// fee > payout → tidak cukup, carry forward (tidak dipotong sebagian)
	}
	if totalDeducted > 0 {
		slog.InfoContext(ctx, "merchant_settlement: cancellation fees deducted from payout",
			"merchant_id", merchantID, "order_id", orderID, "settlement_id", settlementID,
			"total_deducted_idr", totalDeducted, "net_after", *netPayout)
	}
	return totalDeducted, nil
}

// computeMerchantPromoDiscount — FB-101: hitung potongan promo merchant
// (dibiayai merchant) yang berlaku untuk order food ini. Ambil item order +
// promo aktif merchant (window waktu sekarang), hitung diskon per item,
// cap di subtotal. Gagal → return 0 (settlement tetap jalan, tanpa potongan).
func (s *merchantSettlementService) computeMerchantPromoDiscount(ctx context.Context, merchantID, orderID string) (int64, error) {
	items, err := s.repo.ListFoodOrderItemsForPromo(ctx, orderID)
	if err != nil {
		return 0, fmt.Errorf("list food order items for promo: %w", err)
	}
	promos, err := s.repo.ListActiveMerchantPromos(ctx, merchantID, time.Now())
	if err != nil {
		return 0, fmt.Errorf("list active merchant promos: %w", err)
	}
	if len(items) == 0 || len(promos) == 0 {
		return 0, nil
	}

	lines := make([]PromoItemLine, 0, len(items))
	for _, it := range items {
		lines = append(lines, PromoItemLine{
			MenuItemID: it.MenuItemID,
			ItemPrice:  it.ItemPrice,
			Quantity:   it.Quantity,
			Subtotal:   it.Subtotal,
		})
	}
	rules := make([]MerchantPromoRule, 0, len(promos))
	for _, p := range promos {
		menuItemID := ""
		if p.MenuItemID != nil {
			menuItemID = *p.MenuItemID
		}
		rules = append(rules, MerchantPromoRule{
			MenuItemID:     menuItemID,
			DiscountType:   p.DiscountType,
			DiscountValue:  p.DiscountValue,
			MaxDiscountIDR: p.MaxDiscountIDR,
		})
	}

	discount := ComputeMerchantPromoDiscount(lines, rules)
	if discount > 0 {
		slog.InfoContext(ctx, "merchant_settlement: merchant promo discount applied to payout",
			"merchant_id", merchantID, "order_id", orderID,
			"promo_discount_idr", discount)
	}
	return discount, nil
}

func merchantPromoDiscountFromSnapshot(raw string) (int64, bool) {
	if strings.TrimSpace(raw) == "" {
		return 0, false
	}
	var snapshot struct {
		MerchantPromoDiscountIDR int64 `json:"merchant_promo_discount_idr"`
	}
	if err := json.Unmarshal([]byte(raw), &snapshot); err != nil {
		return 0, false
	}
	if snapshot.MerchantPromoDiscountIDR < 0 {
		return 0, true
	}
	return snapshot.MerchantPromoDiscountIDR, true
}

// ─── Helpers ─────────────────────────────────────────────────────────────────

func formatIDR(amount int64) string {
	// Format sederhana: 1500000 → "1.500.000"
	s := fmt.Sprintf("%d", amount)
	result := ""
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			result += "."
		}
		result += string(c)
	}
	return result
}

func maskAccountNumber(account string) string {
	if len(account) <= 4 {
		return "****"
	}
	masked := ""
	for i := 0; i < len(account)-4; i++ {
		masked += "*"
	}
	return masked + account[len(account)-4:]
}
