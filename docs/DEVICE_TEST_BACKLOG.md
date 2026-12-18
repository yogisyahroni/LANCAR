# Daftar Uji yang Membutuhkan Perangkat Fisik (Device-Test Backlog)

**Status:** Aktif — diperbarui setiap kali ada acceptance criteria yang tidak bisa dibuktikan dari sesi server-only
**Owner:** Pemilik proyek (eksekusi saat perangkat + SIM seluler tersedia)
**Dibuat:** 2026-12-07 · **Terakhir diperbarui:** 2026-12-18
**Sumber:** paket ride-hailing 05 (RH-011, RH-012, RH-014); bagian 6–10 ditambahkan 2026-12-18 dari sisa kerja L11, L14, RH-018, RH-024, RH-026, RH-027, dan RH-028

## Aturan pemakaian

Dokumen ini ada karena satu prinsip: **kriteria uji yang butuh perangkat nyata tidak
boleh ditandai selesai tanpa bukti, dan tidak boleh diam-diam dilupakan.** Setiap baris
di bawah adalah acceptance criteria yang kodenya sudah selesai dan teruji di sisi server,
tetapi buktinya membutuhkan perangkat fisik. Saat uji dijalankan, pindahkan hasilnya ke
evidence task terkait dan centang baris ini.

---

## 1. Jaringan & panggilan (RH-012 → PARITY-2026-006)

| # | Uji | Kriteria lulus | Prasyarat | Task terkait |
|---|-----|----------------|-----------|--------------|
| 1.1 | Panggilan WebRTC penumpang↔driver **lewat TURN di jaringan seluler** (matikan Wi-Fi) | Statistik ICE di log klien menunjukkan kandidat `relay` terpilih; panggilan tersambung dan audio dua arah | 2 perangkat Android + SIM seluler (Telkomsel/Indosat), TURN server production yang sama | RH-012 |
| 1.2 | Panggilan lewat TURN saat **pembatasan NAT ketat** (hotspot HP) | Sama seperti 1.1 | 1 perangkat + hotspot | RH-012 |
| 1.3 | Fallback chat muncul otomatis ketika panggilan gagal tersambung di seluler | Chat tetap terbuka, tidak ada nomor telepon tampil | 2 perangkat | RH-012 |
| 1.4 | Report penyalahgunaan panggilan dari kedua sisi di perangkat | Laporan masuk `order_call_reports`, detail ter-scrub | 2 perangkat | RH-012 |

## 2. PIN naik (RH-011 → paket 06 RH-024, paket 07)

| # | Uji | Kriteria lulus | Prasyarat | Task terkait |
|---|-----|----------------|-----------|--------------|
| 2.1 | PIN 4 digit tampil di layar penumpang saat driver tiba (`driver_arrived`), tidak di log aplikasi | PIN terlihat di UI; `adb logcat` tidak memuat PIN | 2 perangkat | RH-024.2, RH-011 |
| 2.2 | Driver memasukkan PIN salah 3× → terkunci, layar driver menampilkan status kunci | Transisi `on_trip` gagal, pesan kunci tampil, sinyal `pin_locked` tercatat di server | 2 perangkat | RH-024, RH-011 |
| 2.3 | PIN benar setelah kunci kedaluwarsa (15 mnt) → perjalanan mulai | `on_trip` berhasil | 2 perangkat | RH-011 |
| 2.4 | Notifikasi FCM "driver tiba (dengan pengingat PIN)" sampai di perangkat | Notifikasi tampil saat aplikasi background | 1 perangkat | RH-024.8 |
| 2.5 | Notifikasi FCM tawaran ride (`ride_offer`) sampai ke perangkat driver dan membuka layar tawaran | Notifikasi tampil (full-screen intent saat layar mati), isi menyebut ETA/jarak tanpa alamat tujuan | 1 perangkat driver + backend uji | RH-021 (butir 3), RH-026 |
| 2.6 | Notifikasi FCM `ride_driver_found` / `ride_trip_started` / `ride_trip_completed` / `ride_cancelled` sampai ke perangkat penumpang | Notifikasi tampil saat aplikasi background; isi tidak memuat nomor telepon atau PIN | 1 perangkat + backend uji | RH-021 (butir 3), RH-024.8 |

