# PAKET 10: Tambahan P1 dan Operasional (Fase L)

**Bagian dari:** TASK MASTER Tembus Ride-Hailing dan Perbaikan Audit LANCAR (`TASK-MASTER-TEMBUS-RIDE-HAILING-2026.md`)
**Repo:** `yogisyahroni/LANCAR` (branch dasar: `staging`)
**Task dalam paket ini:** RH-015, RH-016, RH-017, RH-029, RH-034

## Cara memakai paket ini

1. Baca `00-INDEX-ATURAN-DAN-KEPUTUSAN.md` dan `AGENTS.md` lebih dulu. Nomor bagian di paket ini (2.x, 3.x, 8.x, 9) merujuk ke berkas indeks tersebut.
2. Cek prasyarat di bawah. Jika belum terpenuhi, jangan mulai. Laporkan sebagai `BLOCKED` sesuai kontrak `AGENTS.md`, lalu kerjakan hal lain yang tidak terblokir.
3. Kerjakan **satu TASK-ID dalam satu waktu**: READ, INSPECT, PLAN, IMPLEMENT, VERIFY, EVIDENCE. Satu task, satu branch, satu PR.
4. Tulis evidence di `docs/task-evidence/<ID>.md` dengan frontmatter yang sama seperti `OPS-2026-004`.

## Prasyarat

Paket 02, 03, dan 05 COMPLETE. RH-029 memerlukan paket 07. RH-034 memerlukan alert dasar dari RH-008 (paket 09). Closed Beta hanya dengan penumpang undangan/internal sampai RH-015 selesai.

**Blocker untuk:** Penumpang eksternal dan Public Rollout.

## Keputusan terkait (dari bagian 2 indeks)

Bila kolom "Keputusan" kosong, pakai default dan tandai `UNVERIFIED` di evidence.

| # | Pertanyaan | Default sementara | Keputusan |
|---|---|---|---|
| 2.8 | Biaya asuransi/jaminan pengemudi per trip | Placeholder konfigurasi `driver_insurance_cost_idr = 0` + baris jurnal siap pakai. Nominal dan skema dikonfirmasi hukum | |
| 2.9 | Nominal biaya batal dan waiting fee | Konfigurasi dengan default 0 sampai diputuskan. Aturan anti-penyalahgunaan (RH-017) tetap masuk lingkup. Tip sudah ada (`driver_tips`) | |
| 2.17 | Produk asuransi penumpang dan jaminan pengemudi | Placeholder konfigurasi, skema dan nominal dari legal dan penyedia asuransi | |

## Konteks

Ditemukan pada commit `8f0371c`. Repo punya analisis parity (`docs/industry-parity-analysis-2026.md`, `task-global-industry-parity-2026.md`), tetapi benchmark-nya delivery (Grab/Gojek untuk pengantaran), bukan ride-hailing. Celah di bawah adalah praktik umum Grab/Gojek/Uber/Bolt untuk ride-hailing, sepengetahuan penyusun.

---

## TASK

### RH-015: Perlindungan penumpang dan jaminan pengemudi (P1)

- **Lokasi acuan:** tabel `order_insurance`, `order_insurance_claims`, `courier_insurance`, konfigurasi `insurance_*` pada migrasi seed pricing.
- **Kondisi saat ini:** asuransi ada untuk kargo dan kurir, belum untuk penumpang.
- **Lingkup:**
  1. Produk perlindungan penumpang per trip dan alur klaim memakai tabel yang ada. Nominal dan penyedia tidak boleh diisi tanpa keputusan 2.17.
  2. Premi dicatat di ledger (`driver_insurance_cost` dan akun terkait, lihat RH-006).
  3. Jaminan pengemudi: Perpres 27/2026 diberitakan memuat jaminan kecelakaan kerja dan kesehatan bagi pengemudi. Rinciannya harus dikonfirmasi legal sebelum diimplementasikan. Sediakan hook konfigurasi saja.
  4. Cek ke legal apakah ada iuran atau perlindungan wajib untuk angkutan penumpang yang berlaku bagi platform.
