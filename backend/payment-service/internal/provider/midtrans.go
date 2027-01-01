package provider

import (
	"context"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

// MidtransAdapter wraps the Snap and Core API surfaces: Snap creates the
// payment page, Core answers status and refund, and the notification key is
// verified with the documented SHA-512 formula.
type MidtransAdapter struct {
	baseURL   string
	serverKey string
	client    *http.Client
}

type MidtransConfig struct {
	BaseURL   string
	ServerKey string
	Client    *http.Client
}

func NewMidtransAdapter(config MidtransConfig) (*MidtransAdapter, error) {
	if err := requireProviderConfig("midtrans base url", config.BaseURL); err != nil {
		return nil, err
	}
	if err := requireProviderConfig("midtrans server key", config.ServerKey); err != nil {
		return nil, err
	}
	client := config.Client
	if client == nil {
		client = defaultProviderClient()
	}
	return &MidtransAdapter{
		baseURL:   strings.TrimRight(config.BaseURL, "/"),
		serverKey: config.ServerKey,
		client:    client,
	}, nil
}

func (a *MidtransAdapter) Name() string { return "midtrans" }

func (a *MidtransAdapter) Capabilities() map[Capability]bool {
	return map[Capability]bool{
		CapabilityCreate:     true,
		CapabilityAuthorize:  true,
		CapabilityCapture:    true,
		CapabilityVoid:       true,
		CapabilityRefund:     true,
		CapabilityWebhook:    true,
		CapabilityChargeback: true,
	}
}

type midtransSnapResponse struct {
	Token       string `json:"token"`
	RedirectURL string `json:"redirect_url"`
	StatusCode  string `json:"status_code"`
}

type midtransStatusResponse struct {
	TransactionStatus string `json:"transaction_status"`
	StatusCode        string `json:"status_code"`
	GrossAmount       string `json:"gross_amount"`
	TransactionID     string `json:"transaction_id"`
	OrderID           string `json:"order_id"`
}

func (a *MidtransAdapter) Create(ctx context.Context, request PaymentRequest) (PaymentResponse, error) {
	if strings.TrimSpace(request.IdempotencyKey) == "" {
		return PaymentResponse{}, ErrProviderIdempotencyRequired
	}
	reference := firstNonEmpty(request.IntentID, request.OrderID)
	body := map[string]any{
		"transaction_details": map[string]any{
			"order_id":     reference,
			"gross_amount": request.AmountMinor,
		},
	}
	if request.PaymentMethod != "" {
		body["enabled_payments"] = []string{request.PaymentMethod}
	}
	var result midtransSnapResponse
	if err := doJSON(ctx, a.client, http.MethodPost, a.baseURL+"/snap/v1/transactions", body, a.authHeaders(), &result); err != nil {
		return PaymentResponse{}, err
	}
	return PaymentResponse{
		ProviderReference: reference,
		RawStatus:         "PENDING",
		RequiresAction:    result.RedirectURL != "",
		ActionURL:         result.RedirectURL,
		RawPayload:        mustJSON(result),
	}, nil
}

func (a *MidtransAdapter) Lookup(ctx context.Context, providerReference string) (PaymentResponse, error) {
	if strings.TrimSpace(providerReference) == "" {
		return PaymentResponse{}, ErrProviderReferenceRequired
	}
	var result midtransStatusResponse
	if err := doJSON(ctx, a.client, http.MethodGet, a.baseURL+"/v2/"+providerReference+"/status", nil, a.authHeaders(), &result); err != nil {
		return PaymentResponse{}, err
	}
	return PaymentResponse{
		ProviderReference: firstNonEmpty(result.TransactionID, providerReference),
		RawStatus:         result.TransactionStatus,
		RawPayload:        mustJSON(result),
	}, nil
}

func (a *MidtransAdapter) Refund(ctx context.Context, request RefundRequest) (RefundResponse, error) {
	if strings.TrimSpace(request.ProviderReference) == "" {
		return RefundResponse{}, ErrProviderReferenceRequired
	}
	if strings.TrimSpace(request.IdempotencyKey) == "" {
		return RefundResponse{}, ErrProviderIdempotencyRequired
	}
	body := map[string]any{
		"refund_key": request.IdempotencyKey,
		"amount":     request.AmountMinor,
	}
	var result midtransStatusResponse
	if err := doJSON(ctx, a.client, http.MethodPost, a.baseURL+"/v2/"+request.ProviderReference+"/refund", body, a.authHeaders(), &result); err != nil {
		return RefundResponse{}, err
	}
	return RefundResponse{
		ProviderReference: firstNonEmpty(result.TransactionID, request.ProviderReference),
		RawStatus:         result.TransactionStatus,
		RawPayload:        mustJSON(result),
	}, nil
}

// VerifyWebhook implements the Midtrans notification signature:
// SHA512(order_id + status_code + gross_amount + server_key).
func (a *MidtransAdapter) VerifyWebhook(_ context.Context, request WebhookRequest) error {
	if len(request.Payload) == 0 {
		return errors.New("midtrans notification payload is required")
	}
	var notification struct {
		OrderID      string `json:"order_id"`
		StatusCode   string `json:"status_code"`
		GrossAmount  string `json:"gross_amount"`
		SignatureKey string `json:"signature_key"`
	}
	// A real notification carries many more fields (transaction_id,
	// payment_type, fraud_status, ...), so only the signed subset is read.
	if err := json.Unmarshal(request.Payload, &notification); err != nil {
		return err
	}
	provided := strings.TrimSpace(request.Signature)
	if provided == "" {
		provided = strings.TrimSpace(notification.SignatureKey)
	}
	if provided == "" {
		return errors.New("midtrans signature is required")
	}
	expected := sha512Hex(notification.OrderID + notification.StatusCode + notification.GrossAmount + a.serverKey)
	if len(provided) != len(expected) || subtle.ConstantTimeCompare([]byte(strings.ToLower(provided)), []byte(expected)) != 1 {
		return errors.New("provider signature verification failed")
	}
	return nil
}

func (a *MidtransAdapter) authHeaders() map[string]string {
	return map[string]string{
		"Authorization": "Basic " + basicAuth(a.serverKey, ""),
	}
}

func sha512Hex(value string) string {
	digest := sha512.Sum512([]byte(value))
	return hex.EncodeToString(digest[:])
}
