package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"tembus/merchant-service/internal/domain"

	"github.com/google/uuid"
)

func validateMenuOutletOverrideRequest(req domain.UpsertMenuItemOutletOverrideRequest) error {
	if _, err := uuid.Parse(strings.TrimSpace(req.MenuItemID)); err != nil {
		return errors.New("menu_item_id tidak valid")
	}
	if _, err := uuid.Parse(strings.TrimSpace(req.BranchID)); err != nil {
		return errors.New("branch_id tidak valid")
	}
	if req.PriceIDR != nil && *req.PriceIDR < 0 {
		return errors.New("price_idr tidak boleh negatif")
	}
	if req.PromoID != nil {
		if _, err := uuid.Parse(strings.TrimSpace(*req.PromoID)); err != nil {
			return errors.New("promo_id tidak valid")
		}
	}
	if req.ExpectedVersion != nil && *req.ExpectedVersion < 1 {
		return errors.New("expected_version harus lebih besar dari 0")
	}
	return nil
}

func menuOutletOverrideFingerprint(merchantID, userID string, req domain.UpsertMenuItemOutletOverrideRequest) (string, error) {
	payload, err := json.Marshal(struct {
		MerchantID string                                     `json:"merchant_id"`
		UserID     string                                     `json:"user_id"`
		Request    domain.UpsertMenuItemOutletOverrideRequest `json:"request"`
	}{merchantID, userID, req})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(payload)
	return fmt.Sprintf("%x", sum[:]), nil
}

func (s *merchantServiceImpl) ListMenuItemOutletOverrides(ctx context.Context, userID, menuItemID, branchID string) ([]*domain.MenuItemOutletOverride, error) {
	repository, err := s.requireMenuOutletOverrideRepository()
	if err != nil {
		return nil, err
	}
	menuItemID = strings.TrimSpace(menuItemID)
	if menuItemID != "" {
		if _, parseErr := uuid.Parse(menuItemID); parseErr != nil {
			return nil, errors.New("menu_item_id tidak valid")
		}
	}
	if strings.TrimSpace(branchID) == "" {
		branchID = domain.MerchantAccessFromContext(ctx).BranchID
	}
	merchant, branchID, err := s.resolveMenuOutletScope(ctx, userID, branchID)
	if err != nil {
		return nil, err
	}
	return repository.ListMenuItemOutletOverrides(ctx, merchant.ID, menuItemID, branchID)
}

func (s *merchantServiceImpl) UpsertMenuItemOutletOverride(ctx context.Context, userID string, req domain.UpsertMenuItemOutletOverrideRequest, idempotencyKey string) (*domain.MenuItemOutletOverride, bool, error) {
	if err := validateMenuOutletOverrideRequest(req); err != nil {
		return nil, false, err
	}
	idempotencyKey = strings.TrimSpace(idempotencyKey)
	if len(idempotencyKey) < 12 || len(idempotencyKey) > 200 {
		return nil, false, errors.New("idempotency key wajib diisi dan panjangnya 12-200 karakter")
	}
	merchant, branchID, err := s.resolveMenuOutletScope(ctx, userID, req.BranchID)
	if err != nil {
		return nil, false, err
	}
	repository, err := s.requireMenuOutletOverrideRepository()
	if err != nil {
		return nil, false, err
	}
	req.MenuItemID = strings.TrimSpace(req.MenuItemID)
	req.BranchID = branchID
	if req.PromoID != nil {
		value := strings.TrimSpace(*req.PromoID)
		req.PromoID = &value
	}
	fingerprint, err := menuOutletOverrideFingerprint(merchant.ID, userID, req)
	if err != nil {
		return nil, false, err
	}
	version := int64(0)
	if req.ExpectedVersion != nil {
		version = *req.ExpectedVersion
	}
	override := &domain.MenuItemOutletOverride{
		MerchantID:  merchant.ID,
		MenuItemID:  req.MenuItemID,
		BranchID:    branchID,
		PriceIDR:    req.PriceIDR,
		IsAvailable: req.IsAvailable,
		PromoID:     req.PromoID,
		Version:     version,
		UpdatedBy:   userID,
	}
	return repository.UpsertMenuItemOutletOverride(ctx, override, idempotencyKey, fingerprint)
}
