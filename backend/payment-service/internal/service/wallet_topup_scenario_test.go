package service_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/lib/pq"

	"tembus/payment-service/internal/domain"
	"tembus/payment-service/internal/handler"
	"tembus/payment-service/internal/provider"
	"tembus/payment-service/internal/repository"
	"tembus/payment-service/internal/service"
)

const scenarioDokuSecret = "scenario-doku-secret"

// Multi-party wallet top-up scenarios on real PostgreSQL (AGENTS.md section 15):
// customer starts a PENDING top-up, DOKU posts signed notifications, and the
// admin reconciles balance and ledger. Every test uses a disposable schema.
type topUpScenario struct {
	t       *testing.T
	dsn     string
	schema  string
	adminDB *sql.DB
	now     time.Time
}

func newTopUpScenario(t *testing.T) *topUpScenario {
	t.Helper()
	dsn := os.Getenv("TEMBUS_PAYMENT_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		// Coverage Gate wires the shared database through TEMBUS_TEST_DATABASE_URL
		// for every service; skip counting must not rise when only that is set.
		dsn = os.Getenv("TEMBUS_TEST_DATABASE_URL")
	}
	if dsn == "" {
		t.Skip("TEMBUS_PAYMENT_SERVICE_TEST_DATABASE_URL and TEMBUS_TEST_DATABASE_URL are not configured")
	}
	s := &topUpScenario{t: t, dsn: dsn, now: time.Now().UTC().Truncate(time.Second)}
	s.schema = "wallet_scenario_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	s.adminDB = s.openDB()
	if _, err := s.adminDB.Exec(`CREATE SCHEMA ` + s.schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = s.adminDB.Exec(`DROP SCHEMA ` + s.schema + ` CASCADE`)
		_ = s.adminDB.Close()
	})
	for _, statement := range []string{
		`CREATE TABLE customer_wallets (id UUID PRIMARY KEY, customer_id UUID NOT NULL, balance BIGINT NOT NULL DEFAULT 0, hold_balance BIGINT NOT NULL DEFAULT 0, hold_minimum_required BIGINT NOT NULL DEFAULT 0, currency VARCHAR(3) NOT NULL DEFAULT 'IDR', status VARCHAR(20) NOT NULL DEFAULT 'active', version INT NOT NULL DEFAULT 1, created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW())`,
		`CREATE TABLE courier_wallets (id UUID PRIMARY KEY, courier_id UUID NOT NULL, balance BIGINT NOT NULL DEFAULT 0, hold_balance BIGINT NOT NULL DEFAULT 0, hold_minimum_required BIGINT NOT NULL DEFAULT 0, currency VARCHAR(3) NOT NULL DEFAULT 'IDR', status VARCHAR(20) NOT NULL DEFAULT 'active', version INT NOT NULL DEFAULT 1, created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW())`,
		`CREATE TABLE customer_wallet_transactions (id UUID PRIMARY KEY DEFAULT gen_random_uuid(), wallet_id UUID NOT NULL REFERENCES customer_wallets(id), type VARCHAR(40) NOT NULL, amount NUMERIC(14,2) NOT NULL, fee NUMERIC(14,2) NOT NULL DEFAULT 0, status VARCHAR(40) NOT NULL, reference_id VARCHAR(255), metadata JSONB NOT NULL DEFAULT '{}'::jsonb, created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW())`,
		`CREATE TABLE courier_wallet_transactions (id UUID PRIMARY KEY DEFAULT gen_random_uuid(), wallet_id UUID NOT NULL REFERENCES courier_wallets(id), type VARCHAR(40) NOT NULL, amount NUMERIC(14,2) NOT NULL, fee NUMERIC(14,2) NOT NULL DEFAULT 0, status VARCHAR(40) NOT NULL, reference_id VARCHAR(255), metadata JSONB NOT NULL DEFAULT '{}'::jsonb, created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW())`,
		`CREATE TABLE ledger_journals (id UUID PRIMARY KEY DEFAULT gen_random_uuid(), journal_type VARCHAR(50) NOT NULL, reference_type VARCHAR(50) NOT NULL, reference_id VARCHAR(100) NOT NULL, idempotency_key VARCHAR(100) UNIQUE NOT NULL, reason TEXT, metadata JSONB, created_by VARCHAR(100), actor_role VARCHAR(50), created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE ledger_entries (id UUID PRIMARY KEY DEFAULT gen_random_uuid(), journal_id UUID NOT NULL REFERENCES ledger_journals(id), account_name VARCHAR(100) NOT NULL, debit_idr BIGINT NOT NULL DEFAULT 0, credit_idr BIGINT NOT NULL DEFAULT 0, created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP, CHECK (debit_idr >= 0 AND credit_idr >= 0), CHECK (debit_idr > 0 OR credit_idr > 0))`,
		`CREATE TABLE wallet_webhook_events (id UUID PRIMARY KEY DEFAULT gen_random_uuid(), provider VARCHAR(40) NOT NULL, event_id VARCHAR(255) NOT NULL, reference_id VARCHAR(150) NOT NULL, raw_status VARCHAR(50) NOT NULL DEFAULT '', amount BIGINT NOT NULL DEFAULT 0, currency VARCHAR(3) NOT NULL DEFAULT 'IDR', received_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), UNIQUE (provider, event_id))`,
		`CREATE UNIQUE INDEX idx_customer_wallet_topup_reference_unique ON customer_wallet_transactions(reference_id) WHERE type = 'DEPOSIT' AND reference_id LIKE 'TOPUP-%'`,
		`CREATE TABLE payment_intents (id UUID PRIMARY KEY, order_id UUID NOT NULL, customer_id UUID NOT NULL, market_code VARCHAR(32), currency CHAR(3), amount_minor BIGINT, provider VARCHAR(64), payment_method VARCHAR(64), state VARCHAR(32), provider_raw_status VARCHAR(128), provider_reference VARCHAR(255), routing_rule_version VARCHAR(128), version BIGINT, expires_at TIMESTAMPTZ, created_at TIMESTAMPTZ, updated_at TIMESTAMPTZ)`,
		`CREATE TABLE payment_reconciliation_exceptions (id UUID PRIMARY KEY DEFAULT gen_random_uuid(), intent_id UUID, provider VARCHAR(64) NOT NULL, provider_reference VARCHAR(255), exception_type VARCHAR(64) NOT NULL, expected_state VARCHAR(32), actual_state VARCHAR(32), expected_amount_minor BIGINT, actual_amount_minor BIGINT, currency CHAR(3), provider_batch_date DATE, status VARCHAR(24) NOT NULL DEFAULT 'OPEN' CHECK (status IN ('OPEN','IN_REVIEW','RESOLVED','ACCEPTED')), metadata JSONB NOT NULL DEFAULT '{}'::jsonb, first_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), resolved_at TIMESTAMPTZ, resolved_by UUID, resolution_note TEXT)`,
	} {
		if _, err := s.adminDB.Exec(statement); err != nil {
			t.Fatalf("scenario schema %q: %v", statement[:24], err)
		}
	}
	return s
}

