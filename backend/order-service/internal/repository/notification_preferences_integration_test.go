package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"tembus/order-service/internal/domain"
)

// Regression untuk 42P01 `user_notification_preferences`.
//
// GetPreferences dan UpdatePreferences menyentuh tabel yang tidak pernah dibuat
// migrasi mana pun, sehingga keduanya selalu gagal sebelum eksekusi:
//
//	42P01: relation "user_notification_preferences" does not exist
//
// Artinya preferensi notifikasi pengguna tidak pernah bisa disimpan maupun
// dibaca - setiap pengguna selalu mendapat nilai default. Tabelnya kini dibuat
// oleh migrasi 20261221000003.
//
// Test ini mengeksekusi jalur nyatanya ke Postgres: simpan preferensi, baca
// kembali, lalu simpan lagi dengan nilai berbeda dan tuntut baris yang sama
// diperbarui (bukan digandakan), karena ON CONFLICT (user_id) mengandalkan
// primary key user_id.

func openNotificationPrefsDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("TEMBUS_TEST_DATABASE_URL")
	}
	if dsn == "" {
		if os.Getenv("CI") != "" {
			t.Fatalf("database DSN wajib di CI untuk regresi preferensi notifikasi")
		}
		t.Skip("skip: butuh TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL / TEMBUS_TEST_DATABASE_URL")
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

func seedNotificationPrefsUser(t *testing.T, ctx context.Context, db *sql.DB) uuid.UUID {
	t.Helper()
	userID := uuid.New()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO users (id, phone_number, full_name, role, status, is_verified)
		VALUES ($1, $2, 'Preferensi Notifikasi Test', 'customer', 'active', true)`,
		userID, "+62881"+uuid.NewString()[:8]); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		// Urutan FK: preferensi lebih dulu, baru users. Membalik urutan ini
		// akan ditolak user_notification_preferences_user_id_fkey, dan galat
		// itu tidak boleh ditelan: pembersihan yang gagal diam-diam membuat
		// run kedua menabrak baris sisa run pertama.
		if _, err := db.ExecContext(bg,
			`DELETE FROM user_notification_preferences WHERE user_id = $1`, userID); err != nil {
			t.Errorf("cleanup preferensi notifikasi: %v", err)
			return
		}
		if _, err := db.ExecContext(bg, `DELETE FROM users WHERE id = $1`, userID); err != nil {
			t.Errorf("cleanup user preferensi notifikasi: %v", err)
		}
	})
	return userID
}

func TestUserNotificationPreferencesRoundTrip(t *testing.T) {
	db := openNotificationPrefsDB(t)
	ctx := context.Background()
	userID := seedNotificationPrefsUser(t, ctx, db)
	repo := NewPostgresNotificationRepo(sqlx.NewDb(db, "postgres"))

	// Sebelum ada baris: default, bukan galat.
	initial, err := repo.GetPreferences(ctx, userID)
	if err != nil {
		t.Fatalf("GetPreferences harus mengembalikan default, bukan galat 42P01: %v", err)
	}
	if initial == nil || !initial.EmailEnabled || !initial.PushEnabled {
		t.Fatalf("default preferensi tidak sesuai: %+v", initial)
	}

	// Simpan nilai yang berbeda dari default.
	saved := &domain.UserNotificationPreference{
		UserID:          userID,
		EmailEnabled:    false,
		PushEnabled:     true,
		SMSEnabled:      false,
		WhatsAppEnabled: true,
	}
	if err := repo.UpdatePreferences(ctx, saved); err != nil {
		t.Fatalf("UpdatePreferences harus mengeksekusi INSERT (regresi 42P01): %v", err)
	}

	got, err := repo.GetPreferences(ctx, userID)
	if err != nil {
		t.Fatalf("GetPreferences setelah simpan: %v", err)
	}
	if got.EmailEnabled || got.SMSEnabled || !got.PushEnabled || !got.WhatsAppEnabled {
		t.Fatalf("preferensi tidak terputar balik: %+v", got)
	}

	// Simpanan kedua harus MEMPERBARUI baris yang sama, bukan menambah baris.
	saved.EmailEnabled = true
	saved.SMSEnabled = true
	if err := repo.UpdatePreferences(ctx, saved); err != nil {
		t.Fatalf("UpdatePreferences kedua harus memperbarui (ON CONFLICT user_id): %v", err)
	}
	var count int
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM user_notification_preferences WHERE user_id = $1`, userID).Scan(&count); err != nil {
		t.Fatalf("hitung baris preferensi: %v", err)
	}
	if count != 1 {
		t.Fatalf("jumlah baris preferensi = %d, want 1", count)
	}
	after, err := repo.GetPreferences(ctx, userID)
	if err != nil {
		t.Fatalf("GetPreferences setelah simpanan kedua: %v", err)
	}
	if !after.EmailEnabled || !after.SMSEnabled {
		t.Fatalf("preferensi tidak ikut berubah pada simpanan kedua: %+v", after)
	}
}
