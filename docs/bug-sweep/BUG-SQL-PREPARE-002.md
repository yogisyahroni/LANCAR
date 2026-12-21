# BUG-SQL-PREPARE-002 — lima query gagal PREPARE, semuanya di jalur yang bisa dieksekusi

**Tanggal:** 2026-12-21
**Gate:** `scripts/ci/prepare-all-guard.mjs` (langkah CI `PREPARE every static SQL literal`)
**Ronde:** PREPARE-semua ronde 2 — baseline 20 → 7 kegagalan (16 → 7 identitas unik)
**Ringkasan angka dan pengecualian:** `docs/bug-sweep/PREPARE-ALL.md`

## Cara reproduksi

Tanpa akun dan tanpa test apa pun — cukup minta Postgres mem-parsing literalnya:

```
PREPARE_ALL_DSN=postgres://... PREPARE_ALL_BASELINE=ci/prepare-all-baseline.json \
  node scripts/ci/prepare-all-guard.mjs backend
```

Kelima kegagalan di bawah muncul sebagai `GAGAL <kode> <berkas>:<baris>`.

## Bug 1 — `merchant_promo_discount_idr` tidak ada di `orders` (42703)

**Berkas:** `backend/merchant-service/internal/repository/postgres_merchant_order_repository.go`
(`GetOrderDetail`)

**Galat:** `42703: column o.merchant_promo_discount_idr does not exist`

**Akar masalah:** kolom itu ditambahkan migrasi `20260808000002` ke tabel
`merchant_settlements`, bukan ke `orders`. Query lama selalu gagal 42703, sehingga rincian order
di sisi merchant tidak pernah bisa ditampilkan (bukan sekadar promo yang tampil 0).

**Perbaikan:** diganti subquery
`COALESCE((SELECT SUM(merchant_promo_discount_idr) FROM merchant_settlements WHERE order_id = o.id), 0)`.

## Bug 2 — `INSERT` 18 kolom tapi ekspresi kurang satu (42601)

**Berkas:** `backend/order-service/internal/repository/aggregator_finance_repo.go` (`CreateClaim`)

**Galat:** `42601: INSERT has more target columns than expressions`

**Akar masalah:** daftar kolom berisi 18 nama (`... provider_claim_reference, fee_borne_by, ...`)
tetapi `VALUES` berhenti di `$15` lalu dua `NOW()`. Klaim biaya logistik tidak pernah bisa dibuat.

**Perbaikan:** `$16` ditambahkan untuk `provider_claim_reference`; argumennya sudah dikirim
pemanggil sejak awal.

## Bug 3 — kolom `orders.awb` tidak ada (42703)

**Berkas:** `backend/order-service/internal/repository/merchant_settlement_repository.go` (`GetOrderByAWB`)

**Galat:** `42703: column "awb" does not exist`

**Akar masalah:** kolomnya bernama `awb_number`. Pencarian order lewat nomor AWB selalu error,
bukan mengembalikan "tidak ditemukan".

**Perbaikan:** `SELECT ... awb_number` dan `WHERE awb_number = $1`.

## Bug 4 — `read_at` ambigu (42702)

**Berkas:** `backend/order-service/internal/repository/notification_repo.go` (`MarkAsRead`)

**Galat:** `42702: column reference "read_at" is ambiguous`

**Akar masalah:** `read_at` ada di `communication_deliveries` **dan** `notifications`; keduanya
di-join di query ini.

**Perbaikan:** `COALESCE(d.read_at, NOW())`.

## Bug 5 — `service_duration_minutes` ambigu (42702)

**Berkas:** `backend/order-service/internal/repository/service_report_repository.go`
(`GetTambalBanReportByOrderID`)

**Galat:** `42702: column reference "service_duration_minutes" is ambiguous`

**Akar masalah:** kolom ada di `orders` dan `tambal_ban_reports`. Yang dimaksud durasi pengerjaan
tambal ban, yaitu milik laporan.

**Perbaikan:** `t.service_duration_minutes`.

## Dua cacat gate yang ikut diperbaiki (bukan bug SQL)

1. `looksLikeSql` menganggap prefiks sqlmock (`UPDATE x SET balance` tanpa assignment,
   `INSERT INTO t` tanpa `VALUES`/`SELECT`) sebagai SQL utuh → 42601 palsu. Kini `UPDATE` menuntut
   assignment (`SET kolom = ...`) dan `INSERT` menuntut sumber data.
2. Titik koma penutup ditulis di baris baru. Bila literal diakhiri komentar `--`, `;` sebelumnya
   tertelan komentar, psql menggabungkan pernyataan berikutnya, dan gate melaporkan
   `syntax error at or near pN` yang bukan bug SQL.

## Status regresi — jujur

- **Penjaga regresi nyata:** gate PREPARE itu sendiri. Mengembalikan salah satu dari lima query
  ke bentuk lama membuat gate gagal lagi (kode dan kolom disebut di keluaran).
- **Belum ada test integrasi repository khusus** untuk kelima metode ini (`GetOrderDetail`,
  `CreateClaim`, `GetOrderByAWB`, `MarkAsRead`, `GetTambalBanReportByOrderID`); yang ada baru test
  service ber-mock. Itu dicatat sebagai pekerjaan berikutnya, bukan diklaim selesai.
