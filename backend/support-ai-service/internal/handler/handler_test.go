package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"tembus/support-ai-service/internal/domain"
	"tembus/support-ai-service/internal/provider"
	"tembus/support-ai-service/internal/triage"
)

type memStore struct {
	conversations map[uuid.UUID]domain.Conversation
	messages      map[uuid.UUID][]domain.StoredMessage
	decisions     map[uuid.UUID][]domain.DecisionRecord
	spentMicros   int64
}

func newMemStore() *memStore {
	return &memStore{
		conversations: map[uuid.UUID]domain.Conversation{},
		messages:      map[uuid.UUID][]domain.StoredMessage{},
		decisions:     map[uuid.UUID][]domain.DecisionRecord{},
	}
}

func (s *memStore) CreateConversation(_ context.Context, conversation domain.Conversation) error {
	s.conversations[conversation.ID] = conversation
	return nil
}

func (s *memStore) GetConversation(_ context.Context, id, customerID uuid.UUID) (domain.Conversation, error) {
	conversation, ok := s.conversations[id]
	if !ok || conversation.CustomerID != customerID {
		return domain.Conversation{}, domain.ErrConversationNotFound
	}
	return conversation, nil
}

func (s *memStore) RecordTurn(_ context.Context, turn domain.TurnRecord) error {
	id := turn.Decision.ConversationID
	s.messages[id] = append(s.messages[id], turn.User, turn.Assistant)
	s.decisions[id] = append(s.decisions[id], turn.Decision)
	return nil
}

func (s *memStore) DailyCostMicros(context.Context, uuid.UUID, time.Time) (int64, error) {
	return s.spentMicros, nil
}

func (s *memStore) OpenSupportCase(_ context.Context, _ domain.EscalationInput) (uuid.UUID, error) {
	return uuid.New(), nil
}

func (s *memStore) ListMessages(_ context.Context, conversationID uuid.UUID) ([]domain.StoredMessage, error) {
	return s.messages[conversationID], nil
}

func (s *memStore) ListDecisions(_ context.Context, conversationID uuid.UUID) ([]domain.DecisionRecord, error) {
	return s.decisions[conversationID], nil
}

func newTestHandler(store triage.Store) *Handler {
	svc := triage.New(triage.Config{
		Provider: provider.NewLocal(),
		Store:    store,
		Now:      func() time.Time { return time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC) },
	})
	return New(svc)
}

func newMux(h *Handler) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/support/ai/messages", h.SendMessage)
	mux.HandleFunc("GET /api/v1/support/ai/conversations/{id}", h.GetConversation)
	return mux
}

func post(mux *http.ServeMux, header, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/support/ai/messages", strings.NewReader(body))
	if header != "" {
		req.Header.Set("X-User-ID", header)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestSendMessageRequiresIdentity(t *testing.T) {
	mux := newMux(newTestHandler(newMemStore()))

	rec := post(mux, "", `{"message":"status pesanan"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing header: want 401, got %d", rec.Code)
	}
	rec = post(mux, "not-a-uuid", `{"message":"status pesanan"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad header: want 400, got %d", rec.Code)
	}
}

func TestSendMessageReturnsAnswerAndAuditTrail(t *testing.T) {
	customerID := uuid.New()
	mux := newMux(newTestHandler(newMemStore()))

	rec := post(mux, customerID.String(), `{"message":"status pesanan tracking","market_code":"id-jk"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var result domain.TriageResult
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if result.Answer == "" || len(result.Citations) == 0 {
		t.Fatalf("expected a cited answer, got %+v", result)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/support/ai/conversations/"+result.ConversationID.String(), nil)
	req.Header.Set("X-User-ID", customerID.String())
	read := httptest.NewRecorder()
	mux.ServeHTTP(read, req)
	if read.Code != http.StatusOK {
		t.Fatalf("conversation read: want 200, got %d", read.Code)
	}
}

func TestGetConversationScopedToCaller(t *testing.T) {
	owner := uuid.New()
	mux := newMux(newTestHandler(newMemStore()))

	created := post(mux, owner.String(), `{"message":"status pesanan"}`)
	var result domain.TriageResult
	if err := json.Unmarshal(created.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/support/ai/conversations/"+result.ConversationID.String(), nil)
	req.Header.Set("X-User-ID", uuid.New().String())
	other := httptest.NewRecorder()
	mux.ServeHTTP(other, req)
	if other.Code != http.StatusNotFound {
		t.Fatalf("foreign conversation: want 404, got %d", other.Code)
	}
}

func TestSendMessageRejectsBadJSON(t *testing.T) {
	mux := newMux(newTestHandler(newMemStore()))
	customerID := uuid.New().String()

	if rec := post(mux, customerID, `{"message":`); rec.Code != http.StatusBadRequest {
		t.Fatalf("truncated JSON: want 400, got %d", rec.Code)
	}
	if rec := post(mux, customerID, `{"message":"hi","unexpected":1}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown field: want 400, got %d", rec.Code)
	}
	if rec := post(mux, customerID, `{"message":"hi","conversation_id":"nope"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad conversation id: want 400, got %d", rec.Code)
	}
}

func TestSendMessageQuotaExceeded(t *testing.T) {
	store := newMemStore()
	store.spentMicros = triage.DefaultDailyCostQuotaMicros
	mux := newMux(newTestHandler(store))

	rec := post(mux, uuid.New().String(), `{"message":"status pesanan"}`)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("want 429, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "ERR_SUPPORT_AI_QUOTA_EXCEEDED") {
		t.Fatalf("unexpected body %s", rec.Body.String())
	}
}

func TestHealth(t *testing.T) {
	rec := httptest.NewRecorder()
	Health(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "OK" {
		t.Fatalf("want 200 OK body, got %d %q", rec.Code, rec.Body.String())
	}
}
