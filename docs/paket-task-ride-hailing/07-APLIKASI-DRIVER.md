# PAKET 07: Aplikasi Driver Android (Fase I)

**Bagian dari:** TASK MASTER Tembus Ride-Hailing dan Perbaikan Audit LANCAR (`TASK-MASTER-TEMBUS-RIDE-HAILING-2026.md`)
**Repo:** `yogisyahroni/LANCAR` (branch dasar: `staging`)
**Task dalam paket ini:** RH-026, RH-027, RH-028

## Cara memakai paket ini

1. Baca `00-INDEX-ATURAN-DAN-KEPUTUSAN.md` dan `AGENTS.md` lebih dulu. Nomor bagian di paket ini (2.x, 3.x, 8.x, 9) merujuk ke berkas indeks tersebut.
2. Cek prasyarat di bawah. Jika belum terpenuhi, jangan mulai. Laporkan sebagai `BLOCKED` sesuai kontrak `AGENTS.md`, lalu kerjakan hal lain yang tidak terblokir.
3. Kerjakan **satu TASK-ID dalam satu waktu**: READ, INSPECT, PLAN, IMPLEMENT, VERIFY, EVIDENCE. Satu task, satu branch, satu PR.
4. Tulis evidence di `docs/task-evidence/<ID>.md` dengan frontmatter yang sama seperti `OPS-2026-004`.

## Prasyarat

RH-020 disetujui dan RH-021 selesai (paket 04). RH-027 memerlukan snapshot tawaran (RH-005, paket 03). RH-026 memerlukan RH-010 dan RH-002. RH-028 memerlukan sisi server PIN dari RH-011 (paket 05).

**Blocker untuk:** Closed Beta.

## Keputusan terkait (dari bagian 2 indeks)

Bila kolom "Keputusan" kosong, pakai default dan tandai `UNVERIFIED` di evidence.

| # | Pertanyaan | Default sementara | Keputusan |
|---|---|---|---|
| 2.16 | Batas jam online/mengemudi dan jeda wajib | Konfigurasi dengan default konservatif bertanda `UNVERIFIED` (tidak ada angka regulasi yang diverifikasi) | |
| 2.19 | Sumber desain UX ride-hailing | Belum ada desain di repo. Agent menyusun spesifikasi alur dan state (RH-020) dan menunggu persetujuan pemilik sebelum membuat UI. Visual mengikuti `DESIGN.md` dan design system yang ada | Disetujui pemilik proyek 2026-12-09 dengan catatan parameter ekonomi wajib dinamis via admin dan kontrak mengikuti best practice standar industri global. RH-020 COMPLETE. |
| 2.20 | Cakupan platform | Android customer, Android driver, dan admin dashboard. Web customer hanya memastikan tidak rusak (RH-031). Tidak ada klien iOS di repo ini, jadi di luar lingkup | |
| 2.21 | Versi aplikasi minimum dan persentase rilis bertahap | Versi minimum diset setelah RH-032. Rilis bertahap mulai dari jalur internal testing, lalu persentase kecil | |
| 2.22 | Tujuan perjalanan ditampilkan ke driver sebelum accept | Tampilkan jarak dan area saja, alamat lengkap setelah accept. Putuskan sesuai praktik dan kebijakan privasi | |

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

### RH-026: Aplikasi driver, pendaftaran dan verifikasi untuk ride-hailing (P0)

- **Lokasi acuan (di `android-app/app/src/main/java/com/tembus/courier/`):** `ui/screens/auth/CourierRegistrationScreen.kt` dan `CourierRegistrationViewModel.kt`, layar pindai KTP (`KtpScannerScreen.kt`, cari lokasinya), `ui/screens/face/*` (`ActiveLivenessScreen`, `FaceVerificationScreen`), `OnDemandServiceActivationCard.kt`, `CapabilityAvailability.kt`, `CapabilityStatusPill.kt`.
- **Lingkup:**
  1. Pengajuan kapabilitas ride-hailing: pilih jenis kendaraan dari katalog (RH-002), foto kendaraan, foto STNK, foto SIM, pindai KTP, selfie hidup dan pencocokan wajah (RH-010).
  2. Layar status pengajuan dengan alasan penolakan yang jelas dan jalur kirim ulang. Batas percobaan dan antrean review manual tampil sebagai pesan, bukan error teknis.
  3. Verifikasi ulang berkala (selfie saat mulai shift atau sesuai kebijakan) memakai alur wajah yang ada.
  4. Persetujuan (consent) pemrosesan biometrik dan identitas ditampilkan dan dicatat sebelum pengambilan data (klausul dari RH-010).
  5. Dokumen yang kedaluwarsa (SIM, STNK) memicu peringatan dan penonaktifan kapabilitas.
