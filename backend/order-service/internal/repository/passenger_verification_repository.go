package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// F7: sumber bukti verifikasi nomor penumpang.
//
// `users.phone_verified_at` diisi auth-service hanya ketika OTP untuk nomor itu
// benar-benar diperiksa. Kolomnya bertipe waktu, bukan boolean, karena yang
// dibutuhkan badge adalah kapan verifikasi terjadi: bukti berumur terlalu lama
// tidak boleh tetap menaikkan level. Nilai NULL berarti tidak ada bukti, dan itu
// harus dibaca apa adanya, bukan sebagai "tidak perlu verifikasi".
//
// Catatan lintas layanan: query ini membaca tabel milik auth-service. Pola yang
// sama sudah dipakai booker_verification_repository.go; ketergantungannya
// sengaja dibatasi pada satu kolom waktu.

// passengerVerificationRepo membaca bukti verifikasi telepon dari tabel users.
type passengerVerificationRepo struct {
	db *sql.DB
}

// NewPassengerVerificationRepo membangun pembaca bukti verifikasi penumpang.
func NewPassengerVerificationRepo(db *sql.DB) *passengerVerificationRepo {
	return &passengerVerificationRepo{db: db}
}

// PassengerPhoneVerifiedAt mengembalikan waktu verifikasi telepon terakhir.
//
// Waktu nol berarti tidak ada bukti: pengguna tidak ditemukan, akun sudah
// dihapus, atau kolomnya memang NULL. Ketiganya bukan gangguan, jadi bukan error.
func (r *passengerVerificationRepo) PassengerPhoneVerifiedAt(ctx context.Context, userID string) (time.Time, error) {
	if r == nil || r.db == nil {
		return time.Time{}, errors.New("passenger verification: database tidak tersedia")
	}
	userID = normalizeUUIDText(userID)
	if userID == "" {
		// Tanpa penumpang yang sah tidak ada yang bisa diverifikasi.
		return time.Time{}, nil
	}

	var verifiedAt sql.NullTime
	err := r.db.QueryRowContext(ctx, `
		SELECT phone_verified_at
		  FROM users
		 WHERE id = $1::uuid
		   AND deleted_at IS NULL`, userID).Scan(&verifiedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return time.Time{}, nil
		}
		return time.Time{}, fmt.Errorf("passenger verification: baca users.phone_verified_at: %w", err)
	}
	if !verifiedAt.Valid {
		return time.Time{}, nil
	}
	return verifiedAt.Time.UTC(), nil
}
