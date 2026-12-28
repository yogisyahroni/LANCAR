package service

import (
	"context"
	"errors"

	"tembus/merchant-service/internal/domain"

	"github.com/google/uuid"
)

func (s *merchantAccessService) UpdateBranch(ctx context.Context, ownerUserID, merchantID, branchID string, req domain.UpdateMerchantBranchRequest) (*domain.MerchantBranch, error) {
	if s.accessRepo == nil {
		return nil, errors.New("merchant access repository not wired")
	}
	if _, err := s.ownerMerchant(ctx, ownerUserID, merchantID); err != nil {
		return nil, err
	}
	if _, err := uuid.Parse(branchID); err != nil {
		return nil, errors.New("branch_id tidak valid")
	}
	if err := s.accessRepo.UpdateBranch(ctx, merchantID, branchID, req); err != nil {
		return nil, err
	}
	return s.accessRepo.GetBranch(ctx, merchantID, branchID)
}

func (s *merchantAccessService) AssignStaffBranches(ctx context.Context, ownerUserID, merchantID, staffID string, assignment domain.MerchantStaffBranchAssignment) error {
	if s.accessRepo == nil || s.staffRepo == nil {
		return errors.New("merchant access repository not wired")
	}
	if _, err := s.ownerMerchant(ctx, ownerUserID, merchantID); err != nil {
		return err
	}
	if _, err := uuid.Parse(staffID); err != nil {
		return errors.New("staff_id tidak valid")
	}
	if len(assignment.BranchIDs) == 0 {
		return errors.New("minimal satu branch harus diberikan")
	}
	return s.accessRepo.ReplaceStaffBranches(ctx, merchantID, staffID, assignment.BranchIDs)
}

func (s *merchantAccessService) ListStaffBranches(ctx context.Context, requesterUserID, merchantID, staffID string) ([]string, error) {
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
	if m.UserID != requesterUserID {
		if _, err := s.authorizeFromContext(ctx, requesterUserID, merchantID, domain.PermManageStaff); err != nil {
			return nil, err
		}
	}
	return s.accessRepo.ListStaffBranches(ctx, merchantID, staffID)
}
