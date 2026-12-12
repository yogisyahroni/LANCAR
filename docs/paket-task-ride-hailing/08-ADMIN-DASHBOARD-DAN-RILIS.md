# PAKET 08: Admin Dashboard dan Rilis (Fase J)

**Bagian dari:** TASK MASTER Tembus Ride-Hailing dan Perbaikan Audit LANCAR (`TASK-MASTER-TEMBUS-RIDE-HAILING-2026.md`)
**Repo:** `yogisyahroni/LANCAR` (branch dasar: `staging`)
**Task dalam paket ini:** RH-030, RH-032

## Cara memakai paket ini

1. Baca `00-INDEX-ATURAN-DAN-KEPUTUSAN.md` dan `AGENTS.md` lebih dulu. Nomor bagian di paket ini (2.x, 3.x, 8.x, 9) merujuk ke berkas indeks tersebut.
2. Cek prasyarat di bawah. Jika belum terpenuhi, jangan mulai. Laporkan sebagai `BLOCKED` sesuai kontrak `AGENTS.md`, lalu kerjakan hal lain yang tidak terblokir.
3. Kerjakan **satu TASK-ID dalam satu waktu**: READ, INSPECT, PLAN, IMPLEMENT, VERIFY, EVIDENCE. Satu task, satu branch, satu PR.
4. Tulis evidence di `docs/task-evidence/<ID>.md` dengan frontmatter yang sama seperti `OPS-2026-004`.

## Prasyarat

RH-030: RH-001 dan RH-002 (paket 02) untuk tarif dan katalog, serta antrean review dari RH-010 dan RH-011 (paket 05). RH-032: dikerjakan paralel dengan paket 06 dan 07, dan selesai sebelum rilis apa pun.

**Blocker untuk:** Closed Beta.

## Keputusan terkait (dari bagian 2 indeks)

Bila kolom "Keputusan" kosong, pakai default dan tandai `UNVERIFIED` di evidence.

| # | Pertanyaan | Default sementara | Keputusan |
|---|---|---|---|
| 2.1 | Batas komisi platform untuk motor | `commission_rate_motor <= 8%` (validasi keras di config) | |
| 2.5 | Nilai tabel tarif resmi (lihat 3.3) | Nilai fixture bertanda `UNVERIFIED`, wajib diganti dari dokumen resmi Kemenhub terbaru sebelum Closed Beta | |
| 2.21 | Versi aplikasi minimum dan persentase rilis bertahap | Versi minimum diset setelah RH-032. Rilis bertahap mulai dari jalur internal testing, lalu persentase kecil | |

## Konteks aplikasi

Dokumen sebelumnya hampir seluruhnya backend. Bagian ini menutup sisi aplikasi dan operasional. Semua path di bawah diperiksa pada commit `8f0371c`.

**Peta aplikasi di repo:**

| Aplikasi | Folder | Paket | Catatan |
|---|---|---|---|
| Customer Android | `android-app-customer/` | `com.tembus.customer` | minSdk 26, targetSdk 36. Alur layanan per jenis (booking, service, tracking). Flow Maestro baru mencakup login/register/onboarding saja |
| Driver Android | `android-app/` | `com.tembus.courier` | minSdk 26, targetSdk 36. `domain/CourierFlow.kt` adalah state machine kanonis, dengan test `CourierFlowResolverTest.kt` |
| Admin dashboard | `admin-dashboard/` | React + Playwright | Sudah ada halaman tarif, zona, flag, kill switch, verifikasi kurir, safety, fraud |
| Customer web | `frontend/` | Next.js | Di luar lingkup MVP (RH-031) |
| Merchant (app dan web) | `android-app-merchant/`, `merchant-web/` | | Tidak terkait ride-hailing |
| iOS | tidak ada di repo | | Di luar lingkup (2.20) |

---

## TASK

### RH-030: Admin dashboard untuk konfigurasi dan operasi ride-hailing (P0)

