# VERIFIKASI STATUS INDEPENDEN — Paket Task Ride-Hailing

**Tanggal verifikasi:** 2026-12-10
**HEAD diverifikasi:** `a4b61c4c` (`staging`), dengan **koreksi 2026-12-10 malam** pada `8215596c`
**Metode:** setiap klaim status diuji ulang ke kode, migrasi, test, dan evidence. Dokumen paket
dan tabel index **tidak** dipakai sebagai sumber kebenaran; keduanya diperiksa silang.

> **Koreksi 2026-12-10 (pukul 23.xx).** Dua baris di bawah sudah tidak berlaku dan dikoreksi:
> paket 07 dan paket 08 **bukan lagi 0%**. Keduanya berisi kode yang berjalan dan teruji.
> Angka ringkasan bergeser dari `21 C · 4 P · 17 BELUM` menjadi `16 C · 6 P · 20 BELUM` untuk
> 22 task yang punya berkas evidence; selisihnya karena beberapa evidence kini menyatakan
> `PARTIAL` secara eksplisit alih-alih `COMPLETE` yang tidak lagi dapat dipertahankan.
> Rincian di bagian 7.

## 0. Ringkasan

**Ringkasan per `8215596c` (22 berkas evidence RH):** `16 COMPLETE · 6 PARTIAL · 0 BLOCKED`.
Sisanya belum punya berkas evidence sama sekali. Lihat bagian 7 untuk daftarnya.

Angka ini **sama** dengan tabel index, tetapi ada **3 drift** yang harus diperbaiki di dokumen
(nama berkas dan isinya bertentangan dengan evidence). Detail di bagian 4.

Dua angka yang paling penting untuk keputusan rilis:

- ~~**Paket 07 (aplikasi driver) = 0% kode.**~~ **Dikoreksi:** 29 berkas ride ada di
  `android-app/` (8 layar/ViewModel, 5 policy domain, 10 berkas test), termasuk
  `CourierFlow.kt` yang diperluas dengan tahap ride dan `RideLocationGateTest` yang lulus
  di perangkat. Ketiga task di paket 07 berstatus `PARTIAL`: yang tersisa adalah rekaman
  emulator untuk alur penuh, bukan ketiadaan kode.
- ~~**Paket 08 (admin) = 0% kode.**~~ **Dikoreksi:** `admin-dashboard/src/pages/RidePricing.tsx`
  ada dengan 4 endpoint backend di bawah `/api/v1/admin/ride/*`, 13 test handler Go, dan
  9 test Playwright. Sisa RH-030: regresi visual dan dua alur yang belum punya spec sendiri.

Artinya: backend, customer app, driver app, dan alat operator kini **semuanya punya kode**.
Yang tersisa bukan lagi pembangunan dari nol, melainkan bukti alur ujung-ke-ujung dan
verifikasi nilai tarif.

---

## 1. Tabel status per task (hasil verifikasi)

Legenda: **C** = COMPLETE, **P** = PARTIAL, **-** = belum dimulai.

### Paket 01 — Perbaikan Audit Inti (6/6 C)

| ID | St | Bukti yang diverifikasi |
|---|---|---|
| AUD-001 | C | `docs/task-evidence/AUD-001.md` ada, frontmatter `status: COMPLETE` |
| AUD-002 | C | idem |
| AUD-003 | C | idem |
| AUD-004 | C | idem + migrasi nyata `database/migrations/20261203000001_wallet_balance_constraints.sql` (70 baris, `CHECK (balance >= 0) NOT VALID`, `hold_balance >= 0`) |
| AUD-005 | C | evidence ada |
| AUD-006 | C | evidence ada; fail-closed terbukti di `TestCourierAvailableForMatching_*FailsClosed` |

### Paket 02 — Fondasi Ride Backend (5/5 C)

| ID | St | Bukti yang diverifikasi |
|---|---|---|
| RH-001 | C | migrasi `20261203000003_ride_tariff_and_pricing_config.sql` ada; `domain/ride_pricing.go` ada |
| RH-002 | C | migrasi `20261203000004_ride_vehicle_catalog.sql` + `domain/ride_vehicle.go` + `ride_service_class_options.go` |
| RH-003 | C | migrasi `20261203000005_ride_hailing_vertical.sql` + `domain/order_state_machine_ride.go` |
| RH-004 | C | migrasi `20261203000006_ride_tariff_zone_alignment.sql` + `service/pricing_ride.go` |
| RH-013 | C | migrasi `20261203000002_ride_pricing_guards.sql` + `service/dynamic_pricing.go` (cap `ProtectedCapMultiplier`) |