### Yang sudah bisa dijalankan di emulator (2026-12-08)

- **Pemulihan process death**: `maestro/ride-process-death.yaml` PASS di
  Pixel_6_Pro_customer (API 37) — state tersimpan bertahan, tidak crash, onboarding
  tidak terulang. Pemulihan ride aktif (C16) masih butuh order nyata.
- **Struk ride = settlement server**: `RideSafetyA11yTest` membuktikan layar
  menampilkan nominal server apa adanya (tidak ada hitungan klien).
- **Target sentuh dan label a11y**: PASS pada `fontScale 2.0`.
- **Gerbang ride saat flag mati**: `maestro/ride-entry-gate.yaml` PASS — deep link
  `tembus://ride/home` tidak membuka alur ride dan aplikasi tetap hidup.

## 3. Toolkit keselamatan ride (RH-011 alert otomatis → RH-025)

| # | Uji | Kriteria lulus | Prasyarat | Task terkait |
|---|-----|----------------|-----------|--------------|
| 3.1 | Alert `route_deviation` tampil di layar trip saat driver keluar koridor | Banner peringatan muncul di perangkat penumpang | 2 perangkat + rute uji nyata | RH-025, RH-011 |
| 3.2 | Alert `no_movement`/`stopped_too_long` terpicu saat kendaraan diam melewati ambang | Banner + notifikasi muncul; tidak muncul pada perjalanan normal | 2 perangkat | RH-025 |
| 3.3 | SOS ganda (tap berulang/koneksi buruk) menghasilkan **satu** insiden | Server menerima 1 insiden meski tap >1× (idempotency key klien) | 1 perangkat | RH-025 |
| 3.4 | Flow Maestro SOS + share trip dengan backend uji | Skenario Maestro hijau end-to-end | Emulator/perangkat + backend uji **dengan flag ride_hailing menyala dan order ride aktif** | RH-025 |
| 3.5 | Pembaca layar (TalkBack) dapat mengoperasikan seluruh komponen safety | Semua tombol safety berlabel konten aksesibilitas | 1 perangkat | RH-025 |

### Status 2026-12-08 (temuan sesi lanjutan)

- **3.3 sebagian terbukti tanpa perangkat**: middleware `RequireIdempotencyKey` di
  lima route `couriers/sos/*` (order-service) + `requireIdempotencyKey` di
  `customer/orders/:id/sos` (admin-service), dibuktikan otomatis oleh
  `backend/admin-service/src/contracts/rideOpenapiContract.test.ts`. Uji tap
  ganda nyata di perangkat tetap perlu.
- **3.4 flow sudah ditulis**: `android-app-customer/maestro/ride-sos-share.yaml`.
  Belum dijalankan karena backend uji mematikan flag ride.
- **2.5/2.6 (push ride)**: payload server dibuktikan lewat `httptest` (tipe event, data minimum, tanpa nomor telepon/PIN). Yang masih butuh perangkat: memastikan notifikasi benar-benar tampil saat aplikasi background.
- **3.5 jalur aksesibilitas terbukti di emulator**: `RideSafetyA11yTest`
  (6 test PASS) memverifikasi `CustomAccessibilityAction` pada tombol SOS, label
  `contentDescription`, dan target sentuh ≥48dp pada `fontScale 2.0`. Yang masih
  perlu perangkat: mendengar TalkBack benar-benar membacakan label tersebut.

## 4. Batas jam driver (RH-014 → paket 07)

