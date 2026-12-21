# BUG-USERS-STORE-NAME-001 — kolom yang dipakai kode tapi tidak pernah dibuat migrasi

**Status:** FIXED (migrasi + verifikasi) — tetapi **tanpa test regresi** (lihat "Sisa pekerjaan")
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

## Sisa pekerjaan — disebut apa adanya

**Tidak ada test regresi untuk bug ini.** Yang membuktikan perbaikan hanyalah
gerbang PREPARE: sebelum migrasi keempat pernyataan gagal `42703`, sesudahnya
lolos. Itu bukti parse, bukan bukti eksekusi.

Test integrasi yang layak (registrasi lewat `Create` lalu `GetByPhoneNumber`,
dan `GetByID` payment link) belum ditulis karena kebutuhan fixture-nya lebih besar
dari yang tersisa di ronde ini. Sampai test itu ada, status perbaikan ini
**PARTIAL**, bukan COMPLETE.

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
