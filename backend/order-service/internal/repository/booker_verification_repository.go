package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"tembus/order-service/internal/domain"
)

// F6: sumber bukti verifikasi pemesan.
//
// Gerbang "pemesanan bagi orang lain wajib akun terverifikasi" sudah punya aturan
// dan test, tetapi selama ini tidak menegakkan apa pun karena tidak ada sumber
// bukti. Larangan itu benar: `users.is_verified` bernilai true untuk SELURUH akun,
// jadi memakainya berarti gerbang yang selalu terbuka sambil terlihat aman.
//
// Verifikasi yang NYATA ternyata sudah ada di sistem ini: auth-service mencatat
// setiap OTP di `customer_otp_challenges`, lengkap dengan `purpose`, `channel`,
// `expires_at`, dan `used_at`. Sebuah baris dengan purpose `registration_phone`
// yang `used_at` terisi berarti pemilik nomor itu benar-benar memasukkan kode yang
// dikirim ke nomor tersebut — bukti penguasaan nomor, bukan klaim.
//
// Jadi yang dibutuhkan bukan tabel verifikasi baru, melainkan membaca bukti yang
// sudah terkumpul. Menambah tabel ketiga untuk fakta yang sama justru menciptakan
// dua sumber kebenaran tentang "apakah nomor ini terverifikasi".
//
// Catatan lintas layanan: query ini membaca tabel milik auth-service. Di repo ini
// semua layanan berbagi satu database dan order-service memang membaca tabel
// layanan lain pada beberapa jalur; ia dibatasi pada satu kolom waktu agar tidak
// menjadi ketergantungan yang lebih lebar dari yang diperlukan.

// bookerVerificationRepo membaca bukti verifikasi telepon seorang pemesan.
type bookerVerificationRepo struct {
	db *sql.DB
}

// NewBookerVerificationRepo membangun pembaca bukti verifikasi pemesan.
func NewBookerVerificationRepo(db *sql.DB) *bookerVerificationRepo {
	return &bookerVerificationRepo{db: db}
}

// BookedForOtherAllowed adalah antarmuka sempit yang dipakai service, supaya
// service tidak bergantung pada repository konkret.
type BookedForOtherAllowed interface {
	BookerPhoneVerifiedAt(ctx context.Context, userID string) (time.Time, error)
}

// BookerPhoneVerifiedAt mengembalikan waktu verifikasi telepon terakhir pemesan.
//
// Waktu nol berarti belum pernah terverifikasi — dan itu harus dibaca sebagai
// "tidak ada bukti", bukan sebagai "tidak perlu verifikasi".
//
// Yang dihitung hanya OTP yang:
//   - berhasil dipakai (`used_at` terisi): kode yang tidak pernah dimasukkan tidak
//     membuktikan apa pun;
//   - ditujukan untuk verifikasi nomor (`purpose = 'registration_phone'`): OTP
//     untuk keperluan lain tidak boleh dipakai sebagai bukti kepemilikan nomor;
//   - dikirim lewat kanal yang menyentuh nomor itu (`whatsapp`/`sms`), bukan
//     kanal dalam aplikasi yang tidak membuktikan apa pun tentang nomor.
//
// `user_id` divalidasi sebagai UUID agar query tidak pernah dijalankan dengan
// nilai yang tidak bisa dicocokkan.
func (r *bookerVerificationRepo) BookerPhoneVerifiedAt(ctx context.Context, userID string) (time.Time, error) {
	if r == nil || r.db == nil {
		return time.Time{}, fmt.Errorf("%w: database tidak tersedia", domain.ErrBookerVerificationUnavailable)
	}
	userID = normalizeUUIDText(userID)
	if userID == "" {
		// Tanpa pemesan yang sah tidak ada yang bisa diverifikasi. Ini bukan
		// gangguan, jadi bukan error: hasilnya "tidak ada bukti".
		return time.Time{}, nil
	}

	var verifiedAt sql.NullTime
	err := r.db.QueryRowContext(ctx, `
		SELECT MAX(used_at)
		  FROM customer_otp_challenges
		 WHERE user_id = $1::uuid
		   AND purpose = 'registration_phone'
		   AND used_at IS NOT NULL
		   AND channel IN ('whatsapp', 'sms')`, userID).Scan(&verifiedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// MAX() atas nol baris menghasilkan satu baris NULL, sehingga ErrNoRows
			// praktis tidak terjadi; tetap ditangani agar perilakunya eksplisit.
			return time.Time{}, nil
		}
		return time.Time{}, fmt.Errorf("%w: %v", domain.ErrBookerVerificationUnavailable, err)
	}
	if !verifiedAt.Valid {
		return time.Time{}, nil
	}
	return verifiedAt.Time.UTC(), nil
}

// normalizeUUIDText memangkas spasi dan menolak bentuk yang jelas bukan UUID,
// supaya nilai kosong/aneh tidak dikirim ke database sebagai cast yang gagal.
func normalizeUUIDText(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) != 36 {
		return ""
	}
	return trimmed
}
