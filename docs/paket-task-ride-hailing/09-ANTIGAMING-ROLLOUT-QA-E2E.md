# PAKET 09: Anti-gaming, Rollout, dan QA E2E (Fase K)

**Bagian dari:** TASK MASTER Tembus Ride-Hailing dan Perbaikan Audit LANCAR (`TASK-MASTER-TEMBUS-RIDE-HAILING-2026.md`)
**Repo:** `yogisyahroni/LANCAR` (branch dasar: `staging`)
**Task dalam paket ini:** RH-007, RH-008, RH-033

## Cara memakai paket ini

1. Baca `00-INDEX-ATURAN-DAN-KEPUTUSAN.md` dan `AGENTS.md` lebih dulu. Nomor bagian di paket ini (2.x, 3.x, 8.x, 9) merujuk ke berkas indeks tersebut.
2. Cek prasyarat di bawah. Jika belum terpenuhi, jangan mulai. Laporkan sebagai `BLOCKED` sesuai kontrak `AGENTS.md`, lalu kerjakan hal lain yang tidak terblokir.
3. Kerjakan **satu TASK-ID dalam satu waktu**: READ, INSPECT, PLAN, IMPLEMENT, VERIFY, EVIDENCE. Satu task, satu branch, satu PR.
4. Tulis evidence di `docs/task-evidence/<ID>.md` dengan frontmatter yang sama seperti `OPS-2026-004`.

## Prasyarat

RH-007 dan RH-008 setelah paket 03. RH-033 setelah paket 06 dan 07 berfungsi di staging.

**Blocker untuk:** Closed Beta.

## Keputusan terkait (dari bagian 2 indeks)

Bila kolom "Keputusan" kosong, pakai default dan tandai `UNVERIFIED` di evidence.

| # | Pertanyaan | Default sementara | Keputusan |
|---|---|---|---|
| 2.4 | Zona dan kota beta pertama | Zona II (Jabodetabek) sebagai fixture saja. Kota final belum ditentukan | |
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

### RH-007: Anti-gaming dan ingest lokasi

- **Lokasi acuan:** `internal/infrastructure/redis_repository.go` (`GeoAdd`), `internal/handler/tracking_handler.go`, `domain/tracking_anomaly.go`.
- **Lingkup:**
  - Verifikasi ingest lokasi sanggup menerima update 2–5 detik per driver tanpa membanjiri DB transaksional (posisi real-time di Redis, riwayat trip di jalur terpisah), tanpa memory/listener leak saat koneksi putus-sambung.
  - Load test (k6 atau setara) dengan profil bertahap. Catat hasilnya di evidence.
  - Deteksi mock location dan loncatan koordinat sebagai sinyal. Hasilnya menurunkan kelayakan insentif, bukan menggagalkan order diam-diam.
  - Rate limit pembuatan order dan accept per akun.
- **Acceptance criteria:**
  - [x] Hasil load test terdokumentasi (throughput, latensi p95, penggunaan memori).
  - [x] Test: lompatan lokasi tidak masuk akal tidak memicu insentif.
  - [x] Test: koneksi putus-sambung berulang tidak menambah listener/goroutine (cek leak).

**Status: COMPLETE** — Evidence: `docs/task-evidence/RH-007.md` (2026-12-10).

Yang dikerjakan:

1. **Gate insentif berbasis integritas GPS** (`incentive_integrity.go` + 9 test). Pelanggaran
   GPS segar menurunkan kelayakan insentif tanpa menggagalkan order; masa berlaku gate
   30 menit dengan alasan tertulis.
2. **Test kebocoran reconnect** (`websocket_leak_test.go`): 40 siklus putus-sambung,
   `clients/rooms` kembali 0, goroutine kembali baseline, event bus tetap 3 subscription.
3. **Load test** (`scripts/load/ride-gps-ingest.k6.js`) dengan hasil terdokumentasi.
4. **Defect Redis GEO ditutup.** Sebelumnya ingest tidak pernah menulis ke
   `courier_locations`, sedangkan `order_matching_assign_service.go:278` memakai
   `FindNearbyCouriers` sebagai satu-satunya sumber kandidat dispatch — jadi dispatch
   selalu mendapat himpunan kosong. Sekarang ingest menulis member =
   `courier_profiles.id`, dan roundtrip dibuktikan lewat HTTP ingest nyata
   (`abea1fcc-…` muncul di `GEOSEARCH`, `users.id` tidak).

Catatan performa yang tetap terbuka (release follow-up, bukan penghalang task): pada
beban 200 driver p95 ingest 476,9 ms menembus target engineering 400 ms. Pada 100 driver
p95 128,5 ms dengan 0 kegagalan. Tiga penyebab yang sudah dinamai ada di evidence §4.

### RH-008: Feature flag, shadow mode, dan rollout

