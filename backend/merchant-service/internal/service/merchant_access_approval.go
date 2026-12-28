package service

import (
	"context"
	"errors"
	"strings"

	"tembus/merchant-service/internal/domain"

	"github.com/google/uuid"
)

func (s *merchantAccessService) CreateSecurityApproval(ctx context.Context, ownerUserID, merchantID string, req domain.CreateSecurityApprovalRequest) (*domain.MerchantSecurityApproval, error) {
	if s.accessRepo == nil {
		return nil, errors.New("merchant access repository not wired")
	}
	if _, err := s.ownerMerchant(ctx, ownerUserID, merchantID); err != nil {
		return nil, err
	}
	if err := req.Validate(); err != nil {
		return nil, err
	}
	if existing, err := s.accessRepo.GetSecurityApprovalByKey(ctx, merchantID, ownerUserID, req.IdempotencyKey); err != nil {
		return nil, err
	} else if existing != nil {
		return existing, nil
	}
	approval := &domain.MerchantSecurityApproval{
		ID: uuid.New().String(), MerchantID: merchantID, RequestedBy: ownerUserID,
		ChangeType: strings.TrimSpace(req.ChangeType), IdempotencyKey: strings.TrimSpace(req.IdempotencyKey),
		Status: "pending",
	}
	if err := s.accessRepo.CreateSecurityApproval(ctx, approval); err != nil {
		return nil, err
	}
	return approval, nil
}

func (s *merchantAccessService) ApproveSecurityApproval(ctx context.Context, approverID, approverRole, merchantID, approvalID string, req domain.ApproveSecurityApprovalRequest) error {
	if s.accessRepo == nil {
		return errors.New("merchant access repository not wired")
	}
	switch strings.ToLower(strings.TrimSpace(approverRole)) {
	case "ops_security", "ops_admin", "finance_admin", "super_admin":
	default:
		return errors.New("role tidak berwenang menyetujui perubahan high-risk")
	}
	if strings.TrimSpace(req.ApprovalReference) == "" || len(strings.TrimSpace(req.ApprovalReference)) > 160 {
		return errors.New("approval_reference wajib diisi")
	}
	if _, err := uuid.Parse(approvalID); err != nil {
		return errors.New("approval_id tidak valid")
	}
	return s.accessRepo.ApproveSecurityApproval(ctx, merchantID, approvalID, approverID, strings.TrimSpace(req.ApprovalReference))
}
