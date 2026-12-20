# Sapuan placeholder ganda di SQL backend

**Tanggal:** 2026-12-21
**Akar masalah:** `BUG-MERCHANT-TRANSITION-001` — satu placeholder dipakai sebagai
nilai kolom (`SET status = $1`) sekaligus sebagai pembanding teks
(`CASE WHEN $1 = 'preparing'`). Postgres menyimpulkan tipe dari **semua**
pemakaian; dua kesimpulan yang tidak bisa disatukan menolak seluruh statement
**sebelum dieksekusi** dengan:

```
inconsistent types deduced for parameter $N ... (42P08)
```

## Metode

Dua lapis, karena satu lapis saja tidak cukup:

1. **Guard statis** (`scripts/ci/sql-placeholder-guard.mjs`) menyisir literal SQL
   di `backend/**/*.go`, dan menandai placeholder yang ditetapkan di klausa `SET`
   tanpa cast **dan** dibandingkan dengan literal teks.
2. **Bukti `PREPARE`** — setiap kandidat dijalankan sebagai `PREPARE` ke Postgres
   sungguhan. Hanya yang mengembalikan `42P08` yang dianggap bug. Guard statis
   tanpa verifikasi ini menghasilkan 13 positif palsu pada percobaan pertama.

Jumlah: **1.710 literal SQL** diperiksa, **41 kandidat** diuji `PREPARE`.

## Hasil: 4 query benar-benar tidak bisa dijalankan

Semuanya gagal **sebelum** eksekusi, jadi tidak ada satu pun yang "kadang jalan".

| # | Berkas | Placeholder | Akibat bagi pengguna | Perbaikan |
|---|---|---|---|---|
| 1 | `merchant-service/internal/repository/postgres_merchant_order_repository.go` (`TransitionOrder`) | `$1` (`status` + `CASE WHEN $1 = 'preparing'`) | Merchant tidak bisa menerima order, menandai siap, atau membatalkan | `$1::text` — dicatat di `BUG-MERCHANT-TRANSITION-001.md` |
| 2 | `auth-service/internal/repository/postgres_repository.go` (`UpdateStatus`) | `$1` (`status` + `CASE WHEN $1 = 'suspended'`) | `SuspendCourier` selalu gagal; kurir tidak bisa ditangguhkan | `$1::text` |
| 3 | `developer-platform-service/internal/store.go` (`MarkDeliveryFailure`) | `$2` (`status` + `CASE WHEN $2 = 'retry'`) | Jadwal retry webhook tidak pernah ditulis saat pengiriman gagal | `$2::text` |
| 4 | `order-service/internal/repository/postgres_order_status_repository.go` (`UpdateStatusOptimistic`) | `$1` (`status` + `CASE WHEN $1 = 'searching'`) | Transisi optimistik (jalur utama klien) selalu gagal | `$1::text` |
| 5 | `order-service/internal/repository/ride_vehicle_repository.go` (`SetVerificationStatus`) | `$2` (`verification_status` + `'approved'`), lalu `$3` (`uuid`) | Verifikasi kendaraan kurir selalu gagal; diperbaiki dua tahap: `42P08` lalu `42804` | `$2::text` dan `$3::uuid` |

### Nuansa yang perlu dicatat

`order-service` `UpdateStatus` (varian non-optimistik) **lolos** `PREPARE` meski
polanya sama, karena klausa `AND (status = $1 ...)` di WHERE menambatkan parameter
ke tipe kolom. Itu keberuntungan, bukan keamanan: mengubah WHERE sedikit saja akan
memunculkan kembali `42P08`. Kedua varian kini memakai cast eksplisit.

### Bug kedua di query yang sama

`SetVerificationStatus` mengandung dua cacat tipe berlapis. Setelah `42P08`
diperbaiki dengan `$2::text`, muncul:

```
column "verified_by" is of type uuid but expression is of type text (42804)
```

`CASE ... THEN $3 ELSE NULL` menyimpulkan `$3` sebagai `text` karena cabang
`ELSE NULL`, padahal kolomnya `uuid`. Diperbaiki dengan `$3::uuid`. Keduanya
ditemukan **hanya** karena test-nya mengeksekusi SQL ke Postgres.

### Status test per query

