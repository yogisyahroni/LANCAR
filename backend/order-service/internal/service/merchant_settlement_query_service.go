package service

import (
	"context"
	"fmt"
	"tembus/order-service/internal/domain"
)

func (s *merchantSettlementService) GetByPaymentLink(ctx context.Context, paymentLinkID string) (*domain.MerchantSettlement, error) {
	key := fmt.Sprintf("settle-%s", paymentLinkID)
	return s.repo.GetByIdempotencyKey(ctx, key)
}

func (s *merchantSettlementService) ListByMerchant(ctx context.Context, merchantID string, limit, offset int) ([]*domain.MerchantSettlement, error) {
	return s.repo.ListByMerchantID(ctx, merchantID, limit, offset)
}

func (s *merchantSettlementService) ListAll(ctx context.Context, status string, limit, offset int) ([]*domain.MerchantSettlement, error) {
	return s.repo.ListAll(ctx, status, limit, offset)
}
