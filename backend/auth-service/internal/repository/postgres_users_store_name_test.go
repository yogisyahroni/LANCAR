package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"github.com/google/uuid"
	_ "github.com/lib/pq"

	"tembus/auth-service/internal/domain"
)

// Regression for BUG-USERS-STORE-NAME-001.
//
// `users.store_name` dan `users.default_pickup_address` dipakai oleh empat
// pernyataan auth-service (GetByPhoneNumber, GetByID, Create, Update) tetapi
// tidak pernah dibuat migrasi mana pun, sehingga semuanya ditolak Postgres
// dengan 42703 sebelum dieksekusi:
//
//	column "store_name" of relation "users" does not exist
//
// Artinya registrasi dan login tidak pernah bisa berjalan pada basis data yang
// dibangun dari migrasi repo ini.
//
// Test ini mengeksekusi pernyataan itu ke Postgres sungguhan: Create (INSERT),
// GetByPhoneNumber (SELECT), dan GetByID (SELECT). Ketiganya menyebut
// store_name, jadi hilangnya kolom akan langsung menghasilkan 42703 - bukan
// kegagalan asersi yang ambigu.

func openUsersStoreDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEMBUS_TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	}
	if dsn == "" {
		if os.Getenv("CI") != "" {
			t.Fatalf("database DSN wajib di CI untuk regresi users.store_name")
		}
		t.Skip("skip: butuh TEMBUS_TEST_DATABASE_URL / TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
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

func TestUserStoreNameRoundTripsThroughCreateAndRead(t *testing.T) {
	db := openUsersStoreDB(t)
	repo := NewPostgresRepository(db, db)
	ctx := context.Background()

	storeName := "Toko " + uuid.NewString()[:8]
	pickup := "Jl. Regresi No. 1"
	phone := "+62883" + uuid.NewString()[:8]
	// email unik supaya GetByPhoneNumber (yang mencari phone ATAU email) hanya
	// menemukan baris ini.
	email := "reg-" + uuid.NewString()[:8] + "@example.test"

	user := &domain.User{
		ID:          uuid.NewString(),
		PhoneNumber: phone,
		Email:       &email,
		FullName:    "Regresi Store Name",
		Role:        domain.RoleCustomer,
		Status:      domain.StatusActive,
		StoreName:   &storeName,
		// DefaultPickupAddress diuji lewat kolomnya sendiri di bawah; bukan
		// bagian domain.User, jadi tidak diset di sini.
	}
	if err := repo.Create(ctx, user); err != nil {
		t.Fatalf("Create harus mengeksekusi INSERT (regresi 42703 store_name): %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM users WHERE phone_number = $1`, phone)
	})

	// GetByPhoneNumber menyebut store_name di daftar kolomnya.
	byPhone, err := repo.GetByPhoneNumber(ctx, phone)
	if err != nil {
		t.Fatalf("GetByPhoneNumber harus mengeksekusi SELECT (regresi 42703): %v", err)
	}
	if byPhone == nil {
		t.Fatal("GetByPhoneNumber mengembalikan nil untuk pengguna yang baru dibuat")
	}
	if byPhone.StoreName == nil || *byPhone.StoreName != storeName {
		t.Fatalf("store_name tidak terputar balik: got %v, want %q", byPhone.StoreName, storeName)
	}

	// GetByID menyebut store_name juga.
	byID, err := repo.GetByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("GetByID harus mengeksekusi SELECT (regresi 42703): %v", err)
	}
	if byID == nil {
		t.Fatal("GetByID mengembalikan nil untuk pengguna yang baru dibuat")
	}
	if byID.StoreName == nil || *byID.StoreName != storeName {
		t.Fatalf("store_name lewat GetByID: got %v, want %q", byID.StoreName, storeName)
	}

	// Kolom kedua yang hilang pada bug yang sama: default_pickup_address.
	// Ia tidak dipetakan ke domain.User, jadi diperiksa langsung di database -
	// yang penting adalah kolomnya ada dan bisa ditulis.
	if _, err := db.ExecContext(ctx, `
		UPDATE users SET default_pickup_address = $1 WHERE id = $2`,
		pickup, user.ID); err != nil {
		t.Fatalf("default_pickup_address harus ada dan bisa ditulis (regresi 42703): %v", err)
	}
	var stored sql.NullString
	if err := db.QueryRowContext(ctx, `
		SELECT default_pickup_address FROM users WHERE id = $1`, user.ID).Scan(&stored); err != nil {
		t.Fatalf("read default_pickup_address: %v", err)
	}
	if !stored.Valid || stored.String != pickup {
		t.Fatalf("default_pickup_address = %v, want %q", stored, pickup)
	}
}
