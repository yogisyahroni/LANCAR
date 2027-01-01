package handler

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tembus/payment-service/internal/domain"
)

type recordingWalletService struct {
	domain.WalletService
	events []domain.WalletWebhookEvent
	err    error
}

func (s *recordingWalletService) HandleTopUpWebhook(_ context.Context, event domain.WalletWebhookEvent) error {
	s.events = append(s.events, event)
	return s.err
}

func TestDokuWalletTopUpWebhookDispatchesVerifiedAmountAndStatus(t *testing.T) {
	body := `{"order":{"invoice_number":"TOPUP-ref-1","amount":51000,"currency":"IDR"},"transaction":{"status":"SUCCESS","original_request_id":"evt-1"},"customer":{"email":"pii@example.test","phone":"628111222333"}}`
	svc := &recordingWalletService{}
	handler := NewWebhookHandler(svc, webhookTestRegistry(t), &unknownReferenceRepo{})
	recorder := httptest.NewRecorder()

	serveWebhook(handler, recorder, dokuSignedRequest(t, body))

	if recorder.Code != http.StatusOK || recorder.Body.String() != "SUCCESS" {
		t.Fatalf("status=%d body=%q, want 200 SUCCESS", recorder.Code, recorder.Body.String())
	}
	if len(svc.events) != 1 {
		t.Fatalf("service events=%d, want 1", len(svc.events))
	}
	event := svc.events[0]
	if event.Provider != "doku" || event.EventID != "evt-1" || event.ReferenceID != "TOPUP-ref-1" ||
		event.RawStatus != "SUCCESS" || event.Amount != 51_000 || event.Currency != "IDR" {
		t.Fatalf("unexpected wallet event: %+v", event)
	}
}

func TestDokuWalletWebhookRejectsBadSignatureAndMalformedAmount(t *testing.T) {
	body := `{"order":{"invoice_number":"TOPUP-ref-1","amount":51000,"currency":"IDR"},"transaction":{"status":"SUCCESS","original_request_id":"evt-1"}}`
	svc := &recordingWalletService{}
	handler := NewWebhookHandler(svc, webhookTestRegistry(t), &unknownReferenceRepo{})

	forged := dokuSignedRequest(t, body)
	forged.Header.Set("Signature", "HMACSHA256=forged")
	forgedRecorder := httptest.NewRecorder()
	serveWebhook(handler, forgedRecorder, forged)
	if forgedRecorder.Code != http.StatusUnauthorized || len(svc.events) != 0 {
		t.Fatalf("forged webhook status=%d events=%d, want 401 and no event", forgedRecorder.Code, len(svc.events))
	}

	malformedBody := strings.Replace(body, `"amount":51000`, `"amount":"not-a-number"`, 1)
	malformedRecorder := httptest.NewRecorder()
	serveWebhook(handler, malformedRecorder, dokuSignedRequest(t, malformedBody))
	if malformedRecorder.Code != http.StatusBadRequest || len(svc.events) != 0 {
		t.Fatalf("malformed amount status=%d events=%d, want 400 and no event", malformedRecorder.Code, len(svc.events))
	}
}

func TestWalletCallbacksIgnoreNonTerminalStatusesAndDispatchXendit(t *testing.T) {
	pending := `{"order":{"invoice_number":"TOPUP-ref-1","amount":51000,"currency":"IDR"},"transaction":{"status":"PENDING","original_request_id":"evt-p"}}`
	svc := &recordingWalletService{}
	handler := NewWebhookHandler(svc, webhookTestRegistry(t), &unknownReferenceRepo{})
	recorder := httptest.NewRecorder()
	serveWebhook(handler, recorder, dokuSignedRequest(t, pending))
	if recorder.Code != http.StatusOK || recorder.Body.String() != "IGNORED" || len(svc.events) != 0 {
		t.Fatalf("non-terminal doku callback status=%d body=%q events=%d, want 200 IGNORED", recorder.Code, recorder.Body.String(), len(svc.events))
	}

	xenditRequest := httptest.NewRequest(http.MethodPost, "/webhooks/xendit", strings.NewReader(`{"id":"inv-1","external_id":"TOPUP-x","status":"PAID"}`))
	xenditRequest.Header.Set("x-callback-token", "xendit-callback-token")
	xenditRecorder := httptest.NewRecorder()
	serveWebhook(handler, xenditRecorder, xenditRequest)
	if xenditRecorder.Code != http.StatusOK || len(svc.events) != 1 || svc.events[0].Provider != "xendit" || svc.events[0].ReferenceID != "TOPUP-x" {
		t.Fatalf("xendit callback status=%d events=%+v", xenditRecorder.Code, svc.events)
	}
}

func TestWebhookLogsContainNoSecretsOrPii(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	defer slog.SetDefault(previous)

	body := `{"order":{"invoice_number":"TOPUP-ref-1","amount":51000,"currency":"IDR"},"transaction":{"status":"SUCCESS","original_request_id":"evt-1"},"customer":{"email":"pii@example.test","phone":"628111222333"}}`
	svc := &recordingWalletService{}
	handler := NewWebhookHandler(svc, webhookTestRegistry(t), &unknownReferenceRepo{})
	recorder := httptest.NewRecorder()
	request := dokuSignedRequest(t, body)
	signature := request.Header.Get("Signature")
	serveWebhook(handler, recorder, request)

	badRecorder := httptest.NewRecorder()
	serveWebhook(handler, badRecorder, httptest.NewRequest(http.MethodPost, "/webhooks/doku", strings.NewReader(body)))

	logged := logs.String()
	for _, forbidden := range []string{"doku-secret", signature, "pii@example.test", "628111222333", "HMACSHA256"} {
		if forbidden != "" && strings.Contains(logged, forbidden) {
			t.Fatalf("webhook log leaked forbidden value %q: %s", forbidden, logged)
		}
	}
}
