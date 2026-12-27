package service

import (
	"context"
	"errors"
	"strings"
	"tembus/merchant-service/internal/domain"
)

// requireMerchant memastikan user punya merchant & return merchant-nya.
func (s *merchantServiceImpl) requireMerchant(ctx context.Context, userID string) (*domain.Merchant, error) {
	m, err := s.merchantRepo.GetByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if m != nil {
		return m, nil
	}
	if s.accessRepo == nil {
		return nil, errors.New("merchant belum terdaftar")
	}
	access := domain.MerchantAccessFromContext(ctx)
	if access.SessionToken == "" || access.BranchID == "" || access.DeviceID == "" {
		return nil, errors.New("merchant session, branch, dan device wajib diisi untuk staff")
	}
	session, err := s.accessRepo.AuthorizeDeviceSession(ctx, domain.MerchantSessionAuthorization{
		UserID: userID, MerchantID: "", BranchID: access.BranchID, DeviceID: access.DeviceID,
		SessionToken: access.SessionToken, RequiredPermission: access.RequiredPermission,
	})
	if err != nil {
		return nil, err
	}
	return s.merchantRepo.GetByID(ctx, session.MerchantID)
}

func (s *merchantServiceImpl) requireOwnerMerchant(ctx context.Context, userID string) (*domain.Merchant, error) {
	m, err := s.merchantRepo.GetByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, errors.New("merchant tidak ditemukan — daftar dulu")
	}
	return m, nil
}

// requireOperationalManager allows the business owner or an active manager
// staff member with a valid branch/device session to control outlet state.
// Cashier, kitchen, finance and marketing users may still read the portal or
// perform their own scoped capabilities, but cannot silently change whether an
// outlet accepts work.
func (s *merchantServiceImpl) requireOperationalManager(ctx context.Context, userID string) (*domain.Merchant, error) {
	m, err := s.merchantRepo.GetByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if m != nil {
		return m, nil
	}
	if s.accessRepo == nil {
		return nil, errors.New("merchant access repository not wired")
	}
	access := domain.MerchantAccessFromContext(ctx)
	if strings.TrimSpace(access.SessionToken) == "" || strings.TrimSpace(access.BranchID) == "" || strings.TrimSpace(access.DeviceID) == "" {
		return nil, errors.New("merchant session, branch, dan device wajib diisi untuk staff")
	}
	session, err := s.accessRepo.AuthorizeDeviceSession(ctx, domain.MerchantSessionAuthorization{
		UserID:             userID,
		BranchID:           access.BranchID,
		DeviceID:           access.DeviceID,
		SessionToken:       access.SessionToken,
		RequiredPermission: domain.PermViewStore,
	})
	if err != nil {
		return nil, err
	}
	if domain.NormalizeStaffRole(session.EffectiveRole) != domain.StaffRoleManager {
		return nil, errors.New("hanya owner atau manager outlet yang boleh mengubah status operasional")
	}
	merchant, err := s.merchantRepo.GetByID(ctx, session.MerchantID)
	if err != nil {
		return nil, err
	}
	if merchant == nil {
		return nil, errors.New("merchant tidak ditemukan")
	}
	return merchant, nil
}

func (s *merchantServiceImpl) requireApprovedHighRisk(ctx context.Context, userID, merchantID, approvalID, changeType string) error {
	if s.accessRepo == nil {
		return errors.New("high-risk approval repository not wired")
	}
	if strings.TrimSpace(approvalID) == "" {
		return errors.New("approval_id wajib untuk perubahan high-risk")
	}
	return s.accessRepo.ValidateApprovedSecurityApproval(ctx, merchantID, userID, approvalID, changeType)
}
