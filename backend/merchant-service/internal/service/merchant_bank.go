package service

import (
	"context"
	"errors"
	"strings"
	"tembus/merchant-service/internal/domain"
)

// UpdateBankAccount — FB-114: update rekening bank merchant untuk payout.
// Semua field wajib. Rekening baru → bank_account_verified di-reset false
// sampai admin approve (verifikasi ulang).
func (s *merchantServiceImpl) UpdateBankAccount(ctx context.Context, userID string, req domain.UpdateBankAccountRequest) (*domain.Merchant, error) {
	m, err := s.requireOwnerMerchant(ctx, userID)
	if err != nil {
		return nil, err
	}
	if len(strings.TrimSpace(req.IdempotencyKey)) < 12 {
		return nil, errors.New("idempotency_key minimal 12 karakter untuk rekening payout")
	}
	if err := s.requireApprovedHighRisk(ctx, userID, m.ID, req.ApprovalID, "bank_account"); err != nil {
		return nil, err
	}
	bankName := strings.TrimSpace(req.BankName)
	accountNumber := strings.TrimSpace(req.BankAccountNumber)
	accountHolder := strings.TrimSpace(req.BankAccountHolder)
	if bankName == "" || accountNumber == "" || accountHolder == "" {
		return nil, errors.New("bank_name, bank_account_number, dan bank_account_holder wajib diisi")
	}
	if len(accountNumber) < 5 || len(accountNumber) > 30 {
		return nil, errors.New("nomor rekening tidak valid (5-30 digit)")
	}
	// Rekening berubah? Kalau sama persis, jangan reset verifikasi.
	changed := m.BankName == nil || m.BankAccountNumber == nil ||
		bankName != *ptrOr(m.BankName, "") || accountNumber != *ptrOr(m.BankAccountNumber, "") ||
		accountHolder != *ptrOr(m.BankAccountHolder, "")
	if err := s.merchantRepo.UpdateBankAccount(ctx, m.ID, domain.UpdateBankAccountRequest{
		BankName:          bankName,
		BankAccountNumber: accountNumber,
		BankAccountHolder: accountHolder,
		RekeningBankURL:   req.RekeningBankURL,
	}, changed); err != nil {
		return nil, err
	}
	return s.merchantRepo.GetByID(ctx, m.ID)
}

// ptrOr — helper kecil: return isi pointer atau fallback string.
func ptrOr(p *string, fallback string) *string {
	if p == nil {
		return &fallback
	}
	return p
}
