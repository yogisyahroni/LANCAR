# BUG-USERS-STORE-NAME-001 — kolom yang dipakai kode tapi tidak pernah dibuat migrasi

**Status:** FIXED (migrasi + test regresi, dibuktikan dua arah)
**Ditemukan:** 2026-12-21, oleh gerbang PREPARE (`scripts/ci/prepare-all-guard.mjs`)
**Tingkat:** Kritis — login, registrasi, dan pembacaan payment link tidak pernah bisa berjalan
**Berkas:** `backend/auth-service/internal/repository/postgres_repository.go`,
`backend/order-service/internal/repository/payment_link_repository.go`,
`database/migrations/20261221000001_users_store_name_and_default_pickup_address.sql`

## Gejala

Lima pernyataan ditolak Postgres sebelum dieksekusi:

```
42703: column "store_name" does not exist
42703: column "store_name" of relation "users" does not exist
```

Yang terdampak:

| Metode | Berkas | Akibat |
|---|---|---|
| `GetByPhoneNumber` | `auth-service/.../postgres_repository.go:27` | Login tidak bisa mencari pengguna |
| `GetByID` | idem `:55` | Pemuatan profil pengguna gagal |
| `Create` (INSERT) | idem `:75` | Registrasi pengguna gagal |
| `Update` (UPDATE) | idem `:83` | Perubahan profil gagal |
| payment link `GetByID` | `order-service/.../payment_link_repository.go:69` | Pembacaan payment link gagal |

Pada basis data yang dibangun dari migrasi repo ini, `users` **tidak punya**
`store_name` maupun `default_pickup_address`, sementara kode memilih dan menulis
keduanya.

## Akar masalah

Dua kolom dipakai di kode (domain `User.StoreName`, handler auth, query
repository) tetapi **tidak pernah dibuat oleh migrasi mana pun**. Semua 455
migrasi disisir: satu-satunya `store_name` yang pernah ada adalah kolom di tabel
`payment_links` (ditambah lalu dihapus di migrasi lain), bukan di `users`.

Jenis cacat ini tidak dapat terlihat dari kompilasi, tidak terlihat dari test
yang memakai `sqlmock`, dan tidak terlihat dari review tipe — hanya terlihat
ketika Postgres benar-benar mem-parsing pernyataannya.

## Perbaikan

Migrasi `20261221000001_users_store_name_and_default_pickup_address.sql`
(anotasi `-- +goose Up` / `-- +goose Down`, sesuai konvensi 454 migrasi lain):

```sql
ALTER TABLE users ADD COLUMN IF NOT EXISTS store_name VARCHAR(200);
ALTER TABLE users ADD COLUMN IF NOT EXISTS default_pickup_address VARCHAR(500);
```

Tanpa backfill: kolom baru boleh kosong, dan nilai lamanya memang tidak pernah ada.
Setelah migrasi diterapkan, **42703 turun 30 → 24** pada gerbang PREPARE dan
empat kegagalan di atas hilang.

## Mengapa lolos

Tiga sebab, dan ketiganya berlapis:

1. Test auth dan payment link tidak mengeksekusi SQL ke Postgres.
2. Kolom ini bukan bagian dari skema yang pernah diuji migrasinya.
3. Tidak ada yang mem-PREPARE pernyataan tersebut, jadi galat tipe/skema tidak
   pernah muncul sampai ada pengguna sungguhan.

## Test regresi

`backend/auth-service/internal/repository/postgres_users_store_name_test.go`

Menjalankan tiga pernyataan yang menyebut kolom itu ke Postgres sungguhan:
`Create` (INSERT), `GetByPhoneNumber` (SELECT), `GetByID` (SELECT), lalu menulis
dan membaca `default_pickup_address`. Nilai `store_name` dituntut terputar balik
utuh, bukan sekadar "tidak error".

Bukti dua arah, karena test yang lulus saja tidak membuktikan apa pun:

| Skema | Hasil |
|---|---|
| Dengan migrasi `20261221000001` | **PASS** |
| Kolom dihapus (`ALTER TABLE users DROP COLUMN`) | **FAIL** — `42703 column "store_name" of relation "users" does not exist` |

## Temuan sampingan: skema bisa menyimpang dari riwayat goose

Saat mengembalikan kolom untuk uji dua arah, `goose up` melaporkan
`no migrations to run. current version: 20261221000001` — padahal kolomnya baru
saja dihapus manual, jadi skema tidak lagi cocok dengan versi yang tercatat.
Artinya pada database yang pernah disentuh manual, `goose up` **tidak** akan
memperbaiki skema. Itu bukan bug kode, tetapi jebakan operasional yang perlu
diketahui: pemulihan harus lewat migrasi eksplisit, bukan mengandalkan goose
melihat versi.

## Sisa pekerjaan

Test regresi menutup jalur auth (`Create`, `GetByPhoneNumber`, `GetByID`).
Jalur `Update` dan pembacaan payment link di order-service **belum** punya test
integrasi sendiri; keduanya menyebut kolom yang sama dan diperbaiki oleh migrasi
yang sama, tetapi itu belum dieksekusi oleh test.

## Dampak lintas lapisan

| Permukaan | Status | Alasan |
|---|---|---|
| Database / migrasi | **MUST_CHANGE** | Migrasi baru ditambahkan |
| Backend — auth (login/registrasi/profil) | **MUST_CHANGE** | Diperbaiki lewat migrasi; kode tidak berubah |
| Backend — payment link | **MUST_CHANGE** | Idem |
| Admin web / customer web / merchant web | NO_IMPACT | Konsumen endpoint yang sama; kontrak respons tidak berubah |
| Android | NO_IMPACT | Idem |
| Config / flags / env | NO_IMPACT | Tidak ada variabel baru |
| Observability | NO_IMPACT | Galat yang sama tercatat selama ini; setelah migrasi tidak muncul lagi |
