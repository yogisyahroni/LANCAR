package repository_test

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/lib/pq"

	"tembus/payment-service/internal/domain"
	"tembus/payment-service/internal/handler"
	"tembus/payment-service/internal/provider"
	"tembus/payment-service/internal/repository"
)

func newIntentExceptionSchema(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEMBUS_PAYMENT_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("TEMBUS_TEST_DATABASE_URL")
	}
	if dsn == "" {
		t.Skip("TEMBUS_PAYMENT_SERVICE_TEST_DATABASE_URL and TEMBUS_TEST_DATABASE_URL are not configured")
	}
	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	if err := admin.Ping(); err != nil {
		_ = admin.Close()
		t.Fatal(err)
	}
	schema := "intent_exception_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := admin.Exec(`CREATE SCHEMA ` + schema); err != nil {
		_ = admin.Close()
		t.Fatal(err)
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		_, _ = admin.Exec(`DROP SCHEMA ` + schema + ` CASCADE`)
		_ = admin.Close()
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() {
		_ = db.Close()
		_, _ = admin.Exec(`DROP SCHEMA ` + schema + ` CASCADE`)
		_ = admin.Close()
	})
	if _, err := db.Exec(`SET search_path TO ` + schema); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`CREATE TABLE payment_intents (id UUID PRIMARY KEY, order_id UUID NOT NULL, customer_id UUID NOT NULL, market_code VARCHAR(32) NOT NULL, currency CHAR(3) NOT NULL, amount_minor BIGINT NOT NULL, provider VARCHAR(64) NOT NULL, payment_method VARCHAR(64) NOT NULL, state VARCHAR(32) NOT NULL, provider_raw_status VARCHAR(128), provider_reference VARCHAR(255), routing_rule_version VARCHAR(128) NOT NULL, idempotency_key VARCHAR(128) NOT NULL, request_hash CHAR(64) NOT NULL, version BIGINT NOT NULL DEFAULT 1, expires_at TIMESTAMPTZ NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW())`,
		`CREATE TABLE payment_intent_events (id UUID PRIMARY KEY DEFAULT gen_random_uuid(), intent_id UUID NOT NULL REFERENCES payment_intents(id), event_id VARCHAR(255) NOT NULL, source VARCHAR(32) NOT NULL, provider_raw_status VARCHAR(128) NOT NULL, normalized_state VARCHAR(32) NOT NULL, provider_reference VARCHAR(255), payload JSONB NOT NULL DEFAULT '{}'::jsonb, occurred_at TIMESTAMPTZ NOT NULL, received_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), UNIQUE (intent_id, event_id))`,
		`CREATE TABLE payment_reconciliation_exceptions (id UUID PRIMARY KEY DEFAULT gen_random_uuid(), intent_id UUID REFERENCES payment_intents(id), provider VARCHAR(64) NOT NULL, provider_reference VARCHAR(255), exception_type VARCHAR(64) NOT NULL, expected_state VARCHAR(32), actual_state VARCHAR(32), expected_amount_minor BIGINT, actual_amount_minor BIGINT, currency CHAR(3), provider_batch_date DATE, status VARCHAR(24) NOT NULL DEFAULT 'OPEN' CHECK (status IN ('OPEN','IN_REVIEW','RESOLVED','ACCEPTED')), metadata JSONB NOT NULL DEFAULT '{}'::jsonb, first_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), resolved_at TIMESTAMPTZ, resolved_by UUID, resolution_note TEXT)`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func seedPaymentIntent(t *testing.T, db *sql.DB, providerName, reference string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	now := time.Now().UTC()
	_, err := db.Exec(`INSERT INTO payment_intents
		(id, order_id, customer_id, market_code, currency, amount_minor, provider, payment_method, state,
		 provider_reference, routing_rule_version, idempotency_key, request_hash, version, expires_at, created_at, updated_at)
		VALUES ($1,$2,$3,'id-jk','IDR',125000,$4,'qris','CREATED',$5,'test-rule',$6,$7,1,$8,$9,$9)`,
		id, uuid.New(), uuid.New(), providerName, reference, "idem-"+id.String(),
		strings.Repeat("a", 64), now.Add(time.Hour), now)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestApplyEventInvalidTransitionRecordsDurableException(t *testing.T) {
	db := newIntentExceptionSchema(t)
	intentID := seedPaymentIntent(t, db, "doku", "ref-invalid-1")
	repo := repository.NewPostgresPaymentIntentRepository(db)
	occurredAt := time.Now().UTC()
	first := domain.PaymentIntentEvent{
		IntentID:          intentID,
		EventID:           "evt-invalid-1",
		Source:            "provider_webhook",
		ProviderRawStatus: "SUCCESS",
		NormalizedState:   domain.PaymentIntentPaid,
		ProviderReference: "ref-invalid-1",
		Payload:           []byte(`{"status":"SUCCESS"}`),
		OccurredAt:        occurredAt,
	}
	if _, err := repo.ApplyEvent(context.Background(), first); !errors.Is(err, domain.ErrInvalidPaymentTransition) {
		t.Fatalf("invalid transition error = %v, want ErrInvalidPaymentTransition", err)
	}
	var state string
	var version int64
	if err := db.QueryRow(`SELECT state, version FROM payment_intents WHERE id=$1`, intentID).Scan(&state, &version); err != nil {
		t.Fatal(err)
	}
	if state != "CREATED" || version != 1 {
		t.Fatalf("invalid transition mutated intent: state=%s version=%d", state, version)
	}
	var expectedState, actualState, currency, status, eventID, rawStatus string
	var expectedAmount, actualAmount sql.NullInt64
	if err := db.QueryRow(`SELECT expected_state, actual_state, expected_amount_minor, actual_amount_minor, currency, status,
		metadata->>'event_id', metadata->>'provider_raw_status'
		FROM payment_reconciliation_exceptions WHERE intent_id=$1 AND exception_type='INVALID_TRANSITION_CALLBACK'`, intentID).
		Scan(&expectedState, &actualState, &expectedAmount, &actualAmount, &currency, &status, &eventID, &rawStatus); err != nil {
		t.Fatal(err)
	}
	if expectedState != "CREATED" || actualState != "PAID" || !expectedAmount.Valid || expectedAmount.Int64 != 125000 ||
		actualAmount.Valid || currency != "IDR" || status != "OPEN" || eventID != "evt-invalid-1" || rawStatus != "SUCCESS" {
		t.Fatalf("invalid transition exception fields = %s->%s amount=%+v/%+v cur=%s status=%s event=%s raw=%s",
			expectedState, actualState, expectedAmount, actualAmount, currency, status, eventID, rawStatus)
	}
	if _, err := db.Exec(`UPDATE payment_reconciliation_exceptions SET first_seen_at=NOW()-INTERVAL '1 hour', last_seen_at=NOW()-INTERVAL '1 hour' WHERE intent_id=$1`, intentID); err != nil {
		t.Fatal(err)
	}
	second := first
	second.EventID = "evt-invalid-2"
	second.ProviderRawStatus = "PAID"
	if _, err := repo.ApplyEvent(context.Background(), second); !errors.Is(err, domain.ErrInvalidPaymentTransition) {
		t.Fatalf("second invalid transition error = %v, want ErrInvalidPaymentTransition", err)
	}
	var exceptionCount, eventCount int
	var firstSeen, lastSeen time.Time
	if err := db.QueryRow(`SELECT COUNT(*) FROM payment_reconciliation_exceptions WHERE intent_id=$1 AND exception_type='INVALID_TRANSITION_CALLBACK'`, intentID).Scan(&exceptionCount); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM payment_intent_events WHERE intent_id=$1`, intentID).Scan(&eventCount); err != nil {
		t.Fatal(err)
	}
	var metadataEventID string
	if err := db.QueryRow(`SELECT first_seen_at, last_seen_at, metadata->>'event_id' FROM payment_reconciliation_exceptions WHERE intent_id=$1`, intentID).Scan(&firstSeen, &lastSeen, &metadataEventID); err != nil {
		t.Fatal(err)
	}
	if exceptionCount != 1 || eventCount != 2 || !lastSeen.After(firstSeen) || metadataEventID != "evt-invalid-2" {
		t.Fatalf("dedupe result: exceptions=%d events=%d lastSeen=%s firstSeen=%s metadataEvent=%s",
			exceptionCount, eventCount, lastSeen, firstSeen, metadataEventID)
	}
	if _, err := repo.ApplyEvent(context.Background(), first); err != nil {
		t.Fatalf("replayed invalid event id must be idempotent: %v", err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM payment_intent_events WHERE intent_id=$1`, intentID).Scan(&eventCount); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM payment_reconciliation_exceptions WHERE intent_id=$1`, intentID).Scan(&exceptionCount); err != nil {
		t.Fatal(err)
	}
	if eventCount != 2 || exceptionCount != 1 {
		t.Fatalf("replay changed rows: events=%d exceptions=%d", eventCount, exceptionCount)
	}
}

func TestApplyEventLateTerminalCallbackDedupesException(t *testing.T) {
	db := newIntentExceptionSchema(t)
	intentID := seedPaymentIntent(t, db, "doku", "ref-late-1")
	repo := repository.NewPostgresPaymentIntentRepository(db)
	now := time.Now().UTC()
	if _, err := repo.ApplyEvent(context.Background(), domain.PaymentIntentEvent{
		IntentID: intentID, EventID: "evt-expired", Source: "provider_webhook",
		ProviderRawStatus: "EXPIRED", NormalizedState: domain.PaymentIntentExpired,
		ProviderReference: "ref-late-1", OccurredAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	for i, eventID := range []string{"evt-late-1", "evt-late-2"} {
		_, err := repo.ApplyEvent(context.Background(), domain.PaymentIntentEvent{
			IntentID: intentID, EventID: eventID, Source: "provider_webhook",
			ProviderRawStatus: "PAID", NormalizedState: domain.PaymentIntentPaid,
			ProviderReference: "ref-late-1", Payload: []byte(`{"status":"PAID"}`),
			OccurredAt: now.Add(time.Duration(i+1) * time.Second),
		})
		if !errors.Is(err, domain.ErrPaymentIntentTerminal) {
			t.Fatalf("late callback %s error = %v, want ErrPaymentIntentTerminal", eventID, err)
		}
	}
	var exceptionCount, eventCount int
	var state string
	if err := db.QueryRow(`SELECT COUNT(*) FROM payment_reconciliation_exceptions WHERE intent_id=$1 AND exception_type='LATE_TERMINAL_CALLBACK'`, intentID).Scan(&exceptionCount); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM payment_intent_events WHERE intent_id=$1`, intentID).Scan(&eventCount); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT state FROM payment_intents WHERE id=$1`, intentID).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if exceptionCount != 1 || eventCount != 3 || state != "EXPIRED" {
		t.Fatalf("late terminal dedupe: exceptions=%d events=%d state=%s, want 1/3/EXPIRED",
			exceptionCount, eventCount, state)
	}
}

func TestWebhookHandlerAcknowledgesInvalidTransitionOnlyAfterDurableException(t *testing.T) {
	db := newIntentExceptionSchema(t)
	firstIntent := seedPaymentIntent(t, db, "xendit", "inv-invalid-1")
	repo := repository.NewPostgresPaymentIntentRepository(db)
	xendit, err := provider.NewXenditAdapter(provider.XenditConfig{BaseURL: "http://127.0.0.1:1", APIKey: "test-key", CallbackToken: "callback-token"})
	if err != nil {
		t.Fatal(err)
	}
	webhook := handler.NewWebhookHandler(nil, provider.NewRegistry(xendit), repo)
	mux := http.NewServeMux()
	mux.HandleFunc("/webhooks/{provider}", webhook.Webhook)
	post := func(reference string) *httptest.ResponseRecorder {
		body := `{"id":"` + reference + `","external_id":"intent-1","status":"PAID"}`
		request := httptest.NewRequest(http.MethodPost, "/webhooks/xendit", strings.NewReader(body))
		request.Header.Set("x-callback-token", "callback-token")
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, request)
		return recorder
	}
	okRecorder := post("inv-invalid-1")
	if okRecorder.Code != http.StatusOK || okRecorder.Body.String() != "IGNORED" {
		t.Fatalf("invalid transition webhook = %d %q, want 200 IGNORED", okRecorder.Code, okRecorder.Body.String())
	}
	var exceptions, events int
	if err := db.QueryRow(`SELECT COUNT(*) FROM payment_reconciliation_exceptions WHERE intent_id=$1 AND exception_type='INVALID_TRANSITION_CALLBACK'`, firstIntent).Scan(&exceptions); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM payment_intent_events WHERE intent_id=$1`, firstIntent).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if exceptions != 1 || events != 1 {
		t.Fatalf("acknowledged invalid callback: exceptions=%d events=%d, want durable evidence", exceptions, events)
	}

	if _, err := db.Exec(`DROP TABLE payment_reconciliation_exceptions`); err != nil {
		t.Fatal(err)
	}
	secondIntent := seedPaymentIntent(t, db, "xendit", "inv-invalid-2")
	failedRecorder := post("inv-invalid-2")
	if failedRecorder.Code != http.StatusInternalServerError {
		t.Fatalf("invalid transition without exception storage = %d %q, want 500 for provider retry", failedRecorder.Code, failedRecorder.Body.String())
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM payment_intent_events WHERE intent_id=$1`, secondIntent).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if events != 0 {
		t.Fatalf("failed exception write must roll back the event row, got %d rows", events)
	}
}
