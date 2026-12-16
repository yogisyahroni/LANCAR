package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"tembus/order-service/internal/domain"
)

// L8: pendaftaran jaminan sosial kurir harus idempoten.
//
// Constraint `courier_insurance_courier_type_unique` mencegah dua polis bpjs_tk
// untuk satu kurir — itu benar, karena setiap baris membawa premi bulanan.
// Tetapi constraint saja membuat pendaftaran KEDUA gagal, bukan memperbarui.
// Akibatnya kurir yang menekan tombol dua kali (retry, double tap, koneksi
// putus) menerima error padahal ia sudah terdaftar, dan aplikasi tidak bisa
// membedakan "sudah terdaftar" dari "gagal mendaftar".
//
// Test ini menuntut jalur yang benar: pendaftaran ulang mengembalikan polis yang
// SAMA (id sama), dengan valid_from diperbarui, dan tetap hanya satu baris.

// openInsuranceDB mengembalikan keduanya: *sql.DB untuk kueri verifikasi,
// *sqlx.DB karena konstruktor repository memerlukannya.
func openInsuranceDB(t *testing.T) (*sql.DB, *sqlx.DB) {
	t.Helper()
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL tidak diset")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.Ping(); err != nil {
		t.Fatalf("ping db: %v", err)
	}
	sx, err := sqlx.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open sqlx: %v", err)
	}
	t.Cleanup(func() { _ = db.Close(); _ = sx.Close() })
	return db, sx
}

// seedCourier membuat user + courier_profile agar FK courier_insurance terpenuhi,
// dan mengembalikan courier_profiles.id.
func seedCourier(t *testing.T, db *sql.DB) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	phone := "+62811" + uuid.NewString()[:8]
	var userID uuid.UUID
	if err := db.QueryRowContext(ctx,
		`INSERT INTO users (id, phone_number, full_name, role, created_at, updated_at)
		 VALUES ($1, $2, 'Kurir Uji L8', 'courier', NOW(), NOW()) RETURNING id`,
		uuid.New(), phone).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}

	var courierID uuid.UUID
	if err := db.QueryRowContext(ctx,
		`INSERT INTO courier_profiles (id, user_id, created_at, updated_at)
		 VALUES ($1, $2, NOW(), NOW()) RETURNING id`,
		uuid.New(), userID).Scan(&courierID); err != nil {
		t.Fatalf("seed courier profile: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(`DELETE FROM courier_insurance WHERE courier_id = $1`, courierID)
		_, _ = db.Exec(`DELETE FROM courier_profiles WHERE id = $1`, courierID)
		_, _ = db.Exec(`DELETE FROM users WHERE id = $1`, userID)
	})
	return courierID
}

func TestEnrolmentIsIdempotentPerCourierAndType(t *testing.T) {
	db, sx := openInsuranceDB(t)
	repo := NewInsuranceRepository(sx)
	ctx := context.Background()
	courierID := seedCourier(t, db)

	first := &domain.CourierInsurance{
		CourierID:         courierID,
		Type:              "bpjs_tk",
		Provider:          "bpjs_ketenagakerjaan",
		CoverageIDR:       50000000,
		PremiumMonthlyIDR: 16800,
		CompanyShareIDR:   10000,
		CourierShareIDR:   6800,
		Status:            domain.InsuranceStatusPendingProviderActivation,
		ValidFrom:         time.Now(),
	}
	if err := repo.CreateCourierInsurance(ctx, first); err != nil {
		t.Fatalf("pendaftaran pertama harus berhasil: %v", err)
	}

	// Pendaftaran kedua untuk kurir dan jenis yang sama.
	second := &domain.CourierInsurance{
		CourierID:         courierID,
		Type:              "bpjs_tk",
		Provider:          "bpjs_ketenagakerjaan",
		CoverageIDR:       75000000,
		PremiumMonthlyIDR: 20000,
		CompanyShareIDR:   12000,
		CourierShareIDR:   8000,
		Status:            domain.InsuranceStatusPendingProviderActivation,
		ValidFrom:         time.Now().Add(time.Hour),
	}
	if err := repo.CreateCourierInsurance(ctx, second); err != nil {
		t.Fatalf("pendaftaran ulang tidak boleh gagal; kurir sudah terdaftar dan hanya perlu diperbarui: %v", err)
	}

	var rowCount int
	if err := db.QueryRow(
		`SELECT COUNT(*) FROM courier_insurance WHERE courier_id = $1 AND type = 'bpjs_tk'`,
		courierID).Scan(&rowCount); err != nil {
		t.Fatalf("hitung baris: %v", err)
	}
	if rowCount != 1 {
		t.Fatalf("baris = %d, want 1 — pendaftaran ulang tidak boleh menambah polis (setiap baris membawa premi)", rowCount)
	}

	// Baris yang sama harus mencerminkan nilai terbaru, bukan nilai pendaftaran pertama.
	var coverage int
	if err := db.QueryRow(
		`SELECT coverage_idr FROM courier_insurance WHERE courier_id = $1 AND type = 'bpjs_tk'`,
		courierID).Scan(&coverage); err != nil {
		t.Fatalf("baca coverage: %v", err)
	}
	if coverage != 75000000 {
		t.Fatalf("coverage = %d, want 75000000 — pendaftaran ulang harus memperbarui, bukan mengabaikan", coverage)
	}
	if first.ID != second.ID {
		t.Fatalf("id berubah (%s -> %s); pendaftaran ulang harus memakai baris yang sama",
			first.ID, second.ID)
	}
}
