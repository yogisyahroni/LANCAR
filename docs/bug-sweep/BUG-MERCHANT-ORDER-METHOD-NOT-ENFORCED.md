# BUG-MERCHANT-ORDER-METHOD-NOT-ENFORCED

**Status:** DIPERBAIKI 2026-12-27 · `[REVIEW:authz]`
**Area:** `backend/merchant-service` (dua handler order) · **Tingkat:** sedang (penegakan metode, bukan eskalasi hak)

## Ringkasan

`CancelOrder` dan `GetOrderCounts` di `internal/handler/merchant_order_handler.go` tidak memeriksa
`r.Method`. Keduanya menerima metode apa pun dan baru berhenti di `parseUserID`, sehingga pemanggil yang
sah dengan metode salah akan masuk ke badan handler.

## Kenapa ini bukan sekadar gaya

Tidak ada lapisan di depan handler yang menolak metode salah, dan itu sudah diperiksa, bukan diasumsikan:

- Seluruh rute lewat `withAudit` — closure tipis di `cmd/api/main.go:82-84` yang hanya memanggil
  `middleware.BaseChainWithAudit`.
- `internal/middleware/base_middleware.go:163` memakai `r.Method` untuk memutuskan **penulisan audit**,
  bukan untuk menolak permintaan.
- `BaseChain` (`base_middleware.go:264`) hanya merangkai middleware.

Jadi guard di handler adalah satu-satunya pertahanan. Tujuh handler saudara di berkas yang sama sudah
memilikinya (`merchant_order_handler.go:58, 87, 182, 247`), dua ini tidak.

## Bukti perilaku (dijalankan, bukan dibaca)

Test ditulis lebih dulu, sebelum perbaikan:

```
--- FAIL: TestOrderHandlersRejectWrongMethod/CancelOrder_menolak_GET
    order_method_guard_test.go:42: metode GET dijawab 401, padahal harus 405 Method Not Allowed
--- FAIL: TestOrderHandlersRejectWrongMethod/CancelOrder_menolak_PUT
--- FAIL: TestOrderHandlersRejectWrongMethod/GetOrderCounts_menolak_POST
--- FAIL: TestOrderHandlersRejectWrongMethod/GetOrderCounts_menolak_DELETE
```

Jawaban **401** — bukan 405, dan bukan 400 — berarti permintaan itu sudah masuk ke badan handler dan
berhenti di pemeriksaan identitas, bukan ditolak sebagai metode salah.

Setelah guard ditambahkan, keempat kasus PASS. Uji mutasi dengan menghapus guard `GetOrderCounts`:

```
--- FAIL: TestOrderHandlersRejectWrongMethod/GetOrderCounts_menolak_POST
    order_method_guard_test.go:42: metode POST dijawab 401, padahal harus 405
```

lalu hijau lagi setelah dipulihkan. Seluruh paket `merchant-service` hijau (8 paket `ok`),
`go vet` exit 0.

## Yang TIDAK diklaim

- Tidak ada bukti siapa pun pernah mengeksploitasi ini. Yang terbukti hanya bahwa metode salah
  diterima sampai ke badan handler.
- Penyisiran **seluruh** 28 rute di berkas itu dan handler lain di service ini belum selesai.
  Dua handler yang diperbaiki di sini ditemukan saat memetakan rute yang belum beranotasi, bukan
  lewat audit menyeluruh. Butir penyisiran dicatat terpisah.

## Lanjutan 2026-12-27 — tujuh rute sensitif lain, dan angka yang dikoreksi dua kali

Audit lanjutan memperlihatkan cacat yang sama pada rute mutasi/daftar lain. Angka awalnya saya salah
dua kali sebelum sahih, dan itu dicatat supaya tidak terulang:

1. Audit pertama melaporkan "79 handler tanpa guard". **Keliru** — daftarnya memuat fungsi pembantu
   (`parseUserID`, `respondError`, `respondJSON`, `forward`, `portal`) dan heuristik hanya memindai 12
   baris pertama badan fungsi.
2. Pemindaian badan fungsi penuh lalu memberi **40 rute** tanpa pengecekan di mux maupun handler.
   Angka ini lebih baik, tetapi tetap perlu dipersempit: sebagian rute memang dipilah metode di mux
   (`cmd/api/main.go` memakai `switch r.Method` / `if r.Method ==` untuk 16 rute, mis.
   `/merchant/ads` baris 336-345 dan `/merchant/orders/{id}/items` baris 319-325).

Yang kemudian diperbaiki dan **dibuktikan**, tujuh rute dengan metode terverifikasi dari pemanggil
nyatanya (bukan tebakan):

| Handler | Metode | Pemanggil terverifikasi |
|---|---|---|
| `AcceptOrder` | POST | `merchant-web/src/pages/Orders.tsx:74` |
| `MarkReady` | POST | `merchant-web/src/pages/Orders.tsx:94` |
| `RejectOrder` | POST | `merchant-web/src/pages/Orders.tsx:84` |
| `ListOrders` | GET | `merchant-web/src/pages/Orders.tsx:39` |
| `ApproveSecurityApproval` | POST | `merchant-web/src/pages/Settlements.tsx:53,76` |
| `PublishCatalog` | POST | `merchant-web/src/pages/Menu.tsx:109` |
| `RollbackCatalog` | POST | `merchant-web/src/pages/Menu.tsx:122` |

Test ditulis lebih dulu; ketujuhnya **merah** dengan pola sama — 401, bukan 405:

```
--- FAIL: TestSensitiveMerchantRoutesRejectWrongMethod/AcceptOrder_menolak_GET
    sensitive_method_guard_test.go:51: AcceptOrder dengan GET dijawab 401, padahal harus
    405 Method Not Allowed (kalau 401, permintaan metode salah sudah masuk ke badan handler)
```

Setelah guard: ketujuh PASS. Uji mutasi menghapus guard `RejectOrder` →

```
--- FAIL: TestSensitiveMerchantRoutesRejectWrongMethod/RejectOrder_menolak_GET
    sensitive_method_guard_test.go:51: RejectOrder dengan GET dijawab 401, padahal harus 405
```

→ dipulihkan hijau. 8 paket `ok`, `go vet` exit 0.

**Masih terbuka dan TIDAK diklaim selesai:** sekitar 33 rute lain dari daftar 40 belum disisir satu per
satu terhadap pemanggilnya, dan rute di service Go lain belum diaudit dengan metode yang sama.

## Berkas

- `internal/handler/order_method_guard_test.go` (baru — penjaga perilaku)
- `internal/handler/merchant_order_handler.go` (`CancelOrder`, `GetOrderCounts`: guard metode)
