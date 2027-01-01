package provider

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func dokuNotificationHeaders(secret, clientID, requestID, timestamp, target string, payload []byte) http.Header {
	digest := sha256.Sum256(payload)
	digestB64 := base64.StdEncoding.EncodeToString(digest[:])
	component := dokuSignatureComponent(clientID, requestID, timestamp, target, digestB64)
	headers := http.Header{}
	headers.Set("Client-Id", clientID)
	headers.Set("Request-Id", requestID)
	headers.Set("Request-Timestamp", timestamp)
	headers.Set("Digest", digestB64)
	headers.Set("Signature", "HMACSHA256="+signDokuComponent(secret, component))
	return headers
}

func TestDokuOutboundRequestSigningUsesOfficialComponent(t *testing.T) {
	var gotSignature, gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		digest := sha256.Sum256(body)
		component := dokuSignatureComponent(
			r.Header.Get("Client-Id"),
			r.Header.Get("Request-Id"),
			r.Header.Get("Request-Timestamp"),
			r.URL.Path,
			base64.StdEncoding.EncodeToString(digest[:]),
		)
		gotPath = r.URL.Path
		gotSignature = r.Header.Get("Signature")
		if want := "HMACSHA256=" + signDokuComponent("doku-secret", component); gotSignature != want {
			t.Errorf("outbound doku signature = %q, want multi-line component signature", gotSignature)
		}
		_, _ = w.Write([]byte(`{"response":{"payment":{"url":"https://pay.doku/abc","status":"REDIRECT"}}}`))
	}))
	defer server.Close()

	adapter, err := NewDokuAdapter(DokuConfig{BaseURL: server.URL, ClientID: "doku-client", SecretKey: "doku-secret", Client: server.Client()})
	if err != nil {
		t.Fatalf("new doku adapter: %v", err)
	}
	if _, err := adapter.Create(context.Background(), testRequest()); err != nil {
		t.Fatalf("create: %v", err)
	}
	if gotPath != "/checkout/v1/payment" || !strings.HasPrefix(gotSignature, "HMACSHA256=") {
		t.Fatalf("outbound request path=%q signature=%q", gotPath, gotSignature)
	}
}

func TestDokuVerifyWebhookAcceptsOfficialComponentAndRejectsBadInputs(t *testing.T) {
	payload := []byte(`{"order":{"invoice_number":"intent-123","amount":150000},"transaction":{"status":"SUCCESS"}}`)
	fixedNow := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	const target = "/api/v1/payments/doku"
	adapter, err := NewDokuAdapter(DokuConfig{
		BaseURL:       "http://127.0.0.1:1",
		ClientID:      "doku-client",
		SecretKey:     "doku-secret",
		RequestTarget: target,
		ReplayWindow:  300 * time.Second,
		Now:           func() time.Time { return fixedNow },
	})
	if err != nil {
		t.Fatalf("new doku adapter: %v", err)
	}
	timestamp := fixedNow.Add(-30 * time.Second).Format(time.RFC3339)
	validHeaders := dokuNotificationHeaders("doku-secret", "doku-client", "req-1", timestamp, target, payload)

	request := func(headers http.Header, body []byte) WebhookRequest {
		return WebhookRequest{Payload: body, Signature: headers.Get("Signature"), Header: headers, Target: target}
	}
	if err := adapter.VerifyWebhook(context.Background(), request(validHeaders, payload)); err != nil {
		t.Fatalf("valid official doku notification rejected: %v", err)
	}

	// A client cannot swap the body after signing: the digest is part of the
	// signed component and the HMAC covers the raw bytes.
	tampered := []byte(`{"order":{"invoice_number":"intent-123","amount":999999},"transaction":{"status":"SUCCESS"}}`)
	if err := adapter.VerifyWebhook(context.Background(), request(validHeaders, tampered)); err == nil {
		t.Fatal("doku notification with tampered body accepted")
	}

	// Wrong signature on an otherwise valid component.
	forged := validHeaders.Clone()
	forged.Set("Signature", "HMACSHA256="+base64.StdEncoding.EncodeToString([]byte("wrong")))
	if err := adapter.VerifyWebhook(context.Background(), request(forged, payload)); err == nil {
		t.Fatal("doku notification with forged signature accepted")
	}

	// Missing/legacy raw-body signature without HMACSHA256= prefix.
	legacy := validHeaders.Clone()
	legacy.Set("Signature", strings.TrimPrefix(validHeaders.Get("Signature"), "HMACSHA256="))
	if err := adapter.VerifyWebhook(context.Background(), request(legacy, payload)); err == nil {
		t.Fatal("doku notification without HMACSHA256= prefix accepted")
	}

	// Wrong Client-Id and wrong Request-Target are rejected before processing.
	wrongClient := dokuNotificationHeaders("doku-secret", "other-client", "req-1", timestamp, target, payload)
	if err := adapter.VerifyWebhook(context.Background(), request(wrongClient, payload)); err == nil {
		t.Fatal("doku notification with wrong client id accepted")
	}
	wrongTarget := dokuNotificationHeaders("doku-secret", "doku-client", "req-1", timestamp, "/api/v1/payments/doku/other", payload)
	if err := adapter.VerifyWebhook(context.Background(), request(wrongTarget, payload)); err == nil {
		t.Fatal("doku notification signed for a different target accepted")
	}

	// Missing headers fail closed.
	if err := adapter.VerifyWebhook(context.Background(), WebhookRequest{Payload: payload, Header: http.Header{}}); err == nil {
		t.Fatal("doku notification without signed headers accepted")
	}

	// Stale and future timestamps are outside the replay window.
	staleTS := fixedNow.Add(-301 * time.Second).Format(time.RFC3339)
	staleHeaders := dokuNotificationHeaders("doku-secret", "doku-client", "req-2", staleTS, target, payload)
	if err := adapter.VerifyWebhook(context.Background(), request(staleHeaders, payload)); err == nil {
		t.Fatal("stale doku notification timestamp accepted")
	}
	futureTS := fixedNow.Add(301 * time.Second).Format(time.RFC3339)
	futureHeaders := dokuNotificationHeaders("doku-secret", "doku-client", "req-3", futureTS, target, payload)
	if err := adapter.VerifyWebhook(context.Background(), request(futureHeaders, payload)); err == nil {
		t.Fatal("future doku notification timestamp accepted")
	}

	// Empty body and missing configured target fail closed.
	if err := adapter.VerifyWebhook(context.Background(), request(validHeaders, nil)); err == nil {
		t.Fatal("empty doku payload accepted")
	}
	unconfiguredTarget, _ := NewDokuAdapter(DokuConfig{BaseURL: "http://127.0.0.1:1", ClientID: "doku-client", SecretKey: "doku-secret"})
	if err := unconfiguredTarget.VerifyWebhook(context.Background(), request(validHeaders, payload)); err == nil {
		t.Fatal("doku verification without configured request target must fail closed")
	}
}
