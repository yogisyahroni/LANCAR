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

## Lanjutan 2026-12-27 (kedua) — sepuluh rute dashboard dan menu

Pengukuran ulang setelah tujuh guard pertama: **33 dari 66 rute** langsung-wired masih tanpa penegakan
metode di mux maupun handler. Sepuluh di antaranya pemanggilnya sudah terverifikasi, jadi metodenya
ditegakkan tanpa menebak:

| Handler | Metode | Pemanggil terverifikasi |
|---|---|---|
| `ToggleOpen` | POST | `merchant-web/src/pages/Dashboard.tsx:80` |
| `Pause` | POST | `Dashboard.tsx:137`, `Settings.tsx:182` |
| `Resume` | POST | `Dashboard.tsx:137`, `Settings.tsx:181` |
| `Busy` | POST | `Dashboard.tsx:156` |
| `SetAutoAcceptOrders` | PATCH | `Dashboard.tsx:117` |
| `GetPortalContext` | GET | `merchant-web/src/lib/portal-context.ts:41,48` |
| `Search` | GET | `merchant-web/src/components/Layout.tsx:115` |
| `GetCatalogReadiness` | GET | `merchant-web/src/pages/Menu.tsx:83` |
| `ListCatalogPublications` | GET | `Menu.tsx:84` |
| `Audit.List` | GET | `merchant-web/src/pages/Audit.tsx:13,24` |

Kesepuluhnya **merah lebih dulu**, seragam dengan pola yang sama:

```
--- FAIL: TestDashboardAndMenuRoutesRejectWrongMethod/ToggleOpen_menolak_GET
    dashboard_method_guard_test.go:57: ToggleOpen dengan GET dijawab 401, padahal harus
    405 Method Not Allowed (kalau 401, permintaan metode salah sudah masuk ke badan handler)
```

Setelah guard: kesepuluh PASS. Total 21 kasus uji penjaga metode hijau di tiga berkas
(`order_method_guard_test.go`, `sensitive_method_guard_test.go`, `dashboard_method_guard_test.go`).
Uji mutasi menghapus guard `SetAutoAcceptOrders` (satu-satunya PATCH) →

```
--- FAIL: TestDashboardAndMenuRoutesRejectWrongMethod/SetAutoAcceptOrders_menolak_GET
    dashboard_method_guard_test.go:57: SetAutoAcceptOrders dengan GET dijawab 401, padahal harus 405
```

→ dipulihkan hijau. 8 paket `ok`, `go vet` exit 0.

**Sengaja TIDAK ditegakkan, karena pemanggilnya belum ditemukan:** `staff/accept`,
`operating-hours/closures`, `operating-hours/closures/{id}`, `operating-state/{id}/override`,
`food-docs`, `merchant/upload`. Menegakkan metode di sana berarti menebak, dan tebakan bisa memutus
klien. Statusnya UNKNOWN, bukan "selesai".

**Masih terbuka:** sekitar 23 rute lain belum disisir, dan service Go lain belum diaudit.

## Lanjutan 2026-12-27 (ketiga) — delapan rute dining, promo, dan access

Setelah batch kedua, tersisa **24 rute** langsung-wired tanpa penegakan. Delapan di antaranya pemanggilnya
sudah diverifikasi **path dan metode sekaligus** — bukan dicocokkan per potongan path, karena dua path
berbagi fragmen (`/merchant/dining/reservations` dipanggil GET di `Dining.tsx:89` tetapi POST di `:161`
untuk sub-rute `no-show`):

| Handler | Metode | Pemanggil terverifikasi |
|---|---|---|
| `ImportMenuCSV` | POST | `merchant-web/src/pages/Menu.tsx:195,211` |
| `UpdateTable` | PATCH | `merchant-web/src/pages/Dining.tsx:129,145` |
| `Availability` | GET | `Dining.tsx:88` |
| `ListReservations` | GET | `Dining.tsx:89` |
| `UpdateBranch` | PATCH | `merchant-web/src/pages/Outlets.tsx:53,69` |
| `CreateDeviceSession` | POST | `merchant-web/src/lib/portal-context.ts:64` |
| `CreateSecurityApproval` | POST | `merchant-web/src/pages/Settlements.tsx:53,76` |
| `Promo.SetActive` | POST | `merchant-web/src/pages/Promo.tsx:55` |

Kedelapannya merah lebih dulu, pola sama:

```
--- FAIL: TestDiningPromoAccessRoutesRejectWrongMethod/UpdateBranch_menolak_GET
    dining_promo_access_method_test.go:53: UpdateBranch dengan GET dijawab 401, padahal harus
    405 Method Not Allowed (kalau 401, permintaan metode salah sudah masuk ke badan handler)
```

Setelah guard: kedelapan PASS. Uji mutasi menghapus guard `UpdateBranch` → merah lagi dengan asersi
tepat → dipulihkan hijau. 8 paket `ok`, `go vet` exit 0.

**Satu kesalahan pengukuran saya sendiri, dicatat:** `audit-logs` sempat muncul di daftar celah padahal ia
sudah ber-guard. Penyebabnya pemetaan saya memakai **nama fungsi** (`List`), dan nama itu bertabrakan
antar-handler (`MerchantAuditHandler.List` vs handler lain). Pemetaan yang benar memakai pasangan
path→handler, bukan nama fungsi saja.

**Masih terbuka:** sekitar 16 rute lain belum disisir, dan service Go lain belum diaudit.

## Lanjutan 2026-12-27 (keempat) — dua rute terakhir yang pemanggilnya terverifikasi

Pengukuran ulang setelah batch ketiga memberi **14 rute** tersisa. Pemanggilnya diverifikasi satu per satu,
dan hanya dua yang metodenya terbaca dari klien nyata:

| Handler | Metode | Pemanggil terverifikasi |
|---|---|---|
| `MarkNoShow` | POST | `merchant-web/src/pages/Dining.tsx:161` |
| `SetMenuItemAvailability` | POST | `merchant-web/src/pages/Menu.tsx:138` |

Keduanya merah lebih dulu (401, bukan 405) → PASS setelah guard. Uji mutasi menghapus guard
`SetMenuItemAvailability` → merah lagi dengan asersi tepat → dipulihkan hijau. 8 paket `ok`,
`go vet` exit 0.

**Dua belas rute sengaja dibiarkan UNKNOWN** karena pemanggilnya tidak ditemukan di merchant-web,
admin-dashboard, maupun ketiga aplikasi Android: `operating-state/{id}/override`, `food-docs`,
`operating-hours/closures{,/{id}}`, `menu/upload`, `merchant/upload`, `menu-categories/{id}`,
`menu/{id}/inventory`, `menu/{id}/moderation`, `ads/performance`, `device-sessions/{id}/{sessionId}`,
`staff/accept`. Menegakkan metode di sana berarti menebak, dan tebakan bisa memutus klien yang tidak
terdeteksi pencarian saya.

**Batas yang tidak diklaim:** ini menutup 19 dari 33 rute langsung-wired yang terukur; 12 tetap terbuka
dengan alasan di atas, dan service Go lain belum diaudit dengan metode yang sama.

## Berkas

- `internal/handler/order_method_guard_test.go` (baru — penjaga perilaku)
- `internal/handler/merchant_order_handler.go` (`CancelOrder`, `GetOrderCounts`: guard metode)
