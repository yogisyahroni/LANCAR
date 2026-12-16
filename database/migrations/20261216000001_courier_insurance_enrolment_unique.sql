-- L8: pendaftaran jaminan sosial kurir akhirnya bisa tersimpan, dan hanya sekali.
--
-- Dua cacat yang membuat `EnrollBPJSTK` mustahil berhasil, keduanya ditemukan
-- dengan mencoba menulis baris sungguhan ke database:
--
-- 1. `courier_insurance.status` bertipe varchar(20), sedangkan nilai yang
--    ditulis service adalah `pending_provider_activation` (27 karakter).
--    Akibatnya INSERT selalu gagal dengan
--    `value too long for type character varying(20)`. Pendaftaran tidak pernah
--    bisa tersimpan sekalipun jalur kodenya dihubungkan — dan handler-nya memang
--    masih stub 503, sehingga tidak ada yang menyadarinya.
--
--    Dilebarkan ke 40, bukan 27: ada margin untuk status baru tanpa migrasi
--    tambahan, dan 40 tetap cukup kecil untuk menolak teks bebas yang tidak
--    seharusnya masuk kolom ini.
--
-- 2. Tidak ada batas jumlah pendaftaran per kurir. Setiap pendaftaran menambah
--    baris, dan setiap baris membawa premi bulanan. Kurir yang menekan tombol
--    tiga kali akan tampak memiliki tiga polis dengan tiga kali potongan.
--
--    UNIQUE(courier_id, type): seorang kurir boleh punya beberapa JENIS jaminan
--    (bpjs_tk, accident), tetapi tidak dua polis bpjs_tk. Pendaftaran ulang
--    setelah kedaluwarsa memperbarui baris yang sama, bukan membuat baris kedua.
--
-- Tabel kosong di semua environment saat migrasi ini ditulis (diverifikasi
-- `SELECT COUNT(*) FROM courier_insurance` = 0), sehingga tidak ada data lama
-- yang perlu dideduplikasi.

-- +goose Up
-- +goose StatementBegin
ALTER TABLE courier_insurance
  ALTER COLUMN status TYPE varchar(40);
-- +goose StatementEnd

-- +goose StatementBegin
DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint WHERE conname = 'courier_insurance_courier_type_unique'
  ) THEN
    ALTER TABLE courier_insurance
      ADD CONSTRAINT courier_insurance_courier_type_unique UNIQUE (courier_id, type);
  END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
ALTER TABLE courier_insurance
  DROP CONSTRAINT IF EXISTS courier_insurance_courier_type_unique;
ALTER TABLE courier_insurance
  ALTER COLUMN status TYPE varchar(20);
