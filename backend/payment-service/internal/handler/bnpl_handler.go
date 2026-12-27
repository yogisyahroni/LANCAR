package handler

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"

	"github.com/google/uuid"

	"tembus/payment-service/internal/domain"
	"tembus/payment-service/internal/middleware"
	"tembus/payment-service/internal/service"
)

// BnplHandler exposes server-side eligibility and the loan lifecycle. Every
// figure in the request is validated against configured rules, never trusted.
type BnplHandler struct {
	svc service.BnplService
}

func NewBnplHandler(svc service.BnplService) *BnplHandler {
	return &BnplHandler{svc: svc}
}

func (h *BnplHandler) respondJSON(w http.ResponseWriter, data any, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func (h *BnplHandler) respondError(w http.ResponseWriter, message string, status int) {
	h.respondJSON(w, map[string]string{"error": message}, status)
}

// requireCustomer reads the identity the API gateway attaches after JWT
// verification and fails closed when it is absent or malformed.
func (h *BnplHandler) requireCustomer(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	raw := r.Header.Get("X-User-ID")
	if raw == "" {
		h.respondError(w, "Unauthorized", http.StatusUnauthorized)
		return uuid.Nil, false
	}
	customerID, err := uuid.Parse(raw)
	if err != nil || customerID == uuid.Nil {
		h.respondError(w, "Invalid User ID", http.StatusBadRequest)
		return uuid.Nil, false
	}
	return customerID, true
}

func decodeBnplBody(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		http.Error(w, `{"error":"Invalid request body"}`, http.StatusBadRequest)
		return false
	}
	return true
}

func (h *BnplHandler) CheckEligibility(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	customerID, ok := h.requireCustomer(w, r)
	if !ok {
		return
	}
	var body struct {
		MarketCode  string `json:"market_code"`
		Currency    string `json:"currency"`
		AmountMinor int64  `json:"amount_minor"`
		TenorMonths int    `json:"tenor_months"`
	}
	if !decodeBnplBody(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.MarketCode) == "" || len(body.Currency) != 3 || body.AmountMinor <= 0 || body.TenorMonths <= 0 {
		h.respondError(w, "market_code, 3-letter currency, positive amount_minor and tenor_months are required", http.StatusBadRequest)
		return
	}
	decision, err := h.svc.CheckEligibility(r.Context(), domain.BnplEligibilityRequest{
		CustomerID:  customerID,
		MarketCode:  body.MarketCode,
		Currency:    body.Currency,
		AmountMinor: body.AmountMinor,
		TenorMonths: body.TenorMonths,
	})
	if err != nil {
		h.respondError(w, "Eligibility check failed", http.StatusInternalServerError)
		return
	}
	h.respondJSON(w, decision, http.StatusOK)
}

func (h *BnplHandler) CreateLoan(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	customerID, ok := h.requireCustomer(w, r)
	if !ok {
		return
	}
	idempotencyKey := r.Header.Get("Idempotency-Key")
	if idempotencyKey == "" {
		idempotencyKey = r.Header.Get("X-Idempotency-Key")
	}
	if idempotencyKey == "" {
		h.respondError(w, "Idempotency-Key header is required", http.StatusBadRequest)
		return
	}
	var body struct {
		OrderID     *string `json:"order_id"`
		MerchantID  *string `json:"merchant_id"`
		MarketCode  string  `json:"market_code"`
		Currency    string  `json:"currency"`
		AmountMinor int64   `json:"amount_minor"`
		TenorMonths int     `json:"tenor_months"`
	}
	if !decodeBnplBody(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.MarketCode) == "" || len(body.Currency) != 3 || body.AmountMinor <= 0 || body.TenorMonths <= 0 {
		h.respondError(w, "market_code, 3-letter currency, positive amount_minor and tenor_months are required", http.StatusBadRequest)
		return
	}
	orderID, ok := parseOptionalUUID(w, body.OrderID, "order_id")
	if !ok {
		return
	}
	merchantID, ok := parseOptionalUUID(w, body.MerchantID, "merchant_id")
	if !ok {
		return
	}

	view, err := h.svc.CreateLoan(r.Context(), service.BnplCreateLoanRequest{
		IdempotencyKey: idempotencyKey,
		CustomerID:     customerID,
		OrderID:        orderID,
		MerchantID:     merchantID,
		MarketCode:     body.MarketCode,
		Currency:       body.Currency,
		AmountMinor:    body.AmountMinor,
		TenorMonths:    body.TenorMonths,
	})
	if err != nil {
		if errors.Is(err, domain.ErrBnplNotEligible) {
			var ineligible *service.BnplIneligibleError
			if errors.As(err, &ineligible) {
				h.respondJSON(w, map[string]any{
					"error":    "BNPL not eligible",
					"decision": ineligible.Decision,
				}, http.StatusUnprocessableEntity)
				return
			}
			h.respondError(w, "BNPL not eligible", http.StatusUnprocessableEntity)
			return
		}
		var invalidTransition error = domain.ErrBnplInvalidTransition
		if errors.Is(err, invalidTransition) {
			h.respondError(w, err.Error(), http.StatusConflict)
			return
		}
		h.respondError(w, "Unable to create BNPL loan", http.StatusInternalServerError)
		return
	}
	h.respondJSON(w, view, http.StatusCreated)
}

