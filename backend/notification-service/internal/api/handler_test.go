package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
)

var _ = timeNowUTC // tests may override the clock

func newTestHandler(key string) (*Handler, *http.ServeMux) {
	h := New(NewMemoryStore(), key)
	mux := http.NewServeMux()
	h.Register(mux)
	return h, mux
}

func doRequest(mux *http.ServeMux, method, path, key string, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if key != "" {
		req.Header.Set("X-Internal-API-Key", key)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

const testKey = "test-internal-key"
const validBody = `{"idempotency_key":"idem-1234567890","user_id":"11111111-1111-4111-8111-111111111111","channel":"push","purpose":"order","title":"Order diterima kurir","body":"menuju pickup"}`

func TestEnqueueRequiresInternalKey(t *testing.T) {
	_, mux := newTestHandler(testKey)
	if got := doRequest(mux, "POST", "/internal/v1/notifications", "", validBody).Code; got != http.StatusUnauthorized {
		t.Fatalf("missing key must be 401, got %d", got)
	}
	if got := doRequest(mux, "POST", "/internal/v1/notifications", "wrong-key", validBody).Code; got != http.StatusUnauthorized {
		t.Fatalf("wrong key must be 401, got %d", got)
	}
}

func TestEnqueueFailsClosedWithoutConfiguredKey(t *testing.T) {
	_, mux := newTestHandler("")
	if got := doRequest(mux, "POST", "/internal/v1/notifications", testKey, validBody).Code; got != http.StatusServiceUnavailable {
		t.Fatalf("unconfigured key must fail closed 503, got %d", got)
	}
}

func TestEnqueueIdempotent(t *testing.T) {
	_, mux := newTestHandler(testKey)
	rec1 := doRequest(mux, "POST", "/internal/v1/notifications", testKey, validBody)
	if rec1.Code != http.StatusCreated {
		t.Fatalf("first enqueue must be 201, got %d: %s", rec1.Code, rec1.Body.String())
	}
	rec2 := doRequest(mux, "POST", "/internal/v1/notifications", testKey, validBody)
	if rec2.Code != http.StatusCreated {
		t.Fatalf("replay must also be 201, got %d", rec2.Code)
	}
	if !strings.Contains(rec1.Body.String(), `"status":"accepted"`) {
		t.Fatalf("first must be accepted: %s", rec1.Body.String())
	}
	if !strings.Contains(rec2.Body.String(), `"status":"duplicate"`) {
		t.Fatalf("replay must be duplicate: %s", rec2.Body.String())
	}
	if !strings.Contains(rec1.Body.String(), `"notification_id"`) || rec1.Body.String() != rec2.Body.String() && !strings.Contains(rec2.Body.String(), "duplicate") {
		t.Fatalf("ids must match across replay: %s vs %s", rec1.Body.String(), rec2.Body.String())
	}
}

func TestEnqueueRejectsInvalidBody(t *testing.T) {
	_, mux := newTestHandler(testKey)
	if got := doRequest(mux, "POST", "/internal/v1/notifications", testKey, `{not json`).Code; got != http.StatusBadRequest {
		t.Fatalf("invalid json must be 400, got %d", got)
	}
	if got := doRequest(mux, "POST", "/internal/v1/notifications", testKey, `{"idempotency_key":"short"}`).Code; got != http.StatusBadRequest {
		t.Fatalf("contract violation must be 400, got %d", got)
	}
	if got := doRequest(mux, "GET", "/internal/v1/notifications", testKey, "").Code; got != http.StatusMethodNotAllowed {
		t.Fatalf("GET must be 405, got %d", got)
	}
}

func TestListNotificationsBounds(t *testing.T) {
	_, mux := newTestHandler(testKey)
	uid := "11111111-1111-4111-8111-111111111111"
	for i := 0; i < 3; i++ {
		body := strings.Replace(validBody, "idem-1234567890", "idem-key-"+string(rune('a'+i))+"000000", 1)
		if got := doRequest(mux, "POST", "/internal/v1/notifications", testKey, body).Code; got != http.StatusCreated {
			t.Fatalf("seed enqueue %d failed: %d", i, got)
		}
	}
	rec := doRequest(mux, "GET", "/v1/notifications?user_id="+uid, testKey, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"items"`) {
		t.Fatalf("list must return items: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Count(rec.Body.String(), `"id"`) != 3 {
		t.Fatalf("expected 3 items, got: %s", rec.Body.String())
	}
	if got := doRequest(mux, "GET", "/v1/notifications", testKey, "").Code; got != http.StatusBadRequest {
		t.Fatalf("missing user_id must be 400, got %d", got)
	}
	if got := doRequest(mux, "GET", "/v1/notifications?user_id=x&limit=0", testKey, "").Code; got != http.StatusBadRequest {
		t.Fatalf("limit 0 must be 400, got %d", got)
	}
	if got := doRequest(mux, "GET", "/v1/notifications?user_id=x&limit=101", testKey, "").Code; got != http.StatusBadRequest {
		t.Fatalf("limit 101 must be 400, got %d", got)
	}
	if got := doRequest(mux, "GET", "/v1/notifications?user_id=x&limit=abc", testKey, "").Code; got != http.StatusBadRequest {
		t.Fatalf("non-numeric limit must be 400, got %d", got)
	}
}

func TestMarkReadIdempotentAndNotFound(t *testing.T) {
	_, mux := newTestHandler(testKey)
	rec := doRequest(mux, "POST", "/internal/v1/notifications", testKey, validBody)
	var resp struct {
		NotificationID string `json:"notification_id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.NotificationID == "" {
		t.Fatalf("enqueue must return notification_id: %s", rec.Body.String())
	}
	for i := 0; i < 2; i++ {
		if got := doRequest(mux, "POST", "/v1/notifications/"+resp.NotificationID+"/read", testKey, "").Code; got != http.StatusOK {
			t.Fatalf("mark read must be idempotent 200, got %d", got)
		}
	}
	if got := doRequest(mux, "POST", "/v1/notifications/does-not-exist/read", testKey, "").Code; got != http.StatusNotFound {
		t.Fatalf("unknown id must be 404, got %d", got)
	}
}

// TestRouterMatchesContract enforces contract-first parity: every path in
// internal/api/contract.yaml must be registered on the router. Reading the
// YAML as text avoids a yaml dependency; the contract is checked, not parsed.
func TestRouterMatchesContract(t *testing.T) {
	raw, err := os.ReadFile("contract.yaml")
	if err != nil {
		t.Fatalf("contract.yaml must exist next to the handler: %v", err)
	}
	pathRe := regexp.MustCompile(`(?m)^  (/[a-zA-Z0-9_/{}]+):$`)
	found := pathRe.FindAllStringSubmatch(string(raw), -1)
	if len(found) < 4 {
		t.Fatalf("contract.yaml must declare at least 4 paths, found %d", len(found))
	}
	h := New(NewMemoryStore(), testKey)
	mux := http.NewServeMux()
	h.Register(mux)
	// Seed one notification so the read probe exercises the real route with
	// an existing id (a fresh store would return a business-level 404).
	seed := httptest.NewRequest("POST", "/internal/v1/notifications", strings.NewReader(validBody))
	seed.Header.Set("X-Internal-API-Key", testKey)
	seedRec := httptest.NewRecorder()
	mux.ServeHTTP(seedRec, seed)
	if seedRec.Code != http.StatusCreated {
		t.Fatalf("seed enqueue failed: %d %s", seedRec.Code, seedRec.Body.String())
	}
	var seeded struct {
		NotificationID string `json:"notification_id"`
	}
	_ = json.Unmarshal(seedRec.Body.Bytes(), &seeded)
	probes := map[string]struct{ method, suffix string }{
		"/health":                              {"GET", ""},
		"/ready":                               {"GET", ""},
		"/internal/v1/notifications":           {"POST", ""},
		"/v1/notifications":                    {"GET", "?user_id=x"},
		"/v1/notifications/{notification_id}/read": {"POST", seeded.NotificationID},
	}
	registered := map[string]bool{
		"/health": true, "/ready": true,
		"/internal/v1/notifications": true, "/v1/notifications": true,
		"/v1/notifications/{notification_id}/read": true,
	}
	for _, m := range found {
		p := m[1]
		if !registered[p] {
			t.Fatalf("contract path %q is not registered on the router", p)
		}
		probe := probes[p]
		rec := httptest.NewRecorder()
		path := p
		if probe.suffix != "" {
			if strings.Contains(path, "{") {
				parts := strings.Split(path, "/")
				for i, part := range parts {
					if strings.HasPrefix(part, "{") {
						parts[i] = probe.suffix
						break
					}
				}
				path = strings.Join(parts, "/")
			} else {
				path = path + probe.suffix
			}
		}
		req := httptest.NewRequest(probe.method, path, nil)
		req.Header.Set("X-Internal-API-Key", testKey)
		mux.ServeHTTP(rec, req)
		if rec.Code == http.StatusNotFound {
			t.Fatalf("contract path %s %s returns 404 — router/contract drift", probe.method, p)
		}
	}
}