| # | Query | Bukti `PREPARE` | Test integrasi |
|---|---|---|---|
| 1 | merchant `TransitionOrder` | 42P08 | ada (accept/ready/cancel/replay) |
| 2 | auth `UpdateStatus` | 42P08 | ada (`postgres_courier_status_test.go`) |
| 3 | developer-platform `MarkDeliveryFailure` | 42P08 | **tidak ada** — lihat di bawah |
| 4 | order `UpdateStatusOptimistic` | 42P08 | ada (`order_placeholder_integration_test.go`) |
| 5 | order `SetVerificationStatus` | 42P08 lalu 42804 | ada (berkas yang sama) |

**Kenapa nomor 3 tidak punya test integrasi.** `developer_webhook_deliveries`
mewajibkan rantai `users → developer_api_clients → developer_webhook_subscriptions →
developer_webhook_deliveries`, dan `source_event_id` ber-FK ke **`event_outbox`** — antrean
event bersama yang dipakai seluruh sistem. Menyisipkan baris ke sana dari satu test
integrasi akan mengotori tabel bersama, bukan menyiapkan fixture yang wajar. Percobaan
pertama saya berhenti tepat di situ, dan saya memilih menghapus test yang belum jadi
daripada menulis ke tabel antrean bersama atau menandainya "selesai" secara palsu.

Bukti untuk query ini tetap ada dan tidak bergantung pada test: `PREPARE` atas teks aslinya
mengembalikan `inconsistent types deduced for parameter $2 ... text versus character varying`,
dan setelah cast `$2::text` statement itu valid. Yang belum ada hanyalah eksekusi lewat Go
pada database sungguhan.

## Mengapa ini lolos selama ini

Test yang ada memakai `sqlmock`, yang mencocokkan SQL sebagai regex dan **tidak
pernah mengirimnya ke Postgres**. Statement yang tidak pernah di-parse tidak bisa
gagal parse. Test tidak salah; ia hanya tidak bisa melihat lapisan itu.

Konsekuensinya ditutup dengan tiga test integrasi yang mengeksekusi SQL nyata:

- `backend/auth-service/internal/repository/postgres_courier_status_test.go`
- `backend/order-service/internal/repository/order_placeholder_integration_test.go`
- test merchant order transition (dari ronde sebelumnya)

## Pemeriksaan otomatis

`scripts/ci/sql-placeholder-guard.mjs` + `scripts/ci/sql-placeholder-guard.test.mjs`.

Guard wajib membuktikan **dua arah**, dan itu yang diuji:

| Perilaku | Test |
|---|---|
| Menangkap query merchant order yang dulu gagal | `ok 1` |
| Menangkap query courier status yang dulu gagal | `ok 2` |
| Tidak menandai query yang sudah di-cast | `ok 3`, `ok 5` |
| Tidak menandai `AND status = $2` di WHERE | `ok 4` |
| Tidak menandai `NULLIF($1, 0)` tanpa penetapan | `ok 6` |
| Seluruh backend bersih | `ok 8` |
| Keluar 1 bila ada temuan | `ok 9` |

Guard yang tidak pernah menyala tidak membuktikan apa pun, jadi kasus "harus
tertangkap" diambil **verbatim dari query yang benar-benar gagal di produksi**.

### Kesalahan guard versi pertama

Versi pertama mencocokkan `kolom = $N` di mana saja, termasuk di klausa WHERE,
dan melaporkan 13 positif palsu. Guard yang berisik akan dimatikan orang, jadi
penetapan sekarang dibatasi ke klausa `SET` saja (`ok 4` mengunci perilaku itu).

## Status sekarang

`node scripts/ci/sql-placeholder-guard.mjs backend` → `OK: tidak ada placeholder
lintas-peran di backend` (exit 0). `PREPARE` atas seluruh kandidat: **0 `42P08`**.

## Sisa risiko

- Guard bekerja pada **literal string**. SQL yang dirakit secara dinamis dari
  potongan variabel tidak tercakup. Di repo ini pola itu ada (mis.
  `SELECT `+merchantColumns+` FROM ...`), dan bagian dinamisnya tidak dapat
  diperiksa dengan cara ini.
- Cast `$N::text` memperbaiki tipe parameter, bukan makna. Bila nilai kolomnya
  bukan teks (mis. `uuid` atau `integer`), kesalahannya akan muncul sebagai
  `42804` dan harus diperbaiki dengan cast yang sesuai — seperti `$3::uuid` di
  `SetVerificationStatus`.
