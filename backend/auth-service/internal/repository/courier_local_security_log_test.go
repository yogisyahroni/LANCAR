package repository

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"tembus/auth-service/internal/domain"
	"tembus/pkg/testdb"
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
	// Urutan FK: log menunjuk profil, profil menunjuk user.
	testdb.Cleanup(t, db,
		testdb.Step{Desc: "hapus jejak keamanan", Query: `DELETE FROM courier_local_security_logs WHERE courier_id = $1`, Args: []any{profileID}},
		testdb.Step{Desc: "hapus profil kurir", Query: `DELETE FROM courier_profiles WHERE id = $1`, Args: []any{profileID}},
		testdb.Step{Desc: "hapus user", Query: `DELETE FROM users WHERE id = $1`, Args: []any{userID}},
	)

	// order_id kini ber-FK ke orders(id) (migrasi 20261221000004), jadi UUID
	// karangan ditolak 23503. Fixture memakai order sungguhan.
	orderID := insertSecurityLogTestOrder(t, db, userID)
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

// Regression: menghapus profil kurir tidak boleh menghapus jejak auditnya.
//
// Sebelum migrasi 20261221000005, courier_id adalah UUID NOT NULL dengan FK
// ON DELETE CASCADE. Konsekuensinya bukti aksi keamanan (panic button, rekam
// paksa, session lock) ikut terhapus begitu profil kurir dihapus - justru pada
// saat bukti itu paling dibutuhkan.
//
// Test ini menuntut dua hal sekaligus: baris audit TETAP ADA setelah profil
// dihapus, dan courier_id menjadi NULL (SET NULL), bukan baris yatim yang
// menunjuk profil yang tidak ada lagi.
func TestCourierSecurityLogSurvivesCourierProfileDeletion(t *testing.T) {
	db := openUsersStoreDB(t)
	ctx := context.Background()
	repo := NewPostgresRepository(db, db)

	const marker = "audit_survives_profile_delete"

	userID := uuid.NewString()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO users (id, phone_number, full_name, role, status, is_verified)
		VALUES ($1, $2, 'Kurir Audit Bertahan', 'courier', 'active', true)`,
		userID, "+62888"+uuid.NewString()[:8]); err != nil {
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
		// Baris audit bisa punya courier_id NULL setelah profil dihapus, jadi
		// pembersihan memakai penanda action_type, bukan courier_id.
		if _, err := db.ExecContext(bg,
			`DELETE FROM courier_local_security_logs WHERE action_type = $1`, marker); err != nil {
			t.Errorf("cleanup jejak audit: %v", err)
		}
		if _, err := db.ExecContext(bg, `DELETE FROM courier_profiles WHERE user_id = $1`, userID); err != nil {
			t.Errorf("cleanup courier_profiles: %v", err)
		}
		if _, err := db.ExecContext(bg, `DELETE FROM users WHERE id = $1`, userID); err != nil {
			t.Errorf("cleanup users: %v", err)
		}
	})

	if err := repo.LogLocalSecurityEvent(ctx, &domain.CourierLocalSecurityLog{
		CourierID:  profileID,
		ActionType: marker,
		Method:     "app",
		CreatedAt:  time.Now().UTC(),
	}); err != nil {
		t.Fatalf("LogLocalSecurityEvent: %v", err)
	}

	// Hapus profil kurir - di sinilah CASCADE dulu menghapus bukti auditnya.
	if _, err := db.ExecContext(ctx, `DELETE FROM courier_profiles WHERE id = $1`, profileID); err != nil {
		t.Fatalf("hapus profil kurir: %v", err)
	}

	var (
		rows      int
		courierID *string
	)
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(*), MAX(courier_id::text) FROM courier_local_security_logs WHERE action_type = $1`,
		marker).Scan(&rows, &courierID); err != nil {
		t.Fatalf("baca jejak audit setelah profil dihapus: %v", err)
	}
	if rows != 1 {
		t.Fatalf("baris jejak audit setelah profil dihapus = %d, want 1 (ON DELETE CASCADE menghapus bukti audit)", rows)
	}
	if courierID != nil {
		t.Fatalf("courier_id setelah profil dihapus = %q, want NULL (SET NULL)", *courierID)
	}
}

