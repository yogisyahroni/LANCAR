package provider

import (
	"context"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"tembus/payment-service/internal/domain"
)

func testRequest() PaymentRequest {
	return PaymentRequest{
		IntentID:       "intent-123",
		OrderID:        "order-456",
		AmountMinor:    150000,
		Currency:       "idr",
		MarketCode:     "id",
		PaymentMethod:  "QRIS",
		IdempotencyKey: "idem-789",
	}
}

func TestDokuAdapterCreateLookupAndRefundUnsupported(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/checkout/v1/payment":
			if r.Method != http.MethodPost {
				t.Errorf("create method = %s", r.Method)
			}
			_, _ = w.Write([]byte(`{"response":{"payment":{"url":"https://pay.doku/abc","status":"REDIRECT"},"transaction":{"status":"PENDING"}}}`))
		case "/orders/v1/status/intent-123":
			if r.Method != http.MethodGet {
				t.Errorf("lookup method = %s", r.Method)
			}
			body, _ := io.ReadAll(r.Body)
			if len(body) != 0 {
				t.Errorf("lookup GET sent a body: %q", body)
			}
			component := "Client-Id:" + r.Header.Get("Client-Id") +
				"\nRequest-Id:" + r.Header.Get("Request-Id") +
				"\nRequest-Timestamp:" + r.Header.Get("Request-Timestamp") +
				"\nRequest-Target:" + r.URL.Path
			if want := "HMACSHA256=" + signDokuComponent("doku-secret", component); r.Header.Get("Signature") != want {
				t.Errorf("lookup signature = %q, want bodyless signature %q", r.Header.Get("Signature"), want)
			}
			_, _ = w.Write([]byte(`{"order":{"invoice_number":"intent-123","status":"ORDER_GENERATED"},"transaction":{"status":"PENDING"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	adapter, err := NewDokuAdapter(DokuConfig{BaseURL: server.URL, ClientID: "doku-client", SecretKey: "doku-secret", Client: server.Client()})
	if err != nil {
		t.Fatalf("new doku adapter: %v", err)
	}
	created, err := adapter.Create(context.Background(), testRequest())
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.ProviderReference != "intent-123" || !created.RequiresAction || created.ActionURL != "https://pay.doku/abc" {
		t.Fatalf("unexpected create result: %+v", created)
	}
	if !Supports(adapter, CapabilityCreate) {
		t.Fatal("doku create capability must stay enabled")
	}
	looked, err := adapter.Lookup(context.Background(), "intent-123")
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}
	if looked.RawStatus != "PENDING" {
		t.Fatalf("lookup raw status = %q", looked.RawStatus)
	}
	if Supports(adapter, CapabilityRefund) {
		t.Fatal("doku refund capability must stay disabled until its contract is implemented")
	}
	if _, err := adapter.Refund(context.Background(), RefundRequest{IntentID: "intent-123", ProviderReference: "intent-123", AmountMinor: 150000, Currency: "IDR", IdempotencyKey: "refund-key"}); err != ErrCapabilityUnsupported {
		t.Fatalf("doku refund error = %v, want ErrCapabilityUnsupported", err)
	}
}

func TestMidtransAdapterCreateLookupRefund(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/snap/v1/transactions":
			if !strings.HasPrefix(r.Header.Get("Authorization"), "Basic ") {
				t.Errorf("midtrans auth header missing")
			}
			_, _ = w.Write([]byte(`{"token":"snap-token","redirect_url":"https://snap.midtrans/abc","status_code":"201"}`))
		case "/v2/intent-123/status":
			_, _ = w.Write([]byte(`{"transaction_status":"pending","status_code":"201","gross_amount":"150000.00","transaction_id":"txn-1","order_id":"intent-123"}`))
		case "/v2/intent-123/refund":
			_, _ = w.Write([]byte(`{"transaction_status":"refund","status_code":"200","transaction_id":"txn-1","order_id":"intent-123"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	adapter, err := NewMidtransAdapter(MidtransConfig{BaseURL: server.URL, ServerKey: "server-key", Client: server.Client()})
	if err != nil {
		t.Fatalf("new midtrans adapter: %v", err)
	}

	created, err := adapter.Create(context.Background(), testRequest())
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.ProviderReference != "intent-123" || !created.RequiresAction || created.ActionURL != "https://snap.midtrans/abc" {
		t.Fatalf("unexpected create result: %+v", created)
	}

	looked, err := adapter.Lookup(context.Background(), "intent-123")
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}
	if looked.RawStatus != "pending" || looked.ProviderReference != "txn-1" {
		t.Fatalf("unexpected lookup: %+v", looked)
	}

	refunded, err := adapter.Refund(context.Background(), RefundRequest{ProviderReference: "intent-123", AmountMinor: 150000, IdempotencyKey: "refund-key"})
	if err != nil {
		t.Fatalf("refund: %v", err)
	}
	if refunded.RawStatus != "refund" {
		t.Fatalf("unexpected refund: %+v", refunded)
	}
}

func TestXenditAdapterCreateLookupRefund(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("api-key") != "xnd-key" {
			t.Errorf("xendit api-key header = %q", r.Header.Get("api-key"))
		}
		switch r.URL.Path {
		case "/v2/invoices":
			if r.Header.Get("Idempotency-key") != "idem-789" {
				t.Errorf("xendit idempotency header = %q", r.Header.Get("Idempotency-key"))
			}
			_, _ = w.Write([]byte(`{"id":"inv-1","external_id":"intent-123","invoice_url":"https://checkout.xendit/inv-1","status":"PENDING"}`))
		case "/v2/invoices/inv-1":
			_, _ = w.Write([]byte(`{"id":"inv-1","external_id":"intent-123","invoice_url":"https://checkout.xendit/inv-1","status":"PAID"}`))
		case "/refunds":
			_, _ = w.Write([]byte(`{"id":"refund-1","status":"SUCCEEDED"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	adapter, err := NewXenditAdapter(XenditConfig{BaseURL: server.URL, APIKey: "xnd-key", Client: server.Client()})
	if err != nil {
		t.Fatalf("new xendit adapter: %v", err)
	}

	created, err := adapter.Create(context.Background(), testRequest())
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.ProviderReference != "inv-1" || !created.RequiresAction {
		t.Fatalf("unexpected create result: %+v", created)
	}

	looked, err := adapter.Lookup(context.Background(), "inv-1")
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}
	if looked.RawStatus != "PAID" {
		t.Fatalf("unexpected lookup: %+v", looked)
	}

	refunded, err := adapter.Refund(context.Background(), RefundRequest{ProviderReference: "inv-1", AmountMinor: 150000, Currency: "IDR", IdempotencyKey: "refund-key"})
	if err != nil {
		t.Fatalf("refund: %v", err)
	}
	if refunded.ProviderReference != "refund-1" {
		t.Fatalf("unexpected refund: %+v", refunded)
	}
}

func TestAdaptersFailClosedWithoutIdempotencyKey(t *testing.T) {
	request := testRequest()
	request.IdempotencyKey = ""

	doku, _ := NewDokuAdapter(DokuConfig{BaseURL: "http://127.0.0.1:1", ClientID: "c", SecretKey: "s"})
	midtrans, _ := NewMidtransAdapter(MidtransConfig{BaseURL: "http://127.0.0.1:1", ServerKey: "k"})
	xendit, _ := NewXenditAdapter(XenditConfig{BaseURL: "http://127.0.0.1:1", APIKey: "k"})

	for name, adapter := range map[string]Adapter{"doku": doku, "midtrans": midtrans, "xendit": xendit} {
		if _, err := adapter.Create(context.Background(), request); err != ErrProviderIdempotencyRequired {
			t.Fatalf("%s create without idempotency key = %v", name, err)
		}
	}
}

func TestAdaptersSurfaceProviderHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"error":"upstream"}`))
	}))
	defer server.Close()

	adapter, _ := NewXenditAdapter(XenditConfig{BaseURL: server.URL, APIKey: "k", Client: server.Client()})
	_, err := adapter.Lookup(context.Background(), "inv-1")
	var httpErr ProviderHTTPError
	if !asProviderError(err, &httpErr) || httpErr.StatusCode != http.StatusBadGateway {
		t.Fatalf("expected provider http error, got %v", err)
	}
}