- **Lokasi acuan:** `internal/featureflags/reader.go` (`IsKillSwitchActive`, parameter `serviceCode`).
- **Lingkup:**
  - Flag per vertikal, per kelas (`RH_*`), dan per mode (`CHAINED`, `THRESHOLD_PICKUP`). Kill switch tiap level terverifikasi terpasang di create order, dispatch, dan pricing.
  - **Shadow mode:** hitung `dispatch_mode` dan insentif, catat ke log/tabel shadow, tetapi **tidak** dibayarkan dan tidak memengaruhi dispatch.
  - Geofence zona beta. Order di luar geofence ditolak dengan pesan jelas.
  - Observability: log terstruktur dengan `order_id`, `driver_id`, `offer_seq`, `correlation_id`. Metrik: waktu mencari driver, rasio accept, jarak jemput, insentif per order, pemakaian anggaran promo, dan alert saat anggaran mendekati habis.
- **Tahap rollout:**
  1. Shadow mode.
  2. `STANDARD` + `CHAINED` di geofence kecil dengan driver terdaftar.
  3. `THRESHOLD_PICKUP`.
  4. Perluasan geofence dan kelas, hanya setelah metrik stabil.
- **Acceptance criteria:**
  - [x] Test: flag mati, jalur ride-hailing tidak dapat dipanggil dan tidak ada efek samping ke vertikal lain. `TestRideFlagOff_RejectsRideQuote`, `TestRideFlagOff_DoesNotAffectOtherVerticals` (harga parsel dibandingkan dengan flag on dan off, harus identik).
  - [x] Test: mode shadow tidak menulis jurnal atau mengubah saldo. `TestRideShadowRecordWritesNoJournalAndNoBalanceChange` menghitung `ledger_journals` dan `ledger_entries` sebelum dan sesudah menulis baris shadow terhadap PostgreSQL nyata; jumlahnya tidak berubah. Trigger append-only menolak UPDATE dan DELETE.
  - [~] Dashboard dan alert dasar tersedia dan teruji. **Sebagian:** 5 metrik shadow terekspos dan 3 alert lolos `promtool check rules` (SUCCESS, 11 rules). Dashboard Grafana belum dibuat, jadi AC ini belum penuh.

  **Status: PARTIAL** — Evidence: `docs/task-evidence/RH-008.md`.

  Sisa lingkup yang belum: dashboard Grafana, gerbang geofence zona beta per tahap rollout, dan pengukuran biaya tulis tabel shadow pada trafik puncak (butuh RH-007).

### RH-033: QA, E2E, dan evidence mobile (P0)

- **Kondisi saat ini:** Maestro baru mencakup login, register, onboarding, dan forgot password (`android-app-customer/maestro`). Belum ada E2E untuk pemesanan, alur driver, maupun komunikasi dua perangkat.
- **Lingkup:**
  1. **Flow Maestro baru:** pemesanan ride, batal, tawaran driver dan accept, PIN dan perjalanan, SOS, dan share trip.
  2. **Skenario dua pihak:** satu emulator customer dan satu emulator driver terhadap staging, atau simulator driver berbasis jejak GPS untuk dispatch dan perjalanan (hubungkan ke load test RH-007).
  3. **Ketahanan:** process death, offline lalu online, izin ditolak atau dicabut (lokasi, kamera, notifikasi, mikrofon), GPS mati, baterai hemat, jaringan lambat.
  4. **Aksesibilitas:** TalkBack, skala font besar, kontras, target sentuh. Mode gelap mengikuti `PARITY-2026-012`.
  5. **i18n:** kelengkapan string ID dan EN untuk layar ride di kedua aplikasi.
  6. **Perangkat:** minSdk proyek (26) sampai targetSdk (36), termasuk perangkat berspesifikasi rendah.
  7. Gunakan emulator dan Android tooling yang tersedia (`AGENTS.md` bagian 17). Lampirkan tangkapan layar atau rekaman sebagai evidence, hanya bila relevan.
- **Acceptance criteria:**
  - [ ] Semua flow Maestro baru lolos dan tersimpan di repo.
  - [ ] Skenario dua pihak lolos dari pemesanan sampai settlement, dan angka cocok dengan jurnal.
  - [ ] Hasil uji ketahanan terdokumentasi, kegagalan menjadi task perbaikan.
  - [ ] `make test` dan `make lint` hijau.

---

## Definition of Done paket

- [ ] Seluruh task (RH-007, RH-008, RH-033) berstatus `COMPLETE` dengan evidence, atau `PARTIAL`/`BLOCKED` dengan alasan dan langkah lanjutan yang spesifik.
- [ ] Semua acceptance criteria tiap task punya bukti test (bukan klaim).
- [ ] `make test` dan `make lint` hijau, serta `graphify update .` dijalankan setelah perubahan kode.
- [ ] Test regresi vertikal lain (paket, makanan, tambal ban, towing, agregator) lolos.
- [ ] Nilai yang masih `UNVERIFIED` dan pertanyaan terbuka dicatat di evidence.
- [ ] Laporan paket memakai format bagian 9 indeks (tabel status, daftar `UNVERIFIED`, pertanyaan terbuka).