- **Acceptance criteria:**
  - [x] Test untuk tiap status pengajuan (menunggu, ditolak, perlu perbaikan, disetujui, kedaluwarsa) — **lapisan aturan**. 18 test di `RideCapabilityPolicyTest`; ViewModel Compose belum ada sehingga ia hanya meneruskan state.
  - [ ] Bukti di emulator untuk alur pendaftaran lengkap, termasuk penolakan izin kamera.
  - [x] Tidak ada NIK mentah di UI maupun log klien (hanya bentuk termask) — `maskNik` dan `redactNikForLog` satu implementasi, 4 test.

**Status: PARTIAL** — Evidence: `docs/task-evidence/RH-026.md`.

### RH-027: Aplikasi driver, online, tawaran, dan accept (P0)

- **Lokasi acuan:** `ui/screens/OnDemandOfferScreens.kt` (enum privat `OfferServiceMode` berisi `FOOD`, `PACKAGE`, `TAMBAL_BAN`, `TOWING`, `OTHER`), `OnDemandIncomingOfferSwipePanel.kt`, `IncomingOfferActivity.kt`, `CourierOfferPolicy.kt`, `OnDemandServiceToggleRow.kt`, `service/LocationTrackerService.kt`, `HasBackgroundLocationPermission.kt`, `service/TEMBUSFirebaseMessagingService.kt`.
- **Lingkup:**
  1. Tambah mode `RIDE` pada `OfferServiceMode` dan layar tawaran ride (jarak dan ETA jemput, jarak perjalanan, area tujuan sesuai 2.22, `driver_net_payout` dari snapshot tawaran, lencana mode `CHAINED` bila relevan, hitung mundur dari TTL server, geser untuk accept).
  2. Accept memakai `Idempotency-Key`. Hasil kalah balapan (`ErrOrderAlreadyAssigned`) ditampilkan sebagai pesan biasa, bukan error.
  3. Tawaran masuk lewat push prioritas tinggi dan `IncomingOfferActivity`. Tangani batasan full-screen intent pada Android terbaru.
  4. Toggle online dan kapabilitas ride, ditambah peringatan dan offline paksa dari aturan batas jam (RH-014), termasuk penjelasan alasannya.
  5. Pelacakan lokasi untuk ride: frekuensi lebih tinggi saat ada ride aktif, hemat baterai saat standby, alur izin lokasi latar belakang yang jelas, dan tipe foreground service yang sesuai.
- **Acceptance criteria:**
  - [x] Test unit untuk kebijakan tawaran (kedaluwarsa, mode CHAINED, tawaran ganda) — 19 test di `RideOfferPolicyTest`.
  - [ ] Bukti emulator: tawaran masuk saat aplikasi di latar belakang, accept, dan kalah balapan — **sebagian**: kartu tawaran (hitung mundur, CHAINED, kalah balapan, kedaluwarsa) lulus 7 test instrumentasi di Pixel_5_kurir; dispatch latar belakang belum terekam.
  - [x] Test: mode tawaran vertikal lain tidak berubah tampilannya — `CourierOfferPolicyTest` tetap 2/2 dan pemetaan mode diuji regresi.
  - [~] Bukti perilaku saat izin lokasi latar belakang dicabut dan saat GPS mati. **Sebagian:** cabang izin dicabut dibuktikan `RideLocationGateTest` (2/2 lulus di Pixel_5_kurir, `BUILD SUCCESSFUL in 46s`); cabang GPS perangkat dimatikan belum dijalankan.

**Status: PARTIAL** — Evidence: `docs/task-evidence/RH-027.md`.

Kartu tawaran ride sudah dibangun (`ui/screens/ride/RideOfferScreen.kt`) beserta host
dialog, pemetaan payload (`offer_expires_at`), dan cabang tunggal di `MainScreenEffects`.
Kalah balapan kini bertipe (`ServerStatusRejection`) dan tidak lagi memunculkan banner
error. Sisa: rekaman tawaran latar belakang pada dispatch nyata (AC2) dan perilaku izin
lokasi latar belakang / GPS mati (AC4).

### RH-028: Aplikasi driver, alur perjalanan (state machine) (P0)

- **Lokasi acuan:** `domain/CourierFlow.kt` (`CourierStage`, `CourierNextActionType`, `CourierFlowResolver.resolve`, `CourierProofTypes`), `app/src/test/java/com/tembus/courier/domain/CourierFlowResolverTest.kt`, pola alur layanan di `ui/screens/service/` (`TowingFlowViewModel`, `TowingFlowScreen`), `OpenCourierMapNavigation.kt`, `ActiveRoutePlanCard.kt`, `ui/screens/sos/*`, `ui/screens/call/*`, `ui/screens/chat/*`.
- **Catatan penting:** `CourierFlow.kt` adalah state machine kanonis (`AGENTS.md`). Alur food sudah dibedakan lewat pemeriksaan `isFoodDeliveryOrder`. Tiru pola itu dengan `isRideHailingOrder`, jangan membuat state machine kedua yang terpisah.
- **Lingkup:**
  1. Tahap ride: ditugaskan, menuju jemput, tiba di jemput, **PIN diperlukan**, dalam perjalanan, tiba di tujuan, selesai, serta varian batal. Tambahkan tahap reservasi berikutnya (chained) setelah order aktif selesai.
  2. Aksi berikutnya per tahap (navigasi, tandai tiba, input PIN, mulai, selesai) dengan transisi ke server hanya lewat endpoint ber-idempotensi.
  3. Layar input PIN: batas percobaan mengikuti server, pesan jelas saat salah atau terkunci. Dukungan OTP di klien (`PICKUP_OTP`) sudah ada, tetapi dukungan backend untuk PIN belum ditemukan, jadi implementasi server ada di RH-011.
  4. Ringkasan akhir perjalanan: tarif, komisi, insentif, dan `driver_net_payout` sama dengan jurnal settlement.
  5. SOS, panggilan, dan chat terpasang di semua tahap aktif.