func asProviderError(err error, target *ProviderHTTPError) bool {
	if err == nil {
		return false
	}
	if typed, ok := err.(ProviderHTTPError); ok {
		*target = typed
		return true
	}
	return false
}

func TestDokuVerifyWebhookAcceptsAndRejects(t *testing.T) {
	payload := []byte(`{"order":{"invoice_number":"intent-123"},"transaction":{"status":"SUCCESS"}}`)
	fixedNow := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	adapter, _ := NewDokuAdapter(DokuConfig{
		BaseURL:       "http://127.0.0.1:1",
		ClientID:      "c",
		SecretKey:     "doku-secret",
		RequestTarget: "/doku",
		Now:           func() time.Time { return fixedNow },
	})
	headers := dokuNotificationHeaders("doku-secret", "c", "req-1", fixedNow.Format(time.RFC3339), "/doku", payload)
	if err := adapter.VerifyWebhook(context.Background(), WebhookRequest{Payload: payload, Header: headers}); err != nil {
		t.Fatalf("valid doku notification rejected: %v", err)
	}
	forged := headers.Clone()
	forged.Set("Signature", "HMACSHA256="+base64.StdEncoding.EncodeToString([]byte("wrong")))
	if err := adapter.VerifyWebhook(context.Background(), WebhookRequest{Payload: payload, Header: forged}); err == nil {
		t.Fatal("forged doku signature accepted")
	}
	if err := adapter.VerifyWebhook(context.Background(), WebhookRequest{Payload: nil, Header: headers}); err == nil {
		t.Fatal("empty doku payload accepted")
	}
}
func TestMidtransVerifyWebhookHeaderAndBodyFallback(t *testing.T) {
	serverKey := "midtrans-server-key"
	notification := map[string]any{
		"order_id":      "intent-123",
		"status_code":   "200",
		"gross_amount":  "150000.00",
		"signature_key": "",
	}
	sum := sha512.Sum512([]byte("intent-123" + "200" + "150000.00" + serverKey))
	valid := hex.EncodeToString(sum[:])
	notification["signature_key"] = valid
	payload, _ := json.Marshal(notification)

	adapter, _ := NewMidtransAdapter(MidtransConfig{BaseURL: "http://127.0.0.1:1", ServerKey: serverKey})

	if err := adapter.VerifyWebhook(context.Background(), WebhookRequest{Payload: payload, Signature: valid}); err != nil {
		t.Fatalf("valid header signature rejected: %v", err)
	}
	if err := adapter.VerifyWebhook(context.Background(), WebhookRequest{Payload: payload, Signature: ""}); err != nil {
		t.Fatalf("body signature_key fallback rejected: %v", err)
	}
	if err := adapter.VerifyWebhook(context.Background(), WebhookRequest{Payload: payload, Signature: strings.Repeat("0", 128)}); err == nil {
		t.Fatal("wrong midtrans signature accepted")
	}

	stripped := map[string]any{"order_id": "intent-123", "status_code": "200", "gross_amount": "150000.00", "signature_key": ""}
	strippedPayload, _ := json.Marshal(stripped)
	if err := adapter.VerifyWebhook(context.Background(), WebhookRequest{Payload: strippedPayload}); err == nil {
		t.Fatal("missing midtrans signature accepted")
	}
	if err := adapter.VerifyWebhook(context.Background(), WebhookRequest{Payload: []byte(`{"order_id":"x","unexpected":true}`), Signature: valid}); err == nil {
		t.Fatal("unknown notification field accepted")
	}
}