- **Lokasi acuan (`admin-dashboard/src/pages/`):** `TariffEngine`, `PricingConfig`, `Zones`, `FeatureFlags`, `KillSwitches`, `DeliveryServices`, `CourierApplications`, `CourierCapabilityApplications`, `CourierFaceVerifications`, `CourierSafetyEvents`, `GPSFraudReview`, `RiskReview`, `Orders`, `OrderExceptions`, `DriverWalletHold`, `EconomicsControlPlane`, `CostIntelligence`, `Cases`, `Disputes`, `AppVersionPolicy`, `MobileReleasePolicies`, `AuditLogs`. Pengujian: Playwright dan regresi visual di `admin-dashboard/e2e`.
- **Lingkup (perluas halaman yang ada, jangan buat paralel):**
  1. **Tarif dan komisi:** kelola `tariff_bands` (dengan `source_ref`, `verified_by`), komisi per tipe kendaraan dengan validasi motor `<= 8%`, kebijakan surge ber-clamp (RH-013).
  2. **Zona:** geofence beta di `Zones`.
  3. **Flag:** flag per kelas dan per mode di `FeatureFlags`, kill switch di `KillSwitches`.
  4. **Katalog kendaraan:** halaman baru untuk katalog dan aturan kelas (RH-002) dengan override manual dan audit.
  5. **Verifikasi driver:** antrean review untuk KTP, wajah, SIM, STNK, dan kendaraan (RH-010), termasuk antrean setelah percobaan ke-3.
  6. **Keselamatan:** konsol insiden SOS penumpang dengan SLA dan status penanganan (perluas `CourierSafetyEvents`).
  7. **Fraud:** antrean ride (trip fiktif, kolusi, insentif yang ditahan) di `GPSFraudReview` dan `RiskReview`.
  8. **Order:** tampilan order ride beserta kedua snapshot (tarif customer dan tawaran driver) di `Orders` dan `OrderExceptions`.
  9. **Ekonomi:** pemakaian anggaran promo, insentif per order, dan margin di `EconomicsControlPlane` atau `CostIntelligence`.
  10. **CS:** kasus barang tertinggal dan sengketa di `Cases` dan `Disputes`.
  11. **Rilis:** versi minimum aplikasi di `AppVersionPolicy` dan `MobileReleasePolicies`.
  12. **Hak akses:** izin baru mengikuti konstanta permission yang ada, dan setiap perubahan konfigurasi tercatat di `AuditLogs`.
- **Acceptance criteria:**
  - [x] Test Playwright untuk tiap alur utama. Rentang tarif dan komisi ditutup oleh `admin-dashboard/e2e/ride-pricing.spec.ts` (9 test, termasuk batas komisi motor 800 bps). Alur setujui/tolak pengajuan driver ditutup `e2e/courier-approval.spec.ts` (6 test: Approve disabled saat requirement belum lengkap, payload `status: Active`, penolakan membawa `reason`). Penanganan SOS ditutup `e2e/courier-safety-events.spec.ts` (8 test: acknowledged/resolved dengan `X-Idempotency-Key`, aksi mengikuti `supported_actions`, filter queue). Total 28 test lulus di chromium dalam satu run.
  - [x] Test: pengguna tanpa izin tidak bisa membuka halaman atau memanggil API-nya. Empat peran diuji (`super_admin`, `finance_admin`, `cs_agent`, `merchant_admin`); `merchant_admin` ditolak dan dialihkan ke `/dashboard`. `GET /api/v1/admin/ride/pricing` tanpa token membalas 401.
  - [x] Regresi visual halaman yang disentuh diperbarui dengan alasan. `visual-regression.spec.ts` kini juga memotret `/ride-pricing` light dan dark dengan fixture payload harga nyata; baseline `admin-ride-pricing-{light,dark}-chromium-win32.png` direkam lalu diverifikasi ulang tanpa `--update-snapshots`. Catatan: baseline terikat platform win32, jadi runner Linux memerlukan baseline sendiri.
  - [x] Semua perubahan konfigurasi menulis `AuditLogs` (siapa, kapan, sebelum, sesudah). `ride_pricing_config_audit` bersifat append-only (trigger menolak UPDATE/DELETE), setiap tulis mewajibkan alasan (`ERR_RIDE_CHANGE_REASON_REQUIRED`), dan 13 test handler membuktikannya.

  **Status: COMPLETE** — Evidence: `docs/task-evidence/RH-030.md`. Nilai tarif resmi tetap `UNVERIFIED` (keputusan 2.5 milik pemilik) dan bukan bagian dari AC ini.

  Catatan implementasi: konsol ada di `admin-dashboard/src/pages/RidePricing.tsx` (route `/ride-pricing`), dengan API `/api/v1/admin/ride/pricing`, `/tariff-bands`, dan `/promo-budget`. Otorisasi ditambahkan di dua lapis setelah ditemukan bahwa seluruh `/api/v1/admin/ride/*` sebelumnya hanya memeriksa autentikasi, bukan peran.

