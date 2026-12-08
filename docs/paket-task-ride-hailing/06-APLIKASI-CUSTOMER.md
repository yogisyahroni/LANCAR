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
| 2.19 | Sumber desain UX ride-hailing | Belum ada desain di repo. Agent menyusun spesifikasi alur dan state (RH-020) dan menunggu persetujuan pemilik sebelum membuat UI. Visual mengikuti `DESIGN.md` dan design system yang ada | |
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
  - [ ] Flow Maestro `ride-booking.yaml` terhadap staging atau mock, dengan evidence emulator.
  - [ ] Label aksesibilitas, target sentuh memadai, dan tampilan benar pada skala font besar.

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
  - [ ] Test pemulihan setelah process death dan setelah offline lalu online.
  - [ ] Flow Maestro untuk pencarian sampai selesai, serta pembatalan.
  - [ ] Angka tarif di layar selesai sama dengan nilai settlement di server.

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
  - [ ] Flow Maestro untuk SOS (dengan backend uji) dan share trip.
  - [ ] Semua komponen safety bisa dioperasikan lewat pembaca layar.

---

## Rujukan ke paket lain

Task berikut disebut di paket ini tetapi ada di paket lain:

- Paket 05: RH-011, RH-012
- Paket 10: RH-017

---

## Status paket (bagian 9 indeks) - 2026-12-08

| Task | Status | Evidence | Catatan |
| --- | --- | --- | --- |
| RH-022 | COMPLETE | `docs/task-evidence/RH-022.md` | Registry layanan, navigasi dashboard, gerbang flag dan geofence, deep link, parsing enum toleran, string ID/EN, telemetri funnel. 4 acceptance criteria lulus unit test. |
| RH-023 | PARTIAL | `docs/task-evidence/RH-023.md` | Layar booking, quote server-only, `Idempotency-Key` sekali per percobaan di draf, state geofence/kelas kosong/quote kedaluwarsa/pembayaran gagal/offline. Terbuka: flow Maestro booking terhadap backend uji dan verifikasi TalkBack plus skala font besar. |
| RH-024 | PARTIAL | `docs/task-evidence/RH-024.md` | Tracking memakai polling, snapshot, `RealtimeEventVersionStore`, Room, pemulihan ride aktif, tarif final dari server, notifikasi data-only, riwayat/detail dan `SupportScreen` ride. Terbuka: pemulihan after process death/offline, Maestro pencarian sampai selesai plus pembatalan, dan kesamaan angka struk dengan jurnal settlement. |
| RH-025 | PARTIAL | `docs/task-evidence/RH-025.md` | Kebijakan toolkit safety, dedupe SOS dan share idempoten, kontak darurat tersamaran, label aksesibilitas. Terbuka: Maestro SOS/share dan operasi TalkBack; celah UX spec C19 (tekan tahan 3 detik dan pengumuman status sekali) belum di-wire. |

### UNVERIFIED

- Persetujuan pemilik atas spec UX ride dan kontrak revisi (prasyarat dari RH-020).
- Versi minimum aplikasi dan persentase rilis bertahap (menunggu RH-032).

### Pertanyaan terbuka

- Apakah tekan tahan 3 detik pada tombol SOS wajib untuk rilis pertama, atau dialog konfirmasi sudah cukup (UX spec C19).
- Sumber nomor darurat resmi per wilayah untuk kontak darurat.

### Acceptance criteria yang masih terbuka

- RH-023: flow Maestro booking, label aksesibilitas dan skala font besar.
- RH-024: pemulihan after process death/offline, Maestro pencarian sampai selesai plus pembatalan, angka struk sama dengan settlement.
- RH-025: Maestro SOS/share, operasi pembaca layar.

---

## Definition of Done paket

- [x] Seluruh task (RH-022, RH-023, RH-024, RH-025) berstatus `COMPLETE` dengan evidence, atau `PARTIAL`/`BLOCKED` dengan alasan dan langkah lanjutan yang spesifik.
- [ ] Semua acceptance criteria tiap task punya bukti test (bukan klaim).
- [ ] `make test` dan `make lint` hijau, serta `graphify update .` dijalankan setelah perubahan kode.
- [ ] Test regresi vertikal lain (paket, makanan, tambal ban, towing, agregator) lolos.
- [x] Nilai yang masih `UNVERIFIED` dan pertanyaan terbuka dicatat di evidence.
- [x] Laporan paket memakai format bagian 9 indeks (tabel status, daftar `UNVERIFIED`, pertanyaan terbuka).
