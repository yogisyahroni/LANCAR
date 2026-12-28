// Package api — HTTP surface of the pilot notification service.
// Contract: internal/api/contract.yaml (contract-first, RISK-REM-R2).
package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"sync"

	"tembus/notification-service/internal/domain"
)

// Store is the persistence port. Implemented by repository.PostgresStore in
// production and by memoryStore in tests.
type Store interface {
	// Enqueue stores a notification. It must be idempotent on IdempotencyKey:
	// replays return (existingID, duplicate=true, nil).
	Enqueue(req domain.EnqueueRequest) (id string, duplicate bool, err error)
	List(userID string, limit int) ([]domain.Notification, error)
	MarkRead(notificationID string) error
}

type memoryStore struct {
	mu    sync.Mutex
	items map[string]domain.Notification // keyed by idempotency key
	byID  map[string]string              // notification id -> idempotency key
	order []string
}

func NewMemoryStore() Store {
	return &memoryStore{items: map[string]domain.Notification{}, byID: map[string]string{}}
}

func (m *memoryStore) Enqueue(req domain.EnqueueRequest) (string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if existing, ok := m.items[req.IdempotencyKey]; ok {
		return existing.ID, true, nil
	}
	id := newID()
	n := domain.Notification{
		ID: id, UserID: req.UserID, Channel: req.Channel, Purpose: req.Purpose,
		Title: req.Title, Body: req.Body, Status: "pending", CreatedAt: nowRFC3339(),
	}
	m.items[req.IdempotencyKey] = n
	m.byID[id] = req.IdempotencyKey
	m.order = append(m.order, req.IdempotencyKey)
	return id, false, nil
}

func (m *memoryStore) List(userID string, limit int) ([]domain.Notification, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]domain.Notification, 0, limit)
	for i := len(m.order) - 1; i >= 0 && len(out) < limit; i-- {
		n := m.items[m.order[i]]
		if n.UserID == userID {
			out = append(out, n)
		}
	}
	return out, nil
}

func (m *memoryStore) MarkRead(notificationID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	key, ok := m.byID[notificationID]
	if !ok {
		return domain.ErrUnknownNotification
	}
	n := m.items[key]
	readAt := nowRFC3339()
	n.Status = "read"
	n.ReadAt = &readAt
	m.items[key] = n
	return nil
}

// ---- helpers kept testable ----

func newID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		// Fail closed: never return a predictable id.
		panic("notification-service: entropy unavailable")
	}
	return hex.EncodeToString(b)
}

func nowRFC3339() string {
	return timeNowUTC().Format("2006-01-02T15:04:05Z07:00")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

// Handler wires the contract endpoints to a Store.
type Handler struct {
	store          Store
	internalAPIKey string
}

func New(store Store, internalAPIKey string) *Handler {
	return &Handler{store: store, internalAPIKey: internalAPIKey}
}

// requireInternalKey enforces the X-Internal-API-Key security scheme from
// contract.yaml. Fail-closed when the key is not configured.
func (h *Handler) requireInternalKey(w http.ResponseWriter, r *http.Request) bool {
	if h.internalAPIKey == "" {
		writeError(w, http.StatusServiceUnavailable, "INTERNAL_KEY_UNCONFIGURED", "internal api key not configured")
		return false
	}
	if r.Header.Get("X-Internal-API-Key") != h.internalAPIKey {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "missing or invalid internal api key")
		return false
	}
	return true
}

// requireMethod menegakkan satu metode per rute dan menyertakan header Allow
// (RFC 9110 §15.5.6) supaya klien tahu metode apa yang sah, bukan menebak dari
// badan 405. Metode yang diizinkan harus berasal dari kontrak atau pemanggil
// nyata, bukan tebakan.
func requireMethod(w http.ResponseWriter, r *http.Request, method string) bool {
	if r.Method != method {
		w.Header().Set("Allow", method)
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", method+" required")
		return false
	}
	return true
}

// EnqueueNotification implements POST /internal/v1/notifications.
func (h *Handler) EnqueueNotification(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	if !h.requireInternalKey(w, r) {
		return
	}
	var req domain.EnqueueRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "body must be json")
		return
	}
	if err := req.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error())
		return
	}
	id, duplicate, err := h.store.Enqueue(req)
	if err != nil {
		log.Printf("enqueue failed: %v", err)
		writeError(w, http.StatusInternalServerError, "ENQUEUE_FAILED", "could not store notification")
		return
	}
	status := "accepted"
	if duplicate {
		status = "duplicate"
	}
	// Cukup satu penulisan status: writeJSON sudah menulis header. Memanggil
	// WriteHeader di sini sebelumnya membuat respons menulis status dua kali dan
	// memunculkan "superfluous response.WriteHeader call" di log pada SETIAP
	// enqueue yang berhasil.
	writeJSON(w, http.StatusCreated, map[string]string{"notification_id": id, "status": status})
}

// ListNotifications implements GET /v1/notifications?user_id=&limit=.
func (h *Handler) ListNotifications(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) {
		return
	}
	if !h.requireInternalKey(w, r) {
		return
	}
	userID := strings.TrimSpace(r.URL.Query().Get("user_id"))
	if userID == "" || len(userID) > 64 {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "user_id is required (max 64)")
		return
	}
	limit := 20
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n := 0
		for _, c := range raw {
			if c < '0' || c > '9' {
				writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "limit must be an integer")
				return
			}
			n = n*10 + int(c-'0')
			if n > 100 {
				writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "limit max 100")
				return
			}
		}
		if n < 1 {
			writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "limit min 1")
			return
		}
		limit = n
	}
	items, err := h.store.List(userID, limit)
	if err != nil {
		log.Printf("list failed: %v", err)
		writeError(w, http.StatusInternalServerError, "LIST_FAILED", "could not list notifications")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// MarkNotificationRead implements POST /v1/notifications/{id}/read. Idempotent.
func (h *Handler) MarkNotificationRead(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	if !h.requireInternalKey(w, r) {
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/v1/notifications/")
	id = strings.TrimSuffix(id, "/read")
	if id == "" || len(id) > 64 {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "notification_id required")
		return
	}
	err := h.store.MarkRead(id)
	switch {
	case errors.Is(err, domain.ErrUnknownNotification):
		writeError(w, http.StatusNotFound, "NOT_FOUND", "unknown notification")
	case err != nil:
		log.Printf("mark read failed: %v", err)
		writeError(w, http.StatusInternalServerError, "MARK_READ_FAILED", "could not mark read")
	default:
		writeJSON(w, http.StatusOK, map[string]string{"status": "read"})
	}
}

// Register mounts the contract routes on mux. Health and readiness live here
// so the contract.yaml surface and the router stay in parity (enforced by
// TestRouterMatchesContract).
func (h *Handler) Register(mux *http.ServeMux) {
	// /health: GET saja. Pemanggil terverifikasi = probe compose
	// (docker-compose.yml:1217 → main.go --healthcheck, http.Get).
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		if !requireMethod(w, r, http.MethodGet) {
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","service":"notification-service"}`))
	})
	mux.HandleFunc("/ready", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ready","service":"notification-service"}`))
	})
	mux.HandleFunc("/internal/v1/notifications", h.EnqueueNotification)
	mux.HandleFunc("/v1/notifications", h.ListNotifications)
	mux.HandleFunc("/v1/notifications/", h.MarkNotificationRead)
}
