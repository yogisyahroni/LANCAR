package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"tembus/merchant-service/internal/domain"

	"github.com/google/uuid"
)

func newSessionToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (s *merchantAccessService) CreateDeviceSession(ctx context.Context, userID, merchantID string, req domain.CreateMerchantDeviceSessionRequest) (*domain.MerchantDeviceSession, error) {
	if s.accessRepo == nil {
		return nil, errors.New("merchant access repository not wired")
	}
	if err := req.Validate(); err != nil {
		return nil, err
	}
	token, err := newSessionToken()
	if err != nil {
		return nil, err
	}
	ttl := 12 * time.Hour
	if req.TTLMinutes > 0 {
		ttl = time.Duration(req.TTLMinutes) * time.Minute
	}
	session, err := s.accessRepo.CreateDeviceSession(ctx, domain.MerchantSessionAuthorization{
		UserID: userID, MerchantID: merchantID, BranchID: req.BranchID,
		DeviceID: req.DeviceID, SessionToken: token,
	}, strings.TrimSpace(req.DeviceLabel), ttl)
	if err != nil {
		return nil, err
	}
	return session, nil
}

func (s *merchantAccessService) authorizeFromContext(ctx context.Context, userID, merchantID string, permission int) (*domain.MerchantDeviceSession, error) {
	if s.accessRepo == nil {
		return nil, errors.New("merchant access repository not wired")
	}
	access := domain.MerchantAccessFromContext(ctx)
	if strings.TrimSpace(access.SessionToken) == "" || strings.TrimSpace(access.BranchID) == "" || strings.TrimSpace(access.DeviceID) == "" {
		return nil, errors.New("merchant session, branch, dan device wajib diisi")
	}
	return s.accessRepo.AuthorizeDeviceSession(ctx, domain.MerchantSessionAuthorization{
		UserID: userID, MerchantID: merchantID, BranchID: access.BranchID,
		DeviceID: access.DeviceID, SessionToken: access.SessionToken,
		RequiredPermission: permission,
	})
}

func (s *merchantAccessService) AuthorizeDeviceSession(ctx context.Context, input domain.MerchantSessionAuthorization) (*domain.MerchantDeviceSession, error) {
	if s.accessRepo == nil {
		return nil, errors.New("merchant access repository not wired")
	}
	return s.accessRepo.AuthorizeDeviceSession(ctx, input)
}

func (s *merchantAccessService) RevokeDeviceSession(ctx context.Context, userID, merchantID, sessionID string) error {
	if s.accessRepo == nil {
		return errors.New("merchant access repository not wired")
	}
	if _, err := uuid.Parse(sessionID); err != nil {
		return errors.New("session_id tidak valid")
	}
	return s.accessRepo.RevokeDeviceSession(ctx, merchantID, userID, sessionID)
}
