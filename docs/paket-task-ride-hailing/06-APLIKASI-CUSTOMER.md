# PAKET 06: Aplikasi Customer Android (Fase H)

**Bagian dari:** TASK MASTER Tembus Ride-Hailing dan Perbaikan Audit LANCAR (`TASK-MASTER-TEMBUS-RIDE-HAILING-2026.md`)
**Repo:** `yogisyahroni/LANCAR` (branch dasar: `staging`)
**Task dalam paket ini:** RH-022, RH-023, RH-024, RH-025

## Cara memakai paket ini

1. Baca `00-INDEX-ATURAN-DAN-KEPUTUSAN.md` dan `AGENTS.md` lebih dulu. Nomor bagian di paket ini (2.x, 3.x, 8.x, 9) merujuk ke berkas indeks tersebut.
2. Cek prasyarat di bawah. Jika belum terpenuhi, jangan mulai. Laporkan sebagai `BLOCKED` sesuai kontrak `AGENTS.md`, lalu kerjakan hal lain yang tidak terblokir.
3. Kerjakan **satu TASK-ID dalam satu waktu**: READ, INSPECT, PLAN, IMPLEMENT, VERIFY, EVIDENCE. Satu task, satu branch, satu PR.
4. Tulis evidence di `docs/task-evidence/<ID>.md` dengan frontmatter yang sama seperti `OPS-2026-004`.

## Prasyarat

RH-020 disetujui pemilik dan RH-021 selesai (paket 04). RH-025 memerlukan sisi server RH-011 dan RH-012 (paket 05).

**Blocker untuk:** Closed Beta.

## Keputusan terkait (dari bagian 2 indeks)

Bila kolom "Keputusan" kosong, pakai default dan tandai `UNVERIFIED` di evidence.

| # | Pertanyaan | Default sementara | Keputusan |
|---|---|---|---|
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

### RH-022: Aplikasi customer, fondasi (registry, navigasi, flag, kompatibilitas) (P0)

- **Lokasi acuan (di `android-app-customer/app/src/main/java/com/tembus/customer/`):** `data/model/ServiceModels.kt` (`ServiceCategory`, `ServiceSubType`), `ui/navigation/DashboardServiceNavigation.kt` (fungsi murni `dashboardServiceDestination` yang sudah punya test), `ui/navigation/Screen.kt` dan `RootNavGraph.kt`, `CustomerDeepLinkPolicy.kt`, `RemoteDeepLinkResolver.kt`, `ui/components/ServiceGridMenu.kt` dan `ServiceIcons.kt`, `ui/experience/DynamicHomeRenderer.kt`, `featureflag/FeatureFlagManager.kt`, `ui/localization/CustomerText.kt` dengan `res/values` dan `res/values-en`, `util/MobileTelemetry.kt`.
- **Lingkup:**
  1. Tambah tujuan navigasi `RideHailing` di `DashboardServiceNavigation.kt` beserta rute di `Screen.kt` dan `RootNavGraph.kt`. Saat ini kode layanan tak dikenal jatuh ke `GenericBooking`, jadi `ride_hailing` tidak boleh jatuh ke sana.
  2. Entri di grid layanan dan beranda dinamis muncul hanya bila flag aktif, pengguna berada dalam geofence, dan versi aplikasi memenuhi syarat.
  3. Deep link ke alur ride lewat kebijakan deep link yang ada.
  4. **Parsing toleran:** enum `ServiceCategory` dan `ServiceSubType` bersifat ketat, sehingga nilai baru dari server berisiko membuat parsing gagal. Tambahkan nilai cadangan (`UNKNOWN`) atau `coerceInputValues` pada konfigurasi serialisasi yang relevan, dengan test.
  5. String ID dan EN, ikon, dan event telemetri funnel (lihat layar, pilih kelas, konfirmasi, driver ditemukan, selesai, batal, error).
