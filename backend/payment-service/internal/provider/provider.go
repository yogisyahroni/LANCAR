package provider

import (
	"context"
	"net/http"
)

type Capability string

const (
	CapabilityCreate     Capability = "create"
	CapabilityAuthorize  Capability = "authorize"
	CapabilityCapture    Capability = "capture"
	CapabilityVoid       Capability = "void"
	CapabilityRefund     Capability = "refund"
	CapabilityTokenize   Capability = "tokenize"
	CapabilityChallenge  Capability = "challenge"
	CapabilityWebhook    Capability = "webhook"
	CapabilityChargeback Capability = "chargeback"
)

type PaymentRequest struct {
	IntentID       string
	OrderID        string
	AmountMinor    int64
	Currency       string
	MarketCode     string
	PaymentMethod  string
	IdempotencyKey string
	Token          string
}

type PaymentResponse struct {
	ProviderReference string
	RawStatus         string
	RequiresAction    bool
	ActionURL         string
	RawPayload        []byte
}

type RefundRequest struct {
	IntentID          string
	ProviderReference string
	AmountMinor       int64
	Currency          string
	IdempotencyKey    string
}

type RefundResponse struct {
	ProviderReference string
	RawStatus         string
	RawPayload        []byte
}

// WebhookRequest is the raw inbound provider notification plus the headers
// needed for provider-specific signature checks. Target is the path the
// provider signed; reverse proxies may rewrite the path before it reaches the
// payment service, so adapters verify against their configured target instead.
type WebhookRequest struct {
	Payload   []byte
	Signature string
	Header    http.Header
	Target    string
}

// Adapter is deliberately capability-oriented. Implementations must return
// ErrCapabilityUnsupported for operations the provider does not advertise;
// callers must not emulate a successful result.
type Adapter interface {
	Name() string
	Capabilities() map[Capability]bool
	Create(ctx context.Context, request PaymentRequest) (PaymentResponse, error)
	Lookup(ctx context.Context, providerReference string) (PaymentResponse, error)
	Refund(ctx context.Context, request RefundRequest) (RefundResponse, error)
	VerifyWebhook(ctx context.Context, request WebhookRequest) error
}
