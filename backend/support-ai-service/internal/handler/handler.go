// Package handler exposes the tier-1 support engine over HTTP. Identity comes
// from the gateway-injected X-User-ID header and is never read from the body, so
// a caller cannot ask about another customer's conversation.
package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"tembus/support-ai-service/internal/domain"
	"tembus/support-ai-service/internal/triage"
)

const maxRequestBody = 64 << 10

// Handler serves the support AI routes.
type Handler struct {
	svc *triage.Service
}

// New builds the handler.
func New(svc *triage.Service) *Handler { return &Handler{svc: svc} }

type messageRequest struct {
	ConversationID string `json:"conversation_id"`
	MarketCode     string `json:"market_code"`
	ServiceCode    string `json:"service_code"`
	Message        string `json:"message"`
}

// SendMessage runs one customer message through triage.
func (h *Handler) SendMessage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "ERR_METHOD_NOT_ALLOWED", "method not allowed")
		return
	}
	customerID, ok := customerFromHeader(w, r)
	if !ok {
		return
	}

	var req messageRequest
	if err := decodeJSON(w, r, &req); err != nil {
		return
	}

	input := domain.MessageInput{
		CustomerID:  customerID,
		MarketCode:  req.MarketCode,
		ServiceCode: req.ServiceCode,
		Message:     req.Message,
	}
	if strings.TrimSpace(req.ConversationID) != "" {
		id, err := uuid.Parse(strings.TrimSpace(req.ConversationID))
		if err != nil {
			writeError(w, http.StatusBadRequest, "ERR_INVALID_INPUT", "conversation_id must be a UUID")
			return
		}
		input.ConversationID = &id
	}

	result, err := h.svc.HandleMessage(r.Context(), input)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// GetConversation returns the audit trail of one conversation owned by the caller.
func (h *Handler) GetConversation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "ERR_METHOD_NOT_ALLOWED", "method not allowed")
		return
	}
	customerID, ok := customerFromHeader(w, r)
	if !ok {
		return
	}
	conversationID, err := uuid.Parse(strings.TrimSpace(r.PathValue("id")))
	if err != nil {
		writeError(w, http.StatusBadRequest, "ERR_INVALID_INPUT", "conversation id must be a UUID")
		return
	}

	view, err := h.svc.Conversation(r.Context(), conversationID, customerID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// Health is the container health probe.
func Health(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("OK"))
}

func customerFromHeader(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	raw := strings.TrimSpace(r.Header.Get("X-User-ID"))
	if raw == "" {
		writeError(w, http.StatusUnauthorized, "ERR_UNAUTHENTICATED", "X-User-ID header is required")
		return uuid.Nil, false
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		writeError(w, http.StatusBadRequest, "ERR_INVALID_INPUT", "X-User-ID must be a UUID")
		return uuid.Nil, false
	}
	return id, true
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBody)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, "ERR_INVALID_INPUT", "request body must be valid JSON")
		return err
	}
	return nil
}

func writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "ERR_INVALID_INPUT", "invalid input")
	case errors.Is(err, domain.ErrQuotaExceeded):
		writeError(w, http.StatusTooManyRequests, "ERR_SUPPORT_AI_QUOTA_EXCEEDED", "daily support cost quota reached, contact a human agent")
	case errors.Is(err, domain.ErrConversationNotFound):
		writeError(w, http.StatusNotFound, "ERR_CONVERSATION_NOT_FOUND", "conversation not found")
	default:
		writeError(w, http.StatusInternalServerError, "ERR_INTERNAL", "support assistant is unavailable")
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"status":  "error",
		"code":    code,
		"message": message,
	})
}
