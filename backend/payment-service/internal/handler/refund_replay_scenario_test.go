package handler_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	_ "github.com/lib/pq"

	"tembus/payment-service/internal/handler"
	"tembus/pkg/actors"
)

// Skenario level 2/3: provider mengirim ulang webhook refund SUCCEEDED, baik
// duplikat persis maupun dengan event_id baru. Satu refund hanya boleh
// menghasilkan satu klaim event dan satu kredit ledger. Fixture sintetis,
// PostgreSQL nyata dengan constraint unik yang sama seperti produksi.

func refundReplayDDL() []string {
	return []string{
		`CREATE TABLE payment_intents (
			id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
			order_id uuid NOT NULL,
			customer_id uuid NOT NULL,
			market_code varchar(32) NOT NULL DEFAULT 'ID',
			currency char(3) NOT NULL DEFAULT 'IDR',
			amount_minor bigint NOT NULL,
			provider varchar(64) NOT NULL DEFAULT 'doku',
			payment_method varchar(64) NOT NULL DEFAULT 'VA',
			state varchar(32) NOT NULL DEFAULT 'PAID',
			provider_raw_status varchar(128),
			provider_reference varchar(255),
			routing_rule_version varchar(128) NOT NULL DEFAULT 'wp30',
			version bigint NOT NULL DEFAULT 1,
			expires_at timestamptz NOT NULL DEFAULT NOW() + interval '1 hour',
			created_at timestamptz NOT NULL DEFAULT NOW(),
			updated_at timestamptz NOT NULL DEFAULT NOW()
		)`,
		`CREATE TABLE payment_refunds (
			id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
			intent_id uuid NOT NULL REFERENCES payment_intents(id),
			idempotency_key varchar(160) NOT NULL UNIQUE,
			amount_minor bigint NOT NULL CHECK (amount_minor > 0),
			currency char(3) NOT NULL,
			provider_reference varchar(255),
			provider_raw_status varchar(128),
			status varchar(32) NOT NULL DEFAULT 'REQUESTED',
			ledger_journal_id uuid,
			created_at timestamptz NOT NULL DEFAULT NOW(),
			updated_at timestamptz NOT NULL DEFAULT NOW()
		)`,
		`CREATE TABLE payment_refund_events (
			id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
			refund_id uuid NOT NULL REFERENCES payment_refunds(id),
			event_id varchar(255) NOT NULL,
			provider_raw_status varchar(128) NOT NULL,
			normalized_status varchar(32) NOT NULL,
			provider_reference varchar(255),
			payload jsonb NOT NULL DEFAULT '{}'::jsonb,
			occurred_at timestamptz NOT NULL,
			received_at timestamptz NOT NULL DEFAULT NOW(),
			UNIQUE (refund_id, event_id)
		)`,
		`CREATE TABLE payment_refund_ledger_entries (
			id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
			refund_id uuid NOT NULL REFERENCES payment_refunds(id),
			intent_id uuid NOT NULL REFERENCES payment_intents(id),
			entry_type varchar(32) NOT NULL,
			provider_reference varchar(255) NOT NULL,
			amount_minor bigint NOT NULL CHECK (amount_minor > 0),
			currency char(3) NOT NULL,
			idempotency_key varchar(255) NOT NULL UNIQUE,
			created_at timestamptz NOT NULL DEFAULT NOW(),
			UNIQUE (refund_id, entry_type)
		)`,
		`CREATE TABLE payment_chargeback_ledger_entries (
			id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
			chargeback_id uuid NOT NULL,
			intent_id uuid NOT NULL REFERENCES payment_intents(id),
			entry_type varchar(32) NOT NULL,
			liability_owner varchar(64) NOT NULL,
			provider_case_reference varchar(255) NOT NULL,
			amount_minor bigint NOT NULL,
			currency char(3) NOT NULL,
			idempotency_key varchar(255) NOT NULL UNIQUE,
			created_at timestamptz NOT NULL DEFAULT NOW()
		)`,
		`CREATE TABLE payment_reconciliation_exceptions (
			id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
			intent_id uuid,
			provider varchar(64) NOT NULL,
			provider_reference varchar(255),
			exception_type varchar(64) NOT NULL,
			expected_state varchar(32),
			actual_state varchar(32),
			expected_amount_minor bigint,
			actual_amount_minor bigint,
			currency char(3),
			status varchar(24) NOT NULL DEFAULT 'OPEN',
			metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
			first_seen_at timestamptz NOT NULL DEFAULT NOW(),
			last_seen_at timestamptz NOT NULL DEFAULT NOW()
		)`,
	}
}

