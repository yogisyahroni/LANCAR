package handler

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"tembus/payment-service/internal/domain"
	"tembus/payment-service/internal/provider"
)

// dokuSignedRequest builds a notification with a valid official DOKU signature
// so handler tests can prove verification runs before any processing.
func dokuSignedRequest(t *testing.T, body string) *http.Request {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/webhooks/doku", strings.NewReader(body))
	now := time.Now().UTC()
	timestamp := now.Format(time.RFC3339)
	digest := sha256.Sum256([]byte(body))
	digestB64 := base64.StdEncoding.EncodeToString(digest[:])
	component := strings.Join([]string{
		"Client-Id:client",
		"Request-Id:req-test",
		"Request-Timestamp:" + timestamp,
		"Request-Target:/webhooks/doku",
		"Digest:" + digestB64,
	}, "\n")
	mac := hmac.New(sha256.New, []byte("doku-secret"))
	_, _ = mac.Write([]byte(component))
	request.Header.Set("Client-Id", "client")
	request.Header.Set("Request-Id", "req-test")
	request.Header.Set("Request-Timestamp", timestamp)
	request.Header.Set("Digest", digestB64)
	request.Header.Set("Signature", "HMACSHA256="+base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	return request
}

func webhookTestRegistry(t *testing.T) *provider.Registry {
	t.Helper()
	doku, err := provider.NewDokuAdapter(provider.DokuConfig{BaseURL: "http://127.0.0.1:1", ClientID: "client", SecretKey: "doku-secret", RequestTarget: "/webhooks/doku"})
	if err != nil {
		t.Fatalf("doku adapter: %v", err)
	}
	midtrans, err := provider.NewMidtransAdapter(provider.MidtransConfig{BaseURL: "http://127.0.0.1:1", ServerKey: "midtrans-server-key"})
	if err != nil {
		t.Fatalf("midtrans adapter: %v", err)
	}
	xendit, err := provider.NewXenditAdapter(provider.XenditConfig{BaseURL: "http://127.0.0.1:1", APIKey: "xendit-key", CallbackToken: "xendit-callback-token"})
	if err != nil {
		t.Fatalf("xendit adapter: %v", err)
	}
	return provider.NewRegistry(doku, midtrans, xendit)
}

// unknownReferenceRepo makes the intent lookup miss, exercising the "provider
// callback for something this service does not track" path.
type unknownReferenceRepo struct {
	paymentIntentRepoStub
	applied bool
}

func (s *unknownReferenceRepo) FindByProviderReference(_ context.Context, _, _ string) (*domain.PaymentIntent, error) {
	return nil, sql.ErrNoRows
}

func (s *unknownReferenceRepo) ApplyEvent(_ context.Context, event domain.PaymentIntentEvent) (*domain.PaymentIntent, error) {
	s.applied = true
	return s.paymentIntentRepoStub.ApplyEvent(context.Background(), event)
}

// serveWebhook routes through the same pattern main uses so {provider} is set.
func serveWebhook(handler *WebhookHandler, recorder *httptest.ResponseRecorder, request *http.Request) {
	mux := http.NewServeMux()
	mux.HandleFunc("/webhooks/{provider}", handler.Webhook)
	mux.ServeHTTP(recorder, request)
}

func TestWebhookRejectsWrongSignaturePerProvider(t *testing.T) {
	cases := []struct {
		provider string
		body     string
		header   string
		value    string
	}{
		{"doku", `{"order":{"invoice_number":"inv-1"},"transaction":{"status":"SUCCESS"}}`, "Signature", "wrong-signature"},
		{"midtrans", `{"order_id":"order-1","status_code":"200","gross_amount":"1000.00","transaction_status":"settlement"}`, "X-Signature", "wrong-signature"},
		{"xendit", `{"id":"inv-1","external_id":"intent-1","status":"PAID"}`, "x-callback-token", "wrong-token"},
		{"xendit", `{"id":"inv-1","external_id":"intent-1","status":"PAID"}`, "x-callback-token", ""},
	}
	for _, tc := range cases {
		repo := &paymentIntentRepoStub{}
		handler := NewWebhookHandler(nil, webhookTestRegistry(t), repo)
		request := httptest.NewRequest(http.MethodPost, "/webhooks/"+tc.provider, strings.NewReader(tc.body))
		if tc.value != "" {
			request.Header.Set(tc.header, tc.value)
		}
		recorder := httptest.NewRecorder()

		serveWebhook(handler, recorder, request)

		if recorder.Code != http.StatusUnauthorized {
			t.Fatalf("%s with %q signature: status = %d, want 401", tc.provider, tc.value, recorder.Code)
		}
		if repo.event != nil {
			t.Fatalf("%s with rejected signature must not apply an event", tc.provider)
		}
	}
}

func TestWebhookUnknownProviderReturns404(t *testing.T) {
	handler := NewWebhookHandler(nil, webhookTestRegistry(t), &paymentIntentRepoStub{})
	request := httptest.NewRequest(http.MethodPost, "/webhooks/unknown-acquirer", strings.NewReader(`{}`))
	recorder := httptest.NewRecorder()

	serveWebhook(handler, recorder, request)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", recorder.Code)
	}
}