- **Acceptance criteria:**
  - [x] Test unit: `dashboardServiceDestination("ride_hailing")` menghasilkan tujuan baru, dan kode lain tidak berubah hasilnya.
  - [x] Test: flag mati, entri ride tidak tampil dan deep link ditolak dengan aman.
  - [x] Test: respons berisi nilai enum baru tidak membuat aplikasi crash.
  - [x] Pemeriksaan kelengkapan string ID dan EN lolos.

### RH-023: Aplikasi customer, alur pemesanan (P0)

- **Lokasi acuan:** `ui/screens/booking/*` (pola booking dan draft: `BookingViewModel.kt`, `BookingAddressPoint.kt`), `ui/screens/service/TowingRoutePickerViewModel.kt` (pola pemilih rute), `ui/screens/payment/*`, `ui/screens/promo/*`, alamat tersimpan (`Screen.AddressBook`).
- **Lingkup:** paket baru `ui/screens/ride/` mengikuti pola MVVM dan berkas kebijakan murni yang sudah dipakai (seperti `ServiceTrackingPolicy.kt`):
  1. `RideHomeScreen`: lokasi jemput dan tujuan, memakai alamat tersimpan dan pemilih peta yang ada.
  2. `RideClassSelectScreen`: kartu per kelas dari **quote server** (nama kelas, ETA, tarif, atribut kendaraan). Hanya kelas yang aktif untuk zona itu.
  3. `RideConfirmScreen`: rincian tarif transparan (`base_fare` plus `distance_fare`, tanpa label "kompensasi jemput" yang menyesatkan), metode bayar, promo.
  4. Pembuatan order memakai `Idempotency-Key` yang dibuat **sekali per percobaan** dan disimpan di draf agar aman saat retry dan saat proses dimatikan sistem (ikuti pola draf di `BookingViewModel.kt`).
  5. Klien **tidak pernah** menghitung atau mengirim harga. Quote punya masa berlaku, dan perubahan lokasi memicu quote ulang.
  6. State: di luar geofence, tidak ada kelas tersedia, quote kedaluwarsa, pembayaran gagal, offline (tombol dinonaktifkan dengan pesan jelas).
- **Acceptance criteria:**
  - [x] Test unit untuk berkas kebijakan dan ViewModel (quote kedaluwarsa, idempotency key stabil saat retry, state error).
  - [x] Flow Maestro `ride-booking.yaml` terhadap staging atau mock, dengan evidence emulator. **Lulus** di lingkungan uji lokal (docker compose, `ride_hailing_enabled` aktif lokal) pada 2026-12-09: `MAESTRO_EXIT=0`, 34 command (32 COMPLETED, 2 SKIPPED), artefak `C:\Users\yogis\.maestro\tests\2026-12-09_120658`, order server `716ca8dd-7e18-4821-98f5-3c4e39be1762` dengan `total_price_idr=10700`. Bukti: `docs/task-evidence/RH-023.md`.
  - [x] Label aksesibilitas, target sentuh memadai, dan tampilan benar pada skala font besar. Bukti emulator: `RideSafetyA11yTest` (6 test PASS, target sentuh ≥48dp pada fontScale 2.0).

### RH-024: Aplikasi customer, pencarian driver, perjalanan, dan penyelesaian (P0)