- **Acceptance criteria:**
  - [x] Tabel test `CourierFlowResolverTest` diperluas: setiap tahap ride menghasilkan satu aksi berikutnya yang benar, tanpa mengubah hasil test alur paket, food, tambal ban, dan towing — 14 test baru, 8 test lama tetap hijau.
  - [ ] Bukti emulator untuk alur penuh dari terima sampai selesai. Rintangan sebelumnya (gerbang `market eligibility`) sudah diverifikasi terbuka: `courier_market_eligibility` mengembalikan `is_eligible=t, reason_codes={}` setelah `scripts/ops/ride-courier-harness.sql`. Yang belum: rekaman satu order nyata dengan dua pihak aktif.
  - [x] Test: PIN salah berulang menampilkan status terkunci, bukan loop tanpa akhir — `PICKUP_PIN_LOCKED` + `CONTACT_SUPPORT`, tanpa aksi PIN; backend kini membalas 423 `ERR_BOARDING_PIN_LOCKED` (sebelumnya 500), diuji di `parcel_handler_pin_test.go`.

**Status: PARTIAL** — Evidence: `docs/task-evidence/RH-028.md`.

Layar pengajuan kapabilitas sudah ada (`ui/screens/ride/RideApplicationScreen.kt`) dengan
lima status, batas percobaan, consent, dan NIK termask; 6 test instrumentasi di perangkat.
Sisa: alur kamera dan unggah dokumen.

Layar perjalanan ride sudah ada (`ui/screens/ride/`), terhubung ke rute `RIDE_FLOW`, dan
`OrderRepository` memperlakukan ride sebagai server-first karena PIN diverifikasi server
di dalam transaksi transisi.

Di emulator Pixel_5_kurir (Android 11): APK terpasang, login kurir UAT nyata berhasil,
dashboard tampil, dan **9 test instrumentasi Compose lulus** yang merender setiap tahap
layar termasuk keadaan PIN terkunci (kontrol PIN hilang, diganti "Hubungi Operasional").
Sisa satu untuk AC2: satu order ride yang berjalan dari tawaran diterima sampai
`completed` — tertahan gerbang `market eligibility` akun kurir uji, bukan oleh layar.

> **Catatan penyimpangan yang disengaja.** Paket menyebut aksi "input PIN, mulai" sebagai
dua langkah. Backend memverifikasi PIN **sebagai** transisi `driver_arrived → on_trip`
(`boarding_pin.go:15`), jadi `VERIFY_BOARDING_PIN` membawa `targetStatus = on_trip`.
Langkah "mulai" terpisah akan menciptakan state yang tidak ada di server. `AGENTS.md` §6
(kebenaran transaksi server-authoritative) yang dipakai.

---

## Rujukan ke paket lain

Task berikut disebut di paket ini tetapi ada di paket lain:

- Paket 02: RH-002
- Paket 05: RH-010, RH-011, RH-014

---

## Definition of Done paket

- [x] Seluruh task (RH-026, RH-027, RH-028) berstatus `COMPLETE` dengan evidence, atau `PARTIAL`/`BLOCKED` dengan alasan dan langkah lanjutan yang spesifik — ketiganya `PARTIAL` dengan evidence dan langkah lanjutan tertulis.
- [x] Semua acceptance criteria tiap task punya bukti test (bukan klaim), dan yang belum terbukti ditandai `NOT RUN` beserta alasan.
- [x] Gate yang relevan hijau: `:app:compileDebugKotlin` dan `:app:assembleDebug` BUILD SUCCESSFUL, `:app:testDebugUnitTest --rerun-tasks` **108 test / 0 gagal / 0 skip**, `make check-line-budget` OK. `make test`/`make lint` adalah gate Go/Node dan tidak mencakup Kotlin, jadi keduanya bukan gate yang tepat untuk perubahan paket ini; disebut apa adanya, bukan diklaim dijalankan.
- [x] Test regresi vertikal lain (paket, makanan, tambal ban, towing) lolos — `CourierFlowResolverTest` 8/8 dan seluruh suite 108/108.
- [ ] Nilai yang masih `UNVERIFIED` dan pertanyaan terbuka dicatat di evidence.
- [ ] Laporan paket memakai format bagian 9 indeks (tabel status, daftar `UNVERIFIED`, pertanyaan terbuka).
