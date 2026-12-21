package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"github.com/google/uuid"
	_ "github.com/lib/pq"

	"tembus/merchant-service/internal/domain"
)

// Regression untuk dua cacat pada jalur unggah foto buku tabungan merchant.
//
// `UpdateBankAccount` melakukan upsert ke merchant_documents:
//
//	INSERT INTO merchant_documents (merchant_id, doc_type, file_url, created_at)
//	VALUES ($1, 'rekening_bank', $2, NOW())
//	ON CONFLICT (merchant_id, doc_type)
//	DO UPDATE SET file_url = EXCLUDED.file_url, updated_at = NOW()
//
// Dua hal salah sekaligus, dan keduanya membuat unggahan SELALU gagal:
//
//  1. `created_at` dan `updated_at` tidak ada di merchant_documents (kolomnya
//     `uploaded_at`) -> 42703 sebelum eksekusi. Ditemukan gate PREPARE.
//  2. `ON CONFLICT (merchant_id, doc_type)` tidak punya unique index yang
//     menopangnya -> ditolak saat EKSEKUSI dengan "there is no unique or
//     exclusion constraint matching the ON CONFLICT specification". Gate
//     PREPARE tidak dapat melihat yang ini karena parse-nya sah; karena itu
//     migrasi 20261221000002 menambahkan index uniknya.
//
// Test ini mengeksekusi jalur nyatanya ke Postgres: panggil dua kali dengan URL
// berbeda, dan tuntut tepat satu baris dengan URL terbaru. Kalau salah satu
// cacat kembali, panggilan pertama gagal atau barisnya menjadi dua.

func openBankAccountDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEMBUS_MERCHANT_FINANCE_TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("TEMBUS_TEST_DATABASE_URL")
	}
	if dsn == "" {
		if os.Getenv("CI") != "" {
			t.Fatalf("database DSN wajib di CI untuk regresi unggah buku tabungan")
		}
		t.Skip("skip: butuh TEMBUS_MERCHANT_FINANCE_TEST_DATABASE_URL / TEMBUS_TEST_DATABASE_URL")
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

// seedBankAccountMerchant membuat merchant baru supaya test tidak mengubah
// fixture bersama yang dipakai test lain.
func seedBankAccountMerchant(t *testing.T, ctx context.Context, db *sql.DB) string {
	t.Helper()
	ownerID := uuid.NewString()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO users (id, phone_number, full_name, role, status, is_verified)
		VALUES ($1, $2, 'Rekening Bank Owner', 'merchant', 'active', true)`,
		ownerID, "+62882"+uuid.NewString()[:8]); err != nil {
		t.Fatalf("seed owner: %v", err)
	}
	merchantID := uuid.NewString()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO merchants (id, user_id, nama_toko, alamat, market_code, is_open)
		VALUES ($1, $2, 'Rekening Bank Test', 'Jl. Uji No. 3', 'id-jk', TRUE)`,
		merchantID, ownerID); err != nil {
		t.Fatalf("seed merchant: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(),
			`DELETE FROM merchant_documents WHERE merchant_id = $1`, merchantID)
		_, _ = db.ExecContext(context.Background(),
			`DELETE FROM merchants WHERE id = $1`, merchantID)
		_, _ = db.ExecContext(context.Background(),
			`DELETE FROM users WHERE id = $1`, ownerID)
	})
	return merchantID
}

func TestUpdateBankAccountUploadsPassbookPhoto(t *testing.T) {
	db := openBankAccountDB(t)
	ctx := context.Background()
	merchantID := seedBankAccountMerchant(t, ctx, db)
	repo := NewPostgresMerchantRepository(db, db)
	concrete, ok := repo.(*postgresMerchantRepository)
	if !ok {
		t.Fatal("NewPostgresMerchantRepository tidak mengembalikan *postgresMerchantRepository")
	}

	firstURL := "https://example.test/buku-tabungan-1.jpg"
	req := domain.UpdateBankAccountRequest{
		BankName:          "BCA",
		BankAccountNumber: "1234567890",
		BankAccountHolder: "Rekening Bank Test",
		RekeningBankURL:   firstURL,
	}
	// changed=true: nomor rekening berubah, jadi status verifikasi direset.
	if err := concrete.UpdateBankAccount(ctx, merchantID, req, true); err != nil {
		t.Fatalf("UpdateBankAccount harus mengeksekusi upsert dokumen: %v", err)
	}

	var count int
	var storedURL string
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*), COALESCE(MAX(file_url), '')
		FROM merchant_documents
		WHERE merchant_id = $1 AND doc_type = 'rekening_bank'`, merchantID).
		Scan(&count, &storedURL); err != nil {
		t.Fatalf("read merchant document: %v", err)
	}
	if count != 1 {
		t.Fatalf("jumlah dokumen rekening_bank = %d, want 1", count)
	}
	if storedURL != firstURL {
		t.Fatalf("file_url = %q, want %q", storedURL, firstURL)
	}
	// Kolom yang benar-benar ada harus terisi; ini yang membuktikan query
	// memakai nama kolom yang sah.
	var uploadedAt sql.NullTime
	if err := db.QueryRowContext(ctx, `
		SELECT uploaded_at FROM merchant_documents
		WHERE merchant_id = $1 AND doc_type = 'rekening_bank'`, merchantID).
		Scan(&uploadedAt); err != nil {
		t.Fatalf("read uploaded_at: %v", err)
	}
	if !uploadedAt.Valid {
		t.Error("uploaded_at harus terisi oleh pernyataan upsert")
	}

	// Unggahan kedua dengan URL berbeda harus MEMPERBARUI baris yang sama,
	// bukan menambah baris baru - itulah yang dijamin index unik.
	secondURL := "https://example.test/buku-tabungan-2.jpg"
	req.RekeningBankURL = secondURL
	if err := concrete.UpdateBankAccount(ctx, merchantID, req, false); err != nil {
		t.Fatalf("UpdateBankAccount kedua harus memperbarui, bukan gagal: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*), COALESCE(MAX(file_url), '')
		FROM merchant_documents
		WHERE merchant_id = $1 AND doc_type = 'rekening_bank'`, merchantID).
		Scan(&count, &storedURL); err != nil {
		t.Fatalf("read merchant document setelah upsert kedua: %v", err)
	}
	if count != 1 {
		t.Fatalf("jumlah dokumen setelah upsert kedua = %d, want 1 (unique index menopang ON CONFLICT)", count)
	}
	if storedURL != secondURL {
		t.Fatalf("file_url setelah upsert kedua = %q, want %q", storedURL, secondURL)
	}
}
