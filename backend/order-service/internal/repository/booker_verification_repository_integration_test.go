package repository

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// F6: bukti verifikasi pemesan dibaca dari OTP yang SUDAH tercatat.
//
// Gerbang "pemesanan bagi orang lain wajib akun terverifikasi" hanya bermakna
// kalau buktinya nyata. Test ini membuktikan bahwa yang dihitung benar-benar
// bukti kepemilikan nomor, bukan sekadar baris apa pun di tabel.
func openBookerVerificationDB(t *testing.T) *sql.DB {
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
	// Koneksi ditutup lewat t.Cleanup, BUKAN lewat defer di test yang memanggil
	// helper ini. Urutannya penting: defer berjalan sebelum t.Cleanup, sehingga
	// pembersihan fixture akan mengeksekusi DELETE pada koneksi yang sudah
	// tertutup — gagal diam-diam, dan sampahnya menumpuk di database setiap run.
	// Sebagai t.Cleanup yang didaftarkan paling awal, ini justru berjalan paling
	// akhir (LIFO), setelah pembersihan baris.
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// seedOTPChallenge menulis satu baris OTP dengan bentuk yang ditentukan test.
func seedOTPChallenge(t *testing.T, db *sql.DB, userID, purpose, channel string, usedAt *time.Time) string {
	t.Helper()
	id := uuid.NewString()
	var used any
	if usedAt != nil {
		used = *usedAt
	}
	transactionID := uuid.NewString()
	// customer_otp_challenges.transaction_id menunjuk transaksi autentikasi induk,
	// jadi baris itu harus ada lebih dulu. Mengarang UUID akan ditolak foreign key,
	// dan mematikan pemeriksaan itu berarti menguji skema yang berbeda dari produksi.
	if _, err := db.Exec(`
		INSERT INTO customer_auth_transactions (id, type, user_id, expires_at)
		VALUES ($1::uuid, 'phone_otp', $2::uuid, now() + interval '5 minutes')`,
		transactionID, userID); err != nil {
		t.Fatalf("seed auth transaction: %v", err)
	}
	if _, err := db.Exec(`
		INSERT INTO customer_otp_challenges
			(id, transaction_id, user_id, purpose, identifier_hash, recipient_mask, channel, provider, code_hash, expires_at, used_at)
		VALUES ($1, $2, $3::uuid, $4, 'hash', '****', $5, 'test', 'code', now() + interval '5 minutes', $6)`,
		id, transactionID, userID, purpose, channel, used); err != nil {
		t.Fatalf("seed otp challenge (%s/%s): %v", purpose, channel, err)
	}
	return id
}

func seedBookerUser(t *testing.T, db *sql.DB) string {
	t.Helper()
	userID := uuid.NewString()
	if _, err := db.Exec(`
		INSERT INTO users (id, phone_number, email, full_name, role, is_verified, created_at, updated_at)
		VALUES ($1::uuid, $2, $3, $4, 'customer', true, now(), now())`,
		userID,
		"+62812"+strings.ReplaceAll(userID[:8], "-", "5"),
		"booker-"+userID[:8]+"@test.local",
		"Booker "+userID[:8]); err != nil {
		// Kegagalan membuat fixture adalah kegagalan TEST, bukan alasan untuk
		// melewatinya. Versi sebelumnya memakai Skipf di sini, dan akibatnya tiga
		// test tampak "lulus dengan catatan" padahal tidak pernah menguji apa pun.
		t.Fatalf("tidak dapat membuat fixture user: %v", err)
	}
	t.Cleanup(func() {
		// Urutan penting: anak dulu, induk belakangan. Meninggalkan baris transaksi
		// berarti setiap test run menumpuk sampah yang membuat hitungan "berapa
		// banyak verifikasi terjadi" tidak lagi dapat dipercaya.
		_, _ = db.Exec(`DELETE FROM customer_otp_challenges WHERE user_id = $1::uuid`, userID)
		_, _ = db.Exec(`DELETE FROM customer_auth_transactions WHERE user_id = $1::uuid`, userID)
		_, _ = db.Exec(`DELETE FROM users WHERE id = $1::uuid`, userID)
	})
	return userID
}

func TestBookerPhoneVerifiedAtOnlyCountsProofOfNumberOwnership(t *testing.T) {
	db := openBookerVerificationDB(t)
	ctx := context.Background()
	userID := seedBookerUser(t, db)

	// OTP yang benar-benar dipakai untuk verifikasi nomor lewat WhatsApp.
	verifiedAt := time.Now().UTC().Add(-3 * time.Hour).Truncate(time.Second)
	seedOTPChallenge(t, db, userID, "registration_phone", "whatsapp", &verifiedAt)

	repo := NewBookerVerificationRepo(db)
	got, err := repo.BookerPhoneVerifiedAt(ctx, userID)
	if err != nil {
		t.Fatalf("baca bukti verifikasi: %v", err)
	}
	if !got.Equal(verifiedAt) {
		t.Fatalf("waktu verifikasi = %s, mau %s", got, verifiedAt)
	}
}

func TestBookerPhoneVerifiedAtIgnoresUnusedAndUnrelatedOTP(t *testing.T) {
	db := openBookerVerificationDB(t)
	ctx := context.Background()
	userID := seedBookerUser(t, db)

	// Kode yang dikirim tetapi tidak pernah dimasukkan tidak membuktikan apa pun.
	seedOTPChallenge(t, db, userID, "registration_phone", "whatsapp", nil)
	// OTP untuk keperluan lain bukan bukti kepemilikan nomor.
	used := time.Now().UTC().Add(-time.Hour)
	seedOTPChallenge(t, db, userID, "login", "whatsapp", &used)

	repo := NewBookerVerificationRepo(db)
	got, err := repo.BookerPhoneVerifiedAt(ctx, userID)
	if err != nil {
		t.Fatalf("baca bukti verifikasi: %v", err)
	}
	if !got.IsZero() {
		t.Fatalf("menganggap %s sebagai bukti padahal tidak ada OTP verifikasi nomor yang dipakai", got)
	}
}

func TestBookerPhoneVerifiedAtIgnoresInAppChannel(t *testing.T) {
	// Kanal dalam aplikasi tidak membuktikan penguasaan nomor apa pun.
	db := openBookerVerificationDB(t)
	ctx := context.Background()
	userID := seedBookerUser(t, db)

	used := time.Now().UTC().Add(-time.Hour)
	seedOTPChallenge(t, db, userID, "registration_phone", "in_app", &used)

	repo := NewBookerVerificationRepo(db)
	got, err := repo.BookerPhoneVerifiedAt(ctx, userID)
	if err != nil {
		t.Fatalf("baca bukti verifikasi: %v", err)
	}
	if !got.IsZero() {
		t.Fatalf("OTP lewat kanal in_app dianggap bukti kepemilikan nomor: %s", got)
	}
}

func TestBookerPhoneVerifiedAtUnknownUserHasNoEvidence(t *testing.T) {
	// Akun tanpa bukti bukan error: itu fakta "belum terverifikasi", dan gerbang
	// harus bisa membedakannya dari gangguan.
	db := openBookerVerificationDB(t)
	ctx := context.Background()

	repo := NewBookerVerificationRepo(db)
	got, err := repo.BookerPhoneVerifiedAt(ctx, uuid.NewString())
	if err != nil {
		t.Fatalf("pengguna tanpa OTP seharusnya bukan error: %v", err)
	}
	if !got.IsZero() {
		t.Fatalf("pengguna tanpa OTP menghasilkan waktu verifikasi %s", got)
	}
}

func TestBookerPhoneVerifiedAtRejectsMalformedUserID(t *testing.T) {
	db := openBookerVerificationDB(t)
	ctx := context.Background()

	repo := NewBookerVerificationRepo(db)
	got, err := repo.BookerPhoneVerifiedAt(ctx, "bukan-uuid")
	if err != nil {
		t.Fatalf("id tidak sah seharusnya bukan error: %v", err)
	}
	if !got.IsZero() {
		t.Fatalf("id tidak sah menghasilkan bukti verifikasi %s", got)
	}
}
