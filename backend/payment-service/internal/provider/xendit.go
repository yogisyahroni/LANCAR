package provider

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
)

// XenditAdapter covers invoices, refunds and callbacks. Xendit does not sign
// the callback body; it sends a shared token, which must be compared in
// constant time and must fail closed when the token is not configured.
type XenditAdapter struct {
	baseURL       string
	apiKey        string
	callbackToken string
	client        *http.Client
}

type XenditConfig struct {
	BaseURL       string
	APIKey        string
	CallbackToken string
	Client        *http.Client
}

func NewXenditAdapter(config XenditConfig) (*XenditAdapter, error) {
	if err := requireProviderConfig("xendit base url", config.BaseURL); err != nil {
		return nil, err
	}
	if err := requireProviderConfig("xendit api key", config.APIKey); err != nil {
		return nil, err
	}
	client := config.Client
	if client == nil {
		client = defaultProviderClient()
	}
	return &XenditAdapter{
		baseURL:       strings.TrimRight(config.BaseURL, "/"),
		apiKey:        config.APIKey,
		callbackToken: config.CallbackToken,
		client:        client,
	}, nil
}

func (a *XenditAdapter) Name() string { return "xendit" }

func (a *XenditAdapter) Capabilities() map[Capability]bool {
	return map[Capability]bool{
		CapabilityCreate:    true,
		CapabilityRefund:    true,
		CapabilityWebhook:   true,
		CapabilityTokenize:  true,
		CapabilityChallenge: true,
	}
}

type xenditInvoice struct {
	ID         string `json:"id"`
	ExternalID string `json:"external_id"`
	InvoiceURL string `json:"invoice_url"`
	Status     string `json:"status"`
}

func (a *XenditAdapter) Create(ctx context.Context, request PaymentRequest) (PaymentResponse, error) {
	if strings.TrimSpace(request.IdempotencyKey) == "" {
		return PaymentResponse{}, ErrProviderIdempotencyRequired
	}
	body := map[string]any{
		"external_id":      firstNonEmpty(request.IntentID, request.OrderID, request.IdempotencyKey),
		"amount":           request.AmountMinor,
		"currency":         strings.ToUpper(request.Currency),
		"description":      "Tembus payment " + firstNonEmpty(request.IntentID, request.OrderID),
		"invoice_duration": 1800,
	}
	if request.PaymentMethod != "" {
		body["payment_methods"] = []string{request.PaymentMethod}
	}
	var result xenditInvoice
	headers := map[string]string{"api-key": a.apiKey, "Idempotency-key": request.IdempotencyKey}
	if err := doJSON(ctx, a.client, http.MethodPost, a.baseURL+"/v2/invoices", body, headers, &result); err != nil {
		return PaymentResponse{}, err
	}
	return PaymentResponse{
		ProviderReference: firstNonEmpty(result.ID, result.ExternalID),
		RawStatus:         result.Status,
		RequiresAction:    result.InvoiceURL != "",
		ActionURL:         result.InvoiceURL,
		RawPayload:        mustJSON(result),
	}, nil
}

func (a *XenditAdapter) Lookup(ctx context.Context, providerReference string) (PaymentResponse, error) {
	if strings.TrimSpace(providerReference) == "" {
		return PaymentResponse{}, ErrProviderReferenceRequired
	}
	var result xenditInvoice
	headers := map[string]string{"api-key": a.apiKey}
	if err := doJSON(ctx, a.client, http.MethodGet, a.baseURL+"/v2/invoices/"+providerReference, nil, headers, &result); err != nil {
		return PaymentResponse{}, err
	}
	return PaymentResponse{
		ProviderReference: firstNonEmpty(result.ID, providerReference),
		RawStatus:         result.Status,
		RawPayload:        mustJSON(result),
	}, nil
}

func (a *XenditAdapter) Refund(ctx context.Context, request RefundRequest) (RefundResponse, error) {
	if strings.TrimSpace(request.ProviderReference) == "" {
		return RefundResponse{}, ErrProviderReferenceRequired
	}
	if strings.TrimSpace(request.IdempotencyKey) == "" {
		return RefundResponse{}, ErrProviderIdempotencyRequired
	}
	body := map[string]any{
		"invoice_id":  request.ProviderReference,
		"amount":      request.AmountMinor,
		"currency":    strings.ToUpper(request.Currency),
		"reason":      "requested_by_tembus",
		"external_id": request.IdempotencyKey,
	}
	var result struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	headers := map[string]string{"api-key": a.apiKey, "Idempotency-key": request.IdempotencyKey}
	if err := doJSON(ctx, a.client, http.MethodPost, a.baseURL+"/refunds", body, headers, &result); err != nil {
		return RefundResponse{}, err
	}
	return RefundResponse{
		ProviderReference: firstNonEmpty(result.ID, request.ProviderReference),
		RawStatus:         result.Status,
		RawPayload:        mustJSON(result),
	}, nil
}

// VerifyWebhook compares the x-callback-token header value with the configured
// token. Both must be non-empty and the comparison is constant time.
func (a *XenditAdapter) VerifyWebhook(_ context.Context, request WebhookRequest) error {
	provided := strings.TrimSpace(request.Signature)
	expected := strings.TrimSpace(a.callbackToken)
	if provided == "" || expected == "" {
		return errors.New("xendit callback token is required")
	}
	if subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) != 1 {
		return errors.New("provider signature verification failed")
	}
	return nil
}