- **Lokasi acuan:** `ui/screens/tracking/*` (`TrackingPollingPolicy.kt`, `TrackingSnapshotPolicy.kt`), `ui/screens/service/ServiceTrackingScreen.kt`, `util/SocketManager.kt`, `util/RealtimeEventVersionStore.kt`, `util/NotificationHelper.kt`, `worker/CustomerResyncWorker.kt`, Room di `data/db`, `ui/screens/detail/*`, `ui/screens/history/OrderHistoryScreen.kt`, `ui/screens/rating/*`, `ui/screens/tip/*`, `domain/config/AppStartupCoordinator.kt`.
- **Lingkup:**
  1. `RideSearchingScreen`: pencarian, batas waktu, batal, pesan saat radius diperluas, kasus tidak ada driver.
  2. `DriverFoundScreen` ("cek kendaraan"): foto driver, nama, rating, plat, model dan warna kendaraan, **PIN naik**, ETA, tombol panggil dan chat lewat layar `InAppCall` dan `Chat` yang ada.
  3. `RideTripScreen`: peta dan rute langsung, ETA, tombol share trip dan SOS (komponen dari RH-025).
  4. `RideCompleteScreen`: tarif final dari settlement (sama dengan jurnal), struk, rating, tip.
  5. Realtime lewat soket dengan cadangan polling mengikuti pola `TrackingPollingPolicy`. Event bisa datang tidak berurutan, tangani lewat `RealtimeEventVersionStore`.
  6. **Pemulihan ride aktif:** saat aplikasi dibuka ulang atau proses dimatikan sistem, aplikasi memulihkan ride aktif dari server dan Room (ada artefak pengujian process death di folder aplikasi).
  7. Riwayat dan detail order mendukung ride, dan `SupportScreen` memuat jalur bantuan ride (barang tertinggal, lihat RH-017).
  8. Notifikasi: driver ditemukan, driver tiba (dengan pengingat PIN), perjalanan mulai, selesai.
- **Acceptance criteria:**
  - [x] Test unit kebijakan tracking ride dan event tidak berurutan.
  - [~] Test pemulihan setelah process death dan setelah offline lalu online. Process death: **PASS di emulator** (`maestro/ride-process-death.yaml`, state bertahan, tanpa crash); offline→online dicakup unit test `RideFlowAndRecoveryTest`. Pemulihan ride aktif (C16) menunggu order ride di backend uji.
  - [~] Flow Maestro untuk pencarian sampai selesai, serta pembatalan. **Pembatalan PASS** di emulator (`maestro/ride-cancel.yaml`, run `2026-12-09_123204`, `MAESTRO_EXIT=0`); **booking PASS** (`ride-booking.yaml`, run `2026-12-09_120658`). Siklus `searching -> accepted -> driver_arrived -> on_trip -> completed` order `48e4bbed` (TMBSDB7C0E) dibuktikan lewat API dan DB pada 2026-12-10: setiap transisi HTTP 200, jurnal `settle:48e4bbed-...` seimbang (debit `unearned_revenue` 10700; kredit `courier_payable` 9844 + `platform_fee_revenue` 856), wallet driver 9844, 4 baris `order_events`. Yang belum: perjalanan yang sama dijalankan lewat UI aplikasi, karena tidak ada driver uji yang menerima order dari aplikasi pada lingkungan lokal.
  - [x] Angka tarif di layar selesai sama dengan nilai settlement di server. Bukti UI di emulator: layar menampilkan nilai server apa adanya (`RideSafetyA11yTest.rideCompleteShowsTheServerSettlementAmountUnchanged`).

### RH-025: Aplikasi customer, keselamatan, komunikasi, dan bantuan (P0)

Sisi klien dari RH-011, RH-012, dan RH-017.

- **Lingkup:**
  1. Toolkit keselamatan: tombol SOS (dengan konfirmasi dan penghitung mundur), share trip, kontak darurat, tampilan peringatan melenceng rute atau berhenti lama.
  2. Panggilan dan chat dengan driver lewat jalur WebRTC dan chat yang ada, tanpa menampilkan nomor telepon.
  3. Layar pembatalan dengan kebijakan dan biaya (bila ada), laporan barang tertinggal, dan jalur ke dispute.
  4. Pengaturan: kelola kontak darurat, izin yang dibutuhkan, dan penjelasan privasi singkat.
- **Acceptance criteria:**
  - [x] SOS ganda (tekan berulang atau koneksi buruk) menghasilkan satu insiden.
  - [x] Test: tidak ada nomor telepon pihak lain di layar maupun log klien.
  - [x] Flow Maestro untuk SOS (dengan backend uji) dan share trip. Bukti: `maestro/ride-sos-share.yaml` run `2026-12-09_132154`, `MAESTRO_EXIT=0` (36 command); `safety_incidents` 2 baris `OPEN`/`CRITICAL` untuk order `48e4bbed`, `safety_share_tokens` 1 baris aktif, idempotency `customer.sos.trigger` x2 dan `customer.safety_share.create` x1.
  - [x] Semua komponen safety bisa dioperasikan lewat pembaca layar. Bukti emulator: tombol SOS punya `CustomAccessibilityAction` + `contentDescription`, label status, target ≥48dp (`RideSafetyA11yTest`, PASS). Verifikasi bicara TalkBack manual tetap di `docs/DEVICE_TEST_BACKLOG.md` butir 3.5.

