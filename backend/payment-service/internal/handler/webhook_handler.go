package handler

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"tembus/payment-service/internal/domain"
	"tembus/payment-service/internal/middleware"
	"tembus/payment-service/internal/provider"
)

const maxWebhookBodyBytes = 1 << 20

type WebhookHandler struct {
	svc      domain.WalletService
	registry *provider.Registry
	intents  domain.PaymentIntentRepository
}

func NewWebhookHandler(svc domain.WalletService, registry *provider.Registry, intents domain.PaymentIntentRepository) *WebhookHandler {
	return &WebhookHandler{svc: svc, registry: registry, intents: intents}
}

// signatureHeader returns the header carrying the provider signature. Midtrans
// signs inside the body, so an empty value makes the adapter use signature_key.
func signatureHeader(r *http.Request, providerName string) string {
	switch providerName {
	case "xendit":
		return strings.TrimSpace(r.Header.Get("x-callback-token"))
	case "doku":
		return strings.TrimSpace(r.Header.Get("Signature"))
	default:
		return strings.TrimSpace(r.Header.Get("X-Signature"))
	}
}

// Webhook receives provider notifications behind POST /webhooks/{provider}.
// The signature is verified against the raw body before any state is read or
// mutated, and every provider is dispatched through the same canonical path so
// a new acquirer cannot bypass the state machine.
func (h *WebhookHandler) Webhook(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	providerName := strings.ToLower(strings.TrimSpace(r.PathValue("provider")))
	correlationID := middleware.GetCorrelationID(r.Context())

	adapter, ok := h.registry.Get(providerName)
	if !ok {
		slog.WarnContext(r.Context(), "webhook_unknown_provider", "correlation_id", correlationID, "provider", providerName)
		h.respondError(w, "Unknown provider", http.StatusNotFound)
		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxWebhookBodyBytes))
	if err != nil {
		h.respondError(w, "Invalid payload", http.StatusBadRequest)
		return
	}
	webhookRequest := provider.WebhookRequest{
		Payload:   body,
		Signature: signatureHeader(r, providerName),
		Header:    r.Header,
		Target:    r.URL.Path,
	}
	if err := adapter.VerifyWebhook(r.Context(), webhookRequest); err != nil {
		slog.WarnContext(r.Context(), "webhook_signature_rejected", "correlation_id", correlationID, "provider", providerName)
		h.respondError(w, "Invalid webhook credentials", http.StatusUnauthorized)
		return
	}

	notification, err := provider.ParseNotification(providerName, body)
	if err != nil {
		h.respondError(w, "Invalid payload", http.StatusBadRequest)
		return
	}

	intent, err := h.intents.FindByProviderReference(r.Context(), providerName, notification.Reference)
	missing := errors.Is(err, sql.ErrNoRows) || (err == nil && intent == nil)
	if err != nil && !missing {
		slog.ErrorContext(r.Context(), "webhook_reference_lookup_failed", "correlation_id", correlationID, "provider", providerName, "error", err)
		h.respondError(w, "Failed to resolve payment", http.StatusInternalServerError)
		return
	}
	if missing {
		// A reference with no payment intent is either a wallet top-up or
		// disbursement (Xendit/DOKU) or a callback for something this service does
		// not track. Both are acknowledged so the provider stops retrying.
		if providerName == "xendit" && h.handleXenditWalletCallback(w, r, notification, correlationID) {
			return
		}
		if providerName == "doku" && h.handleDokuWalletCallback(w, r, notification, correlationID) {
			return
		}
		slog.InfoContext(r.Context(), "webhook_reference_unknown", "correlation_id", correlationID, "provider", providerName, "reference", notification.Reference)
		h.respondSuccess(w, "IGNORED")
		return
	}

	state, recognized := provider.CanonicalStatus(providerName, notification.RawStatus)
	if !recognized {
		slog.WarnContext(r.Context(), "webhook_status_unrecognized", "correlation_id", correlationID, "provider", providerName, "provider_status", notification.RawStatus)
	}

	eventID := strings.TrimSpace(notification.ProviderEventID)
	if eventID == "" {
		eventID = providerName + ":" + notification.Reference + ":" + strings.ToUpper(strings.TrimSpace(notification.RawStatus))
	}
	event := domain.PaymentIntentEvent{
		IntentID:          intent.ID,
		EventID:           eventID,
		Source:            "provider_webhook",
		ProviderRawStatus: notification.RawStatus,
		NormalizedState:   state,
		ProviderReference: notification.Reference,
		Payload:           provider.SanitizePayload(body),
		OccurredAt:        time.Now().UTC(),
	}
	if _, err := h.intents.ApplyEvent(r.Context(), event); err != nil {
		if errors.Is(err, domain.ErrPaymentIntentTerminal) || errors.Is(err, domain.ErrInvalidPaymentTransition) {
			// The callback is authentic but cannot move the intent. The repository
			// records terminal callbacks as reconciliation exceptions; either way a
			// retry would repeat the same result, so acknowledge it.
			slog.WarnContext(r.Context(), "webhook_event_not_applied", "correlation_id", correlationID, "provider", providerName, "intent_id", intent.ID, "state", state, "error", err)
			h.respondSuccess(w, "IGNORED")
			return
		}
		slog.ErrorContext(r.Context(), "webhook_event_apply_failed", "correlation_id", correlationID, "provider", providerName, "intent_id", intent.ID, "error", err)
		h.respondError(w, "Failed to process callback", http.StatusInternalServerError)
		return
	}

	h.respondSuccess(w, "SUCCESS")
}