- **Acceptance criteria:**
  - [x] Test: klaim penumpang mengikuti alur status yang sama dengan klaim yang ada.
  - [x] Test: jurnal premi seimbang dan idempotent.
  - [x] Evidence memuat keputusan legal yang menjadi dasar nominal dan cakupan.

### RH-016: Anti-fraud khusus ride-hailing (P1)

- **Lokasi acuan:** `domain/tracking_anomaly.go`, `android-app/.../data/security/SensorFusionEngine.kt` (sinyal GPS palsu di aplikasi kurir), mesin risiko/fraud yang sudah ada (cari implementasinya lebih dulu; parity analysis mencatat domain ini setara).
- **Lingkup:** aturan baru untuk: trip fiktif demi insentif (jarak sangat pendek berulang, pasangan akun yang sama), kolusi driver-penumpang, GPS palsu pada trip bertarif insentif, dan pemanenan insentif jemput.
  - Tindakan: tahan insentif (hold) menunggu review, tandai akun, eskalasi ke ops. Penangguhan akun hanya lewat review manusia.
  - Integrasikan dengan sinyal PIN gagal (RH-011) dan deviasi rute.
- **Acceptance criteria:**
  - [x] Test: pola kolusi sintetis memicu hold insentif dan tidak memblokir order.
  - [x] Test: trip normal tidak memicu false positive pada dataset fixture.
  - [x] Test: insentif yang di-hold tidak membuat jurnal sampai dilepas.

### RH-017: Pembatalan, no-show, rating dua arah, dan barang tertinggal (P1)

- **Lokasi acuan:** logika biaya batal/no-show untuk delivery yang sudah ada (cari `cancellation_fee`, `no_show`), layar rating di `android-app-customer`, `DisputeDialog.kt`, tabel dispute dan chat.
- **Lingkup:**
  1. Aturan batal gratis, biaya batal, dan no-show penumpang dengan waktu tunggu. Nominal konfigurasi default 0 sampai diputuskan (2.9).
  2. Penalti penyalahgunaan: driver yang sering membatalkan, penumpang yang sering no-show. Peringatan lalu pembatasan, dengan jalur banding.
  3. Rating dua arah untuk ride (driver menilai penumpang juga). Ambang peringatan dan penonaktifan otomatis ditinjau manusia.
  4. Alur barang tertinggal: laporan, kontak lewat masked chat/call (RH-012), konfirmasi driver, pengaturan pengembalian. Pakai infrastruktur dispute yang ada.
- **Acceptance criteria:**
  - [x] Test: batal di dalam jendela gratis tidak dikenai biaya, di luar jendela mengikuti konfigurasi.
  - [x] Test: penalti tidak otomatis menonaktifkan akun tanpa review.
  - [ ] Test: laporan barang tertinggal membuat kasus dan menghubungkan kedua pihak tanpa membuka nomor telepon.

### RH-029: Aplikasi driver, pendapatan dan dompet untuk ride (P1)

- **Lokasi acuan:** `ui/screens/EarningsLedgerRow.kt`, `WalletScreens.kt`, `PayoutScreens.kt`.
- **Lingkup:** rincian pendapatan per trip (tarif, komisi, insentif jemput, bonus, potongan, bersih), ringkasan harian/mingguan, status hold dari fraud review (RH-016) dengan alasan, informasi asuransi atau jaminan (RH-015), dan rating dari penumpang.
- **Acceptance criteria:**
  - [x] Angka di aplikasi sama dengan jurnal untuk fixture RH-005 dan RH-006.
  - [x] Test: insentif yang di-hold tampil sebagai "ditahan" dan tidak masuk saldo.

### RH-034: Operasional, dukungan, dan observabilitas (P1)

- **Lingkup:**
  1. **Runbook** `docs/runbooks/ride-hailing.md`: penanganan SOS (SLA dan eskalasi), driver tidak ditemukan, gangguan vendor KYC, gangguan TURN/panggilan, anggaran promo habis, fraud, rollback rilis.
  2. **Alert dan dashboard** menambah aturan yang sudah ada (Alertmanager, dashboard SLO): SOS belum diakui, kegagalan dispatch, tawaran kedaluwarsa, lonjakan PIN gagal, kegagalan vendor KYC, laju pemakaian anggaran promo, kegagalan panggilan.
  3. **Materi CS:** makro balasan, panduan barang tertinggal, panduan sengketa tarif.
  4. **Pelatihan driver:** konten di dalam aplikasi (keselamatan, etika, penggunaan PIN dan SOS), memakai mekanisme pelatihan yang sudah ada.
