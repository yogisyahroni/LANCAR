package service

import (
	"context"
	"errors"
	"strings"

	"tembus/merchant-service/internal/domain"
)

type merchantAccessService struct {
	merchantRepo domain.MerchantRepository
	staffRepo    domain.StaffRepository
	accessRepo   domain.MerchantAccessRepository
}

func NewMerchantAccessService(mr domain.MerchantRepository, sr domain.StaffRepository, ar domain.MerchantAccessRepository) domain.MerchantAccessService {
	return &merchantAccessService{merchantRepo: mr, staffRepo: sr, accessRepo: ar}
}

func (s *merchantAccessService) ownerMerchant(ctx context.Context, userID, merchantID string) (*domain.Merchant, error) {
	m, err := s.merchantRepo.GetByID(ctx, merchantID)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, errors.New("merchant tidak ditemukan")
	}
	if m.UserID != userID {
		return nil, errors.New("hanya owner merchant yang boleh melakukan perubahan ini")
	}
	return m, nil
}

func (s *merchantAccessService) CreateBranch(ctx context.Context, ownerUserID, merchantID string, req domain.CreateMerchantBranchRequest) (*domain.MerchantBranch, error) {
	if s.accessRepo == nil {
		return nil, errors.New("merchant access repository not wired")
	}
	if _, err := s.ownerMerchant(ctx, ownerUserID, merchantID); err != nil {
		return nil, err
	}
	if err := req.Validate(); err != nil {
		return nil, err
	}
	branch := &domain.MerchantBranch{
		MerchantID: merchantID,
		Code:       strings.ToUpper(strings.TrimSpace(req.Code)),
		Name:       strings.TrimSpace(req.Name),
		Address:    strings.TrimSpace(req.Address),
		IsActive:   true,
	}
	if err := s.accessRepo.CreateBranch(ctx, branch); err != nil {
		return nil, err
	}
	return branch, nil
}

func (s *merchantAccessService) ListBranches(ctx context.Context, requesterUserID, merchantID string) ([]*domain.MerchantBranch, error) {
	if s.accessRepo == nil {
		return nil, errors.New("merchant access repository not wired")
	}
	m, err := s.merchantRepo.GetByID(ctx, merchantID)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, errors.New("merchant tidak ditemukan")
	}
	if m.UserID == requesterUserID {
		return s.accessRepo.ListBranches(ctx, merchantID)
	}
	access, err := s.authorizeFromContext(ctx, requesterUserID, merchantID, domain.PermViewStore)
	if err != nil {
		return nil, err
	}
	branch, err := s.accessRepo.GetBranch(ctx, merchantID, access.BranchID)
	if err != nil {
		return nil, err
	}
	if branch == nil {
		return nil, errors.New("branch tidak ditemukan")
	}
	return []*domain.MerchantBranch{branch}, nil
}

func portalCapabilities(permissions int, owner bool, corporate bool) []string {
	capabilities := make([]string, 0, 10)
	appendIf := func(permission int, name string) {
		if permissions&permission == permission {
			capabilities = append(capabilities, name)
		}
	}
	appendIf(domain.PermViewStore, "view_store")
	appendIf(domain.PermManageMenu, "manage_menu")
	appendIf(domain.PermAcceptOrder, "accept_order")
	appendIf(domain.PermUpdatePrep, "update_prep")
	appendIf(domain.PermChatCustomer, "chat_customer")
	// Staff management is a business/PT capability. Do not expose it to an
	// individual merchant even when the owner permission mask is the full
	// owner mask, and fail closed for stale staff rows on an individual
	// merchant. The Staff service enforces the same rule for writes; this
	// prevents the portal shell from advertising an unavailable capability.
	if corporate {
		appendIf(domain.PermManageStaff, "manage_staff")
	}
	appendIf(domain.PermViewReports, "view_reports")
	appendIf(domain.PermManagePromo, "manage_promo")
	if owner {
		capabilities = append(capabilities, "manage_branch", "manage_payout", "manage_withdrawal")
	}
	return capabilities
}