| # | Uji | Kriteria lulus | Prasyarat | Task terkait |
|---|-----|----------------|-----------|--------------|
| 4.1 | Driver online melewati ambang warning → notifikasi FCM terlihat di perangkat driver | Notifikasi warning tampil; setelah `forced_offline`, toggle duty mati dari server | 1 perangkat driver + akses admin untuk memanipulasi sesi uji | RH-014, RH-024/07 |

---

## 5. Skenario dua pihak (RH-033)

RH-033 meminta bukti dua klien pada perjalanan yang sama. Flow Maestro untuk kedua sisi
sudah ada di repo (`android-app-customer/maestro/ride-two-party-customer.yaml` dan
`android-app/maestro/ride-two-party-driver.yaml`), tetapi Maestro hanya menggerakkan satu
perangkat per flow — jadi bukti **serentak** hanya bisa dihasilkan di sini.

| # | Uji | Kriteria lulus | Prasyarat | Task terkait |
|---|-----|----------------|-----------|--------------|
| 5.1 | Customer memesan, driver menerima tawaran | Layar customer berpindah dari "Mencari driver terdekat" ke informasi driver; driver melihat order yang sama | 2 perangkat (atau 1 perangkat + emulator), 2 akun berbeda, geofence sama, driver online | RH-033 |
| 5.2 | PIN naik menyeberang antar perangkat | PIN pada layar customer sama dengan yang diminta aplikasi driver; perjalanan mulai hanya setelah PIN benar | Sama seperti 5.1 | RH-033, RH-011 |
| 5.3 | Nomor pelanggan TIDAK tampil di perangkat driver | Kartu penumpang pada aplikasi driver menampilkan nama, tanpa nomor telepon (+62/08) di layar mana pun; kontak hanya lewat chat dan panggilan in-app | Sama seperti 5.1 | RH-033, PARITY-2026-006 |
| 5.4 | Perjalanan berjalan bersamaan | Kedua perangkat menunjukkan tahap yang sama pada saat yang sama; tidak ada layar yang tertinggal tahap | Sama seperti 5.1 | RH-033 |
| 5.5 | Ketahanan: aplikasi customer dimatikan di tengah perjalanan | Driver tetap dapat menyelesaikan perjalanan; status order tidak menggantung; customer yang membuka ulang aplikasi kembali ke tahap yang benar | Sama seperti 5.1 | RH-033 |
| 5.6 | Ketahanan: koneksi driver terputus sementara | Setelah tersambung lagi, driver kembali ke tahap yang benar tanpa membuat order ganda | Sama seperti 5.1, plus cara mematikan data seluler | RH-033 |

Hasil yang diharapkan dicatat di `docs/task-evidence/RH-033.md` bagian "Bukti perangkat",
beserta tangkapan layar `ride-two-party-01` … `ride-two-party-07` yang dihasilkan flow.

## 6. Permukaan ride yang baru dibangun (L11, L14, RH-024)

Butir-butir ini dikerjakan 2026-12-17/18. Sisi kode selesai dan diuji, tetapi bukti
rendering dan interaksi hanya bisa dihasilkan di perangkat.

| # | Uji | Kriteria lulus | Prasyarat | Task terkait |
|---|-----|----------------|-----------|--------------|
| 6.1 | Tautan "Apa arti alasan pembatasan ini?" pada kartu pembatasan akun **membuka** katalog penjelasan | Tombol terlihat di kartu pembatasan, tertekan, dan membuka layar katalog keputusan otomatis | 1 perangkat kurir dengan `enforcementActions` aktif (bisa disiapkan admin) | L11 butir 3 |
| 6.2 | Pemilih kebutuhan aksesibilitas di layar konfirmasi ride terbaca pembaca layar | Keempat opsi terbaca beserta keadaan "dipilih"; tinggi sentuh ≥44dp pada `fontScale 2.0` | 1 perangkat customer + TalkBack | L14 |
| 6.3 | Penumpang yang memilih `wheelchair_ramp` **tidak** ditawari kendaraan tanpa kemampuan itu | Tawaran hanya sampai ke kurir yang kendaraannya menyatakan kemampuan tersebut di katalog | 2 perangkat, 2 akun kurir dengan katalog kendaraan berbeda | L14 |
| 6.4 | Pemulihan ride aktif setelah aplikasi customer dibunuh (C16) | Membuka ulang aplikasi mengembalikan ke tahap ride yang benar | 1 perangkat + order ride aktif | RH-024 AC2 |
| 6.5 | Perjalanan penuh lewat UI dengan kurir uji | Memesan → kurir menerima → PIN → perjalanan → selesai, seluruhnya dari layar | 2 perangkat + kurir uji lolos market eligibility | RH-024 AC3 |