// handleXenditWalletCallback keeps the wallet top-up and disbursement callbacks
// working. It reports true when the notification was a wallet event, so the
// payment-intent path is skipped.
func (h *WebhookHandler) handleXenditWalletCallback(w http.ResponseWriter, r *http.Request, notification provider.Notification, correlationID string) bool {
	if h.svc == nil || notification.ExternalID == "" {
		return false
	}
	var err error
	switch strings.ToUpper(strings.TrimSpace(notification.RawStatus)) {
	case "PAID":
		eventID := strings.TrimSpace(notification.ProviderEventID)
		if eventID == "" {
			eventID = "xendit:" + notification.ExternalID + ":PAID"
		}
		err = h.svc.HandleTopUpWebhook(r.Context(), domain.WalletWebhookEvent{
			Provider:    "xendit",
			EventID:     eventID,
			ReferenceID: notification.ExternalID,
			RawStatus:   notification.RawStatus,
			Amount:      notification.Amount,
			Currency:    notification.Currency,
		})
	case "COMPLETED":
		err = h.svc.HandleDisbursementCallback(r.Context(), notification.ExternalID, "COMPLETED")
	case "FAILED":
		err = h.svc.HandleDisbursementCallback(r.Context(), notification.ExternalID, "FAILED")
	default:
		return false
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "xendit_wallet_callback_failed", "correlation_id", correlationID, "external_id", notification.ExternalID, "status", notification.RawStatus, "error", err)
		h.respondError(w, "Failed to process wallet callback", http.StatusInternalServerError)
		return true
	}
	h.respondSuccess(w, "SUCCESS")
	return true
}

// handleDokuWalletCallback routes DOKU notifications whose reference is a
// wallet top-up rather than a payment intent. Only terminal outcomes are
// processed; the service validates the amount and never resurrects a terminal
// transaction from a late callback.
func (h *WebhookHandler) handleDokuWalletCallback(w http.ResponseWriter, r *http.Request, notification provider.Notification, correlationID string) bool {
	if h.svc == nil || strings.TrimSpace(notification.Reference) == "" {
		return false
	}
	status := strings.ToUpper(strings.TrimSpace(notification.RawStatus))
	switch status {
	case "SUCCESS", "PAID", "SETTLEMENT", "FAILED", "EXPIRED":
	default:
		return false
	}
	eventID := strings.TrimSpace(notification.ProviderEventID)
	if eventID == "" {
		eventID = "doku:" + notification.Reference + ":" + status
	}
	err := h.svc.HandleTopUpWebhook(r.Context(), domain.WalletWebhookEvent{
		Provider:    "doku",
		EventID:     eventID,
		ReferenceID: notification.Reference,
		RawStatus:   notification.RawStatus,
		Amount:      notification.Amount,
		Currency:    notification.Currency,
	})
	if err != nil {
		slog.ErrorContext(r.Context(), "doku_wallet_callback_failed", "correlation_id", correlationID, "reference", notification.Reference, "status", status, "error", err)
		h.respondError(w, "Failed to process wallet callback", http.StatusInternalServerError)
		return true
	}
	h.respondSuccess(w, "SUCCESS")
	return true
}

func (h *WebhookHandler) respondSuccess(w http.ResponseWriter, body string) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
}

func (h *WebhookHandler) respondError(w http.ResponseWriter, message string, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