func (s *topUpScenario) openDB() *sql.DB {
	s.t.Helper()
	db, err := sql.Open("postgres", s.dsn)
	if err != nil {
		s.t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		s.t.Fatal(err)
	}
	if _, err := db.Exec(`SET search_path TO ` + s.schema); err != nil {
		s.t.Fatal(err)
	}
	return db
}

func (s *topUpScenario) seedTopUp(amount, fee int64, reference string) (uuid.UUID, uuid.UUID) {
	s.t.Helper()
	walletID, customerID := uuid.New(), uuid.New()
	if _, err := s.adminDB.Exec(`INSERT INTO customer_wallets (id, customer_id) VALUES ($1, $2)`, walletID, customerID); err != nil {
		s.t.Fatal(err)
	}
	if _, err := s.adminDB.Exec(`INSERT INTO customer_wallet_transactions (wallet_id, type, amount, fee, status, reference_id) VALUES ($1, 'DEPOSIT', $2, $3, 'PENDING', $4)`, walletID, amount, fee, reference); err != nil {
		s.t.Fatal(err)
	}
	return walletID, customerID
}

func (s *topUpScenario) webhookHandler(db *sql.DB) http.Handler {
	s.t.Helper()
	doku, err := provider.NewDokuAdapter(provider.DokuConfig{
		BaseURL: "http://127.0.0.1:1", ClientID: "client", SecretKey: scenarioDokuSecret,
		RequestTarget: "/webhooks/doku", ReplayWindow: 5 * time.Minute,
		Now: func() time.Time { return s.now },
	})
	if err != nil {
		s.t.Fatal(err)
	}
	walletRepo := repository.NewPostgresWalletRepository(db, db)
	svc := service.NewWalletService(walletRepo, repository.NewPostgresLedgerRepository(db), nil, db, nil)
	h := handler.NewWebhookHandler(svc, provider.NewRegistry(doku), repository.NewPostgresPaymentIntentRepository(db))
	mux := http.NewServeMux()
	mux.HandleFunc("/webhooks/{provider}", h.Webhook)
	return mux
}

func (s *topUpScenario) postTopUp(h http.Handler, reference, status string, total int64, eventID string) *httptest.ResponseRecorder {
	return s.postWithSecret(h, reference, status, total, eventID, scenarioDokuSecret)
}

