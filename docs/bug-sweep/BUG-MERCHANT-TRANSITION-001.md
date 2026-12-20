# BUG-MERCHANT-TRANSITION-001 — merchant order transitions always fail with 42P08

**Status:** FIXED (perbaikan + test regresi di ronde yang sama)
**Ditemukan:** 2026-12-20, saat mengaktifkan `TestMerchantLifecycleReleaseGateIntegration`
**Tingkat:** Kritis — seluruh aksi order dari sisi merchant gagal
**Berkas:** `backend/merchant-service/internal/repository/postgres_merchant_order_repository.go`

## Gejala

Setiap transisi status order oleh merchant gagal dengan galat Postgres:

```
persist merchant order transition: pq: inconsistent types deduced for parameter $1
at position 3:16 (42P08)
```

Yang terdampak adalah semua aksi merchant pada order makanan:

- **Terima order** (`pending_merchant` → `preparing`)
- **Tandai siap** (`preparing` → `searching`)
- **Batalkan order** (`pending_merchant` → `cancelled`)

Artinya merchant tidak bisa menerima pesanan sama sekali. Ini bukan galat tampilan:
transaksinya ditolak database, jadi tidak ada perubahan status dan tidak ada audit
event yang tercatat.

## Akar masalah

Satu placeholder dipakai dalam dua peran yang menghasilkan tipe berbeda:

```sql
UPDATE orders
SET status = $1,                                       -- $1 sebagai NILAI kolom
    merchant_accepted_at = CASE WHEN $1 = 'preparing'  -- $1 sebagai PEMBANDING teks
    ...
```

Postgres menyimpulkan tipe parameter dari **seluruh** pemakaiannya. Sebagai nilai
untuk `status` (kolom `character varying`) ia menyimpulkan satu tipe, dan sebagai
pembanding dengan literal teks ia menyimpulkan tipe lain. Karena kedua kesimpulan
tidak bisa disatukan, seluruh statement ditolak **sebelum** dieksekusi.

## Mengapa lolos

Satu-satunya test yang menyentuh jalur ini adalah
`TestMerchantLifecycleReleaseGateIntegration`, dan test itu **di-skip** di CI karena
env fixture-nya tidak diisi. Selama test di-skip, jalur transisi merchant tidak
pernah dieksekusi oleh gate mana pun — jadi kode yang tidak pernah bisa berjalan
tetap terlihat "hijau".

Ini pola yang berulang di repo ini: bukan test yang gagal, tetapi test yang tidak
pernah berjalan. Ronde ini menutup jalurnya dengan mengaktifkan test tersebut di CI.

## Perbaikan

Cast eksplisit pada setiap pemakaian parameter, sehingga semua pemakaian menyimpulkan
tipe yang sama (`text`):

```sql
SET status = $1::text,
    merchant_accepted_at = CASE WHEN $1::text = 'preparing' THEN ...
    cancellation_reason  = CASE WHEN $1::text = 'cancelled' THEN NULLIF($2::text, '') ...
```

## Test regresi

`backend/merchant-service/internal/repository/postgres_merchant_order_transition_test.go`:

| Test | Yang dijaga |
|---|---|
| `TestMerchantOrderTransitionAcceptsPendingOrder` | Terima order lalu tandai siap benar-benar mengubah status |
| `TestMerchantOrderTransitionCancelStoresReason` | Batalkan menyimpan `cancellation_reason` dan `reject_reason` |
| `TestMerchantOrderTransitionReplayIsIdempotent` | Replay dengan idempotency key sama menghasilkan tepat satu audit event |
| `TestMerchantOrderTransitionRejectsInvalidTarget` | Merchant tidak bisa melompat ke `delivered`/`completed`/`accepted` |

Test membuat order lewat jalur yang dituntut trigger: status terminal dulu
(`delivered`, bebas dari syarat leg), tambahkan `order_legs` leg 1, baru pindah ke
`pending_merchant`. Membuat `pending_merchant` langsung ditolak
`enforce_order_leg_lifecycle`, dan leg tidak bisa dibuat sebelum order ada (FK).

## Bukti mutasi

Satu-satunya mutasi yang sah untuk bug ini adalah mengembalikan bentuk kode persis
sebelum perbaikan:

| Mutasi | Hasil |
|---|---|
| Cabut cast `$1::text` pada `SET status` | **TERBUNUH** — `42P08` muncul kembali, test gagal |

Dua kandidat mutasi lain **tidak sah** dan sengaja tidak dihitung: selama
`SET status = $1::text` masih ada, mencabut cast pada salah satu pembanding tidak
menciptakan ambiguitas (Postgres tetap menyimpulkan `text`). Hal yang sama berlaku
untuk `NULLIF($2::text, '')`. Melaporkannya "HIDUP" akan menyesatkan karena bug-nya
tidak benar-benar kembali.

## Dampak pada permukaan lain

| Permukaan | Status | Alasan |
|---|---|---|
| Backend — aksi merchant (terima/siap/batal) | **MUST_CHANGE** | Diperbaiki di repo ini |
| Admin web / merchant web | NO_IMPACT | Memanggil endpoint yang sama; tidak ada kontrak yang berubah |
| Android merchant app | NO_IMPACT | Idem; bentuk request/response tetap |
| Database / migrasi | NO_IMPACT | Hanya tipe parameter di query aplikasi, skema tidak berubah |
| Observability | NO_IMPACT | Galat yang sama sudah tercatat; setelah perbaikan tidak lagi muncul |

## Sisa pekerjaan

Perbaikan ini membuktikan jalur transisi berjalan, tetapi **belum** membuktikan
perilaku di bawah beban (mis. dua merchant menekan terima bersamaan). Penutupan itu
menunggu test konkurensi tersendiri; dicatat sebagai sisa pekerjaan, bukan
dinyatakan selesai diam-diam.
