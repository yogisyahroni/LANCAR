package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"tembus/merchant-service/internal/domain"
)

func (s *merchantServiceImpl) ListOrders(ctx context.Context, userID string, status string, page, pageSize int) ([]*domain.MerchantOrderView, int, error) {
	m, err := s.requireMerchant(ctx, userID)
	if err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 50
	}
	offset := (page - 1) * pageSize

	// Validasi status filter — hanya status yang sah
	allowed := map[string]bool{
		"": true, "pending_merchant": true, "preparing": true, "searching": true,
		"accepted": true, "picking_up": true, "picked_up": true, "delivering": true,
		"delivered": true, "cancelled_by_merchant": true, "cancelled": true,
	}
	if !allowed[status] {
		return nil, 0, fmt.Errorf("status filter tidak dikenal: %s", status)
	}

	rows, err := s.orderRepo.ListByMerchant(ctx, m.ID, status, pageSize, offset)
	if err != nil {
		return nil, 0, err
	}
	total, err := s.orderRepo.CountByMerchant(ctx, m.ID, status)
	if err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (s *merchantServiceImpl) GetOrderCounts(ctx context.Context, userID string) (*domain.MerchantOrderCounts, error) {
	m, err := s.requireMerchant(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.orderRepo.CountOperationalByMerchant(ctx, m.ID)
}

func (s *merchantServiceImpl) GetOrderDetail(ctx context.Context, userID, orderID string) (*domain.MerchantOrderDetail, error) {
	m, err := s.requireMerchant(ctx, userID)
	if err != nil {
		return nil, err
	}
	repo, ok := s.orderRepo.(domain.MerchantOrderDetailRepository)
	if !ok {
		return nil, errors.New("detail order belum tersedia")
	}
	return repo.GetOrderDetail(ctx, m.ID, strings.TrimSpace(orderID))
}