func (s *topUpScenario) postWithSecret(h http.Handler, reference, status string, total int64, eventID, secret string) *httptest.ResponseRecorder {
	body := fmt.Sprintf(`{"order":{"invoice_number":%q,"amount":%d,"currency":"IDR"},"transaction":{"status":%q,"original_request_id":%q},"customer":{"email":"customer@example.test","phone":"628111222333"}}`, reference, total, status, eventID)
	timestamp := s.now.Format(time.RFC3339)
	digest := sha256.Sum256([]byte(body))
	digestB64 := base64.StdEncoding.EncodeToString(digest[:])
	component := strings.Join([]string{
		"Client-Id:client", "Request-Id:req-" + eventID, "Request-Timestamp:" + timestamp,
		"Request-Target:/webhooks/doku", "Digest:" + digestB64,
	}, "\n")
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(component))
	request := httptest.NewRequest(http.MethodPost, "/webhooks/doku", strings.NewReader(body))
	request.Header.Set("Client-Id", "client")
	request.Header.Set("Request-Id", "req-"+eventID)
	request.Header.Set("Request-Timestamp", timestamp)
	request.Header.Set("Digest", digestB64)
	request.Header.Set("Signature", "HMACSHA256="+base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	recorder := httptest.NewRecorder()
	h.ServeHTTP(recorder, request)
	return recorder
}

type adminReconciliation struct {
	balance       int64
	status        string
	journals      int
	events        int
	debit, credit int64
}

func (s *topUpScenario) reconcile(walletID uuid.UUID, reference string) adminReconciliation {
	s.t.Helper()
	var r adminReconciliation
	if err := s.adminDB.QueryRow(`SELECT balance FROM customer_wallets WHERE id = $1`, walletID).Scan(&r.balance); err != nil {
		s.t.Fatal(err)
	}
	if err := s.adminDB.QueryRow(`SELECT status FROM customer_wallet_transactions WHERE reference_id = $1`, reference).Scan(&r.status); err != nil {
		s.t.Fatal(err)
	}
	if err := s.adminDB.QueryRow(`SELECT COUNT(*) FROM ledger_journals WHERE reference_id = $1`, reference).Scan(&r.journals); err != nil {
		s.t.Fatal(err)
	}
	if err := s.adminDB.QueryRow(`SELECT COUNT(*) FROM wallet_webhook_events WHERE reference_id = $1`, reference).Scan(&r.events); err != nil {
		s.t.Fatal(err)
	}
	if err := s.adminDB.QueryRow(`SELECT COALESCE(SUM(entry.debit_idr),0), COALESCE(SUM(entry.credit_idr),0) FROM ledger_entries entry JOIN ledger_journals journal ON journal.id = entry.journal_id WHERE journal.reference_id = $1`, reference).Scan(&r.debit, &r.credit); err != nil {
		s.t.Fatal(err)
	}
	return r
}

func TestWalletTopUpSuccessCreditsOnceAndBalancesLedger(t *testing.T) {
	s := newTopUpScenario(t)
	const ref = "TOPUP-success"
	walletID, _ := s.seedTopUp(50_000, 1_000, ref)
	h := s.webhookHandler(s.openDB())

	if rec := s.postTopUp(h, ref, "SUCCESS", 51_000, "evt-success-1"); rec.Code != http.StatusOK || rec.Body.String() != "SUCCESS" {
		t.Fatalf("valid SUCCESS webhook: status=%d body=%q", rec.Code, rec.Body.String())
	}
	after := s.reconcile(walletID, ref)
	if after.balance != 50_000 || after.status != string(domain.StatusCompleted) || after.journals != 1 || after.events != 1 || after.debit != 51_000 || after.credit != 51_000 {
		t.Fatalf("after SUCCESS: %+v, want balance/completed/1 journal/1 event and balanced total paid 51000", after)
	}

	// Duplicate provider delivery (same event id) must not add another event
	// row; a second success event id is recorded but cannot credit again.
	if rec := s.postTopUp(h, ref, "SUCCESS", 51_000, "evt-success-1"); rec.Code != http.StatusOK {
		t.Fatalf("duplicate event id: status=%d body=%q", rec.Code, rec.Body.String())
	}
	if sameEvent := s.reconcile(walletID, ref); sameEvent.events != 1 {
		t.Fatalf("duplicate event id recorded twice: %+v", sameEvent)
	}
	if rec := s.postTopUp(h, ref, "SUCCESS", 51_000, "evt-success-2"); rec.Code != http.StatusOK {
		t.Fatalf("second success event: status=%d body=%q", rec.Code, rec.Body.String())
	}
	dup := s.reconcile(walletID, ref)
	if dup.balance != 50_000 || dup.journals != 1 || dup.events != 2 || dup.debit != 51_000 || dup.credit != 51_000 {
		t.Fatalf("duplicate webhook credited again: %+v", dup)
	}
}