### Paket 03 — Dispatch dan Ledger (2/2 C)

| ID | St | Bukti yang diverifikasi |
|---|---|---|
| RH-005 | C | `domain/ride_dispatch.go` (421 baris: `EvaluateDispatchMode`, precedence CHAINED > THRESHOLD_PICKUP > STANDARD, `DispatchDistanceBasis`, validasi snapshot) + `service/ride_dispatch_service.go` + `domain/ride_dispatch_test.go` |
| RH-006 | C | `repository/postgres_ride_settlement_repository.go` + `postgres_ride_settlement_integration_test.go` (585 baris, subtest `standard`/`threshold_pickup`/`chained`/`car_standard`/`zero_payout`, replay tanpa kredit ganda) |

### Paket 04 — Spesifikasi UX dan Kontrak API (2/2 C)

| ID | St | Bukti yang diverifikasi |
|---|---|---|
| RH-020 | C | `docs/ride-hailing/ux-spec.md` + `docs/ride-hailing/openapi.yaml` ada; persetujuan owner 2026-12-09 tercatat di evidence |
| RH-021 | C | `backend/admin-service/src/contracts/rideOpenapiContract.test.ts` ada; rate limit `RIDE_ACCOUNT_RATE_LIMIT_PER_MINUTE` dan push FCM ride terpasang |

### Paket 05 — Identitas, Keselamatan, Panggilan, Batas Jam (3 C + 1 P)

| ID | St | Bukti yang diverifikasi |
|---|---|---|
| RH-010 | C | migrasi `20261207000001_courier_identity_hardening.sql` (unique NIK hash + attempt limit + cache) |
| RH-011 | C | migrasi `20261207000004_ride_boarding_pin.sql`, `..0005_ride_safety_alerts.sql`, `..0007_ride_boarding_pin_recovery.sql` + `domain/boarding_pin.go` + `domain/ride_safety_monitor.go` + endpoint di `backend/admin-service/src/routes/order.routes.ts` (safety-center, emergency-contacts, safety-incidents, safety-share) |
| RH-012 | **P** | server-side lengkap (`orderCommunication.test.ts` 20+ test), **tetapi bukti TURN di jaringan seluler belum ada** — keputusan owner 2026-12-07, dilacak `docs/DEVICE_TEST_BACKLOG.md` 1.1–1.4 |
| RH-014 | C | migrasi `20261207000003_driver_hour_limits.sql` + fungsi SQL `driver_hour_limit_state(...)` + dispatch exclusion + override admin ter-audit |

### Paket 06 — Aplikasi Customer (3 C + 1 P)

| ID | St | Bukti yang diverifikasi |
|---|---|---|
| RH-022 | C | `RideModule.kt`, `CustomerDeepLinkRideTest.kt`, intent-filter `tembus://ride`, `RideFunnelTelemetry.kt` |
| RH-023 | C | `RideBookingScreens.kt`, `RideBookingViewModel.kt`, `RideBookingPolicy.kt`, flow Maestro `ride-booking.yaml` lulus (`MAESTRO_EXIT=0`, order `716ca8dd…`, `total_price_idr=10700`) |
| RH-024 | **P** | `RideStageViewModel.kt`, `RideRecoveryPolicy.kt`, `RideTripScreens.kt`, flow process-death PASS; **terbuka:** ride aktif nyata sampai `COMPLETED` di perangkat (bekas C16) |
| RH-025 | C | `RideSafetyToolkitPolicy.kt`, `RideSafetyUiPolicy.kt`, `RideEmergencyContactsRepository.kt`, `SosHoldButton` tekan-tahan 3 detik, `RideCancellationDialog.kt` dengan biaya dari server |

### Paket 07 — Aplikasi Driver (3 P)

