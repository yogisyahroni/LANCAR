# AUD-009 — hasil verifikasi butir yang belum diaudit

Status keseluruhan: **PARTIAL**. Sembilan butir diperiksa; yang tidak tuntas dinyatakan apa adanya,
bukan dibulatkan menjadi PASS.

| # | Butir | Status | Bukti |
|---|---|---|---|
| 1 | Authz/IDOR di seluruh endpoint, WebSocket, event handler (5 layanan) | NOT_VERIFIED | Enumerasi menyeluruh belum dilakukan. Yang sudah ada: aturan kepemilikan ride satu sumber (`domain.OwnershipOf`) dipakai handler cancel, no-show, dan rating — tetapi 5 layanan belum dipetakan endpoint per endpoint. |
| 2 | Snapshot tarif terkunci saat accept | PASS | Snapshot final ditulis saat penawaran dan settlement membaca snapshot itu, bukan tarif hari ini (`driver_offer_snapshots` → `buildRideSettlementLedgerEntries`). Perubahan konfigurasi tarif setelah accept tidak mengubah angka yang sudah dibekukan. |
| 3 | `TotalAmount float64` tidak dipakai untuk kalkulasi uang | PASS | `integration_gateway_client.go:79` hanya field pada DTO respons AWB. `CreateAWB` (baris 159–165) mengembalikan `AWBResponse` tanpa `TotalAmount`; tidak ada satu pun pembacaan `.TotalAmount` pada kode non-test di order-service. |
| 4 | Kill switch per vertikal dipasang di create/dispatch/pricing | PARTIAL | `IsKillSwitchActive` dipakai 5 kali: `reader.go` (definisi), `food_order_service.go:24`, `order_create.go:80`. Jalur **pricing** tidak memanggilnya secara langsung — belum ada bukti bahwa kill switch menahan harga, hanya bahwa ia menahan pembuatan order. |
| 5 | Rekonsiliasi wallet vs ledger | PASS (keberadaan) / NOT_VERIFIED (perilaku) | `backend/admin-service/src/controllers/walletReconciliation.controller.ts` ada. Perilaku pembandingan saldo vs jurnal tidak diuji di ronde ini. |
| 6 | Ingest lokasi: throttle/validasi frekuensi, tidak membanjiri DB, tidak bocor saat putus-sambung | NOT_VERIFIED | Belum diperiksa. Membutuhkan uji beban/koneksi, bukan pembacaan kode. |
| 7 | Timeout/circuit breaker pada HTTP client order-service | PARTIAL | 12 literal `http.Client{` di order-service; 9 menyetel `Timeout` di baris yang sama, **3 tidak**. Tidak ada circuit breaker di order-service. |
| 8 | Silent failure dan kebocoran error | PARTIAL | Sapuan `_ = <repo>.<Write>` di seluruh backend (non-test) menemukan **14 lokasi** di luar jalur uang yang sudah diperbaiki ronde lalu: 6× `UpdateWebhookAuditEvent` di `payment_service.go` (baris 312/318/340/355/380/429/499), `chargeback_handler.go:121` (insert `payment_reconciliation_exceptions`), `postgres_repository.go:446-447` (ads billing), `postgres_merchant_staff_repository.go:103`, `postgres_order_transition_boarding_pin.go:44`. 280 titik handler mengirim `err.Error()` ke klien; sampel yang dibuka memakai pesan sendiri, bukan teks SQL/driver, tetapi tidak semuanya diperiksa. |
| 9 | Secrets (gitleaks) | PARTIAL | Lihat bagian di bawah. |

## Butir 9 — gitleaks, dan kenapa angkanya harus dibaca hati-hati

Pemindaian seluruh pohon kerja (`--no-git`) melaporkan **203 temuan**. Angka itu menyesatkan:

| Kelompok | Temuan |
|---|---|
| `graphify-out/` (artefak, tidak ter-track) | 109 |
| `backend/` | 26 |
| `android-app-customer/` | 23 |
| `.tmp-ops/` (tidak ter-track, 0 berkas di git) | 10 |
| `android-app/` | 10 |
| `.env` (**tidak ter-track**) | 7 |
| `android-app-merchant/` | 7 |
| `certs/` (**tidak ter-track**) | 6 |
| sisanya (dashboard, landing page) | 3 |

Setelah disaring dengan `git ls-files`, **hanya 19 temuan berada di berkas yang benar-benar
ter-commit**. `.env` dan `certs/` nol berkas ter-track — jadi kredensial lokal tidak ikut ke repo.

Sampel 19 temuan ter-track yang diperiksa, semuanya positif palsu dari aturan `generic-api-key`
terhadap **nama identifier**, bukan nilai rahasia:

- `PPH21_COURIER_RATE_NON_NPWP` — nama kunci konfigurasi pajak
- `marketing_ad_spend_30d_idr` — nama kunci metrik
- `on_demand_safety_v1` — nama template pelatihan
- `"access_token": "eyJhbGciOiJIUzI1..."` di `landing-page/src/app/docs/page.tsx` — contoh
  terpotong pada halaman dokumentasi publik, bukan token yang bisa dipakai

Sisa temuan belum ditriase satu per satu. Karena itu statusnya PARTIAL, bukan PASS.

## Kesimpulan

Tidak ada temuan kritis baru di ronde ini, tetapi tiga hal tetap terbuka dan tidak saya tutup
dengan klaim: 14 tulisan DB yang masih menelan error, 3 HTTP client tanpa timeout eksplisit, dan
19 temuan gitleaks yang baru disampel. Ketiganya pekerjaan lokal biasa, bukan penghalang eksternal.