func TestWalletTopUpFailedExpiredAndLateWebhookNeverCredit(t *testing.T) {
	for _, tc := range []struct {
		rawStatus string
		want      domain.TransactionStatus
	}{
		{"FAILED", domain.StatusFailed},
		{"EXPIRED", domain.StatusExpired},
	} {
		t.Run(tc.rawStatus, func(t *testing.T) {
			s := newTopUpScenario(t)
			ref := "TOPUP-" + strings.ToLower(tc.rawStatus)
			walletID, _ := s.seedTopUp(25_000, 0, ref)
			h := s.webhookHandler(s.openDB())

			if rec := s.postTopUp(h, ref, tc.rawStatus, 25_000, "evt-"+tc.rawStatus); rec.Code != http.StatusOK {
				t.Fatalf("%s webhook: status=%d body=%q", tc.rawStatus, rec.Code, rec.Body.String())
			}
			res := s.reconcile(walletID, ref)
			if res.status != string(tc.want) || res.balance != 0 || res.journals != 0 {
				t.Fatalf("after %s: %+v, want terminal status without credit or journal", tc.rawStatus, res)
			}

			// Late SUCCESS after terminal failure/expiry is acknowledged (200)
			// but must not resurrect the transaction or credit the wallet.
			if rec := s.postTopUp(h, ref, "SUCCESS", 25_000, "evt-late-"+tc.rawStatus); rec.Code != http.StatusOK {
				t.Fatalf("late SUCCESS webhook: status=%d body=%q", rec.Code, rec.Body.String())
			}
			late := s.reconcile(walletID, ref)
			if late.status != string(tc.want) || late.balance != 0 || late.journals != 0 {
				t.Fatalf("late SUCCESS mutated terminal state: %+v", late)
			}
		})
	}
}

func TestWalletTopUpRejectsAttackersAndBadAmountsBeforeCredit(t *testing.T) {
	s := newTopUpScenario(t)
	const ref = "TOPUP-rejected"
	walletID, _ := s.seedTopUp(40_000, 500, ref)
	h := s.webhookHandler(s.openDB())

	forged := s.postWithSecret(h, ref, "SUCCESS", 40_500, "evt-forged", "wrong-secret")
	if forged.Code != http.StatusUnauthorized {
		t.Fatalf("forged signature: status=%d body=%q, want 401", forged.Code, forged.Body.String())
	}
	mismatch := s.postTopUp(h, ref, "SUCCESS", 40_000, "evt-bad-amount")
	if mismatch.Code != http.StatusOK || mismatch.Body.String() != "SUCCESS" {
		t.Fatalf("authentic wrong amount: status=%d body=%q, want 200 ack with exception", mismatch.Code, mismatch.Body.String())
	}
	res := s.reconcile(walletID, ref)
	if res.status != string(domain.StatusPending) || res.balance != 0 || res.journals != 0 || res.events != 0 {
		t.Fatalf("rejected callbacks must leave state untouched: %+v", res)
	}
	var exceptions int
	if err := s.adminDB.QueryRow(`SELECT COUNT(*) FROM payment_reconciliation_exceptions WHERE provider_reference=$1 AND exception_type='WALLET_TOPUP_AMOUNT_MISMATCH' AND intent_id IS NULL AND status='OPEN'`, ref).Scan(&exceptions); err != nil || exceptions != 1 {
		t.Fatalf("wrong amount must leave one durable exception: count=%d err=%v", exceptions, err)
	}
}

func TestWalletTopUpConcurrentCallbacksCreditOnce(t *testing.T) {
	s := newTopUpScenario(t)
	const ref = "TOPUP-concurrent"
	walletID, _ := s.seedTopUp(30_000, 0, ref)
	handlers := []http.Handler{s.webhookHandler(s.openDB()), s.webhookHandler(s.openDB())}

	var wg sync.WaitGroup
	codes := make([]int, len(handlers))
	for i := range handlers {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			codes[i] = s.postTopUp(handlers[i], ref, "SUCCESS", 30_000, fmt.Sprintf("evt-race-%d", i)).Code
		}(i)
	}
	wg.Wait()
	for i, code := range codes {
		if code != http.StatusOK {
			t.Fatalf("concurrent webhook %d: status=%d, want 200", i, code)
		}
	}
	res := s.reconcile(walletID, ref)
	if res.balance != 30_000 || res.status != string(domain.StatusCompleted) || res.journals != 1 || res.debit != 30_000 || res.credit != 30_000 {
		t.Fatalf("concurrent callbacks broke credit-once invariant: %+v", res)
	}
}
