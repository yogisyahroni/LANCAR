# BUG-MERCHANT-DOCUMENT-UPSERT-001 — unggah foto buku tabungan selalu gagal (dua cacat sekaligus)

**Status:** FIXED (perbaikan + migrasi + test regresi)
**Ditemukan:** 2026-12-21, saat menutup kegagalan baseline gerbang PREPARE
**Tingkat:** Tinggi — merchant tidak bisa mengunggah foto buku tabungan
**Berkas:** `backend/merchant-service/internal/repository/postgres_merchant_repository.go`,
`database/migrations/20261221000002_merchant_documents_unique_merchant_doctype.sql`

## Gejala

`UpdateBankAccount` menjalankan upsert ke `merchant_documents`, dan pernyataan itu
gagal dengan **dua cara berbeda**:

1. Sebelum eksekusi (ditemukan gerbang PREPARE):

```
42703: column "created_at" of relation "merchant_documents" does not exist
42703: column "updated_at" of relation "merchant_documents" does not exist
```

2. Saat eksekusi (ditemukan manual, sesudah cacat pertama diperbaiki):

```
ERROR: there is no unique or exclusion constraint matching the ON CONFLICT specification
```

Akibat bagi merchant: mengunggah foto buku tabungan **selalu** gagal, sehingga
verifikasi rekening bank tidak pernah bisa lengkap.

## Akar masalah (dua, bertumpuk)

**Cacat pertama — nama kolom.** Tabel `merchant_documents` hanya punya
`id, merchant_id, doc_type, file_url, uploaded_at`. Query menulis `created_at` dan
`updated_at`, yang tidak pernah ada.

**Cacat kedua — `ON CONFLICT` tanpa penopang.** Query memakai
`ON CONFLICT (merchant_id, doc_type)`, tetapi skema hanya punya PRIMARY KEY (`id`)
dan index biasa pada `merchant_id`. Postgres menerima **parse** pernyataan seperti
itu, lalu menolaknya saat eksekusi karena tidak ada unique index yang menjamin
pasangan itu unik.

Ini contoh penting dari batas gerbang PREPARE: ia mem-PREPARE pernyataan, dan
`ON CONFLICT` tanpa index tetap lolos PREPARE. Yang menangkapnya adalah eksekusi
nyata ke database.

## Perbaikan

1. Query memakai kolom yang benar-benar ada:

```sql
INSERT INTO merchant_documents (merchant_id, doc_type, file_url, uploaded_at)
VALUES ($1, 'rekening_bank', $2, NOW())
ON CONFLICT (merchant_id, doc_type)
DO UPDATE SET file_url = EXCLUDED.file_url, uploaded_at = NOW()
```

2. Migrasi `20261221000002` menambahkan index unik yang menopang `ON CONFLICT`:

```sql
CREATE UNIQUE INDEX IF NOT EXISTS merchant_documents_merchant_doctype_key
  ON merchant_documents (merchant_id, doc_type);
```

Migrasi memeriksa duplikat lebih dulu di dalam blok `DO` dan gagal dengan pesan
jelas bila sudah ada data yang melanggar, bukan gagal samar di `CREATE INDEX`.
Blok itu dibungkus `-- +goose StatementBegin/End` karena goose memecah berkas di
titik koma secara default — percobaan pertama migrasi gagal
`syntax error at or near "DECLARE"` tanpa penanda itu.

Index ini juga menyatakan invarian yang memang diandaikan kode: **satu dokumen per
(merchant, jenis dokumen)**.

## Test regresi

`backend/merchant-service/internal/repository/merchant_bank_account_document_test.go`

- Membuat merchant sendiri (bukan mengubah fixture bersama), lalu memanggil
  `UpdateBankAccount` **dua kali** dengan URL berbeda.
- Menuntut tepat **satu** baris `rekening_bank` dengan URL terbaru. Kalau cacat
  pertama kembali, panggilan pertama gagal. Kalau cacat kedua kembali, panggilan
  pertama gagal dengan pelanggaran `ON CONFLICT`, atau baris menjadi dua.
- Memeriksa `uploaded_at` terisi — kolom itu yang membuktikan query memakai nama
  kolom yang sah, bukan sekadar tidak error.

Bukti dua arah untuk cacat kedua, dijalankan manual pada DB bermigrasi penuh:

| Keadaan skema | Hasil upsert |
|---|---|
| Sebelum migrasi `20261221000002` | GAGAL — `there is no unique or exclusion constraint matching the ON CONFLICT specification` |
| Sesudah migrasi | BERHASIL — dua insert menjadi 1 baris, `file_url` = URL terbaru |

## Dampak lintas lapisan

| Permukaan | Status | Alasan |
|---|---|---|
| Database / migrasi | **MUST_CHANGE** | Index unik baru |
| Backend — merchant `UpdateBankAccount` | **MUST_CHANGE** | Query diperbaiki |
| Merchant web (form rekening bank) | NO_IMPACT | Memanggil endpoint yang sama; kontrak tidak berubah |
| Admin dashboard | NO_IMPACT | Tidak membaca kolom ini secara langsung |
| Android merchant | NO_IMPACT | Idem |
| Observability | NO_IMPACT | Galat lama tercatat; setelah perbaikan tidak muncul lagi |

## Sisa pekerjaan

Doc type lain (`ktp_pemilik`, `nib`, `foto_tempat_usaha`) ditulis lewat jalur
berbeda dan belum punya test yang membuktikan upsert-nya berjalan. Index unik yang
sama berlaku untuk semuanya, tetapi itu belum dieksekusi oleh test.