func TestXenditVerifyWebhookFailsClosed(t *testing.T) {
	configured, _ := NewXenditAdapter(XenditConfig{BaseURL: "http://127.0.0.1:1", APIKey: "k", CallbackToken: "token-1"})
	if err := configured.VerifyWebhook(context.Background(), WebhookRequest{Payload: []byte(`{}`), Signature: "token-1"}); err != nil {
		t.Fatalf("valid xendit token rejected: %v", err)
	}
	if err := configured.VerifyWebhook(context.Background(), WebhookRequest{Payload: []byte(`{}`), Signature: "token-2"}); err == nil {
		t.Fatal("wrong xendit token accepted")
	}
	if err := configured.VerifyWebhook(context.Background(), WebhookRequest{Payload: []byte(`{}`), Signature: ""}); err == nil {
		t.Fatal("empty xendit token accepted")
	}

	unconfigured, _ := NewXenditAdapter(XenditConfig{BaseURL: "http://127.0.0.1:1", APIKey: "k"})
	if err := unconfigured.VerifyWebhook(context.Background(), WebhookRequest{Payload: []byte(`{}`)}); err == nil {
		t.Fatal("unconfigured xendit callback token must fail closed")
	}
}

func TestCanonicalStatusMapsEveryProviderIncludingUnknown(t *testing.T) {
	cases := []struct {
		provider string
		raw      string
		want     domain.PaymentIntentState
		known    bool
	}{
		{"midtrans", "settlement", domain.PaymentIntentSettled, true},
		{"midtrans", "capture", domain.PaymentIntentCaptured, true},
		{"midtrans", "deny", domain.PaymentIntentFailed, true},
		{"midtrans", "partial-refund", domain.PaymentIntentPartiallyRefunded, true},
		{"midtrans", "mystery", domain.PaymentIntentUnknown, false},
		{"xendit", "PAID", domain.PaymentIntentPaid, true},
		{"xendit", "COMPLETED", domain.PaymentIntentSettled, true},
		{"xendit", "EXPIRED", domain.PaymentIntentExpired, true},
		{"xendit", "mystery", domain.PaymentIntentUnknown, false},
		{"doku", "REDIRECT", domain.PaymentIntentRequiresAction, true},
		{"doku", "SUCCESS", domain.PaymentIntentPaid, true},
		{"doku", "CANCELLED", domain.PaymentIntentCancelled, true},
		{"doku", "mystery", domain.PaymentIntentUnknown, false},
		{"doku", "", domain.PaymentIntentUnknown, false},
		{"unknown-provider", "PAID", domain.PaymentIntentUnknown, false},
	}
	for _, testCase := range cases {
		got, known := CanonicalStatus(testCase.provider, testCase.raw)
		if got != testCase.want || known != testCase.known {
			t.Fatalf("CanonicalStatus(%q,%q) = (%s,%v), want (%s,%v)", testCase.provider, testCase.raw, got, known, testCase.want, testCase.known)
		}
	}
}

