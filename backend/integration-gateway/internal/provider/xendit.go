package provider

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"tembus/integration-gateway/internal/domain"
	"time"
)

type XenditProvider struct {
	secretKey  string
	httpClient *http.Client
	cb         *CircuitBreaker
}

func NewXenditProvider() *XenditProvider {
	fail, succ, to := getCircuitBreakerConfig("XENDIT")
	return &XenditProvider{
		secretKey:  os.Getenv("XENDIT_SECRET_KEY"),
		httpClient: &http.Client{Timeout: 15 * time.Second},
		cb:         NewCircuitBreaker("xendit_api", fail, succ, to),
	}
}

func (x *XenditProvider) breakerOutcome(err error, statusCode int) {
	if err != nil || statusCode >= 500 {
		x.cb.RecordFailure()
	} else {
		x.cb.RecordSuccess()
	}
	if x.cb.State() == "open" {
		slog.Warn("provider_circuit_open", "provider", "xendit", "breaker", "xendit_api", "state", x.cb.State())
	}
}

func (x *XenditProvider) CreateInvoice(ctx context.Context, req domain.InvoiceRequest) (*domain.InvoiceResponse, error) {
	if x.secretKey == "" {
		return nil, errors.New("XENDIT_SECRET_KEY is not configured")
	}

	payload := map[string]any{
		"external_id": req.ReferenceID,
		"amount":      req.Amount,
		"payer_email": req.CustomerEmail,
		"description": req.Description,
		"customer": map[string]any{
			"given_names": req.CustomerName,
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.xendit.co/v2/invoices", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}

	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(x.secretKey+":")))

	if err := x.cb.Allow(); err != nil {
		return nil, fmt.Errorf("xendit create invoice circuit open: %w", err)
	}
	resp, err := x.httpClient.Do(httpReq)
	if err != nil {
		x.breakerOutcome(err, 0)
		return nil, fmt.Errorf("xendit create invoice request failed: %w", err)
	}
	defer resp.Body.Close()
	x.breakerOutcome(nil, resp.StatusCode)

	var data struct {
		ID         string `json:"id"`
		InvoiceURL string `json:"invoice_url"`
		ErrorCode  string `json:"error_code"`
		Message    string `json:"message"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, fmt.Errorf("failed to parse xendit response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("xendit rejected invoice: %s - %s", data.ErrorCode, data.Message)
	}

	return &domain.InvoiceResponse{
		Token:      data.ID,
		InvoiceURL: data.InvoiceURL,
	}, nil
}

func (x *XenditProvider) CreateDisbursement(ctx context.Context, req domain.DisbursementRequest) (*domain.DisbursementResponse, error) {
	if x.secretKey == "" {
		return nil, errors.New("XENDIT_SECRET_KEY is not configured")
	}

	payload := map[string]any{
		"external_id":         req.ReferenceID,
		"amount":              req.Amount,
		"bank_code":           req.BeneficiaryBank,
		"account_holder_name": req.BeneficiaryName,
		"account_number":      req.BeneficiaryAccount,
		"description":         req.Notes,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.xendit.co/disbursements", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}

	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(x.secretKey+":")))
	httpReq.Header.Set("X-Idempotency-Key", req.ReferenceID)

	if err := x.cb.Allow(); err != nil {
		return nil, fmt.Errorf("xendit disbursement circuit open: %w", err)
	}
	resp, err := x.httpClient.Do(httpReq)
	if err != nil {
		x.breakerOutcome(err, 0)
		return nil, fmt.Errorf("xendit disbursement request failed: %w", err)
	}
	defer resp.Body.Close()
	x.breakerOutcome(nil, resp.StatusCode)

	var data struct {
		ID        string `json:"id"`
		Status    string `json:"status"`
		ErrorCode string `json:"error_code"`
		Message   string `json:"message"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, fmt.Errorf("failed to parse xendit response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("xendit rejected disbursement: %s - %s", data.ErrorCode, data.Message)
	}

	return &domain.DisbursementResponse{
		Status:      data.Status,
		ReferenceID: data.ID,
	}, nil
}

// QueryDisbursement resolves an ambiguous create response without issuing a
// second transfer. Xendit identifies the transfer by the provider id returned
// by create; the external id is accepted as a fallback for older responses.
func (x *XenditProvider) QueryDisbursement(ctx context.Context, query domain.DisbursementQuery) (*domain.DisbursementResponse, error) {
	referenceID := strings.TrimSpace(query.ReferenceID)
	if x.secretKey == "" {
		return nil, errors.New("XENDIT_SECRET_KEY is not configured")
	}
	if strings.TrimSpace(referenceID) == "" {
		return nil, errors.New("disbursement reference is required")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.xendit.co/disbursements/"+url.PathEscape(referenceID), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(x.secretKey+":")))
	if err := x.cb.Allow(); err != nil {
		return nil, fmt.Errorf("xendit disbursement query circuit open: %w", err)
	}
	resp, err := x.httpClient.Do(req)
	if err != nil {
		x.breakerOutcome(err, 0)
		return nil, fmt.Errorf("xendit disbursement query failed: %w", err)
	}
	defer resp.Body.Close()
	x.breakerOutcome(nil, resp.StatusCode)
	var data struct {
		ID         string `json:"id"`
		ExternalID string `json:"external_id"`
		Status     string `json:"status"`
		ErrorCode  string `json:"error_code"`
		Message    string `json:"message"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, fmt.Errorf("failed to parse xendit disbursement status: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("xendit disbursement query rejected: %s - %s", data.ErrorCode, data.Message)
	}
	return &domain.DisbursementResponse{Status: data.Status, ReferenceID: firstNonEmptyDisbursement(data.ID, data.ExternalID)}, nil
}

func firstNonEmptyDisbursement(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
