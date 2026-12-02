package bnpl

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"tembus/payment-service/internal/domain"
)

func TestSimulatorCreateLoanIsDeterministicAndRejectsInvalidRequests(t *testing.T) {
	s := NewSimulator()
	loanID := uuid.New()

	first, err := s.CreateLoan(context.Background(), domain.BnplPartnerLoanRequest{LoanID: loanID, AmountMinor: 500000, TenorMonths: 3})
	if err != nil {
		t.Fatalf("CreateLoan: %v", err)
	}
	second, _ := s.CreateLoan(context.Background(), domain.BnplPartnerLoanRequest{LoanID: loanID, AmountMinor: 500000, TenorMonths: 3})
	if !first.Approved || first.PartnerLoanRef != second.PartnerLoanRef {
		t.Fatalf("expected stable approval, got %q then %q", first.PartnerLoanRef, second.PartnerLoanRef)
	}
	if !strings.Contains(first.PartnerLoanRef, strings.ToUpper(loanID.String())) {
		t.Fatalf("partner ref %q does not carry the loan id", first.PartnerLoanRef)
	}

	rejected, err := s.CreateLoan(context.Background(), domain.BnplPartnerLoanRequest{LoanID: loanID})
	if err != nil {
		t.Fatalf("CreateLoan invalid: %v", err)
	}
	if rejected.Approved || rejected.Reason != "INVALID_REQUEST" {
		t.Fatalf("expected INVALID_REQUEST, got %+v", rejected)
	}
}

func TestSimulatorRequiresReferences(t *testing.T) {
	s := NewSimulator()
	ctx := context.Background()

	if err := s.CancelLoan(ctx, "", "reason"); err == nil {
		t.Fatal("expected CancelLoan to reject an empty partner loan ref")
	}
	if err := s.CaptureInstallment(ctx, "SIM-1", "", 1000); err == nil {
		t.Fatal("expected CaptureInstallment to reject an empty installment ref")
	}
	if err := s.CaptureInstallment(ctx, "SIM-1", "INST-1", 0); err == nil {
		t.Fatal("expected CaptureInstallment to reject a non-positive amount")
	}
	if err := s.CaptureInstallment(ctx, "SIM-1", "INST-1", 1000); err != nil {
		t.Fatalf("CaptureInstallment valid: %v", err)
	}
	if err := s.HealthCheck(ctx); err != nil {
		t.Fatalf("HealthCheck: %v", err)
	}
}
