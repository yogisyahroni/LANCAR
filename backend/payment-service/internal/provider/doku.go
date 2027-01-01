package provider

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// defaultDokuReplayWindow is an internal anti-replay policy, not a DOKU
// documented limit (UNVERIFIED/ILLUSTRATIVE). Override with
// DOKU_WEBHOOK_REPLAY_WINDOW_SECONDS.
const defaultDokuReplayWindow = 300 * time.Second

// DokuAdapter integrates Doku JAPI as the third acquirer. Doku signs every
// request with HMAC-SHA256 over a documented multi-line header component and
// signs notifications with the same key over that component.
type DokuAdapter struct {
	baseURL       string
	clientID      string
	secretKey     string
	requestTarget string
	replayWindow  time.Duration
	client        *http.Client
	now           func() time.Time
}

type DokuConfig struct {
	BaseURL   string
	ClientID  string
	SecretKey string
	// RequestTarget is the public notification path DOKU signs in
	// Request-Target (for example /api/v1/payments/doku). Empty fails closed.
	RequestTarget string
	ReplayWindow  time.Duration
	Now           func() time.Time
	Client        *http.Client
}

func NewDokuAdapter(config DokuConfig) (*DokuAdapter, error) {
	if err := requireProviderConfig("doku base url", config.BaseURL); err != nil {
		return nil, err
	}
	if err := requireProviderConfig("doku client id", config.ClientID); err != nil {
		return nil, err
	}
	if err := requireProviderConfig("doku secret key", config.SecretKey); err != nil {
		return nil, err
	}
	client := config.Client
	if client == nil {
		client = defaultProviderClient()
	}
	nowFn := config.Now
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	replayWindow := config.ReplayWindow
	if replayWindow <= 0 {
		replayWindow = defaultDokuReplayWindow
	}
	target := strings.TrimSpace(config.RequestTarget)
	if target != "" && !strings.HasPrefix(target, "/") {
		target = "/" + target
	}
	return &DokuAdapter{
		baseURL:       strings.TrimRight(config.BaseURL, "/"),
		clientID:      config.ClientID,
		secretKey:     config.SecretKey,
		requestTarget: target,
		replayWindow:  replayWindow,
		client:        client,
		now:           nowFn,
	}, nil
}

func (a *DokuAdapter) Name() string { return "doku" }

func (a *DokuAdapter) Capabilities() map[Capability]bool {
	return map[Capability]bool{
		CapabilityCreate:     true,
		CapabilityAuthorize:  true,
		CapabilityRefund:     true,
		CapabilityWebhook:    true,
		CapabilityChargeback: true,
	}
}

type dokuPayload struct {
	Order struct {
		InvoiceNumber string `json:"invoice_number"`
		Amount        int64  `json:"amount"`
		Currency      string `json:"currency"`
	} `json:"order"`
	Payment struct {
		PaymentMethodTypes []string `json:"payment_method_types,omitempty"`
	} `json:"payment,omitempty"`
	Customer struct {
		ID string `json:"id,omitempty"`
	} `json:"customer,omitempty"`
}

type dokuResult struct {
	Order struct {
		InvoiceNumber string `json:"invoice_number"`
		Status        string `json:"status"`
	} `json:"order"`
	Payment struct {
		URL           string `json:"url"`
		InvoiceNumber string `json:"invoice_number"`
		Status        string `json:"status"`
	} `json:"payment"`
	Transaction struct {
		Status string `json:"status"`
	} `json:"transaction"`
	Refund struct {
		RefundID string `json:"refund_id"`
		Status   string `json:"status"`
	} `json:"refund"`
}

type dokuEnvelope struct {
	Response *dokuResult `json:"response"`
	dokuResult
}

func (e dokuEnvelope) pick() dokuResult {
	if e.Response != nil {
		return *e.Response
	}
	return e.dokuResult
}

