-- F6: data penumpang ketika ride dipesan untuk orang lain.
--
-- Bentuk tabel, bukan kolom pada `orders`, dan alasannya adalah retensi. Nama dan
-- nomor telepon penumpang adalah data pribadi pihak ketiga yang tidak membuka
-- aplikasi. Nomor itu berguna selama perjalanan dan sesaat sesudahnya, lalu tidak
-- lagi. Kalau ia menjadi kolom `orders`, satu-satunya cara menghapusnya adalah
-- mengubah baris riwayat perjalanan — atau membiarkannya tersimpan selamanya
-- karena riwayat perjalanan justru tidak boleh dihapus. Dengan tabel terpisah,
-- masa simpan nomor telepon bisa lebih pendek daripada masa simpan trip: cukup
-- kosongkan phone pada baris ini, dan riwayat perjalanan tetap utuh.
--
-- Kunci primer pada order_id, bukan id baru, karena satu order hanya punya satu
-- penumpang. Primary key itu sekaligus membuat penyimpanan idempoten: replay
-- permintaan yang sama tidak bisa menghasilkan dua baris.
--
-- `relationship` disimpan sebagai daftar tertutup pada level CHECK, bukan hanya
-- diperiksa di aplikasi, karena nilai ini dipakai driver untuk menilai risiko dan
-- tidak boleh berubah arti hanya karena satu jalur tulis melewatkan validasi.

-- +goose Up
CREATE TABLE IF NOT EXISTS ride_booked_passengers (
  order_id         UUID PRIMARY KEY REFERENCES orders(id) ON DELETE CASCADE,
  booked_by_id     UUID NOT NULL,
  passenger_id     UUID,
  relationship     TEXT NOT NULL,
  passenger_name   TEXT NOT NULL,
  passenger_phone  TEXT,
  consent_given    BOOLEAN NOT NULL DEFAULT FALSE,
  consent_at       TIMESTAMPTZ,
  notified_at      TIMESTAMPTZ,
  phone_purged_at  TIMESTAMPTZ,
  created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),

  CONSTRAINT ride_booked_passengers_relationship_ck
    CHECK (relationship IN ('self', 'family', 'friend', 'colleague', 'other')),
  CONSTRAINT ride_booked_passengers_name_ck
    CHECK (length(btrim(passenger_name)) BETWEEN 1 AND 80),
  -- Nomor telepon boleh kosong hanya setelah dibersihkan sesuai retensi, jadi
  -- "kosong" harus berarti "sudah dihapus dengan sengaja", bukan "lupa diisi".
  CONSTRAINT ride_booked_passengers_phone_ck
    CHECK (
      passenger_phone IS NULL
      OR (btrim(passenger_phone) <> '' AND length(btrim(passenger_phone)) BETWEEN 9 AND 16)
    ),
  -- Persetujuan tanpa waktu, atau waktu tanpa persetujuan, keduanya berarti data
  -- yang tidak bisa dipertanggungjawabkan. Penumpang tidak membuka aplikasi, jadi
  -- catatan persetujuan inilah satu-satunya bukti bahwa ia diberi tahu.
  CONSTRAINT ride_booked_passengers_consent_ck
    CHECK ((consent_given AND consent_at IS NOT NULL) OR (NOT consent_given AND consent_at IS NULL)),
  CONSTRAINT ride_booked_passengers_self_ck
    CHECK (relationship <> 'self' OR passenger_phone IS NOT NULL OR phone_purged_at IS NOT NULL)
);

-- Hanya satu dari tiga keadaan yang sah: nomor masih ada (belum dibersihkan),
-- atau nomor sudah dihapus dan waktunya dicatat.
ALTER TABLE ride_booked_passengers
  DROP CONSTRAINT IF EXISTS ride_booked_passengers_purge_ck,
  ADD CONSTRAINT ride_booked_passengers_purge_ck
    CHECK (
      (passenger_phone IS NOT NULL AND phone_purged_at IS NULL)
      OR (passenger_phone IS NULL AND phone_purged_at IS NOT NULL)
    );

-- Driver pada akhirnya perlu menghubungi penumpang selama trip, dan pertanyaan
-- yang ditanyakan ke tabel ini selalu per order. Indeks tambahan untuk pekerjaan
-- retensi: cari baris yang nomornya masih ada dan tripnya sudah lama selesai.
CREATE INDEX IF NOT EXISTS ride_booked_passengers_retention_idx
  ON ride_booked_passengers (created_at)
  WHERE passenger_phone IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS ride_booked_passengers_retention_idx;
DROP TABLE IF EXISTS ride_booked_passengers;
