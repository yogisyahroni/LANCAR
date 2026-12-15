-- F1: rating dua arah - driver menilai penumpang.
--
-- Kenapa tabel sendiri: orders.courier_rating adalah kolom milik penumpang.
-- Menyimpan rating balik di kolom yang sama akan menimpa rating penumpang, dan
-- satu kejadian tidak boleh mengubah catatan pihak lain.
--
-- Kenapa UNIQUE(order_id, driver_id): satu arah, satu penilaian. Kirim ulang
-- (retry, double tap, idempotency key yang sama) harus mendarat di baris yang
-- sama, bukan menambah baris yang menggeser rata-rata.
--
-- Tanpa tabel agregat: rata-rata dihitung saat dibaca (AVG/COUNT). Penumpang
-- belum punya tabel profil seperti courier_profiles, dan kolom agregat di users
-- akan menjadi milik semua role sekaligus. Hitungan langsung dari tabel rating
-- selalu konsisten dengan barisnya, tanpa backfill dan tanpa dua sumber angka.
--
-- +goose Up
CREATE TABLE IF NOT EXISTS ride_passenger_rating (
  id          UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
  order_id    UUID NOT NULL REFERENCES orders(id),
  driver_id   UUID NOT NULL REFERENCES users(id),
  customer_id UUID NOT NULL REFERENCES users(id),
  score       SMALLINT NOT NULL CHECK (score BETWEEN 1 AND 5),
  -- char_length menghitung karakter, sama dengan hitungan rune di
  -- domain.ValidateRideRating. Komentar kosong sah; kalau diisi, minimal 10
  -- karakter supaya berisi sesuatu.
  comment     TEXT NOT NULL DEFAULT '' CHECK (
    char_length(comment) = 0 OR char_length(comment) BETWEEN 10 AND 500
  ),
  -- Himpunan tertutup. Label bebas tidak bisa dihitung dan cepat berubah jadi
  -- tempat menulis keluhan panjang yang seharusnya lewat jalur banding.
  tags        TEXT[] NOT NULL DEFAULT '{}' CHECK (
    tags <@ ARRAY['late_at_pickup', 'rude', 'safety_concern', 'unclean', 'no_show_risk']::TEXT[]
  ),
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  CONSTRAINT ride_passenger_rating_one_per_direction UNIQUE (order_id, driver_id),
  CONSTRAINT ride_passenger_rating_no_self CHECK (driver_id <> customer_id)
);

COMMENT ON TABLE ride_passenger_rating IS
  'F1: penilaian driver terhadap penumpang, satu baris per order per driver.';
COMMENT ON COLUMN ride_passenger_rating.score IS
  'F1: bintang 1..5. Nilai 1-2 dipakai sebagai penanda tinjauan di aplikasi.';
COMMENT ON COLUMN ride_passenger_rating.tags IS
  'F1: label tertutup penyebab rating rendah.';

-- Agregat dibaca per penumpang; urutan created_at dipakai kalau nanti perlu
-- riwayat terbaru. Indeks (customer_id) saja sudah cukup untuk AVG/COUNT, kolom
-- kedua hanya membuat index-only scan mungkin untuk daftar terbaru.
CREATE INDEX IF NOT EXISTS idx_ride_passenger_rating_customer
  ON ride_passenger_rating (customer_id, created_at DESC);

-- +goose Down
DROP INDEX IF EXISTS idx_ride_passenger_rating_customer;
DROP TABLE IF EXISTS ride_passenger_rating;
