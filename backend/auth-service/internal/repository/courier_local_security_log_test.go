package repository

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"tembus/auth-service/internal/domain"
)

// Regression untuk 42P01 `courier_local_security_logs`.
//
// LogLocalSecurityEvent menulis ke tabel yang tidak pernah dibuat migrasi mana
// pun, sehingga pernyataannya selalu ditolak sebelum eksekusi:
//
//	42P01: relation "courier_local_security_logs" does not exist
//
// Akibatnya setiap aksi keamanan lokal kurir (panik, rekam paksa, dan sejenisnya)
// tidak meninggalkan jejak audit sama sekali. Tabelnya kini dibuat oleh migrasi
// 20261221000003, dengan courier_id mengacu courier_profiles.id karena
// AuthService mengisinya dari GetProfileByUserID(...).ID.
//
// Test ini mengeksekusi jalurnya ke Postgres lalu MEMBACA kembali barisnya -
// bukan sekadar menuntut tidak ada galat, karena yang gagal sebelumnya justru
// eksekusi, bukan pemetaan.

func TestLogLocalSecurityEventPersistsRow(t *testing.T) {
	db := openUsersStoreDB(t)
	ctx := context.Background()
	repo := NewPostgresRepository(db, db)

	// Kurir: user lalu profilnya. courier_id menunjuk courier_profiles.id.
	userID := uuid.NewString()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO users (id, phone_number, full_name, role, status, is_verified)
		VALUES ($1, $2, 'Jejak Keamanan Kurir', 'courier', 'active', true)`,
		userID, "+62887"+uuid.NewString()[:8]); err != nil {
		t.Fatalf("seed user: %v", err)
	}

	var profileID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO courier_profiles (
			user_id, onboarding_status, verification_status, is_verified, onboarding_checklist
		) VALUES ($1, 'ACTIVE', 'approved', TRUE, '{"passed": true}'::jsonb)
		RETURNING id::text`, userID).Scan(&profileID); err != nil {
		t.Fatalf("seed courier profile: %v", err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = db.ExecContext(bg, `DELETE FROM courier_local_security_logs WHERE courier_id = $1`, profileID)
		_, _ = db.ExecContext(bg, `DELETE FROM courier_profiles WHERE id = $1`, profileID)
		_, _ = db.ExecContext(bg, `DELETE FROM users WHERE id = $1`, userID)
	})

	orderID := uuid.NewString()
	entry := &domain.CourierLocalSecurityLog{
		CourierID:  profileID,
		ActionType: "panic_button",
		Method:     "app",
		OrderID:    &orderID,
		CreatedAt:  time.Now().UTC(),
	}
	if err := repo.LogLocalSecurityEvent(ctx, entry); err != nil {
		t.Fatalf("LogLocalSecurityEvent harus mengeksekusi INSERT (regresi 42P01): %v", err)
	}

	var (
		gotAction string
		gotMethod string
		gotOrder  string
		count     int
	)
	if err := db.QueryRowContext(ctx, `
		SELECT action_type, method, COALESCE(order_id::text, '')
		FROM courier_local_security_logs
		WHERE courier_id = $1`, profileID).Scan(&gotAction, &gotMethod, &gotOrder); err != nil {
		t.Fatalf("baris jejak keamanan tidak terbaca kembali: %v", err)
	}
	if gotAction != entry.ActionType {
		t.Fatalf("action_type = %q, want %q", gotAction, entry.ActionType)
	}
	if gotMethod != entry.Method {
		t.Fatalf("method = %q, want %q", gotMethod, entry.Method)
	}
	if gotOrder != orderID {
		t.Fatalf("order_id = %q, want %q", gotOrder, orderID)
	}

	// order_id opsional: aksi tanpa order harus tetap tercatat.
	if err := repo.LogLocalSecurityEvent(ctx, &domain.CourierLocalSecurityLog{
		CourierID:  profileID,
		ActionType: "session_lock",
		Method:     "app",
		OrderID:    nil,
		CreatedAt:  time.Now().UTC(),
	}); err != nil {
		t.Fatalf("LogLocalSecurityEvent tanpa order_id harus tetap berhasil: %v", err)
	}
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM courier_local_security_logs WHERE courier_id = $1`, profileID).Scan(&count); err != nil {
		t.Fatalf("hitung jejak keamanan: %v", err)
	}
	if count != 2 {
		t.Fatalf("jumlah jejak keamanan = %d, want 2", count)
	}
}