## 7. Alur tangkapan identitas kurir (RH-026)

Sisa kerja RH-026 adalah **perekaman**, bukan kode: `locally_actionable_remaining`
menyebut "merekam jalur penolakan izin kamera di emulator … dan mengunggah satu KTP uji".

| # | Uji | Kriteria lulus | Prasyarat | Task terkait |
|---|-----|----------------|-----------|--------------|
| 7.1 | Tolak izin kamera saat verifikasi identitas | Layar menjelaskan izin diperlukan dan tidak macet di kamera kosong | Emulator/perangkat, tanpa kredensial | RH-026 |
| 7.2 | Unggah satu KTP uji lewat kamera | Unggahan diterima endpoint, NIK tampil termask di layar | Perangkat + akun kurir uji | RH-026 |

## 8. Tawaran ride latar belakang (RH-027)

| # | Uji | Kriteria lulus | Prasyarat | Task terkait |
|---|-----|----------------|-----------|--------------|
| 8.1 | Tawaran ride masuk lewat push/socket saat aplikasi di latar belakang, pada dispatch dua pihak nyata | Layar tawaran terbuka; menerima/menolak tercatat; kalah balapan tidak menjadi banner galat | 2 perangkat + kurir lolos market eligibility | RH-027 |
| 8.2 | GPS perangkat dimatikan saat tawaran | Cabang penolakan tampil dan tidak macet | 1 perangkat | RH-027 |

## 9. Alur ride penuh di aplikasi kurir (RH-028)

`release_followups` RH-028 mencatat login kurir seeded di emulator belum bisa
diselesaikan, sehingga urutan tawaran-diterima sampai `completed` pada satu order nyata
belum pernah direkam.

| # | Uji | Kriteria lulus | Prasyarat | Task terkait |
|---|-----|----------------|-----------|--------------|
| 9.1 | Login kurir dan alur ride penuh di perangkat | Setiap tahap tampil dan maju sesuai status server; hitung mundur PIN tampil bila `423` terkunci | Perangkat + akun kurir uji + order ride aktif | RH-028 |

## 10. Pembaca layar pada layar penegakan (RH-018)

L10 menyebut audit aksesibilitas sudah dijalankan dan 17 target sentuh dinaikkan ke 44dp,
tetapi verifikasi TalkBack di perangkat tetap `NOT_RUN`.

| # | Uji | Kriteria lulus | Prasyarat | Task terkait |
|---|-----|----------------|-----------|--------------|
| 10.1 | TalkBack pada layar-layar ride baru dan kartu pembatasan | Setiap kontrol terbaca dengan label yang bermakna; urutan fokus masuk akal | 1 perangkat + TalkBack | RH-018 |

## Setelah uji dijalankan

1. Update evidence task terkait (`docs/task-evidence/RH-0XX.md`) — tambahkan bagian
   "Bukti perangkat" dengan tanggal, perangkat, dan hasil.
2. Centang + coret baris di tabel ini, isi kolom "Hasil".
3. Sinkronkan PARITY-2026-006 (RH-012) agar tidak dikerjakan dua kali.

## Yang TIDAK masuk dokumen ini

Item legal/keputusan pemilik (DPA, klausul biometrik, angka retensi) — ditangani
terpisah di `docs/legal/` (lihat keputusan pemilik 2026-12-07: kerjakan sesuai
standar industri global).