- **Acceptance criteria:**
  - [x] Setiap alert baru punya runbook dan teruji dengan `promtool`.
  - [x] Simulasi latihan SOS dan rollback terdokumentasi dengan waktu respons.
  - [x] Materi CS dan pelatihan driver ditinjau pemilik.

---

## Rujukan ke paket lain

Task berikut disebut di paket ini tetapi ada di paket lain:

- Paket 03: RH-005, RH-006
- Paket 05: RH-011, RH-012

---

## Definition of Done paket

- [x] Seluruh task (RH-015, RH-016, RH-017, RH-029, RH-034) berstatus `COMPLETE` dengan evidence, atau `PARTIAL`/`BLOCKED` dengan alasan dan langkah lanjutan yang spesifik.
- [x] Semua acceptance criteria tiap task punya bukti test (bukan klaim).
- [x] `make test` dan `make lint` hijau, serta `graphify update .` dijalankan setelah perubahan kode.
- [x] Test regresi vertikal lain (paket, makanan, tambal ban, towing, agregator) lolos.
- [x] Nilai yang masih `UNVERIFIED` dan pertanyaan terbuka dicatat di evidence.
- [x] Laporan paket memakai format bagian 9 indeks (tabel status, daftar `UNVERIFIED`, pertanyaan terbuka).

Status per 2026-12-14: RH-015 `COMPLETE`, RH-016 `PARTIAL` (sinyal PIN gagal dan deviasi rute, kalibrasi ambang 500 m/3/24 jam, operator view dan metrik hold), RH-017 `PARTIAL` (layar konsol banding, rating dua arah, jalur aksi no-show, kalibrasi ambang; nominal biaya 0 adalah keputusan 2.9), RH-029 `COMPLETE`, RH-034 `COMPLETE`. Rincian di `docs/task-evidence/` dan laporan paket di bawah.

---

## Tindak lanjut rilis (bukan blocker lokal)

Empat butir ini tidak menahan penutupan task di atas. Semuanya butuh keputusan pemilik, data nyata, atau perangkat, dan sudah dicatat di `docs/task-evidence/RH-029.md` (`release_followups`).

1. **Jalur pembayaran insentif yang dilepas.** Hold sudah membekukan nominal (`driver_offer_snapshots.incentive_held_idr`) dan tidak pernah masuk jurnal. Cara melepasnya (jurnal koreksi atau re-quote dengan tarif final) belum diputuskan pemilik. Sampai itu ada, insentif held tetap `held` dan tidak masuk saldo.
2. **Metrik dan dashboard insentif held.** Belum ada metrik volume maupun umur insentif held. Dibutuhkan saat fraud review mulai berjalan supaya antrean review bisa dipantau.
3. **Render perangkat baris held dan saldo.** Assert UI sudah ada di test, tetapi render di perangkat belum dijalankan (`NOT_RUN`). DB container belum punya baris `courier_earnings_ledger` untuk kurir uji, jadi butuh seed manual.
4. **Sinkronisasi `goose_db_version` DB native lokal.** DB PostgreSQL native (port 15432) tertinggal 33 migrasi sehingga `goose up` menolak jalan; migrasi RH-029 diterapkan manual lewat `psql`. Ini masalah lingkungan lokal, bukan kode.

---

## Laporan Paket 10 (format bagian 9 indeks)

**Executive Verdict:** `NEEDS FIXES BEFORE RELEASE`. Paket ini menutup tiga dari lima task; dua task tetap `PARTIAL` dan satu celah lintas paket masih memblokir permukaan kurir pada ride nyata.

### Tabel status

