package repository_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"tembus/payment-service/internal/domain"
	"tembus/payment-service/internal/repository"
)

func setIntentStateAndExpiry(t *testing.T, db *sql.DB, id uuid.UUID, state string, expiresAt time.Time, rawStatus string) {
	t.Helper()
	if _, err := db.Exec(`UPDATE payment_intents SET state=$2, expires_at=$3, provider_raw_status=$4 WHERE id=$1`, id, state, expiresAt, rawStatus); err != nil {
		t.Fatal(err)
	}
}

func TestExpireDuePaymentIntentsTransitionsOnlyDueNonTerminalIntents(t *testing.T) {
	db := newIntentExceptionSchema(t)
	if _, err := db.Exec(`ALTER TABLE payment_intent_events ADD CONSTRAINT payment_intent_events_source_check CHECK (source IN ('provider_webhook','client_return','lookup','reconciliation','admin'))`); err != nil {
		t.Fatal(err)
	}
	repo := repository.NewPostgresPaymentIntentRepository(db)
	now := time.Now().UTC().Truncate(time.Microsecond)
	dueCreated := seedPaymentIntent(t, db, "doku", "ref-expiry-due-created")
	dueAction := seedPaymentIntent(t, db, "doku", "ref-expiry-due-action")
	dueProcessing := seedPaymentIntent(t, db, "doku", "ref-expiry-due-processing")
	dueUnknown := seedPaymentIntent(t, db, "doku", "ref-expiry-due-unknown")
	futureCreated := seedPaymentIntent(t, db, "doku", "ref-expiry-future")
	paidPast := seedPaymentIntent(t, db, "doku", "ref-expiry-paid")
	for _, row := range []struct {
		id     uuid.UUID
		state  string
		expiry time.Time
		raw    string
	}{
		{dueCreated, "CREATED", now.Add(-5 * time.Minute), "PENDING"},
		{dueAction, "REQUIRES_ACTION", now.Add(-6 * time.Minute), "PENDING"},
		{dueProcessing, "PROCESSING", now.Add(-10 * time.Minute), "PROCESSING"},
		{dueUnknown, "UNKNOWN", now.Add(-7 * time.Minute), "UNKNOWN"},
		{futureCreated, "CREATED", now.Add(time.Hour), "PENDING"},
		{paidPast, "PAID", now.Add(-2 * time.Hour), "PAID"},
	} {
		setIntentStateAndExpiry(t, db, row.id, row.state, row.expiry, row.raw)
	}

	expired, err := repo.ExpireDue(context.Background(), now, 10)
	if err != nil || expired != 4 {
		t.Fatalf("first sweep = %d, err=%v, want 4", expired, err)
	}
	dueIDs := []uuid.UUID{dueCreated, dueAction, dueProcessing, dueUnknown}
	wantRaw := map[uuid.UUID]string{
		dueCreated:    "PENDING",
		dueAction:     "PENDING",
		dueProcessing: "PROCESSING",
		dueUnknown:    "UNKNOWN",
	}
	for _, id := range dueIDs {
		var state, rawStatus string
		var version int64
		if err := db.QueryRow(`SELECT state, version, provider_raw_status FROM payment_intents WHERE id=$1`, id).Scan(&state, &version, &rawStatus); err != nil {
			t.Fatal(err)
		}
		if state != string(domain.PaymentIntentExpired) || version != 2 {
			t.Fatalf("expired intent %s: state=%s version=%d, want EXPIRED/2", id, state, version)
		}
		if rawStatus != wantRaw[id] {
			t.Fatalf("expired intent %s raw status = %q, want preserved %q", id, rawStatus, wantRaw[id])
		}
		var eventID, source, eventRaw, normalized string
		var occurredAt time.Time
		if err := db.QueryRow(`SELECT event_id, source, provider_raw_status, normalized_state, occurred_at FROM payment_intent_events WHERE intent_id=$1`, id).Scan(&eventID, &source, &eventRaw, &normalized, &occurredAt); err != nil {
			t.Fatal(err)
		}
		if eventID != "system-expiry" || source != "reconciliation" || eventRaw != "EXPIRED" || normalized != "EXPIRED" || !occurredAt.Equal(now) {
			t.Fatalf("expiry event for %s = %s/%s/%s/%s/%s", id, eventID, source, eventRaw, normalized, occurredAt)
		}
	}
	for _, id := range []uuid.UUID{futureCreated, paidPast} {
		var state string
		var version, events int
		if err := db.QueryRow(`SELECT state, version FROM payment_intents WHERE id=$1`, id).Scan(&state, &version); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(`SELECT COUNT(*) FROM payment_intent_events WHERE intent_id=$1`, id).Scan(&events); err != nil {
			t.Fatal(err)
		}
		wantState := "CREATED"
		if id == paidPast {
			wantState = "PAID"
		}
		if state != wantState || version != 1 || events != 0 {
			t.Fatalf("untouched intent %s: state=%s version=%d events=%d, want %s/1/0", id, state, version, events, wantState)
		}
	}

	again, err := repo.ExpireDue(context.Background(), now, 10)
	if err != nil || again != 0 {
		t.Fatalf("idempotent sweep = %d, err=%v, want 0", again, err)
	}
	var allEvents int
	if err := db.QueryRow(`SELECT COUNT(*) FROM payment_intent_events`).Scan(&allEvents); err != nil {
		t.Fatal(err)
	}
	if allEvents != 4 {
		t.Fatalf("events after replay = %d, want 4", allEvents)
	}

	_, err = repo.ApplyEvent(context.Background(), domain.PaymentIntentEvent{
		IntentID:          dueCreated,
		EventID:           "late-paid-after-expiry",
		Source:            "provider_webhook",
		ProviderRawStatus: "PAID",
		NormalizedState:   domain.PaymentIntentPaid,
		ProviderReference: "ref-expiry-due-created",
		OccurredAt:        now.Add(time.Minute),
	})
	if !errors.Is(err, domain.ErrPaymentIntentTerminal) {
		t.Fatalf("late success after system expiry = %v, want ErrPaymentIntentTerminal", err)
	}
	var state string
	var exceptions int
	if err := db.QueryRow(`SELECT state FROM payment_intents WHERE id=$1`, dueCreated).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM payment_reconciliation_exceptions WHERE intent_id=$1 AND exception_type='LATE_TERMINAL_CALLBACK' AND expected_state='EXPIRED' AND actual_state='PAID'`, dueCreated).Scan(&exceptions); err != nil {
		t.Fatal(err)
	}
	if state != "EXPIRED" || exceptions != 1 {
		t.Fatalf("late success after expiry: state=%s exceptions=%d, want EXPIRED/1", state, exceptions)
	}
}

func TestExpireDuePaymentIntentsRespectsBatchLimit(t *testing.T) {
	db := newIntentExceptionSchema(t)
	repo := repository.NewPostgresPaymentIntentRepository(db)
	now := time.Now().UTC()
	for i := 0; i < 3; i++ {
		id := seedPaymentIntent(t, db, "doku", "ref-expiry-batch-"+string(rune('a'+i)))
		setIntentStateAndExpiry(t, db, id, "CREATED", now.Add(-time.Minute), "PENDING")
	}
	first, err := repo.ExpireDue(context.Background(), now, 2)
	if err != nil || first != 2 {
		t.Fatalf("first batch = %d, err=%v, want 2", first, err)
	}
	second, err := repo.ExpireDue(context.Background(), now, 2)
	if err != nil || second != 1 {
		t.Fatalf("second batch = %d, err=%v, want 1", second, err)
	}
	third, err := repo.ExpireDue(context.Background(), now, 2)
	if err != nil || third != 0 {
		t.Fatalf("third batch = %d, err=%v, want 0", third, err)
	}
}

func TestExpireDuePaymentIntentsSkipsRowsLockedByAnotherTransaction(t *testing.T) {
	ctx := context.Background()
	db := newIntentExceptionSchema(t)
	repo := repository.NewPostgresPaymentIntentRepository(db)
	now := time.Now().UTC()
	id := seedPaymentIntent(t, db, "doku", "ref-expiry-skip-locked")
	setIntentStateAndExpiry(t, db, id, "CREATED", now.Add(-time.Minute), "PENDING")

	var schema string
	if err := db.QueryRowContext(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	// The pool keeps sessions with SET search_path, so open and return a second
	// session with the same schema before the sweep checks SKIP LOCKED.
	db.SetMaxOpenConns(2)
	locker, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = locker.Close() }()
	if _, err := locker.ExecContext(ctx, `SET search_path TO `+schema); err != nil {
		t.Fatal(err)
	}
	other, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.ExecContext(ctx, `SET search_path TO `+schema); err != nil {
		_ = other.Close()
		t.Fatal(err)
	}
	if err := other.Close(); err != nil {
		t.Fatal(err)
	}

	tx, err := locker.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var lockedID uuid.UUID
	if err := tx.QueryRowContext(ctx, `SELECT id FROM payment_intents WHERE id=$1 FOR UPDATE`, id).Scan(&lockedID); err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
	sweepCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	expired, err := repo.ExpireDue(sweepCtx, now, 10)
	if err != nil || expired != 0 {
		_ = tx.Rollback()
		t.Fatalf("sweep while row locked = %d, err=%v, want 0", expired, err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	expired, err = repo.ExpireDue(ctx, now, 10)
	if err != nil || expired != 1 {
		t.Fatalf("sweep after lock released = %d, err=%v, want 1", expired, err)
	}
	var state string
	if err := db.QueryRowContext(ctx, `SELECT state FROM payment_intents WHERE id=$1`, id).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "EXPIRED" {
		t.Fatalf("state after lock released = %s, want EXPIRED", state)
	}
}

func TestExpireDuePaymentIntentsRollsBackWhenEventWriteFails(t *testing.T) {
	db := newIntentExceptionSchema(t)
	repo := repository.NewPostgresPaymentIntentRepository(db)
	now := time.Now().UTC()
	id := seedPaymentIntent(t, db, "doku", "ref-expiry-rollback")
	setIntentStateAndExpiry(t, db, id, "CREATED", now.Add(-time.Minute), "PENDING")
	if _, err := db.Exec(`DROP TABLE payment_intent_events`); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ExpireDue(context.Background(), now, 10); err == nil {
		t.Fatal("expected expiry to fail when the event table is unavailable")
	}
	var state string
	var version int64
	if err := db.QueryRow(`SELECT state, version FROM payment_intents WHERE id=$1`, id).Scan(&state, &version); err != nil {
		t.Fatal(err)
	}
	if state != "CREATED" || version != 1 {
		t.Fatalf("failed expiry must not commit state change: state=%s version=%d", state, version)
	}
}
