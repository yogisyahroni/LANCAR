# BUG-MERCHANT-MASKING-CANCELLED-BY-MERCHANT

**Status:** DIPERBAIKI 2026-12-27 · `[REVIEW:pii]`
**Area:** `backend/merchant-service` (jalur baca order food) · **Tingkat:** sedang (data pribadi, bukan jalur uang)

## Ringkasan

`isOrderInactive` memutuskan kapan nomor telepon customer boleh tampil mentah di respons merchant.
Fungsi itu tidak mengenali `cancelled_by_merchant`, padahal service ini sendiri memperlakukan status
tersebut sebagai pembatalan. Akibatnya order yang dibatalkan dari sisi merchant tetap menampilkan nomor
customer tanpa penyamaran.

## Bukti perilaku (dijalankan, bukan dibaca)

Test yang ditulis lebih dulu, sebelum perbaikan:

```
--- FAIL: TestIsOrderInactiveMaskingPolicy (0.00s)
    order_masking_policy_test.go:49: status "cancelled_by_merchant" dinilai aktif,
    padahal order sudah berakhir; nomor customer akan tampil mentah padahal merchant
    tidak perlu menghubunginya lagi
FAIL	tembus/merchant-service/internal/repository
```

Setelah perbaikan satu baris:

```
--- PASS: TestIsOrderInactiveMaskingPolicy (0.00s)
ok  	tembus/merchant-service/internal/repository
```

Uji mutasi (membuang `delivered` dari daftar status berakhir, untuk membuktikan test menjaga
seluruh daftar — bukan hanya kasus baru):

```
--- FAIL: TestIsOrderInactiveMaskingPolicy (0.00s)
    order_masking_policy_test.go:49: status "delivered" dinilai aktif, padahal order
    sudah berakhir; nomor customer akan tampil mentah ...
```

lalu hijau lagi setelah dipulihkan. Seluruh paket `merchant-service` hijau (8 paket `ok`),
`go vet` exit 0.

## Dari mana daftar statusnya

Daftar tidak dikarang; keduanya diambil dari kode:

- Status sah menurut filter order: `internal/service/merchant_order_service.go:341-345`.
- Status yang dinilai berakhir: `internal/repository/postgres_merchant_order_repository.go:697-704`.

Perbandingan sebelum perbaikan memperlihatkan `cancelled_by_merchant` ada di daftar pertama
dan tidak ada di daftar kedua.

## Yang TIDAK terbukti, dan tidak diklaim

- **UNVERIFIED: apakah `cancelled_by_merchant` pernah muncul di `orders.status`.** Saya mencari
  penulisnya dan tidak menemukan satu pun. `RejectOrder` ternyata menulis
  `status = 'cancelled'` (`postgres_merchant_order_repository.go:164-173`), bukan
  `cancelled_by_merchant`. Yang ada hanya pembacaan (filter `:344`) dan penghitungan
  (`:593`, `:604`) serta satu komentar di `internal/domain/merchant_service.go:179` yang menyebut
  status itu. Jadi perbaikan ini **menutup kemungkinan celah**, bukan memperbaiki kebocoran yang
  terbukti terjadi di produksi.
- **Tidak diklaim:** nomor customer bocor di produksi hari ini.

## Kenapa tetap diperbaiki

Dua pembaca setuju bahwa status itu ada dan berarti "dibatalkan oleh merchant". Membiarkan
pengklasifikasi masking berbeda pendapat dengan pengklasifikasi filter di service yang sama berarti
setiap kali status itu benar-benar ditulis kelak, nomor customer langsung tampil mentah.
Perbaikannya satu baris, reversibel, dan menyejajarkan dua daftar yang seharusnya sama.

## Berkas

- `internal/repository/order_masking_policy_test.go` (baru — penjaga kebijakan)
- `internal/repository/postgres_merchant_order_repository.go` (`isOrderInactive`, satu status ditambah)