### RH-032: Kompatibilitas versi, rilis, dan kebijakan toko aplikasi (P0)

- **Lokasi acuan:** `util/UpdateManager.kt` (customer), halaman `AppVersionPolicy` dan `MobileReleasePolicies`, `PANDUAN_DEPLOYMENT_ANDROID.md`, tag rilis berpola `vX.Y.Z-customer` dan `vX.Y.Z-courier`, `AndroidManifest.xml` kedua aplikasi.
- **Lingkup:**
  1. **Kompatibilitas aplikasi lama:** klien di bawah versi minimum tidak boleh menerima data ride yang bisa membuatnya crash (lihat RH-021 dan RH-022). Paksa pembaruan lewat kebijakan versi bila perlu.
  2. **Deklarasi toko (kerjakan sebagai tugas pemilik sesuai `AGENTS.md` bagian 22):** lokasi latar belakang, tipe foreground service lokasi, justifikasi full-screen intent untuk tawaran, formulir keamanan data (lokasi, dokumen identitas, data wajah/biometrik, panggilan suara), dan pembaruan kebijakan privasi.
  3. **Izin manifest:** kamera, mikrofon, notifikasi, lokasi latar belakang, dan foreground service, masing-masing dengan alasan yang tertulis di UI sebelum meminta izin.
  4. **Rilis bertahap:** jalur internal testing, lalu persentase kecil, dengan kriteria lanjut atau berhenti dan rencana rollback lewat kill switch.
  5. Catatan rilis dan penomoran versi mengikuti pola tag yang ada.
- **Acceptance criteria:**
  - [x] Test: klien versi lama menerima respons yang aman saat ada order ride di akun yang sama. 12 test di `internal/domain/ride_client_gate_test.go` lulus. Sebelum perbaikan, `backend/order-service` tidak membaca satu pun header versi klien, sehingga `GET /api/v1/orders` mengirim order ride ke semua build. Sekarang daftar menyaring baris ride dan detail membalas 404.
  - [~] Daftar deklarasi toko tercatat di evidence sebagai `owner_action_required` dengan langkah rinci. **Sebagian:** tujuh butir beserta alasan teknisnya sudah tercatat di `docs/task-evidence/RH-032.md` §1.1. Pengisian formulir Play Console tetap milik pemilik akun.
  - [ ] Rencana rilis bertahap dan rollback terdokumentasi dan sudah dilatih (simulasi kill switch). Belum dijalankan; menuntut lingkungan staging yang mewakili produksi.

  **Status: PARTIAL** — Evidence: `docs/task-evidence/RH-032.md`.

  Catatan implementasi: gate bersifat gagal-tertutup dan **iners** sampai operator menyetel `MOBILE_CUSTOMER_MIN_VERSION_CODE` (keputusan 2.21). Angka minimum belum ditetapkan pemilik. Endpoint polling dan chat per order belum digerbangi; celah ini dicatat di evidence §6.3.

---

## Rujukan ke paket lain

Task berikut disebut di paket ini tetapi ada di paket lain:

- Paket 02: RH-002, RH-013
- Paket 04: RH-021
- Paket 05: RH-010
- Paket 06: RH-022

---

## Definition of Done paket

- [ ] Seluruh task (RH-030, RH-032) berstatus `COMPLETE` dengan evidence, atau `PARTIAL`/`BLOCKED` dengan alasan dan langkah lanjutan yang spesifik.
- [ ] Semua acceptance criteria tiap task punya bukti test (bukan klaim).
- [ ] `make test` dan `make lint` hijau, serta `graphify update .` dijalankan setelah perubahan kode.
- [ ] Test regresi vertikal lain (paket, makanan, tambal ban, towing, agregator) lolos.
- [ ] Nilai yang masih `UNVERIFIED` dan pertanyaan terbuka dicatat di evidence.
- [ ] Laporan paket memakai format bagian 9 indeks (tabel status, daftar `UNVERIFIED`, pertanyaan terbuka).
