-- Unique index yang dibutuhkan `ON CONFLICT (merchant_id, doc_type)`.
--
-- Ditemukan saat menutup kegagalan baseline gate PREPARE. Query upload foto
-- buku tabungan merchant memakai:
--
--   INSERT INTO merchant_documents (...) VALUES (...)
--   ON CONFLICT (merchant_id, doc_type) DO UPDATE SET ...
--
-- Postgres menerima parse pernyataan itu (jadi gate PREPARE tidak melihat
-- masalahnya), tetapi MENOLAK saat eksekusi:
--
--   there is no unique or exclusion constraint matching the ON CONFLICT
--   specification
--
-- Skema hanya punya PRIMARY KEY (id) dan index biasa pada merchant_id, sehingga
-- tidak ada yang menjamin (merchant_id, doc_type) unik. Akibatnya unggah foto
-- buku tabungan selalu gagal.
--
-- Index ini juga menyatakan invarian yang memang diandaikan kode: satu dokumen
-- per (merchant, jenis dokumen). Sebelum menambahkannya, duplikat yang mungkin
-- sudah terlanjur ada diperiksa di dalam blok DO agar migrasi gagal dengan pesan
-- jelas, bukan gagal samar di CREATE INDEX.

-- +goose Up
-- +goose StatementBegin
-- Goose memecah berkas di titik koma secara default, dan blok DO di bawah berisi
-- titik koma internal. Tanpa StatementBegin/End, migrasi gagal dengan
-- `syntax error at or near "DECLARE"` - persis yang terjadi pada percobaan pertama.
DO $$
DECLARE
  dup_count integer;
BEGIN
  SELECT COUNT(*) INTO dup_count
    FROM (
      SELECT merchant_id, doc_type
        FROM merchant_documents
       GROUP BY merchant_id, doc_type
      HAVING COUNT(*) > 1
    ) d;

  IF dup_count > 0 THEN
    RAISE EXCEPTION
      'merchant_documents has % duplicated (merchant_id, doc_type) groups; '
      'clean them before adding the unique index', dup_count;
  END IF;
END $$;
-- +goose StatementEnd

CREATE UNIQUE INDEX IF NOT EXISTS merchant_documents_merchant_doctype_key
  ON merchant_documents (merchant_id, doc_type);

-- +goose Down
DROP INDEX IF EXISTS merchant_documents_merchant_doctype_key;
