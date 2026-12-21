package platform

import (
	"context"
	"database/sql"
	"testing"
	"time"
)

// Integrasi untuk gerbang PREPARE (docs/bug-sweep/PREPARE-ALL.md), bug #3.
//
// MarkDeliveryFailure menetapkan `status = $2` dan juga membandingkannya dengan
// literal `CASE WHEN $2 = 'retry'`. Tanpa cast, Postgres menyimpulkan dua tipe
// untuk parameter yang sama dan menolak seluruh pernyataan sebelum eksekusi
// (42P08) - jadi pengiriman webhook yang gagal tidak pernah mendapat jadwal
// retry. Diperbaiki dengan $2::text.
//
// Test ini mengeksekusi SQL ke Postgres sungguhan; itu penting karena test lain
// di paket ini tidak menyentuh database sama sekali, dan itulah sebabnya bug ini
// tidak terlihat.

func readDeliveryState(t *testing.T, ctx context.Context, db *sql.DB, id string) (string, sql.NullTime, sql.NullString) {
	t.Helper()
	var status string
	var nextAttempt sql.NullTime
	var lastError sql.NullString
	if err := db.QueryRowContext(ctx, `
		SELECT status, next_attempt_at, last_error
		FROM developer_webhook_deliveries WHERE id = $1`, id).
		Scan(&status, &nextAttempt, &lastError); err != nil {
		t.Fatalf("read delivery: %v", err)
	}
	return status, nextAttempt, lastError
}

func TestMarkDeliveryFailureSchedulesRetryOnTransientError(t *testing.T) {
	db := openDisposableDB(t)
	ctx := context.Background()
	fixture := seedWebhookDelivery(t, ctx, db)

	store := NewStore(db, nil)
	// 503 = kegagalan sementara: harus dijadwalkan ulang, bukan dimatikan.
	delivery := Delivery{ID: fixture.DeliveryID, AttemptCount: 1}
	if err := store.MarkDeliveryFailure(ctx, delivery, 503, "upstream unavailable"); err != nil {
		t.Fatalf("MarkDeliveryFailure harus mengeksekusi SQL (regresi 42P08): %v", err)
	}

	status, nextAttempt, lastError := readDeliveryState(t, ctx, db, fixture.DeliveryID)
	if status != "retry" {
		t.Fatalf("status = %q, want retry", status)
	}
	// Baris inilah bukti intinya: cabang CASE hanya berjalan bila tipe parameter
	// konsisten, jadi jadwal yang tertulis membuktikan perbaikannya.
	if !nextAttempt.Valid {
		t.Fatal("next_attempt_at harus terjadwal untuk kegagalan yang dapat diulang")
	}
	if !nextAttempt.Time.After(time.Now().Add(-time.Minute)) {
		t.Fatalf("next_attempt_at = %s, harus di masa depan", nextAttempt.Time)
	}
	if !lastError.Valid || lastError.String == "" {
		t.Error("last_error harus mencatat alasan kegagalan")
	}
}

func TestMarkDeliveryFailureMarksDeadOnClientError(t *testing.T) {
	db := openDisposableDB(t)
	ctx := context.Background()
	fixture := seedWebhookDelivery(t, ctx, db)

	store := NewStore(db, nil)
	// 400 = permintaan salah dari klien: tidak diulang.
	delivery := Delivery{ID: fixture.DeliveryID, AttemptCount: 1}
	if err := store.MarkDeliveryFailure(ctx, delivery, 400, "bad request"); err != nil {
		t.Fatalf("MarkDeliveryFailure harus mengeksekusi SQL: %v", err)
	}

	status, _, lastError := readDeliveryState(t, ctx, db, fixture.DeliveryID)
	if status != "dead" {
		t.Fatalf("status = %q, want dead untuk respons tidak dapat diulang", status)
	}
	if !lastError.Valid || lastError.String == "" {
		t.Error("last_error harus mencatat alasan kegagalan")
	}
}
