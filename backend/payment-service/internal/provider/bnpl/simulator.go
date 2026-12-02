package bnpl

import (
	"context"
	"fmt"
	"strings"

	"tembus/payment-service/internal/domain"
)

// Simulator is the local financing partner used when no real partner sandbox
// is configured. It is deterministic: the same loan always yields the same
// partner reference, so tests and replays are stable.
type Simulator struct{}

func NewSimulator() *Simulator { return &Simulator{} }

func (s *Simulator) Name() string { return "simulator" }

func (s *Simulator) CreateLoan(_ context.Context, req domain.BnplPartnerLoanRequest) (domain.BnplPartnerLoanResult, error) {
	if req.AmountMinor <= 0 || req.TenorMonths <= 0 {
		return domain.BnplPartnerLoanResult{Approved: false, Reason: "INVALID_REQUEST"}, nil
	}
	return domain.BnplPartnerLoanResult{
		Approved:       true,
		PartnerLoanRef: "SIM-BNPL-" + strings.ToUpper(req.LoanID.String()),
	}, nil
}

func (s *Simulator) CancelLoan(_ context.Context, partnerLoanRef string, _ string) error {
	if partnerLoanRef == "" {
		return fmt.Errorf("simulator: partner loan ref is required")
	}
	return nil
}

func (s *Simulator) CaptureInstallment(_ context.Context, partnerLoanRef string, installmentRef string, amountMinor int64) error {
	if partnerLoanRef == "" || installmentRef == "" || amountMinor <= 0 {
		return fmt.Errorf("simulator: installment capture requires loan ref, installment ref and amount")
	}
	return nil
}

func (s *Simulator) HealthCheck(_ context.Context) error { return nil }
