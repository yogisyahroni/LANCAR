package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"tembus/order-service/internal/domain"
)

// P0 REFUND: klaim baris yang aman, terhadap Postgres sungguhan.
//
// Test unit membuktikan logika service, tetapi jaminan sesungguhnya ada di SQL:
// SELECT ... FOR UPDATE SKIP LOCKED + UPDATE status dalam satu transaksi. Kalau
// klausa itu hilang, dua pemroses kembali dapat melihat baris yang sama dan
// memindahkan uang dua kali — dan test unit dengan mock tidak akan menangkapnya.

func openRefundTestDB(t *testing.T) *sql.DB {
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
	// Penutupan lewat t.Cleanup (did aftarkan paling awal) agar berjalan paling
	// akhir, setelah pembersihan baris. Kalau memakai defer di test, DELETE akan
	// dieksekusi pada koneksi yang sudah tertutup dan gagal diam-diam.
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// seedRefundRow menulis satu baris refunds yang sah menurut foreign key.
//
// refunds.order_id dan refunds.user_id menunjuk tabel lain, jadi fixture memakai
// baris yang SUDAH ada alih-alih mengarang UUID — mengarang akan ditolak database
// dan mengubah test menjadi gagal karena fixture, bukan karena perilaku.
func seedRefundRow(t *testing.T, db *sql.DB, amountIDR int) (uuid.UUID, uuid.UUID) {
	t.Helper()

	var userID, orderID string
	// orders.customer_id dan users.id sama-sama bertipe uuid, jadi join ini tidak
	// perlu cast maupun filter teks. Dua versi sebelumnya gagal karena mengira
	// salah satunya teks: membandingkan kolom uuid dengan '' memicu "invalid input
	// syntax for type uuid", dan regex ~ pada kolom uuid tidak punya operator.
	// Fixture cukup memakai tipe yang sebenarnya.
	err := db.QueryRow(`
		SELECT o.customer_id, o.id
		  FROM orders o
		  JOIN users u ON u.id = o.customer_id
		 WHERE NOT EXISTS (
		       SELECT 1 FROM refunds r
		        WHERE r.order_id = o.id
		          AND r.status IN ('pending', 'processed'))
		 ORDER BY o.created_at DESC
		 LIMIT 1`).Scan(&userID, &orderID)
	switch {
	case err == sql.ErrNoRows:
		// Database memang belum punya order dengan customer sah. Melewati test di
		// sini jujur: tidak ada data untuk diuji, bukan ada yang rusak.
		t.Skip("tidak ada order dengan customer yang sah untuk fixture")
	case err != nil:
		// Galat query adalah FIXTURE yang rusak, bukan data yang tidak ada.
		// Sebelumnya baris ini memakai Skipf, dan akibatnya dua test integrasi
		// tampil "lulus dengan catatan" padahal tidak pernah menguji apa pun.
		t.Fatalf("fixture refund gagal: %v", err)
	}

	refundID := uuid.New()
	if _, err := db.Exec(`
		INSERT INTO refunds (id, order_id, user_id, amount_idr, reason, status, refund_percentage, created_at, updated_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, 'uji klaim konkurensi', 'pending', 100, now(), now())`,
		refundID, orderID, userID, amountIDR); err != nil {
		t.Fatalf("seed refund: %v", err)
	}
	t.Cleanup(func() {
		// Urutan FK menentukan: merchant_statement_entries.refund_id memakai
		// ON DELETE RESTRICT, jadi refund tidak bisa dihapus selama entri
		// statement-nya masih ada. Trigger imutabilitas statement juga menolak
		// DELETE, sehingga dimatikan sementara untuk pembersihan ini.
		//
		// Sebelumnya blok ini menelan galatnya (`_, _ =`), dan akibatnya baris
		// refund 'processed' tertinggal. Run berikutnya lalu gagal 23505 pada
		// idx_refunds_single_active_per_order - kegagalan yang tampak seperti bug
		// query padahal cacat pembersihan test ini sendiri. Karena itu setiap
		// langkah kini dilaporkan.
		bg := context.Background()
		if _, err := db.Exec(
			`ALTER TABLE merchant_statement_entries DISABLE TRIGGER trg_prevent_merchant_statement_mutation`); err != nil {
			t.Errorf("cleanup refund: matikan trigger statement: %v", err)
		}
		if _, err := db.Exec(
			`DELETE FROM merchant_statement_entries WHERE refund_id = $1::uuid`, refundID); err != nil {
			t.Errorf("cleanup refund: hapus entri statement: %v", err)
		}
		if _, err := db.Exec(
			`ALTER TABLE merchant_statement_entries ENABLE TRIGGER trg_prevent_merchant_statement_mutation`); err != nil {
			t.Errorf("cleanup refund: nyalakan kembali trigger statement: %v", err)
		}
		if _, err := db.ExecContext(bg, `DELETE FROM refunds WHERE id = $1::uuid`, refundID); err != nil {
			t.Errorf("cleanup refund: hapus refund: %v", err)
		}
	})
	return refundID, uuid.MustParse(orderID)
}

// Klaim kedua tidak boleh mengembalikan baris yang sudah diklaim klaim pertama.
func TestClaimPendingRefundsTakesEachRowOnce(t *testing.T) {
	db := openRefundTestDB(t)
	ctx := context.Background()
	repo := NewPostgresRefundRepo(sqlx.NewDb(db, "postgres"), nil)

	refundID, _ := seedRefundRow(t, db, 12_000)

	first, err := repo.ClaimPendingRefunds(ctx, 500)
	if err != nil {
		t.Fatalf("klaim pertama: %v", err)
	}
	if !containsRefund(first, refundID) {
		t.Fatalf("klaim pertama tidak memuat refund %s yang baru dibuat", refundID)
	}

	second, err := repo.ClaimPendingRefunds(ctx, 500)
	if err != nil {
		t.Fatalf("klaim kedua: %v", err)
	}
	if containsRefund(second, refundID) {
		t.Fatalf("refund %s diklaim DUA kali; ini duplikasi pembayaran", refundID)
	}

	// Status di database harus benar-benar processing, bukan hanya di memori.
	var status string
	if err := db.QueryRow(`SELECT status FROM refunds WHERE id = $1::uuid`, refundID).Scan(&status); err != nil {
		t.Fatalf("baca status: %v", err)
	}
	if status != string(domain.RefundStatusProcessing) {
		t.Fatalf("status di database = %q, mau processing", status)
	}
}

// Requeue mengembalikan refund yang gagal sebelum uang berpindah ke pending,
// sehingga bisa dicoba lagi — dan TIDAK mengembalikan yang sudah final.
func TestRequeueRefundReturnsProcessingToPendingOnly(t *testing.T) {
	db := openRefundTestDB(t)
	ctx := context.Background()
	repo := NewPostgresRefundRepo(sqlx.NewDb(db, "postgres"), nil)

	refundID, _ := seedRefundRow(t, db, 7_500)
	if _, err := repo.ClaimPendingRefunds(ctx, 500); err != nil {
		t.Fatalf("klaim: %v", err)
	}

	if err := repo.RequeueRefund(ctx, refundID, "payment not found"); err != nil {
		t.Fatalf("requeue: %v", err)
	}

	var status string
	if err := db.QueryRow(`SELECT status FROM refunds WHERE id = $1::uuid`, refundID).Scan(&status); err != nil {
		t.Fatalf("baca status: %v", err)
	}
	if status != string(domain.RefundStatusPending) {
		t.Fatalf("status setelah requeue = %q, mau pending", status)
	}

	// Baris yang sudah processed TIDAK boleh dikembalikan ke pending: itu akan
	// membuatnya diproses dua kali.
	if _, err := db.Exec(`UPDATE refunds SET status = 'processed' WHERE id = $1::uuid`, refundID); err != nil {
		t.Fatalf("tandai processed: %v", err)
	}
	if err := repo.RequeueRefund(ctx, refundID, "tidak boleh berlaku"); err != nil {
		t.Fatalf("requeue pada baris processed: %v", err)
	}
	if err := db.QueryRow(`SELECT status FROM refunds WHERE id = $1::uuid`, refundID).Scan(&status); err != nil {
		t.Fatalf("baca status akhir: %v", err)
	}
	if status != string(domain.RefundStatusProcessed) {
		t.Fatalf("refund processed berubah menjadi %q; itu akan memproses uang dua kali", status)
	}
}

func containsRefund(records []domain.RefundRecord, id uuid.UUID) bool {
	for _, r := range records {
		if r.ID == id {
			return true
		}
	}
	return false
}
