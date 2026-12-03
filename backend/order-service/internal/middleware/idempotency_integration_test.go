package middleware

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
)

// This test uses an isolated PostgreSQL database when
// TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL is configured. It verifies the
// actual cross-request reservation, rather than a process-local mutex.
func TestRequireIdempotencyKeyParallelCreateRunsHandlerOnce(t *testing.T) {
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL is not configured")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	defer db.Close()
	if err := db.PingContext(context.Background()); err != nil {
		t.Fatalf("ping postgres: %v", err)
	}

	sqlxDB := sqlx.NewDb(db, "postgres")
	scope := "qa.parallel.create"
	actor := "qa-parallel-create-user"
	key := "qa-parallel-create-" + time.Now().UTC().Format("20060102150405.000000000")
	defer func() {
		_, _ = db.Exec(`DELETE FROM api_idempotency_keys WHERE scope = $1 AND actor_key = $2 AND idempotency_key = $3`, scope, actor, key)
	}()

	var handlerCalls atomic.Int32
	handler := RequireIdempotencyKey(sqlxDB, scope, func(w http.ResponseWriter, _ *http.Request) {
		if handlerCalls.Add(1) != 1 {
			t.Errorf("parallel idempotency reservation allowed duplicate handler execution")
		}
		time.Sleep(100 * time.Millisecond)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"order_id":"parallel-order"}`))
	})

	ctx := context.WithValue(context.Background(), UserIDKey, actor)
	start := make(chan struct{})
	const parallelAttempts = 10
	responses := make(chan int, parallelAttempts)
	var wg sync.WaitGroup
	for i := 0; i < parallelAttempts; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			req := httptest.NewRequest(http.MethodPost, "/orders", strings.NewReader(`{"estimate_id":"parallel"}`)).WithContext(ctx)
			req.Header.Set("X-Idempotency-Key", key)
			res := httptest.NewRecorder()
			handler(res, req)
			responses <- res.Code
		}()
	}
	close(start)
	wg.Wait()
	close(responses)

	if handlerCalls.Load() != 1 {
		t.Fatalf("parallel create handler calls = %d, want 1", handlerCalls.Load())
	}
	createdOrConflict := 0
	for status := range responses {
		if status != http.StatusCreated && status != http.StatusConflict {
			t.Fatalf("parallel create returned unexpected status %d", status)
		}
		createdOrConflict++
	}
	if createdOrConflict != parallelAttempts {
		t.Fatalf("parallel response count = %d, want %d", createdOrConflict, parallelAttempts)
	}

	var reservationCount int
	if err := db.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM api_idempotency_keys
		WHERE scope = $1 AND actor_key = $2 AND idempotency_key = $3`, scope, actor, key).Scan(&reservationCount); err != nil {
		t.Fatalf("count persisted idempotency reservation: %v", err)
	}
	if reservationCount != 1 {
		t.Fatalf("persisted idempotency reservations = %d, want 1", reservationCount)
	}

	// A retry after the winner completes must replay the persisted response
	// without invoking the create handler a second time.
	replayReq := httptest.NewRequest(http.MethodPost, "/orders", strings.NewReader(`{"estimate_id":"parallel"}`)).WithContext(ctx)
	replayReq.Header.Set("X-Idempotency-Key", key)
	replayRes := httptest.NewRecorder()
	handler(replayRes, replayReq)
	var replayBody struct {
		OrderID string `json:"order_id"`
	}
	if err := json.Unmarshal(replayRes.Body.Bytes(), &replayBody); err != nil {
		t.Fatalf("decode replay response: %v", err)
	}
	if replayRes.Code != http.StatusCreated || replayBody.OrderID != "parallel-order" {
		t.Fatalf("replay response = %d %q, want 201 and original order", replayRes.Code, replayRes.Body.String())
	}
	if handlerCalls.Load() != 1 {
		t.Fatalf("replay invoked create handler; calls = %d, want 1", handlerCalls.Load())
	}
}

func openIdempotencyTestDB(t *testing.T) (*sqlx.DB, func()) {
	t.Helper()
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL is not configured")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	if err := db.PingContext(context.Background()); err != nil {
		t.Fatalf("ping postgres: %v", err)
	}
	return sqlx.NewDb(db, "postgres"), func() { _ = db.Close() }
}

func cleanupIdempotencyKey(t *testing.T, db *sqlx.DB, scope, actor, key string) {
	t.Helper()
	if _, err := db.Exec(`DELETE FROM api_idempotency_keys WHERE scope = $1 AND actor_key = $2 AND idempotency_key = $3`, scope, actor, key); err != nil {
		t.Fatalf("cleanup idempotency key: %v", err)
	}
}

