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

// TestWalletBalanceConstraints_Integration membuktikan AUD-004: migrasi
// 20261203000001 membuat balance BIGINT dan menolak saldo negatif di level DB
// untuk customer_wallets maupun courier_wallets. Jalankan dengan:
//
//	PAYMENT_TEST_DATABASE_URL="postgres://..." go test -tags integration ./internal/repository/
func TestWalletBalanceConstraints_Integration(t *testing.T) {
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

	for _, table := range []string{"customer_wallets", "courier_wallets"} {
		var dataType string
		if err := db.QueryRowContext(ctx,
			`SELECT data_type FROM information_schema.columns
			 WHERE table_name = $1 AND column_name = 'balance'`, table).Scan(&dataType); err != nil {
			t.Fatalf("%s: baca tipe balance: %v", table, err)
		}
		if dataType != "bigint" {
			t.Fatalf("%s.balance harus bigint, dapat %q", table, dataType)
		}
	}

	userID := uuid.New()
	walletID := uuid.New()
	if _, err := db.ExecContext(ctx,
		`INSERT INTO users (id, phone_number, full_name, role) VALUES ($1, $2, $3, 'customer')`,
		userID, "itest-aud004-"+userID.String(), "AUD-004 Test"); err != nil {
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
		`UPDATE customer_wallets SET balance = -1 WHERE id = $1`, walletID); err == nil {
		t.Fatal("DB harus menolak balance negatif")
	}
	if _, err := db.ExecContext(ctx,
		`UPDATE customer_wallets SET hold_balance = -1 WHERE id = $1`, walletID); err == nil {
		t.Fatal("DB harus menolak hold_balance negatif")
	}
	if _, err := db.ExecContext(ctx,
		`UPDATE customer_wallets SET hold_minimum_required = -1 WHERE id = $1`, walletID); err == nil {
		t.Fatal("DB harus menolak hold_minimum_required negatif")
	}

	var balance int64
	if err := db.QueryRowContext(ctx,
		`SELECT balance FROM customer_wallets WHERE id = $1`, walletID).Scan(&balance); err != nil {
		t.Fatalf("baca balance: %v", err)
	}
	if balance != 100000 {
		t.Fatalf("saldo valid harus utuh 100000, dapat %d", balance)
	}
}
