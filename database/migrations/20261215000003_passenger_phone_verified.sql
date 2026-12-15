-- F7: badge verifikasi penumpang - bukti verifikasi nomor telepon.
--
-- Kenapa timestamp, bukan boolean: is_verified di tabel ini default true dan
-- dipakai semua role, jadi tidak bisa dipakai sebagai bukti verifikasi telepon
-- penumpang. Badge butuh bukti yang punya masa berlaku, dan aturan badge
-- (domain/passenger_badge.go) menilai bukti dari waktunya. Satu kolom timestamp
-- juga membuat badge bisa kedaluwarsa tanpa job: cukup dibandingkan dengan now.
--
-- Kenapa di users: OTP customer memverifikasi nomor telepon milik user, bukan
-- milik profil tertentu. Tidak ada tabel profil penumpang, dan menaruhnya di
-- order akan menghitung ulang fakta yang sama di setiap order.
--
-- Nilai NULL berarti belum pernah terverifikasi. Baris lama tidak diisi karena
-- tidak ada bukti historis yang bisa dipakai; backfill dengan now() akan
-- memberi badge ke nomor yang tidak pernah diverifikasi.
--
-- +goose Up
ALTER TABLE users ADD COLUMN IF NOT EXISTS phone_verified_at TIMESTAMPTZ;

COMMENT ON COLUMN users.phone_verified_at IS
  'F7: waktu nomor telepon user terakhir lolos verifikasi OTP. NULL = belum terverifikasi. Dipakai badge penumpang, bukan is_verified.';

-- Telepon hanya diverifikasi lewat OTP; token yang memerlukan ini adalah
-- pemeriksaan "sudah terverifikasi dalam N hari", jadi indeks parsial kecil
-- cukup dan tidak membebani baris yang belum terverifikasi.
CREATE INDEX IF NOT EXISTS idx_users_phone_verified_at
  ON users (phone_verified_at)
  WHERE phone_verified_at IS NOT NULL AND deleted_at IS NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_users_phone_verified_at;
ALTER TABLE users DROP COLUMN IF EXISTS phone_verified_at;
