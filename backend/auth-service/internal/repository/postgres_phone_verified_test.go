package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/lib/pq"
)

// F7: MarkPhoneVerified menulis bukti verifikasi nomor ke kolom timestamp.
// Test ini memakai Postgres sungguhan karena yang dibuktikan adalah bentuk
// data dan perilaku UPDATE, bukan pemanggilan method.
func openPhoneVerifiedDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("TEMBUS_TEST_DATABASE_URL")
	}
	if dsn == "" {
		t.Skip("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL / TEMBUS_TEST_DATABASE_URL tidak diset")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.Ping(); err != nil {
		t.Fatalf("ping db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestMarkPhoneVerifiedWritesTheProofTimestamp(t *testing.T) {
	db := openPhoneVerifiedDB(t)
	repo := NewPostgresRepository(db, db)
	ctx := context.Background()

	phone := fmt.Sprintf("+62888%09d", time.Now().UnixNano()%1_000_000_000)
	var userID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO users (phone_number, full_name, role, status, is_verified)
		VALUES ($1, 'Penumpang F7', 'customer', 'active', true)
		RETURNING id::text`, phone).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM users WHERE id = $1`, userID) })

	if err := repo.MarkPhoneVerified(ctx, userID); err != nil {
		t.Fatalf("MarkPhoneVerified() error = %v", err)
	}

	var phoneVerifiedAt sql.NullTime
	if err := db.QueryRowContext(ctx, `SELECT phone_verified_at FROM users WHERE id = $1`, userID).Scan(&phoneVerifiedAt); err != nil {
		t.Fatalf("read phone_verified_at: %v", err)
	}
	if !phoneVerifiedAt.Valid {
		t.Fatal("phone_verified_at = NULL setelah MarkPhoneVerified, want timestamp")
	}

	// Panggilan ulang adalah jalur normal (verifikasi berikutnya), bukan bukti palsu.
	if err := repo.MarkPhoneVerified(ctx, userID); err != nil {
		t.Fatalf("MarkPhoneVerified() kedua error = %v", err)
	}

	err := repo.MarkPhoneVerified(ctx, uuid.NewString())
	if !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("MarkPhoneVerified(user tidak ada) error = %v, want sql.ErrNoRows", err)
	}
}