func TestWebhookUnknownReferenceIsAcknowledged(t *testing.T) {
	repo := &unknownReferenceRepo{}
	handler := NewWebhookHandler(nil, webhookTestRegistry(t), repo)
	request := httptest.NewRequest(http.MethodPost, "/webhooks/xendit", strings.NewReader(`{"id":"inv-untracked","external_id":"","status":"PAID"}`))
	request.Header.Set("x-callback-token", "xendit-callback-token")
	recorder := httptest.NewRecorder()

	serveWebhook(handler, recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	if body := recorder.Body.String(); body != "IGNORED" {
		t.Fatalf("body = %q, want IGNORED", body)
	}
	if repo.applied {
		t.Fatal("unknown reference must not apply an event")
	}
}

func TestXenditCallbackVerificationFailsClosed(t *testing.T) {
	adapter, err := provider.NewXenditAdapter(provider.XenditConfig{BaseURL: "http://127.0.0.1:1", APIKey: "key", CallbackToken: ""})
	if err != nil {
		t.Fatalf("xendit adapter: %v", err)
	}
	if err := adapter.VerifyWebhook(context.Background(), provider.WebhookRequest{Signature: "anything"}); err == nil {
		t.Fatal("missing deployment secret must fail closed")
	}

	configured, err := provider.NewXenditAdapter(provider.XenditConfig{BaseURL: "http://127.0.0.1:1", APIKey: "key", CallbackToken: "staging-callback-token"})
	if err != nil {
		t.Fatalf("xendit adapter: %v", err)
	}
	if err := configured.VerifyWebhook(context.Background(), provider.WebhookRequest{}); err == nil {
		t.Fatal("missing callback header must fail closed")
	}
	if err := configured.VerifyWebhook(context.Background(), provider.WebhookRequest{Signature: "wrong-token"}); err == nil {
		t.Fatal("incorrect callback token must be rejected")
	}
	if err := configured.VerifyWebhook(context.Background(), provider.WebhookRequest{Signature: "staging-callback-token"}); err != nil {
		t.Fatalf("configured callback token must be accepted: %v", err)
	}
}

func TestDokuWebhookVerificationBeforeProcessing(t *testing.T) {
	const body = `{"order":{"invoice_number":"inv-untracked"},"transaction":{"status":"SUCCESS"}}`
	repo := &unknownReferenceRepo{}
	handler := NewWebhookHandler(nil, webhookTestRegistry(t), repo)

	validRecorder := httptest.NewRecorder()
	serveWebhook(handler, validRecorder, dokuSignedRequest(t, body))
	if validRecorder.Code != http.StatusOK || validRecorder.Body.String() != "IGNORED" {
		t.Fatalf("valid signed doku webhook = %d %q, want 200 IGNORED", validRecorder.Code, validRecorder.Body.String())
	}

	// Same header, different body: verification must fail before state is read.
	tamperedRecorder := httptest.NewRecorder()
	signed := dokuSignedRequest(t, body)
	tamperedRequest := httptest.NewRequest(http.MethodPost, "/webhooks/doku", strings.NewReader(strings.Replace(body, "SUCCESS", "FAILED", 1)))
	tamperedRequest.Header = signed.Header.Clone()
	serveWebhook(handler, tamperedRecorder, tamperedRequest)
	if tamperedRecorder.Code != http.StatusUnauthorized {
		t.Fatalf("tampered doku webhook status = %d, want 401", tamperedRecorder.Code)
	}
	if repo.applied {
		t.Fatal("rejected webhook must not reach apply")
	}
}