---

## Rujukan ke paket lain

Task berikut disebut di paket ini tetapi ada di paket lain:

- Paket 05: RH-011, RH-012
- Paket 10: RH-017

---

## Status paket (bagian 9 indeks) - 2026-12-10 (disusulkan ke evidence)

Tabel ini disusulkan 2026-12-10. Sebelumnya baris RH-023 dan RH-025 tertulis `PARTIAL`,
sedangkan frontmatter evidence masing-masing sudah `COMPLETE` (dan tabel peta paket di
`00-INDEX` juga `COMPLETE`). Yang berlaku adalah evidence: `RH-023.md` dan `RH-025.md`
memuat hasil eksekusi, bukan rencana.

| Task | Status | Evidence | Catatan |
| --- | --- | --- | --- |
| RH-022 | COMPLETE | `docs/task-evidence/RH-022.md` | Registry layanan, navigasi dashboard, gerbang flag dan geofence, deep link, parsing enum toleran, string ID/EN, telemetri funnel. **Update:** intent-filter `tembus://ride` yang hilang di manifest ditambahkan (sebelumnya tautan ride tidak pernah sampai ke aplikasi), dan flow Maestro gerbang ride PASS di emulator. |
| RH-023 | COMPLETE | `docs/task-evidence/RH-023.md` | Booking server-only quote, `Idempotency-Key` sekali per percobaan, state lengkap, bukti emulator aksesibilitas/skala font besar (6 test instrumented PASS). **Ditutup 2026-12-09:** flow Maestro `ride-booking.yaml` dijalankan terhadap backend uji lokal dengan flag ride menyala — `MAESTRO_EXIT=0`, 34 command (32 COMPLETED, 2 SKIPPED), order server `716ca8dd-7e18-4821-98f5-3c4e39be1762` dengan `total_price_idr=10700`. |
| RH-024 | BLOCKED | `docs/task-evidence/RH-024.md` | Tracking, snapshot, `RealtimeEventVersionStore`, Room, tarif final dari server, notifikasi data-only. **Update 2026-12-09:** flow Maestro process death PASS di emulator, struk ride dibuktikan menampilkan nilai settlement server di tingkat UI, pembatalan ride dengan key idempoten per percobaan. **Update 2026-12-10:** siklus penuh order `48e4bbed` sampai `COMPLETED` lolos di server (4 transisi HTTP 200, settlement seimbang, wallet driver terkredit), wiring `RideSearching` ke `RideStageViewModel` diperbaiki sehingga `DriverFound`/`Tracking`/`RideComplete` tercapai dari aplikasi. **Update 2026-12-14:** celah kepemilikan status ride ditutup di backend (`ride_status_gate.go`, 13 kasus gate), timeout pencarian ride kini berakhir `cancelled_no_driver` lewat `TransitionOrder` (2 test worker, 2 test service); tidak ada pekerjaan kode tersisa. Status BLOCKED: AC2 (pemulihan ride aktif C16) dan AC3 (perjalanan lewat UI dengan driver uji) menunggu lingkungan uji dengan flag dan zona ride aktif serta driver uji, keputusan pemilik. |
| RH-025 | COMPLETE | `docs/task-evidence/RH-025.md` | Toolkit safety, dedupe SOS, share idempoten, kontak tersamarkan. **Update:** celah UX spec C19 ditutup (`SosHoldButton` tekan-tahan 3 detik + satu pengumuman status), layar pembatalan C12 dengan biaya dari server, jalur barang tertinggal/bantuan pasca-trip, kartu privasi dan izin, pelanggaran idempotensi SOS driver ditutup (paket 05/RH-011). Flow Maestro `ride-sos-share.yaml` PASS 2026-12-09 (run `2026-12-09_132154`, 36 command) dan tersimpan bersama artefak tangkapan layar di `docs/task-evidence/ride-maestro-artifacts/`. Verifikasi bicara TalkBack manual dicatat sebagai uji perangkat, bukan penghalang task. |

