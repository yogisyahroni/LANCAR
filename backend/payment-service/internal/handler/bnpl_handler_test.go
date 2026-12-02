package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"tembus/payment-service/internal/domain"
	"tembus/payment-service/internal/service"
)

// fakeBnplService lets the handler be exercised without a database. It returns
// whatever the test plants, so each assertion pins one boundary decision.
type fakeBnplService struct {
	view       *service.BnplLoanView
	createErr  error
	createdReq *service.BnplCreateLoanRequest
}

func (f *fakeBnplService) CheckEligibility(context.Context, domain.BnplEligibilityRequest) (*domain.BnplEligibilityDecision, error) {
	return &domain.BnplEligibilityDecision{Eligible: true}, nil
}

func (f *fakeBnplService) CreateLoan(_ context.Context, req service.BnplCreateLoanRequest) (*service.BnplLoanView, error) {
	f.createdReq = &req
	if f.createErr != nil {
		return nil, f.createErr
	}
	return f.view, nil
}

func (f *fakeBnplService) GetLoan(context.Context, uuid.UUID) (*service.BnplLoanView, error) {
	return f.view, nil
}

func (f *fakeBnplService) DisburseToMerchant(context.Context, uuid.UUID) (*domain.BnplMerchantDisbursement, error) {
	return &domain.BnplMerchantDisbursement{Status: "PAID"}, nil
}

func (f *fakeBnplService) RepayInstallment(context.Context, uuid.UUID, uuid.UUID, int64) (*domain.BnplInstallment, error) {
	return &domain.BnplInstallment{Status: "PAID"}, nil
}

func (f *fakeBnplService) MarkInstallmentOverdue(context.Context, uuid.UUID, uuid.UUID) (*domain.BnplDunningEvent, error) {
	return &domain.BnplDunningEvent{Stage: 1}, nil
}

func (f *fakeBnplService) CancelLoan(context.Context, uuid.UUID, string) error { return nil }

func newBnplTestMux(svc service.BnplService) *http.ServeMux {
	h := NewBnplHandler(svc)
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/bnpl/loans", h.CreateLoan)
	mux.HandleFunc("/api/v1/bnpl/loans/{id}", h.GetLoan)
	mux.HandleFunc("/api/internal/bnpl/loans/{id}/disbursements", h.InternalOnly(h.Disburse))
	return mux
}

func TestBnplHandlerRejectsMissingCustomerIdentity(t *testing.T) {
	mux := newBnplTestMux(&fakeBnplService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/bnpl/loans/"+uuid.NewString(), nil)
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

func TestBnplHandlerHidesAnotherCustomersLoan(t *testing.T) {
	owner := uuid.New()
	svc := &fakeBnplService{view: &service.BnplLoanView{Loan: domain.BnplLoan{CustomerID: owner}}}
	mux := newBnplTestMux(svc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/bnpl/loans/"+uuid.NewString(), nil)
	req.Header.Set("X-User-ID", uuid.NewString())
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 for a loan owned by another customer", rec.Code)
	}
}

func TestBnplHandlerRequiresIdempotencyKey(t *testing.T) {
	mux := newBnplTestMux(&fakeBnplService{})
	body := `{"market_code":"id-jk","currency":"IDR","amount_minor":500000,"tenor_months":3}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/bnpl/loans", strings.NewReader(body))
	req.Header.Set("X-User-ID", uuid.NewString())
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 without Idempotency-Key", rec.Code)
	}
}

func TestBnplHandlerMapsIneligibilityToUnprocessable(t *testing.T) {
	svc := &fakeBnplService{createErr: &service.BnplIneligibleError{
		Decision: domain.BnplEligibilityDecision{Eligible: false, Reason: "amount above limit"},
	}}
	mux := newBnplTestMux(svc)
	body := `{"market_code":"id-jk","currency":"IDR","amount_minor":999999999,"tenor_months":3}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/bnpl/loans", strings.NewReader(body))
	req.Header.Set("X-User-ID", uuid.NewString())
	req.Header.Set("Idempotency-Key", "bnpl-test-1")
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", rec.Code)
	}
	var payload struct {
		Decision domain.BnplEligibilityDecision `json:"decision"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.Decision.Reason != "amount above limit" {
		t.Fatalf("decision reason = %q, want server reason", payload.Decision.Reason)
	}
}

func TestBnplHandlerInternalRouteFailsClosedWithoutKey(t *testing.T) {
	t.Setenv("INTERNAL_PAYMENT_API_KEY", "internal-test-key")
	mux := newBnplTestMux(&fakeBnplService{})
	path := "/api/internal/bnpl/loans/" + uuid.NewString() + "/disbursements"

	req := httptest.NewRequest(http.MethodPost, path, nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 without internal key", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, path, nil)
	req.Header.Set("X-Internal-API-Key", "internal-test-key")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 with the configured internal key", rec.Code)
	}
}
