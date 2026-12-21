# BUG-FOOD-SUBSTITUTION-001 — harga substitusi tidak pernah diterapkan (42P08)

**Status:** FIXED (perbaikan + test regresi di ronde yang sama)
**Ditemukan:** 2026-12-21, oleh gerbang PREPARE (`scripts/ci/prepare-all-guard.mjs`)
**Tingkat:** Tinggi — uang: harga pengganti tidak pernah masuk ke order
**Berkas:** `backend/order-service/internal/repository/food_substitution_repository.go`

## Gejala

Dua pernyataan ditolak Postgres **sebelum dieksekusi**:

```
42P08: inconsistent types deduced for parameter $3
DETAIL: integer versus bigint
LINE 1: ... SET item_price = $3, subtotal = $3 * quantity
                          ^
```

Yang terdampak:

- `ResolveFoodSubstitutionAndApply` — jalur "substitusi disetujui".
- `UpdateFoodOrderItemPrice` — pembaruan harga item setelah substitusi.

Akibat bagi pengguna: ketika merchant menyetujui item pengganti dengan harga
berbeda, **harga pengganti tidak pernah tersimpan**. `item_price` dan `subtotal`
tetap memakai harga lama, sehingga tagihan penumpang tidak mencerminkan barang
yang sebenarnya dikirim.

## Akar masalah

Satu parameter dipakai dalam dua peran yang menyimpulkan tipe berbeda:

```sql
SET item_price = $3,              -- $3 sebagai nilai kolom item_price (bigint)
    subtotal   = $3 * quantity    -- $3 dalam perkalian; Postgres pilih integer
```

Go mengirim `newPrice int64`. Postgres menyimpulkan `bigint` dari satu pemakaian
dan `integer` dari pemakaian lain, tidak bisa disatukan, lalu menolak seluruh
pernyataan. Tidak ada baris yang berubah dan tidak ada galat yang sampai ke
pengguna selain kegagalan transaksi.

## Mengapa lolos

Test yang ada untuk jalur ini memakai `sqlmock`, yang mencocokkan SQL sebagai
regex dan tidak pernah mengirim pernyataan ke Postgres. Pernyataan yang tidak
pernah di-parse tidak bisa gagal parse.

## Perbaikan

Cast eksplisit pada kedua pemakaian:

```sql
SET item_price = $3::bigint,
    subtotal   = $3::bigint * quantity
```

## Test regresi

`backend/order-service/internal/repository/food_substitution_price_test.go`

- Membuat merchant, branch, menu item, order, dan order item sendiri (rantai FK
  lengkap), lalu membersihkannya berurutan terbalik.
- Memanggil `UpdateFoodOrderItemPrice` ke Postgres sungguhan.
- Menuntut `item_price == 27500` **dan** `subtotal == price × quantity`. Kolom
  `subtotal` hanya terisi bila cabang perkalian di pernyataan yang sama berjalan,
  jadi ia sekaligus membuktikan tipe parameter konsisten.

## Bukti mutasi

| Mutasi | Hasil |
|---|---|
| Cabut cast pada `UpdateFoodOrderItemPrice` (kembali ke bentuk bug) | **TERBUNUH** — `42P08` muncul kembali |

Satu kandidat mutasi lain **tidak sah** dan sengaja tidak dihitung: menyisakan
cast hanya pada kolom (`item_price = $3::bigint, subtotal = $3 * quantity`).
Sudah dibuktikan lewat `PREPARE`: bentuk itu tetap valid karena cast di kolom
menambatkan `$3` ke `bigint` untuk seluruh pernyataan. Jadi "HIDUP" pada mutasi
itu bukan test yang lemah — mutasinya tidak mengembalikan bug.

## Dampak lintas lapisan

| Permukaan | Status | Alasan |
|---|---|---|
| Backend — jalur substitusi food | **MUST_CHANGE** | Diperbaiki di repo ini |
| Merchant web / customer web | NO_IMPACT | Memanggil endpoint yang sama; kontrak tidak berubah |
| Android (customer/merchant) | NO_IMPACT | Idem |
| Database / migrasi | NO_IMPACT | Hanya cast di query aplikasi, skema tidak berubah |
| Observability | NO_IMPACT | Galat yang sama sudah tercatat; setelah perbaikan tidak lagi muncul |

## Sisa pekerjaan

`ResolveFoodSubstitutionAndApply` memakai pernyataan serupa dan diperbaiki di
commit yang sama, tetapi test regresi hanya mengeksekusi jalur
`UpdateFoodOrderItemPrice`. Jalur "approve substitusi" belum punya test integrasi
tersendiri; dicatat sebagai sisa pekerjaan, bukan dinyatakan selesai.