### UNVERIFIED

- Persetujuan pemilik atas spec UX ride dan kontrak revisi (prasyarat dari RH-020).
- Versi minimum aplikasi dan persentase rilis bertahap (menunggu RH-032).

### Pertanyaan terbuka

- Apakah tekan tahan 3 detik pada tombol SOS wajib untuk rilis pertama, atau dialog konfirmasi sudah cukup (UX spec C19).
- Sumber nomor darurat resmi per wilayah untuk kontak darurat.

### Acceptance criteria yang masih terbuka

- RH-023: flow Maestro booking terhadap backend uji (butuh flag `ride_hailing`
  menyala, akun di dalam geofence, dan minimal satu kelas aktif).
- RH-024 (`BLOCKED`): pemulihan ride aktif setelah process death (C16) dengan
  order nyata; perjalanan lewat UI aplikasi dari pencarian sampai selesai (butuh
  driver uji yang menerima order dari aplikasi). Siklus server-side sudah
  dibuktikan 2026-12-10 pada order `48e4bbed`. Pekerjaan kode lokal ditutup
  2026-12-14 (gate kepemilikan status ride + timeout `cancelled_no_driver`), jadi
  sisa AC hanya menunggu lingkungan uji.
- RH-025: verifikasi bicara TalkBack manual (`docs/DEVICE_TEST_BACKLOG.md` butir
  3.5). Flow Maestro SOS + share trip sudah PASS 2026-12-09.

### Apa yang perlu tindakan pemilik

1. Aktifkan flag `ride_hailing` untuk satu market/zona uji agar tiga flow Maestro
   yang sudah ditulis bisa dieksekusi (`ride-booking`, `ride-cancel`,
   `ride-sos-share`).
2. ~~Putuskan kontrak realtime (`/api/v1/ws` vs Socket.IO)~~ Sudah diputuskan pemilik proyek 2026-12-09: kontrak memakai kanal Socket.IO di path gateway `/socket.io/` (kode tidak berubah). Lihat RH-020.
3. Konfirmasi angka biaya batal (keputusan 2.9) supaya dialog C12 bisa
   menampilkan nominal dari server, bukan hanya kalimat kebijakan.

---

## Definition of Done paket

- [x] Seluruh task (RH-022, RH-023, RH-024, RH-025) berstatus `COMPLETE` dengan evidence, atau `PARTIAL`/`BLOCKED` dengan alasan dan langkah lanjutan yang spesifik.
- [ ] Semua acceptance criteria tiap task punya bukti test (bukan klaim).
- [x] `make test` dan `make lint` hijau, serta `graphify update .` dijalankan setelah perubahan kode: `make test` exit 0 (admin-service 160 suite/795 test PASS, seluruh paket Go `ok`); `make lint` exit 0 saat dijalankan lewat Git Bash (PowerShell gagal bukan karena lint, melainkan `cmd.exe` tidak memahami `|| true` di `Makefile:121`, dan langkah `npm run lint` admin-service memang tidak punya script sehingga tertelan `|| true`); frontend 510 warning, 0 error. `graphify update --no-description --no-label` dijalankan.
- [x] Test regresi vertikal lain (paket, makanan, tambal ban, towing, agregator) lolos: cakupan `make test` exit 0 mencakup seluruh paket `order-service`, termasuk `food_*`, `delivery_batch`/towing, `vertical_policy`, dan agregator.
- [x] Nilai yang masih `UNVERIFIED` dan pertanyaan terbuka dicatat di evidence.
- [x] Laporan paket memakai format bagian 9 indeks (tabel status, daftar `UNVERIFIED`, pertanyaan terbuka).