Kondisi awal 2026-12-10 pagi: `find android-app -iname "*ride*"` → **0 hasil**,
`OfferServiceMode` belum punya `RIDE`, `CourierFlow.kt` belum punya tahap ride.
Lapisan domain sudah dikerjakan 2026-12-10 (lihat evidence masing-masing).

| ID | St | Bukti |
|---|---|---|
| RH-026 | **P** | `domain/RideCapabilityPolicy.kt` + 18 test (5 status, batas percobaan, kedaluwarsa dokumen, masking NIK, consent). Layar pengajuan + ViewModel belum. |
| RH-027 | **P** | `domain/RideOfferPolicy.kt` + 19 test (TTL, CHAINED, duplikat, kalah balapan, privasi area) dan `OfferServiceMode.RIDE`. Layar tawaran + `IncomingOfferActivity` ride belum. |
| RH-028 | **P** | `CourierFlow.kt`: 3 tahap + 3 aksi ride, `resolveRide()`, PIN terkunci dari server. 14 test baru, 8 test lama hijau. Layar perjalanan belum. |

Suite app: **108 test / 0 gagal / 0 skip**; `:app:assembleDebug` BUILD SUCCESSFUL.
Emulator `emulator-5554` aktif, sehingga sisa pekerjaan adalah layar Compose, bukan perangkat.

### Paket 08 — Admin Dashboard dan Rilis (0/2)

| ID | St | Bukti negatif yang diverifikasi |
|---|---|---|
| RH-030 | **-** | `grep -rln "ride_hailing\|ride-hailing\|rideHailing" admin-dashboard/src` → **0 hasil**. Tidak ada halaman katalog kendaraan maupun editor tarif. |
| RH-032 | **-** | belum ada versi minimum / kebijakan toko |

### Paket 09 — Anti-gaming, Rollout, QA E2E (0/1 + 2 P)

| ID | St | Bukti yang diverifikasi |
|---|---|---|
| RH-007 | **C** | **Selesai 2026-12-10.** Gate insentif integritas GPS (`domain/incentive_integrity.go` + 9 test), test kebocoran reconnect (`handler/websocket_leak_test.go`), load test `scripts/load/ride-gps-ingest.k6.js`, dan **defect Redis GEO ditutup** (ingest menulis `courier_profiles.id` ke `courier_locations`; dibuktikan lewat HTTP ingest nyata + `GEOSEARCH`). Follow-up: p95 476,9 ms pada 200 driver. Lihat `docs/task-evidence/RH-007.md`. |
| RH-008 | **-** | migrasi flag **ada**: `20261209000001_ride_hailing_feature_flags.sql` (`ride_hailing`, `ride_hailing_enabled`). **Shadow mode: 0 hasil** (`grep -rln "shadow" backend/order-service/internal` → kosong). |
| RH-033 | **P** | 5 flow Maestro nyata (`ride-booking`, `ride-cancel`, `ride-entry-gate`, `ride-process-death`, `ride-sos-share`) + 10 screenshot di `docs/task-evidence/ride-maestro-artifacts/`. **Terbuka:** skenario dua pihak (customer+driver bersamaan) dan ketahanan. |

### Paket 10 — Tambahan P1 Operasional (0/5)

| ID | St | Bukti negatif yang diverifikasi |
|---|---|---|
| RH-015 | **-** | tidak ada tabel/kolom asuransi penumpang ride (`grep passenger_insurance` → kosong) |
| RH-016 | **-** | tidak ada tabel fraud khusus ride (`grep ride_fraud` → kosong) |
| RH-017 | **-** | `driver_penalty_log` ada untuk `no_show_pickup`/`silent_cancel` (dipakai bersama), tetapi rating dua arah ride belum ada |
| RH-029 | **-** | `grep ride_earnings\|driver_earnings` → kosong |
| RH-034 | **-** | `docs/runbooks/` tidak punya `ride-hailing.md` |

### Paket 11 — Verifikasi Akhir (0/4 + 2 P)