// insertSecurityLogTestOrder membuat order sungguhan untuk fixture jejak audit.
//
// Sebelum migrasi 20261221000004 (FK order_id), fixture ini cukup memakai UUID
// karangan karena tidak ada yang memeriksanya. Setelah FK terpasang, UUID
// karangan ditolak 23503 - dan itu benar: order_id harus menunjuk order nyata.
// Membuat order dari nol lebih tahan lama daripada menyalin baris yang kebetulan
// ada, karena tidak bergantung pada data yang tersisa di database.
func insertSecurityLogTestOrder(t *testing.T, db *sql.DB, customerID string) string {
	t.Helper()
	ctx := context.Background()

	// trg_order_requires_execution_leg adalah constraint trigger DEFERRABLE: ia
	// diperiksa saat transaksi berakhir. Go menjalankan setiap ExecContext di
	// transaksi implisitnya sendiri, jadi order yang di-INSERT tanpa leg akan
	// ditolak P0001 ("has no execution leg") sebelum leg sempat dibuat. Order dan
	// leg 1 karena itu harus dibuat dalam SATU transaksi eksplisit.
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("mulai transaksi order fixture: %v", err)
	}
	defer rollbackUnlessCommitted(t, ctx, tx)

	var orderID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO orders (
			order_number, customer_id, model, status,
			pickup_location, pickup_address, dropoff_location, dropoff_address,
			base_price_idr, total_price_idr, ppn_idr, mdr_idr
		) VALUES (
			$1, $2, 'food', 'pending_payment',
			ST_SetSRID(ST_MakePoint(106.8229, -6.1944), 4326)::geography, 'Jl. Uji 1',
			ST_SetSRID(ST_MakePoint(106.8456, -6.2088), 4326)::geography, 'Jl. Uji 2',
			10000, 12000, 1200, 480
		) RETURNING id::text`,
		"SECLOG-"+uuid.NewString()[:12], customerID).Scan(&orderID); err != nil {
		t.Fatalf("seed order untuk fixture jejak audit: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO order_legs (order_id, leg_number, status, assigned_fee_idr)
		VALUES ($1, 1, 'pending', 0)`, orderID); err != nil {
		t.Fatalf("seed leg 1 untuk order fixture: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit order fixture: %v", err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		// enforce_order_leg_lifecycle menolak menghapus leg selama order masih
		// berstatus aktif, dan FK order_legs_order_id_fkey menolak menghapus
		// order yang leg-nya masih ada. Jadi urutannya: pindahkan order ke
		// status terminal dulu, lalu hapus leg dan order dalam SATU transaksi
		// (trigger-nya DEFERRABLE, jadi diperiksa saat COMMIT ketika order dan
		// leg sudah tidak ada).
		tx, err := db.BeginTx(bg, nil)
		if err != nil {
			t.Errorf("cleanup order fixture: mulai transaksi: %v", err)
			return
		}
		defer rollbackUnlessCommitted(t, bg, tx)
		if _, err := tx.ExecContext(bg,
			`UPDATE orders SET status = 'cancelled' WHERE id = $1`, orderID); err != nil {
			t.Errorf("cleanup order fixture: set status terminal: %v", err)
			return
		}
		if _, err := tx.ExecContext(bg,
			`DELETE FROM order_legs WHERE order_id = $1`, orderID); err != nil {
			t.Errorf("cleanup order_legs fixture: %v", err)
			return
		}
		if _, err := tx.ExecContext(bg, `DELETE FROM orders WHERE id = $1`, orderID); err != nil {
			t.Errorf("cleanup order fixture: %v", err)
			return
		}
		if err := tx.Commit(); err != nil {
			t.Errorf("cleanup order fixture: commit: %v", err)
		}
	})
	return orderID
}

// rollbackUnlessCommitted melepas transaksi fixture secara aman. Galatnya
// DIPERIKSA, bukan dibuang: pemanggilan bare `defer tx.Rollback()` ditolak
// errcheck, dan membuangnya berarti kegagalan melepas transaksi tidak pernah
// terlihat.
//
// sql.ErrTxDone diabaikan dengan sengaja. Setelah tx.Commit() berhasil,
// Rollback mengembalikan ErrTxDone - itu keadaan normal pada deferred rollback,
// bukan kegagalan.
func rollbackUnlessCommitted(t *testing.T, ctx context.Context, tx *sql.Tx) {
	t.Helper()
	if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		t.Errorf("rollback transaksi fixture: %v", err)
	}
}