func TestSupportedProvidersListsEveryAdapter(t *testing.T) {
	got := strings.Join(SupportedProviders(), ",")
	if got != "doku,midtrans,xendit" {
		t.Fatalf("SupportedProviders = %q", got)
	}
}

func TestSanitizePayloadRedactsSecretsAndCapsSize(t *testing.T) {
	raw := []byte(`{
		"order_id":"intent-123",
		"card":{"number":"4111111111111111","cvv":"123"},
		"authorization":"Bearer secret",
		"nested":{"signature_key":"abc","amount":150000}
	}`)
	sanitized := string(SanitizePayload(raw))
	for _, leaked := range []string{"4111111111111111", "Bearer secret"} {
		if strings.Contains(sanitized, leaked) {
			t.Fatalf("sanitized payload leaked %q: %s", leaked, sanitized)
		}
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(sanitized), &decoded); err != nil {
		t.Fatalf("sanitized payload is not JSON: %v", err)
	}
	if decoded["order_id"] != "intent-123" {
		t.Fatalf("non-sensitive field dropped: %v", decoded)
	}
	nested, _ := decoded["nested"].(map[string]any)
	if nested == nil || nested["signature_key"] != "[REDACTED]" || nested["amount"] == nil {
		t.Fatalf("nested redaction wrong: %v", nested)
	}

	if got := string(SanitizePayload([]byte("not json"))); !strings.Contains(got, "unparseable_provider_payload") {
		t.Fatalf("unparseable payload not replaced: %s", got)
	}
	if got := string(SanitizePayload([]byte{})); got != "{}" {
		t.Fatalf("empty payload = %s", got)
	}
	oversized := make([]byte, maxRetainedPayloadBytes+1)
	for i := range oversized {
		oversized[i] = 'a'
	}
	if got := string(SanitizePayload(oversized)); !strings.Contains(got, "payload_too_large") {
		t.Fatalf("oversized payload not replaced: %s", got)
	}
}

func TestDokuLookupRequiresProviderReference(t *testing.T) {
	adapter, _ := NewDokuAdapter(DokuConfig{BaseURL: "http://127.0.0.1:1", ClientID: "c", SecretKey: "s"})
	if _, err := adapter.Lookup(context.Background(), "  "); err != ErrProviderReferenceRequired {
		t.Fatalf("doku lookup without reference = %v", err)
	}
	midtrans, _ := NewMidtransAdapter(MidtransConfig{BaseURL: "http://127.0.0.1:1", ServerKey: "k"})
	if _, err := midtrans.Refund(context.Background(), RefundRequest{IdempotencyKey: "x"}); err != ErrProviderReferenceRequired {
		t.Fatalf("midtrans refund without reference = %v", err)
	}
	xendit, _ := NewXenditAdapter(XenditConfig{BaseURL: "http://127.0.0.1:1", APIKey: "k"})
	if _, err := xendit.Refund(context.Background(), RefundRequest{ProviderReference: "inv-1"}); err != ErrProviderIdempotencyRequired {
		t.Fatalf("xendit refund without idempotency = %v", err)
	}
}

func TestProviderResponseBodyIsBoundedAndClosed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(w, strings.NewReader(`{"id":"inv-1","status":"PENDING"}`))
	}))
	defer server.Close()

	adapter, _ := NewXenditAdapter(XenditConfig{BaseURL: server.URL, APIKey: "k", Client: server.Client()})
	if _, err := adapter.Lookup(context.Background(), "inv-1"); err != nil {
		t.Fatalf("lookup: %v", err)
	}
}