func (h *BnplHandler) GetLoan(w http.ResponseWriter, r *http.Request) {
	// Pembacaan: GET, bukan POST. Kontrak lama mencatat POST karena generator
	// menyimpulkan metode dari guard yang dulu tidak ada di sini.
	if !requireMethod(w, r, http.MethodGet) {
		return
	}
	customerID, ok := h.requireCustomer(w, r)
	if !ok {
		return
	}
	loanID, ok := parsePathUUID(w, r, "id")
	if !ok {
		return
	}
	view, err := h.svc.GetLoan(r.Context(), loanID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			h.respondError(w, "BNPL loan not found", http.StatusNotFound)
			return
		}
		h.respondError(w, "Unable to load BNPL loan", http.StatusInternalServerError)
		return
	}
	// A loan id is not a capability: another customer's loan must look absent.
	if view.Loan.CustomerID != customerID {
		h.respondError(w, "BNPL loan not found", http.StatusNotFound)
		return
	}
	h.respondJSON(w, view, http.StatusOK)
}

func (h *BnplHandler) CancelLoan(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	customerID, ok := h.requireCustomer(w, r)
	if !ok {
		return
	}
	loanID, ok := parsePathUUID(w, r, "id")
	if !ok {
		return
	}
	current, err := h.svc.GetLoan(r.Context(), loanID)
	if err != nil || current.Loan.CustomerID != customerID {
		h.respondError(w, "BNPL loan not found", http.StatusNotFound)
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if !decodeBnplBody(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.Reason) == "" {
		h.respondError(w, "reason is required", http.StatusBadRequest)
		return
	}
	if err := h.svc.CancelLoan(r.Context(), loanID, body.Reason); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			h.respondError(w, "BNPL loan not found", http.StatusNotFound)
			return
		}
		if errors.Is(err, domain.ErrBnplInvalidTransition) {
			h.respondError(w, err.Error(), http.StatusConflict)
			return
		}
		h.respondError(w, "Unable to cancel BNPL loan", http.StatusInternalServerError)
		return
	}
	h.respondJSON(w, map[string]string{"status": "CANCELLED"}, http.StatusOK)
}

func (h *BnplHandler) Disburse(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	loanID, ok := parsePathUUID(w, r, "id")
	if !ok {
		return
	}
	disbursement, err := h.svc.DisburseToMerchant(r.Context(), loanID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			h.respondError(w, "BNPL loan not found", http.StatusNotFound)
			return
		}
		if errors.Is(err, domain.ErrBnplInvalidTransition) {
			h.respondError(w, err.Error(), http.StatusConflict)
			return
		}
		h.respondError(w, "Unable to disburse BNPL loan", http.StatusInternalServerError)
		return
	}
	h.respondJSON(w, disbursement, http.StatusOK)
}

func (h *BnplHandler) RepayInstallment(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	loanID, ok := parsePathUUID(w, r, "id")
	if !ok {
		return
	}
	installmentID, ok := parsePathUUID(w, r, "installmentId")
	if !ok {
		return
	}
	var body struct {
		AmountMinor int64 `json:"amount_minor"`
	}
	if !decodeBnplBody(w, r, &body) {
		return
	}
	if body.AmountMinor <= 0 {
		h.respondError(w, "amount_minor must be positive", http.StatusBadRequest)
		return
	}
	installment, err := h.svc.RepayInstallment(r.Context(), loanID, installmentID, body.AmountMinor)
	if err != nil {
		switch {
		case errors.Is(err, sql.ErrNoRows):
			h.respondError(w, "BNPL installment not found", http.StatusNotFound)
		case errors.Is(err, domain.ErrBnplInvalidTransition):
			h.respondError(w, err.Error(), http.StatusConflict)
		default:
			// The local payment may already be committed; tell the caller the
			// partner leg needs reconciliation instead of implying no money moved.
			h.respondError(w, "Repayment recorded but partner capture needs reconciliation", http.StatusAccepted)
		}
		return
	}
	h.respondJSON(w, installment, http.StatusOK)
}

func (h *BnplHandler) MarkOverdue(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	loanID, ok := parsePathUUID(w, r, "id")
	if !ok {
		return
	}
	installmentID, ok := parsePathUUID(w, r, "installmentId")
	if !ok {
		return
	}
	event, err := h.svc.MarkInstallmentOverdue(r.Context(), loanID, installmentID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			h.respondError(w, "BNPL installment not found", http.StatusNotFound)
			return
		}
		if errors.Is(err, domain.ErrBnplInvalidTransition) {
			h.respondError(w, err.Error(), http.StatusConflict)
			return
		}
		h.respondError(w, "Unable to record overdue installment", http.StatusInternalServerError)
		return
	}
	h.respondJSON(w, event, http.StatusOK)
}

// internalOnly guards the merchant disbursement and dunning routes, which are
// service-to-service and must never be reachable with a customer token alone.
func (h *BnplHandler) InternalOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !middleware.RequireInternalAPIKey(
			r,
			os.Getenv("INTERNAL_PAYMENT_API_KEY"),
			r.Header.Get("X-Internal-API-Key"),
			"bnpl_internal",
		) {
			h.respondError(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func parsePathUUID(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
	value := r.PathValue(name)
	parsed, err := uuid.Parse(value)
	if err != nil || parsed == uuid.Nil {
		http.Error(w, `{"error":"Invalid identifier"}`, http.StatusBadRequest)
		return uuid.Nil, false
	}
	return parsed, true
}

func parseOptionalUUID(w http.ResponseWriter, raw *string, field string) (*uuid.UUID, bool) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil, true
	}
	parsed, err := uuid.Parse(*raw)
	if err != nil || parsed == uuid.Nil {
		http.Error(w, `{"error":"Invalid `+field+`"}`, http.StatusBadRequest)
		return nil, false
	}
	return &parsed, true
}