func (a *DokuAdapter) Create(ctx context.Context, request PaymentRequest) (PaymentResponse, error) {
	if !Supports(a, CapabilityCreate) {
		return PaymentResponse{}, ErrCapabilityUnsupported
	}
	if strings.TrimSpace(request.IdempotencyKey) == "" {
		return PaymentResponse{}, ErrProviderIdempotencyRequired
	}
	reference := dokuReference(request)
	payload := dokuPayload{}
	payload.Order.InvoiceNumber = reference
	payload.Order.Amount = request.AmountMinor
	payload.Order.Currency = strings.ToUpper(request.Currency)
	if request.PaymentMethod != "" {
		payload.Payment.PaymentMethodTypes = []string{strings.ToLower(request.PaymentMethod)}
	}
	payload.Customer.ID = request.IntentID

	var result dokuEnvelope
	if err := a.call(ctx, http.MethodPost, "/checkout/v1/payment", payload, &result); err != nil {
		return PaymentResponse{}, err
	}
	picked := result.pick()
	rawStatus := firstNonEmpty(picked.Transaction.Status, picked.Payment.Status, picked.Order.Status)
	return PaymentResponse{
		ProviderReference: reference,
		RawStatus:         rawStatus,
		RequiresAction:    picked.Payment.URL != "",
		ActionURL:         picked.Payment.URL,
		RawPayload:        mustJSON(result),
	}, nil
}

func (a *DokuAdapter) Lookup(ctx context.Context, providerReference string) (PaymentResponse, error) {
	if strings.TrimSpace(providerReference) == "" {
		return PaymentResponse{}, ErrProviderReferenceRequired
	}
	var result dokuEnvelope
	path := "/orders/v1/status/" + providerReference
	if err := a.call(ctx, http.MethodGet, path, nil, &result); err != nil {
		return PaymentResponse{}, err
	}
	picked := result.pick()
	return PaymentResponse{
		ProviderReference: providerReference,
		RawStatus:         firstNonEmpty(picked.Transaction.Status, picked.Order.Status),
		RawPayload:        mustJSON(result),
	}, nil
}

func (a *DokuAdapter) Refund(ctx context.Context, request RefundRequest) (RefundResponse, error) {
	if !Supports(a, CapabilityRefund) {
		return RefundResponse{}, ErrCapabilityUnsupported
	}
	if strings.TrimSpace(request.ProviderReference) == "" {
		return RefundResponse{}, ErrProviderReferenceRequired
	}
	if strings.TrimSpace(request.IdempotencyKey) == "" {
		return RefundResponse{}, ErrProviderIdempotencyRequired
	}
	body := map[string]any{
		"invoice_number": request.ProviderReference,
		"amount":         request.AmountMinor,
		"currency":       strings.ToUpper(request.Currency),
		"refund_id":      request.IdempotencyKey,
	}
	var result dokuEnvelope
	if err := a.call(ctx, http.MethodPost, "/orders/v1/refunds", body, &result); err != nil {
		return RefundResponse{}, err
	}
	picked := result.pick()
	return RefundResponse{
		ProviderReference: firstNonEmpty(picked.Refund.RefundID, request.ProviderReference),
		RawStatus:         picked.Refund.Status,
		RawPayload:        mustJSON(result),
	}, nil
}

func (a *DokuAdapter) call(ctx context.Context, method, path string, body any, out any) error {
	requestID := strings.ReplaceAll(newProviderRequestID(), "-", "")
	timestamp := a.now().Format(time.RFC3339)
	digestSource := []byte{}
	if body != nil {
		digestSource = mustJSON(body)
	}
	digest := sha256.Sum256(digestSource)
	component := dokuSignatureComponent(a.clientID, requestID, timestamp, path, base64.StdEncoding.EncodeToString(digest[:]))
	headers := map[string]string{
		"Client-Id":         a.clientID,
		"Request-Id":        requestID,
		"Request-Timestamp": timestamp,
		"Signature":         "HMACSHA256=" + signDokuComponent(a.secretKey, component),
	}
	return doJSON(ctx, a.client, method, a.baseURL+path, body, headers, out)
}

func dokuReference(request PaymentRequest) string {
	if strings.TrimSpace(request.IntentID) != "" {
		return request.IntentID
	}
	return "intent-" + strconv.FormatInt(request.AmountMinor, 10)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