// A client that disconnects while the handler runs must not leave the key
// stuck in 'processing': the response is persisted on a detached context and
// the retry replays it.
func TestRequireIdempotencyKeyPersistsAfterClientDisconnect(t *testing.T) {
	db, closeDB := openIdempotencyTestDB(t)
	defer closeDB()

	scope := "qa.disconnect.persist"
	actor := "qa-disconnect-user"
	key := "qa-disconnect-" + time.Now().UTC().Format("20060102150405.000000000")
	defer cleanupIdempotencyKey(t, db, scope, actor, key)

	requestCtx, cancel := context.WithCancel(context.WithValue(context.Background(), UserIDKey, actor))
	defer cancel()

	var handlerCalls atomic.Int32
	handler := RequireIdempotencyKey(db, scope, func(w http.ResponseWriter, _ *http.Request) {
		handlerCalls.Add(1)
		cancel() // simulate the client dropping the connection mid-request
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"order_id":"disconnect-order"}`))
	})

	req := httptest.NewRequest(http.MethodPost, "/orders", strings.NewReader(`{"estimate_id":"disconnect"}`)).WithContext(requestCtx)
	req.Header.Set("X-Idempotency-Key", key)
	res := httptest.NewRecorder()
	handler(res, req)
	if res.Code != http.StatusCreated {
		t.Fatalf("first response = %d, want 201", res.Code)
	}

	var state string
	if err := db.QueryRow(`SELECT state FROM api_idempotency_keys WHERE scope = $1 AND actor_key = $2 AND idempotency_key = $3`, scope, actor, key).Scan(&state); err != nil {
		t.Fatalf("read reservation state: %v", err)
	}
	if state != "completed" {
		t.Fatalf("reservation state = %q, want completed", state)
	}

	replayReq := httptest.NewRequest(http.MethodPost, "/orders", strings.NewReader(`{"estimate_id":"disconnect"}`)).WithContext(context.WithValue(context.Background(), UserIDKey, actor))
	replayReq.Header.Set("X-Idempotency-Key", key)
	replayRes := httptest.NewRecorder()
	handler(replayRes, replayReq)
	var replayBody struct {
		OrderID string `json:"order_id"`
	}
	if err := json.Unmarshal(replayRes.Body.Bytes(), &replayBody); err != nil {
		t.Fatalf("decode replay response: %v", err)
	}
	if replayRes.Code != http.StatusCreated || replayBody.OrderID != "disconnect-order" {
		t.Fatalf("replay response = %d %q", replayRes.Code, replayRes.Body.String())
	}
	if handlerCalls.Load() != 1 {
		t.Fatalf("retry re-ran the handler; calls = %d, want 1", handlerCalls.Load())
	}
}

// A 5xx marks the reservation failed and a retry with the same key and body
// is allowed to run again instead of being locked out for the retention TTL.
func TestRequireIdempotencyKeyAllowsRetryAfterServerError(t *testing.T) {
	db, closeDB := openIdempotencyTestDB(t)
	defer closeDB()

	scope := "qa.failed.retry"
	actor := "qa-failed-user"
	key := "qa-failed-" + time.Now().UTC().Format("20060102150405.000000000")
	defer cleanupIdempotencyKey(t, db, scope, actor, key)

	var attempts atomic.Int32
	handler := RequireIdempotencyKey(db, scope, func(w http.ResponseWriter, _ *http.Request) {
		if attempts.Add(1) == 1 {
			http.Error(w, `{"error":"upstream unavailable"}`, http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"order_id":"retry-order"}`))
	})

	ctx := context.WithValue(context.Background(), UserIDKey, actor)
	firstReq := httptest.NewRequest(http.MethodPost, "/orders", strings.NewReader(`{"estimate_id":"retry"}`)).WithContext(ctx)
	firstReq.Header.Set("X-Idempotency-Key", key)
	firstRes := httptest.NewRecorder()
	handler(firstRes, firstReq)
	if firstRes.Code != http.StatusBadGateway {
		t.Fatalf("first response = %d, want 502", firstRes.Code)
	}

	var state string
	if err := db.QueryRow(`SELECT state FROM api_idempotency_keys WHERE scope = $1 AND actor_key = $2 AND idempotency_key = $3`, scope, actor, key).Scan(&state); err != nil {
		t.Fatalf("read reservation state: %v", err)
	}
	if state != "failed" {
		t.Fatalf("reservation state = %q, want failed", state)
	}

	retryReq := httptest.NewRequest(http.MethodPost, "/orders", strings.NewReader(`{"estimate_id":"retry"}`)).WithContext(ctx)
	retryReq.Header.Set("X-Idempotency-Key", key)
	retryRes := httptest.NewRecorder()
	handler(retryRes, retryReq)
	if retryRes.Code != http.StatusCreated {
		t.Fatalf("retry response = %d %q, want 201", retryRes.Code, retryRes.Body.String())
	}
	if attempts.Load() != 2 {
		t.Fatalf("attempts = %d, want 2", attempts.Load())
	}
}

// An expired 'processing' lock is reclaimable so a crashed process cannot
// block the same intent until the retention TTL.
func TestRequireIdempotencyKeyReclaimsExpiredProcessingLock(t *testing.T) {
	db, closeDB := openIdempotencyTestDB(t)
	defer closeDB()

	scope := "qa.expired.lock"
	actor := "qa-expired-user"
	key := "qa-expired-" + time.Now().UTC().Format("20060102150405.000000000")
	defer cleanupIdempotencyKey(t, db, scope, actor, key)

	body := `{"estimate_id":"expired"}`
	if _, err := db.Exec(`
		INSERT INTO api_idempotency_keys
		  (scope, actor_key, actor_type, idempotency_key, request_hash, state, locked_until)
		VALUES ($1, $2, 'user', $3, $4, 'processing', NOW() - INTERVAL '1 minute')`,
		scope, actor, key, hashBytes([]byte(body))); err != nil {
		t.Fatalf("seed expired reservation: %v", err)
	}

	var calls atomic.Int32
	handler := RequireIdempotencyKey(db, scope, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"order_id":"expired-order"}`))
	})
	req := httptest.NewRequest(http.MethodPost, "/orders", strings.NewReader(body)).WithContext(context.WithValue(context.Background(), UserIDKey, actor))
	req.Header.Set("X-Idempotency-Key", key)
	res := httptest.NewRecorder()
	handler(res, req)

	if res.Code != http.StatusCreated {
		t.Fatalf("status = %d %q, want 201", res.Code, res.Body.String())
	}
	if calls.Load() != 1 {
		t.Fatalf("handler calls = %d, want 1", calls.Load())
	}
}
