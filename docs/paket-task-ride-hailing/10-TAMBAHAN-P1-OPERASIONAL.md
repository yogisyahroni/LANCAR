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
  - [ ] Evidence memuat keputusan legal yang menjadi dasar nominal dan cakupan.

### RH-016: Anti-fraud khusus ride-hailing (P1)

- **Lokasi acuan:** `domain/tracking_anomaly.go`, `android-app/.../data/security/SensorFusionEngine.kt` (sinyal GPS palsu di aplikasi kurir), mesin risiko/fraud yang sudah ada (cari implementasinya lebih dulu; parity analysis mencatat domain ini setara).
- **Lingkup:** aturan baru untuk: trip fiktif demi insentif (jarak sangat pendek berulang, pasangan akun yang sama), kolusi driver-penumpang, GPS palsu pada trip bertarif insentif, dan pemanenan insentif jemput.
  - Tindakan: tahan insentif (hold) menunggu review, tandai akun, eskalasi ke ops. Penangguhan akun hanya lewat review manusia.
  - Integrasikan dengan sinyal PIN gagal (RH-011) dan deviasi rute.
- **Acceptance criteria:**
  - [ ] Test: pola kolusi sintetis memicu hold insentif dan tidak memblokir order.
  - [ ] Test: trip normal tidak memicu false positive pada dataset fixture.
  - [ ] Test: insentif yang di-hold tidak membuat jurnal sampai dilepas.

### RH-017: Pembatalan, no-show, rating dua arah, dan barang tertinggal (P1)

- **Lokasi acuan:** logika biaya batal/no-show untuk delivery yang sudah ada (cari `cancellation_fee`, `no_show`), layar rating di `android-app-customer`, `DisputeDialog.kt`, tabel dispute dan chat.
- **Lingkup:**
  1. Aturan batal gratis, biaya batal, dan no-show penumpang dengan waktu tunggu. Nominal konfigurasi default 0 sampai diputuskan (2.9).
  2. Penalti penyalahgunaan: driver yang sering membatalkan, penumpang yang sering no-show. Peringatan lalu pembatasan, dengan jalur banding.
  3. Rating dua arah untuk ride (driver menilai penumpang juga). Ambang peringatan dan penonaktifan otomatis ditinjau manusia.
  4. Alur barang tertinggal: laporan, kontak lewat masked chat/call (RH-012), konfirmasi driver, pengaturan pengembalian. Pakai infrastruktur dispute yang ada.
- **Acceptance criteria:**
  - [ ] Test: batal di dalam jendela gratis tidak dikenai biaya, di luar jendela mengikuti konfigurasi.
  - [ ] Test: penalti tidak otomatis menonaktifkan akun tanpa review.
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
  - [ ] Materi CS dan pelatihan driver ditinjau pemilik.

---

## Rujukan ke paket lain

Task berikut disebut di paket ini tetapi ada di paket lain:

- Paket 03: RH-005, RH-006
- Paket 05: RH-011, RH-012

---

## Definition of Done paket

- [ ] Seluruh task (RH-015, RH-016, RH-017, RH-029, RH-034) berstatus `COMPLETE` dengan evidence, atau `PARTIAL`/`BLOCKED` dengan alasan dan langkah lanjutan yang spesifik.
- [ ] Semua acceptance criteria tiap task punya bukti test (bukan klaim).
- [ ] `make test` dan `make lint` hijau, serta `graphify update .` dijalankan setelah perubahan kode.
- [ ] Test regresi vertikal lain (paket, makanan, tambal ban, towing, agregator) lolos.
- [ ] Nilai yang masih `UNVERIFIED` dan pertanyaan terbuka dicatat di evidence.
- [ ] Laporan paket memakai format bagian 9 indeks (tabel status, daftar `UNVERIFIED`, pertanyaan terbuka).

Status per 2026-12-14: RH-015 `BLOCKED` (keputusan legal asuransi), RH-016 `PARTIAL` (nominal hold), RH-017 `PARTIAL` (nominal biaya nol dan antrean banding), RH-029 `COMPLETE` (kedua AC terbukti), RH-034 `PARTIAL` (AC1 dan AC2 terbukti, AC3 menunggu tinjauan pemilik). Rincian di `docs/task-evidence/`.