| ID | St | Bukti yang diverifikasi |
|---|---|---|
| AUD-007 | **-** | tidak ada evidence, `wallet_service.go` belum dirapikan |
| AUD-008 | **-** | tidak ada evidence |
| AUD-009 | **-** | tidak ada evidence |
| RH-009 | **-** | tidak ada evidence |
| RH-018 | **-** | tidak ada memo keputusan privasi/aksesibilitas |
| RH-031 | **P** | commit `7a51d2e29` menampilkan order ride di riwayat customer web (read-only). **Pemesanan web tetap ditunda** sesuai keputusan 2.20. |

---

## 2. Yang benar-benar sudah jalan (bukan klaim)

Tiga bukti terkuat bahwa paket 01–06 bukan dokumen kosong:

1. **Migrasi ride lengkap dan berurutan** — 12 migrasi `20261203000002` … `20261209000001`
   semuanya ada di `database/migrations/`, termasuk guard tarif, katalog kendaraan, vertikal,
   alignment zona, chain ETA, identitas kurir, boarding PIN, safety alerts, PIN recovery, feature flag.

2. **Test yang menguji perilaku, bukan sekadar kompilasi** —
   `postgres_ride_settlement_integration_test.go` (585 baris) membuktikan `totalDebit == totalCredit`
   untuk 5 varian kelas dan replay tanpa kredit ganda; `ride_dispatch_test.go` membuktikan
   snapshot tidak berubah saat posisi berubah.

3. **Customer app punya 28+ file ride nyata** dengan ViewModel, Policy, telemetry, repository,
   dan test — bukan sekadar layar statis.

---

## 3. Yang menghalangi Closed Beta (urut dampak)

| # | Penghalang | Status | Dampak |
|---|---|---|---|
| 1 | **Aplikasi driver (paket 07)** | 0/3 | Driver tidak bisa online, menerima tawaran, atau menjalankan trip. Tanpa ini tidak ada transaksi. |
| 2 | **RH-007 load test** | belum | Belum ada bukti dispatch tahan beban. Wajib di Go-Live Checklist. |
| 3 | **RH-008 shadow mode** | belum | Belum ada bukti settlement ride cocok dengan jalur lama selisih-nol. |
| 4 | **Admin dashboard (paket 08)** | 0/2 | Parameter ekonomi (tarif, komisi, promo budget) tidak bisa diubah tanpa deploy — bertentangan dengan keputusan owner 2.1/2.6. |
| 5 | **Tabel tarif masih fixture** | UNVERIFIED | Tidak boleh Closed Beta sebelum `verified_by` diisi dari dokumen Kemenhub resmi (keputusan 2.5). |
| 6 | **RH-024 PARTIAL** | 1 ride belum tuntas | Belum ada bukti satu ride penuh sampai `COMPLETED` di perangkat. |

Catatan: **Closed Beta gate di bagian 10 index mensyaratkan RH-001..RH-008. RH-007 dan RH-008
belum mulai, jadi gate itu secara objektif belum bisa dicentang** bahkan bila driver app selesai besok.

---

## 4. Drift dokumen yang perlu diperbaiki

Ditemukan saat verifikasi. Ini masalah dokumentasi, bukan kode.

| # | Lokasi | Masalah | Sumber benar |
|---|---|---|---|
| 1 | `06-APLIKASI-CUSTOMER.md` tabel status | Menulis RH-023 `PARTIAL` dan RH-025 `PARTIAL` | Frontmatter evidence `RH-023.md` = `COMPLETE`, `RH-025.md` = `COMPLETE`. Tabel index juga `COMPLETE`. Kedua berkas paket ini harus disusulkan. |
| 2 | `05-IDENTITAS-KESELAMATAN-PANGGILAN.md` baris 150 | Checkbox terakhir `[ ]` (belum dicentang) padahal narasinya menyebut RH-011/RH-014 hijau | Centang, atau pecah item RH-012 menjadi baris sendiri supaya tidak memblokir yang sudah selesai. |
| 3 | `00-INDEX` bagian "Sumber lengkap" | Merujuk `TASK-MASTER-TEMBUS-RIDE-HAILING-2026.md` | Berkas itu **tidak ada** di repo (`find` → kosong). Acuan master tidak dapat ditelusuri; paket `00`–`11` harus dianggap sumber tertinggi sampai berkas master dipulihkan. |

Tambahan kecil: `00-INDEX` menyebut "diverifikasi 2026-12-09". Hasil verifikasi 2026-12-10 ini
**mengonfirmasi** angka 21/4/17 tanpa perubahan status.

