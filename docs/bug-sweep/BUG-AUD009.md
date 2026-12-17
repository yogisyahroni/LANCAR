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
| 7 | Timeout/circuit breaker pada HTTP client order-service | PARTIAL (dikoreksi dua kali 2026-12-16) | **Koreksi klaim lama, dan koreksi koreksi saya sendiri.** Versi pertama butir ini menyebut "3 dari 12 `http.Client` tanpa Timeout, tidak ada circuit breaker". Keduanya salah, karena metode saya: saya mencocokkan `Timeout` pada baris yang sama dengan literal `http.Client{`, padahal ketiga klien itu multi-baris. Diperiksa dengan konteks enam baris: **12 dari 12 menyetel `Timeout`** (`maps_repository.go:36` memakai variabel `timeout`, `http_provider.go:40` default 15 detik). Circuit breaker **ada**: `internal/pkg/resilience/circuitbreaker.go`, dipakai `midtrans_gateway.go:106` dan `:196` dengan pola breaker→retry. Koreksi kedua: saya lalu menulis "retry absen", dan itu juga salah — `resilience.WithRetry` (`retry.go:34`) memberi exponential backoff 3 percobaan (300 ms → 3 s) dan **dipakai** di `midtrans_gateway.go:107,:197` serta integration-gateway lewat `doHTTPWithRetry`. Yang **benar-benar** kurang: (a) ~~tidak ada **jitter**~~ — **[SELESAI, diperiksa 2026-12-18]** jitter sudah ada: `DefaultJitterFraction = 0.3`, `applyJitter` hanya memendekkan delay (plafon `MaxDelay` tetap batas atas), dan 5 test lulus termasuk `TestWithRetryAppliesDefaultJitterWhenUnset` serta `TestApplyJitterDiffersBetweenClients`. Klaim "tidak ada jitter" sudah basi. (b) dari ~10 klien HTTP keluar di order-service, hanya payment gateway yang memakai `WithRetry` — `integration_gateway_client.go`, `mlclient`, `maps_repository`, `notification/http_provider`, `inapp_passenger_notifier`, `sos_service`, `driver_penalty_service`, dan `merchant_settlement_disburse_service` memanggil `client.Do` langsung. Jadi PARTIAL karena **cakupan retry dan absennya jitter**, bukan karena timeout atau breaker. |
| 8 | Silent failure dan kebocoran error | PASS (diperbarui 2026-12-16) | **Koreksi status.** Ke-14 lokasi yang dulu terdaftar di sini sudah diperbaiki di commit `164efa7a` dan `f8d451f5` (lihat `BUG-SWALLOW-002.md`), dan sapuan ulang dengan `scripts/check-money-path-swallow.sh` kini **0 temuan di seluruh backend** — termasuk 4 lokasi tambahan yang ditemukan penjaga baru (`SuspendCourier`, `CleanupRateWindows`, `last_used_at`, dua compensating delete item menu). Penjaga itu sendiri dulu rusak: resep lamanya memakai `grep` yang tidak ada di PATH Windows, gagal, lalu `|| echo "✅ ..."` melaporkan bersih tanpa memindai satu berkas pun. Yang tetap tidak diklaim: 280 titik handler yang mengirim `err.Error()` ke klien baru disampel, bukan diperiksa semua. |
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

## Kesimpulan (ditulis ulang 2026-12-16)

Versi pertama kesimpulan ini mendaftar tiga hal yang, setelah dikerjakan, ternyata **tidak lagi benar**
dan dua di antaranya bahkan **tidak pernah** benar:

| Klaim lama | Keadaan sekarang |
|---|---|
| 14 tulisan DB masih menelan error | **0** di seluruh backend; penjaganya sendiri dulu rusak dan sudah diperbaiki (`BUG-SWALLOW-002.md`) |
| 3 HTTP client tanpa timeout eksplisit | **Salah sejak awal**: 12 dari 12 punya `Timeout`; kesalahan saya karena mencocokkan satu baris |
| 19 temuan gitleaks baru disampel | **19/19 ditriase**: semuanya positif palsu (§2.13 di `RH-009.md`) |

**Jitter sudah ditambahkan (2026-12-16).** Sebelumnya `RetryConfig` deterministik: backoff naik
300 ms → 3 s tanpa dispersi, sehingga percobaan ulang dari banyak klien bergerak serempak. Sekarang
`Jitter` (default 0.3) memendekkan delay secara acak ke 70–100% nilai backoff; hanya memendekkan,
tidak pernah melewati `MaxDelay`. Diterapkan di **kedua** paket resilience (order-service dan
`backend/pkg/resilience`), karena keduanya dipakai konsumen berbeda.

Bukti: `retry_jitter_test.go` di kedua paket — `TestApplyJitterSpreadsDelays` (delay penuh pada
random 0, batas bawah pada random 1), `TestApplyJitterDiffersBetweenClients` (dua klien → delay
berbeda, sifat yang memecah sinkronisasi), `TestApplyJitterNeverExceedsInput`,
`TestDefaultRetryConfigEnablesJitter`. Test-nya deterministik dengan sumber acak disuntikkan, bukan
mengukur waktu.

Yang **benar-benar** masih terbuka, dan sudah diverifikasi dengan kode:

1. **Cakupan retry sempit.** Dari klien HTTP keluar di order-service, hanya payment gateway yang
   memakai `WithRetry`; `integration_gateway_client`, `mlclient`, `maps_repository`,
   `notification/http_provider`, `inapp_passenger_notifier`, `sos_service`, `driver_penalty_service`
   dan `merchant_settlement_disburse_service` memanggil `client.Do` langsung.
2. **Authz baru terenumerasi untuk order-service** (0 dari 33 rute admin tanpa guard). payment,
   merchant, auth, dan admin-service belum dipetakan endpoint per endpoint.
3. **Gitleaks riwayat git** (`detect --git`) belum dijalankan penuh; yang ditriase adalah pohon kerja.

Catatan metode yang saya bawa dari ronde ini: dua klaim audit saya sendiri salah karena **cara
memeriksa**, bukan karena kode. Mencocokkan pola pada satu baris untuk konstruksi multi-baris, dan
menyimpulkan "tidak ada" dari pencarian yang berisik, keduanya menghasilkan temuan palsu. Angka
dalam dokumen ini sekarang menyebut bagaimana ia diperoleh.