type refundReplayResponse struct {
	Success   bool `json:"success"`
	Duplicate bool `json:"duplicate"`
	Error     struct {
		Code string `json:"code"`
	} `json:"error"`
	Data struct {
		RefundID       string `json:"refund_id"`
		Status         string `json:"status"`
		LedgerRecorded bool   `json:"ledger_recorded"`
	} `json:"data"`
}

func TestRefundReplaySingleClaimSingleCreditScenario(t *testing.T) {
	s := actors.NewSchema(t, "TEMBUS_PAYMENT_SERVICE_TEST_DATABASE_URL", refundReplayDDL()...)
	const internalKey = "wp30-synthetic-refund-key"
	t.Setenv("INTERNAL_PAYMENT_API_KEY", internalKey)

	customer := actors.NewActor("customer")
	intentID := actors.NewUUID()
	refundID := actors.NewUUID()
	const amount int64 = 50000
	s.Exec(`INSERT INTO payment_intents (id, order_id, customer_id, amount_minor, currency, provider_reference)
		VALUES ($1, $2, $3, $4, 'IDR', 'intent-ref-wp30')`, intentID, actors.NewUUID(), customer.ID, amount)
	s.Exec(`INSERT INTO payment_refunds (id, intent_id, idempotency_key, amount_minor, currency, status)
		VALUES ($1, $2, 'refund-wp30-1', $3, 'IDR', 'REQUESTED')`, refundID, intentID, amount)

	h := handler.NewRefundEventHandler(s.DB)
	post := func(eventID string) (int, refundReplayResponse) {
		t.Helper()
		body := map[string]any{
			"refund_id":           refundID,
			"event_id":            eventID,
			"provider_raw_status": "SUCCEEDED",
			"normalized_status":   "SUCCEEDED",
			"provider_reference":  "provider-refund-wp30",
			"payload":             map[string]any{"synthetic": true},
			"occurred_at":         time.Date(2027, 1, 2, 3, 0, 0, 0, time.UTC),
		}
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal refund event: %v", err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/internal/payment/refunds/events", bytes.NewReader(raw))
		req.Header.Set("X-Internal-API-Key", internalKey)
		rec := httptest.NewRecorder()
		h.Ingest(rec, req)
		var decoded refundReplayResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
			t.Fatalf("decode response %d %q: %v", rec.Code, rec.Body.String(), err)
		}
		return rec.Code, decoded
	}

	start := make(chan struct{})
	type result struct {
		code int
		body refundReplayResponse
	}
	results := make(chan result, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			code, body := post("evt-wp30-1")
			results <- result{code: code, body: body}
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	fresh, duplicates := 0, 0
	for res := range results {
		if res.code != http.StatusOK || !res.body.Success {
			t.Fatalf("concurrent refund event failed: code=%d body=%+v", res.code, res.body)
		}
		if res.body.Duplicate {
			duplicates++
		} else {
			fresh++
			if !res.body.Data.LedgerRecorded {
				t.Fatalf("first acceptance did not record ledger: %+v", res.body.Data)
			}
		}
	}
	if fresh != 1 || duplicates != 1 {
		t.Fatalf("concurrent replay outcomes fresh=%d duplicate=%d, want 1 and 1", fresh, duplicates)
	}

	if got := s.Int(`SELECT COUNT(*) FROM payment_refund_events WHERE refund_id = $1`, refundID); got != 1 {
		t.Fatalf("refund event claims = %d, want 1", got)
	}
	if got := s.Int(`SELECT COUNT(*) FROM payment_refund_ledger_entries WHERE refund_id = $1`, refundID); got != 1 {
		t.Fatalf("refund ledger rows = %d, want 1", got)
	}
	if got := s.Int(`SELECT amount_minor FROM payment_refund_ledger_entries WHERE refund_id = $1`, refundID); got != amount {
		t.Fatalf("refund ledger amount = %d, want %d", got, amount)
	}
	if got := s.String(`SELECT idempotency_key FROM payment_refund_ledger_entries WHERE refund_id = $1`, refundID); got != "refund-ledger:"+refundID {
		t.Fatalf("refund ledger idempotency key = %q, want refund-ledger:<refund_id>", got)
	}
	if got := s.String(`SELECT status FROM payment_refunds WHERE id = $1`, refundID); got != "SUCCEEDED" {
		t.Fatalf("refund status = %q, want SUCCEEDED", got)
	}
	if got := s.String(`SELECT provider_reference FROM payment_refunds WHERE id = $1`, refundID); got != "provider-refund-wp30" {
		t.Fatalf("refund provider reference = %q, want provider-refund-wp30", got)
	}
	if got := s.String(`SELECT state FROM payment_intents WHERE id = $1`, intentID); got != "REFUNDED" {
		t.Fatalf("intent state = %q, want REFUNDED", got)
	}
	if got := s.Int(`SELECT version FROM payment_intents WHERE id = $1`, intentID); got != 2 {
		t.Fatalf("intent version = %d, want 2 after single successful refund", got)
	}
	if got := s.Int(`SELECT COUNT(*) FROM payment_reconciliation_exceptions`); got != 0 {
		t.Fatalf("reconciliation exceptions = %d, want 0", got)
	}

	// Event id baru dengan status SUCCEEDED yang sama tidak boleh menambah
	// kredit kedua. Compensation guard menolak dan mencatat exception.
	code, body := post("evt-wp30-2")
	if code != http.StatusConflict || body.Error.Code != "ERR_REFUND_AFTER_CHARGEBACK" {
		t.Fatalf("new event id replay = code=%d body=%+v, want 409 ERR_REFUND_AFTER_CHARGEBACK", code, body)
	}
	if got := s.Int(`SELECT COUNT(*) FROM payment_refund_ledger_entries WHERE refund_id = $1`, refundID); got != 1 {
		t.Fatalf("refund ledger rows after new event id = %d, want 1", got)
	}
	if got := s.Int(`SELECT COALESCE(SUM(amount_minor), 0) FROM payment_refund_ledger_entries WHERE intent_id = $1`, intentID); got != amount {
		t.Fatalf("total refund credit = %d, want %d", got, amount)
	}
	if got := s.Int(`SELECT version FROM payment_intents WHERE id = $1`, intentID); got != 2 {
		t.Fatalf("intent version after rejected second claim = %d, want 2", got)
	}
	if got := s.Int(`SELECT COUNT(*) FROM payment_reconciliation_exceptions WHERE exception_type = 'REFUND_AFTER_CHARGEBACK'`); got != 1 {
		t.Fatalf("refund after chargeback exceptions = %d, want 1", got)
	}

	// Replay persis event kedua menjawab duplicate tanpa kredit atau exception baru.
	code, body = post("evt-wp30-2")
	if code != http.StatusOK || !body.Success || !body.Duplicate {
		t.Fatalf("exact replay of second event = code=%d body=%+v, want duplicate", code, body)
	}
	if got := s.Int(`SELECT COUNT(*) FROM payment_refund_events WHERE refund_id = $1`, refundID); got != 2 {
		t.Fatalf("refund event claims after new event id and replay = %d, want 2", got)
	}
	if got := s.Int(`SELECT COUNT(*) FROM payment_refund_ledger_entries WHERE refund_id = $1`, refundID); got != 1 {
		t.Fatalf("refund ledger rows after replay = %d, want 1", got)
	}
	if got := s.Int(`SELECT COUNT(*) FROM payment_reconciliation_exceptions`); got != 1 {
		t.Fatalf("reconciliation exceptions after replay = %d, want 1", got)
	}
}
