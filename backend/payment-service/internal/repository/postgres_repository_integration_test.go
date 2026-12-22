//go:build integration

package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"github.com/google/uuid"
	_ "github.com/lib/pq"
)

// TestGetWithdrawByIdempotencyKey_Integration membuktikan method repository baru
// AUD-001 bekerja pada Postgres nyata: key yang tersimpan ditemukan kembali
// (dengan metadata payload), key asing menghasilkan (nil, nil), dan key kosong
// ditolak. Jalankan dengan:
//
//	PAYMENT_TEST_DATABASE_URL="postgres://..." go test -tags integration ./internal/repository/
func TestGetWithdrawByIdempotencyKey_Integration(t *testing.T) {
	dbURL := os.Getenv("PAYMENT_TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("PAYMENT_TEST_DATABASE_URL tidak diset")
	}

	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		t.Fatalf("buka database: %v", err)
	}
	// Jangan `defer db.Close()`: defer berjalan SEBELUM t.Cleanup, sehingga
	// setiap pembersihan baris mengenai database yang sudah tertutup
	// ("sql: database is closed") dan - karena galatnya ditelan - sisa barisnya
	// baru terlihat sebagai run kedua yang merah. t.Cleanup berjalan LIFO:
	// pendaftaran paling awal = eksekusi paling akhir.
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()

	userID := uuid.New()
	walletID := uuid.New()
	key := "itest-withdraw-" + uuid.NewString()

	if _, err := db.ExecContext(ctx,
		`INSERT INTO users (id, phone_number, full_name, role) VALUES ($1, $2, $3, 'customer')`,
		userID, "itest-"+userID.String(), "Integration Test"); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM users WHERE id = $1`, userID)
	})

	if _, err := db.ExecContext(ctx,
		`INSERT INTO customer_wallets (id, customer_id, balance) VALUES ($1, $2, 100000)`,
		walletID, userID); err != nil {
		t.Fatalf("seed wallet: %v", err)
	}
	if _, err := db.ExecContext(ctx,
		`INSERT INTO customer_wallet_transactions
		   (wallet_id, type, amount, fee, status, reference_id, metadata)
		 VALUES ($1, 'WITHDRAWAL', 50000, 0, 'PENDING', $2, jsonb_build_object(
		   'idempotency_key', $3::text,
		   'requested_by', $4::text,
		   'account_number', '1234567890',
		   'account_holder', 'Budi Santoso',
		   'bank_code', 'BCA'))`,
		walletID, "WD-"+key[:8], key, userID.String()); err != nil {
		t.Fatalf("seed transaction: %v", err)
	}

	repo := NewPostgresWalletRepository(db, db)

	tx, err := repo.GetWithdrawByIdempotencyKey(ctx, key)
	if err != nil {
		t.Fatalf("lookup key tersimpan: %v", err)
	}
	if tx == nil || tx.Amount != 50000 || tx.WalletID != walletID {
		t.Fatalf("transaksi tidak sesuai, dapat: %+v", tx)
	}
	if got, _ := tx.Metadata["account_number"].(string); got != "1234567890" {
		t.Fatalf("metadata payload hilang, account_number=%q", got)
	}

	missing, err := repo.GetWithdrawByIdempotencyKey(ctx, "itest-unknown-"+uuid.NewString())
	if err != nil || missing != nil {
		t.Fatalf("key asing harus (nil, nil), dapat tx=%+v err=%v", missing, err)
	}

	if _, err := repo.GetWithdrawByIdempotencyKey(ctx, ""); err == nil {
		t.Fatal("key kosong harus ditolak")
	}
}