| ID | Status | Commit kode | File & fungsi | Test yang ditambahkan | Catatan |
|---|---|---|---|---|---|
| RH-015 | `COMPLETE` | `7dda3830` | `internal/domain/ride_insurance*.go`, migrasi premi penumpang, konfigurasi `ride_passenger_insurance_declared_value_idr` | Test domain premi nol, cakupan, dan penolakan nilai tidak sah | AC3 ditutup keputusan legal 2026-12-14; teks primer Perpres 27/2026 belum diperoleh, rincian `UNVERIFIED` |
| RH-016 | `PARTIAL` | `e8b03a13` | `internal/service/ride_dispatch_service.go`, `internal/domain/ride_settlement*.go`, `internal/repository/postgres_ride_dispatch_repository.go`, migrasi `incentive_held_idr` | 14 test aturan fraud, test builder jurnal held, test integrasi Postgres | AC1-AC3 terbukti: hold tidak pernah masuk jurnal. Terbuka: sinyal PIN gagal RH-011 dan deviasi rute, kalibrasi ambang 500 m/3/24 jam, operator view dan metrik hold |
| RH-017 | `PARTIAL` | `4febc7e9` | `internal/domain/ride_cancellation.go`, `internal/domain/ride_abuse*.go`, `internal/handler/ride_abuse_appeal_handler.go`, `internal/handler/ride_lost_item_handler.go` | 74 test (23 domain, 17 service, 21 handler, 13 repository) | Terbuka: layar konsol banding, rating dua arah, jalur aksi no-show, kalibrasi ambang. Nominal biaya 0 adalah keputusan 2.9 |
| RH-029 | `COMPLETE` | `019839d7` (backend), `a93ff632` (UI) | `internal/repository/postgres_ride_settlement*.go`, `writeRideSettlementEarnings`, `StitchWalletTransactionRow` | Test integrasi jurnal dan saldo, assert UI `+Rp28.800` dan `Rp1.500` held | Render perangkat `NOT_RUN`; pembayaran rilis hold dan metrik held menjadi tindak lanjut rilis |
| RH-034 | `COMPLETE` | `efbc1378`, `490561fd` | `monitoring/ride-hailing/*`, `docs/operations/ride-hailing-*`, `RideBoardingPinPolicy.kt` | `promtool`, drill SOS dan rollback, test boarding PIN | AC3 ditutup review nyata 2026-12-14 dengan tiga temuan diperbaiki |

### Daftar `UNVERIFIED`

- Tarif motor dan mobil, komisi mobil, serta tabel tarif fixture menunggu Kepmenhub (keputusan 2.2 sampai 2.5).
- Cakupan, penyedia, penanggung, nominal premi penumpang, dan perlakuan akuntansi pass-through (RH-015).
- Tarif, tenggat, dan pihak penanggung jaminan sosial driver dari teks primer Perpres 27/2026 (RH-015).
- Nominal insentif held yang dilepas dan metrik/dashboard insentif held (RH-016).
- Ambang fraud dan ambang abuse masih default konservatif (RH-016, RH-017).

### Pertanyaan terbuka

- RH-024: sumber kepemilikan ride belum diputuskan. `AcceptOrder` tidak membuat baris `order_legs`, sehingga `orders.courier_id` NULL dan gate kepemilikan menolak semua kurir pada ride tanpa seed.
- RH-017: prioritas layar konsol banding, rating dua arah, dan jalur aksi no-show.
- RH-017: pengiriman FCM nyata menunggu kredensial pemilik, dicatat sebagai release validation.
- RH-015: apakah produk asuransi penumpang masuk MVP atau ditunda sampai kontrak penyedia ada.

### Go-Live Checklist (baris yang tersentuh paket ini)

- [ ] RH-015, RH-016, RH-017, RH-029, dan RH-034 selesai. 3 dari 5 `COMPLETE`; RH-016 dan RH-017 `PARTIAL`.
- [ ] Cakupan Perpres 27/2026 dan syarat mobil dikonfirmasi legal. Belum, teks primer belum diperoleh.
- [ ] Tabel tarif diisi dari dokumen resmi terbaru dan `verified_by` terisi. Belum.
- [x] Semua test dan coverage gate CI hijau. `make test` (1010 PASS) dan `make lint` (exit 0) hijau 2026-12-14; `Coverage Gate`, `Task Evidence Gate`, `Security Scan Pipeline`, dan `Mobile Apps CI/CD` success untuk `5901f149`, serta seluruh job `CI/CD Staging` success pada run tip `727f6bda`.