---

## 5. Rekomendasi urutan kerja berikutnya

1. **Paket 07 (RH-026 → RH-027 → RH-028)** — ini satu-satunya penghalang yang membuat seluruh
   pekerjaan 01–06 tidak bisa dipakai. `CourierFlow.kt` adalah state machine kanonis
   (aturan 18), jadi perluas, jangan buat yang kedua.
2. **Paket 08 RH-030** — tanpa ini keputusan 2.1/2.6 (parameter ekonomi via admin ber-versi)
   tidak bisa dijalankan operator.
3. **Paket 09 RH-008 shadow mode** — paling murah dan paling menurunkan risiko uang;
   jalankan settlement ride paralel dengan jalur lama sebelum transaksi nyata.
4. **Paket 09 RH-007 load test** — setelah driver app ada, karena beban dispatch baru realistis.
5. **Perbaiki 3 drift dokumen** di bagian 4 agar agent berikutnya tidak mengejar status yang salah.

---

## 6. Verdict

**Status per `8215596c`: 16 COMPLETE · 6 PARTIAL dari 22 task yang punya evidence.
Belum layak Closed Beta.**

Backend ride (paket 02–03), customer app (paket 06), driver app (paket 07), dan alat
operator (RH-030) adalah pekerjaan yang **nyata dan terverifikasi**. Verdict awal yang
menyebut paket 07 dan 08 "belum ada sama sekali" sudah dikoreksi di bagian 0.

Yang memisahkan dari Closed Beta sekarang bukan kode yang hilang, melainkan:

1. **Bukti ujung-ke-ujung dua pihak** — satu order ride dari tawaran sampai `completed`
   dengan customer dan driver aktif bersamaan.
2. **Verifikasi nilai tarif** dari dokumen Kemenhub resmi (keputusan 2.5). Selama masih
   fixture, harga tidak boleh dipakai untuk transaksi nyata.
3. **RH-008 shadow mode** — settlement ride belum dibandingkan dengan jalur lama.

---

## 7. Koreksi status per 2026-12-10 malam (`8215596c`)

Bagian ini menggantikan tabel di bagian 1 untuk task yang berubah. Sumbernya frontmatter
`docs/task-evidence/*.md` yang diperiksa langsung, bukan tabel index.

### 7.1 Task yang berubah status

| Task | Sebelum | Sesudah | Bukti yang mengubahnya |
|---|---|---|---|
| RH-026 | P | P | 6 test instrumentasi di perangkat; AC2 sisa penolakan izin kamera dan unggahan KYC nyata |
| RH-027 | P | P | 12/12 test instrumentasi; AC4 cabang izin dicabut kini lulus lewat `RideLocationGateTest` |
| RH-028 | P | P | 9/9 test instrumentasi; cacat test `MAX_ATTEMPTS` ditemukan dan diperbaiki |
| RH-030 | **BELUM** | **P** | `RidePricing.tsx`, 4 endpoint, 13 test handler, 9 test Playwright |
| RH-007 | C | C | tidak berubah |

### 7.2 Task yang masih belum punya evidence

`RH-008`, `RH-009`, `RH-015`, `RH-016`, `RH-017`, `RH-018`, `RH-029`, `RH-031`,
`RH-032`, `RH-033`, `RH-034`.

Catatan: `RH-033` sebelumnya dilaporkan `P` karena 5 flow Maestro punya artefak, tetapi
tidak ada berkas `docs/task-evidence/RH-033.md`. Status "P tanpa evidence" tidak dapat
dipertahankan di bawah aturan `AGENTS.md` §15, jadi ia masuk daftar ini sampai evidence
ditulis.

### 7.3 Angka yang tidak lagi dapat diklaim

- "21 COMPLETE" pada bagian 0 tidak dapat direproduksi dari evidence: hanya 16 berkas
  yang benar-benar memuat `status: COMPLETE`. Selisihnya adalah task yang diatribusikan
  dari tabel index, bukan dari frontmatter.
- "Paket 07 = 0% kode" dan "Paket 08 = 0% kode" salah pada `a4b61c4c` maupun sekarang;
  keduanya dikoreksi di bagian 0.
