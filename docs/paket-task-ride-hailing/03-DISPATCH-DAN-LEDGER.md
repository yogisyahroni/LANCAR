# PAKET 03: Dispatch, Snapshot Tawaran, dan Ledger (Fase E)

**Bagian dari:** TASK MASTER Tembus Ride-Hailing dan Perbaikan Audit LANCAR (`TASK-MASTER-TEMBUS-RIDE-HAILING-2026.md`)
**Repo:** `yogisyahroni/LANCAR` (branch dasar: `staging`)
**Task dalam paket ini:** RH-005, RH-006

## Cara memakai paket ini

1. Baca `00-INDEX-ATURAN-DAN-KEPUTUSAN.md` dan `AGENTS.md` lebih dulu. Nomor bagian di paket ini (2.x, 3.x, 8.x, 9) merujuk ke berkas indeks tersebut.
2. Cek prasyarat di bawah. Jika belum terpenuhi, jangan mulai. Laporkan sebagai `BLOCKED` sesuai kontrak `AGENTS.md`, lalu kerjakan hal lain yang tidak terblokir.
3. Kerjakan **satu TASK-ID dalam satu waktu**: READ, INSPECT, PLAN, IMPLEMENT, VERIFY, EVIDENCE. Satu task, satu branch, satu PR.
4. Tulis evidence di `docs/task-evidence/<ID>.md` dengan frontmatter yang sama seperti `OPS-2026-004`.

## Prasyarat

Paket 02 COMPLETE. AUD-005 dan AUD-006 (paket 01) COMPLETE. AUD-002 (accept atomik) wajib selesai.

**Blocker untuk:** Closed Beta. Paket 07 (tawaran driver) dan 09 (shadow mode) bergantung pada paket ini.

## Keputusan terkait (dari bagian 2 indeks)

Bila kolom "Keputusan" kosong, pakai default dan tandai `UNVERIFIED` di evidence.

| # | Pertanyaan | Default sementara | Keputusan |
|---|---|---|---|
| 2.1 | Batas komisi platform untuk motor | `commission_rate_motor <= 8%` (validasi keras di config) | Diputuskan pemilik 2026-12-06: angka tidak dikunci, dikelola admin sebagai konfigurasi ber-versi. Rincian di `00-INDEX-ATURAN-DAN-KEPUTUSAN.md` baris 2.1. |
| 2.6 | Sumber dana bonus jemput | `PROMO_BUDGET` dengan cap bulanan. `CUSTOMER_SURCHARGE` **tidak** diaktifkan | Diputuskan pemilik 2026-12-06: `PROMO_BUDGET` bercap, cap diatur admin ber-versi; pemakaian `used_idr` dijadwalkan ke paket berikutnya. Rincian di `00-INDEX` baris 2.6. |
| 2.7 | Komisi tak boleh di bawah floor: berlaku pada komisi yang diakui, atau pada komisi dikurangi biaya promo | Pada **komisi yang diakui** (promo adalah pos beban terpisah dengan cap anggaran) | Diputuskan pemilik 2026-12-06: berlaku pada komisi yang diakui. Rincian di `00-INDEX` baris 2.7. |
| 2.8 | Biaya asuransi/jaminan pengemudi per trip | Placeholder konfigurasi `driver_insurance_cost_idr = 0` + baris jurnal siap pakai. Nominal dan skema dikonfirmasi hukum | Belum diputuskan. Default placeholder `0` tetap berlaku dan ditandai `UNVERIFIED`. |

## Lampiran: definisi domain (salinan bagian 3)

#### 3.1 Kelas layanan (`service_class`)

Kelas diturunkan dari **atribut kendaraan**, bukan daftar merek. Model contoh di bawah hanya ilustrasi untuk test dan seed katalog, bukan whitelist.

| Kode | Kategori | Contoh kendaraan | Aturan atribut (konfigurasi) | Posisi tarif dalam rentang | Aktif di MVP |
|---|---|---|---|---|---|
| `RH_MOTOR_HEMAT` | Motor Hemat | Bebek/matic kecil: Honda Supra X 125, Revo, BeAT; Yamaha Jupiter Z, Mio | `vehicle_type=MOTOR`, `powertrain=ICE`, `engine_cc < 150` | 0% (batas bawah) | Ya |
| `RH_MOTOR_NYAMAN` | Motor Nyaman | Matic besar: Honda PCX 160, Vario 160, ADV 160; Yamaha NMAX, Aerox | `MOTOR`, `ICE`, `engine_cc >= 150` | 100% (batas atas) | Ya |
| `RH_MOTOR_EV` | Motor Listrik (Go Green) | Gesits, Polytron Fox-R, United E-Motor, Viar, Alva One, Honda EM1 e: | `MOTOR`, `powertrain=EV` | Dalam rentang, tidak di bawah batas bawah | Tidak |
| `RH_CAR_HEMAT` | Mobil Hemat | LCGC: Toyota Agya, Daihatsu Ayla, Honda Brio Satya, Suzuki Karimun Wagon R | `CAR`, `ICE`, 4–5 kursi, `tier_hint=HEMAT` | Batas bawah rentang mobil | Tidak |
| `RH_CAR_NYAMAN` | Mobil Nyaman | Avanza, Xenia, Veloz, Xpander, Ertiga, Rush, Raize | `CAR`, 6–7 kursi atau SUV kecil, `tier_hint=NYAMAN` | Tengah rentang | Tidak |
| `RH_CAR_XL` | Mobil XL | Innova Reborn/Zenix, Stargazer | `CAR`, 7 kursi lega, `tier_hint=XL` | Atas rentang | Tidak |
| `RH_CAR_EV` | Mobil Listrik | Wuling Air ev/Binguo, BYD Dolphin/Atto 3/M6, Hyundai Ioniq 5, VinFast VF 5 | `CAR`, `powertrain=EV` | Sesuai rentang mobil | Tidak |

Kelas Premium (Alphard, Camry, dan sejenisnya) **tidak** termasuk dan ditunda sampai ada data permintaan.

Contoh model berasal dari pengetahuan pasar sampai pertengahan 2026. Katalog harus bisa diperbarui admin tanpa deploy.

#### 3.2 Aturan penting tarif

- **Motor:** harga terkunci dalam rentang sempit per zona. Diferensiasi antar kelas motor lewat **posisi tarif** dan **layanan**, bukan pengali besar.
- **Mobil:** rentang lebar, diferensiasi harga lebih leluasa.
- `per_km = min_per_km + (max_per_km - min_per_km) * position_pct` (hitung dengan `big.Rat`, bulatkan half up ke Rupiah).
- Tarif minimal untuk 4 km pertama juga berupa rentang. Posisi yang sama dipakai untuk memilih nilainya.
- Quote **ditolak** bila hasil akhir berada di luar rentang tabel tarif.

#### 3.3 Tabel tarif (`tariff_bands`), nilai fixture

Semua nilai berikut **`UNVERIFIED`**. Berasal dari pemberitaan tentang KP 667/2022. Sumber lain menyebut Zona II Rp2.650–2.750/km, sehingga wajib diganti dari dokumen resmi Kemenhub terbaru (termasuk bila sudah ada revisi).

| `vehicle_type` | Zona | `min_per_km` | `max_per_km` | Biaya minimal 4 km pertama |
|---|---|---|---|---|
| MOTOR | I (Sumatera, Bali, Jawa non-Jabodetabek) | 2000 | 2500 | 8000–10000 |
| MOTOR | II (Jabodetabek) | 2550 | 2800 | 10200–11200 |
| MOTOR | III (Kalimantan, Sulawesi, Nusa Tenggara, Maluku, Papua) | 2300 | 2750 | 9200–11000 |
| CAR | (belum ada angka resmi tervalidasi) | | | wajib diisi dari dokumen resmi |

Kolom wajib: `effective_from`, `effective_to`, `source_ref` (URL/nomor keputusan), `verified_by`, `verified_at`.

---

## TASK

### RH-005: Dispatch, precedence, dan snapshot tawaran driver

- **Lokasi acuan:** `internal/service/order_matching.go` (`courierAvailableForMatching`, `AcceptOrder`), `domain/tracking_anomaly.go`, `internal/featureflags/reader.go`.
- **Masalah di kode saat ini yang harus dikoreksi, bukan dipakai ulang:** logika kurir sibuk mengukur jarak dari GPS live, mensyaratkan sisa waktu **minimal** 15 menit, dan fail-open saat error. Semuanya berlawanan dengan kebutuhan chained dispatch.
- **Lingkup:**
  1. Kandidat dispatch hanya driver `VERIFIED`, `can_ride`, kelas cocok, status tersedia (fail-closed).
  2. Fungsi murni `EvaluateDispatchMode(input) -> {mode, distance_basis, ...}` dengan urutan **tetap dan eksklusif**:
     - **P1 `CHAINED`:** driver sedang order aktif, **titik drop-off akhir** order aktif berjarak `<= chain_max_dropoff_to_pickup_km` dari pickup baru (jarak rute dari server), sisa waktu order aktif `<= chain_max_remaining_minutes`. Insentif threshold **nol**.
     - **P2 `THRESHOLD_PICKUP`:** bukan P1, dan jarak driver ke pickup **pada saat tawaran dibuat** `> pickup_threshold_km`.
     - **P3 `STANDARD`:** selain itu.
  3. Chained berupa **reservasi**, bukan tumpang tindih: order baru aktif setelah order aktif selesai, dengan TTL `chain_reservation_ttl_seconds`. Bila order aktif dibatalkan, molor melewati batas, atau drop-off berubah, reservasi dilepas dan order di-dispatch ulang. Driver tidak pernah membawa penumpang dan paket sekaligus. ETA customer harus memasukkan sisa waktu order aktif.
  4. Tabel baru `driver_offer_snapshots`, **immutable**, unik pada (`order_id`, `driver_id`, `offer_seq`). Menyimpan: `dispatch_mode`, jarak jemput dan basisnya (`chain_dropoff` atau `live_gps_at_offer`), `pickup_incentive_amount`, `funding_source`, `platform_commission_amount`, `driver_net_payout`, versi konfigurasi, serta cap dan floor yang berlaku. Snapshot menjadi **final saat accept**.
  5. Formula insentif P2 (semua `int64`):
     - `C0 = F * commission_rate` (round half up)
     - `I0 = min(pickup_incentive_rate_per_km * max(0, km_jemput - threshold), max_subsidy_per_order)`
     - `take_from_commission = min(I0, C0 - floor_amount)` (tidak boleh negatif)
     - `remainder = I0 - take_from_commission`, dibiayai `PROMO_BUDGET` bila saldo cukup, bila tidak maka insentif dipotong sebesar sisa yang tidak terbiayai
     - `C = C0 - take_from_commission` (komisi yang diakui, tidak di bawah floor)
     - `driver_net_payout = F - C + promo_funded`
  6. Jarak jemput **terkunci** di snapshot saat tawaran. Pergeseran posisi driver sesudahnya tidak mengubah angka. Validasi kewajaran koordinat dan loncatan lokasi memakai `tracking_anomaly.go`.
  7. Accept memakai jalur atomik hasil AUD-002 (`TransitionOrder`) dan idempotency key.
- **Acceptance criteria:**
  - [x] Test tabel precedence: tiap kombinasi (chained eligible atau tidak × jarak di atas atau bawah threshold) menghasilkan tepat satu `dispatch_mode`.
  - [x] Test: order `CHAINED` tidak pernah mendapat insentif threshold.
  - [x] Test: posisi driver berubah setelah tawaran, snapshot tidak berubah.
  - [x] Test: `driver_net_payout` dan komisi tidak pernah negatif, komisi tidak pernah di bawah floor, subsidi tidak melebihi cap.
  - [x] Test: reservasi chained dilepas saat order aktif dibatalkan atau melewati TTL.
  - [x] Test: error baca status driver, driver tidak masuk kandidat (fail-closed).

  Bukti: `docs/task-evidence/RH-005.md`. Test `TestEvaluateDispatchModePrecedence` (tabel kombinasi, tepat satu mode), `TestComputePickupIncentiveChainedHasNoIncentive` (insentif chained nol), `TestBuildOfferSnapshot_LocksDistanceAtOfferTime` (posisi berubah, snapshot tetap), `TestRideOfferSnapshotValidateRejectsInconsistentPayout` + `TestComputePickupIncentiveRespectsSubsidyCap` + `TestComputePickupIncentiveExtremeInputsStayBounded` (tidak negatif, floor, cap), `TestReleaseChainedReservationsForDriverReleasesOtherOrders` + `TestExpireReservationsReportsAffectedRows` (reservasi dilepas), `TestCourierAvailableForMatching_RideChainedGateFailsClosed` + `TestCourierAvailableForMatching_FailsClosedOnRepositoryError` (fail-closed). ETA customer chained dibuktikan `npx jest src/services/onDemandTracking.test.ts` 9/9 lulus.

**Contoh fixture insentif (bukan klaim hukum):** `F=30000`, `commission_rate=8%` → `C0=2400`. Floor 4% → `floor_amount=1200`. Jemput 3 km, threshold 1,5 km, tarif Rp1.000/km → `I0=1500`. `take_from_commission=min(1500, 2400-1200)=1200`, `remainder=300` (dari promo). `C=1200`. `driver_net_payout = 30000 - 1200 + 300 = 29100`.

### RH-006: Settlement dan ledger

- **Lokasi acuan:** `database/migrations/20260710000002_finance_ledger_system.sql`, `20260908000021_multi_currency_money_tax_fx_settlement.sql`, `payment-service/internal/service/wallet_service.go` (pola jurnal dan transaksi).
- **Lingkup:**
  - Satu jurnal seimbang per order selesai, `idempotency_key = "settle:<order_id>"`, `reference_id` ke order. Penyelesaian ganda tidak boleh menggandakan jurnal.
  - Akun baru: `pickup_incentive_expense` (beban promo) dan, bila perlu, `driver_insurance_cost` (placeholder 2.8, produk asuransi lihat RH-015). **Jangan** mencampur insentif ke akun komisi.
  - Baris pajak mengikuti pembangun jurnal pajak yang sudah ada, jangan menulis ulang logika pajak.
  - Angka di aplikasi customer, aplikasi driver, snapshot, dan jurnal **harus identik**.
  - Mutasi saldo wallet driver di transaksi yang sama dengan jurnal. Tidak ada mutasi saldo tanpa baris ledger.
- **Contoh jurnal (fixture RH-005):**
  - Debit penerimaan customer: 30.000
  - Debit `pickup_incentive_expense`: 300
  - Kredit utang ke driver: 29.100
  - Kredit pendapatan komisi: 1.200
  - Total debit = total kredit = 30.300
- **Acceptance criteria:**
  - [x] Test: jurnal seimbang untuk semua mode (`STANDARD`, `CHAINED`, `THRESHOLD_PICKUP`) dan semua kelas aktif.
  - [x] Test: dua kali settle order yang sama menghasilkan satu jurnal dan satu mutasi saldo.
  - [x] Test: rekonsiliasi snapshot, jurnal, dan saldo wallet cocok.
  - [x] Test: tidak ada jalur yang menulis saldo tanpa ledger.

  Bukti: `docs/task-evidence/RH-006.md`. Test integrasi PostgreSQL nyata `TestRideSettlementBooksBalancedJournalAndReplays` subtest `standard`, `threshold_pickup`, `chained`, `car_standard` (kelas CAR), `zero_payout`: `totalDebit == totalCredit == fare + promo`, replay mengembalikan jurnal yang sama tanpa kredit ganda, saldo wallet `before + payout == after`, `COUNT(*)` jurnal `settle:<order_id>` = 1. `TestRideSettlementRejectsMissingSnapshot` membuktikan order ride tanpa snapshot finalized ditolak dengan `ErrTransitionLedgerRequired` dan tidak membukukan jurnal. `rg -n --glob "*.go" "courier_wallets" internal/` menemukan hanya satu jalur tulis (`INSERT`/`UPDATE`) di `postgres_ride_settlement_repository.go`. Fixture RH-005 cocok persis: debit 30.000 + 300, kredit 29.100 + 1.200, total 30.300.

---

## Rujukan ke paket lain

Task berikut disebut di paket ini tetapi ada di paket lain:

- Paket 01: AUD-002
- Paket 10: RH-015

---

## Definition of Done paket

- [x] Seluruh task (RH-005, RH-006) berstatus `COMPLETE` dengan evidence, atau `PARTIAL`/`BLOCKED` dengan alasan dan langkah lanjutan yang spesifik.
  - Bukti: `docs/task-evidence/RH-005.md` dan `docs/task-evidence/RH-006.md`, keduanya `status: COMPLETE` dengan REALITY-2026-003 dan REALITY-2026-011 PASS.
- [x] Semua acceptance criteria tiap task punya bukti test (bukan klaim).
  - Bukti: 6 acceptance RH-005 dan 4 acceptance RH-006 dipetakan ke test yang benar-benar dijalankan, output mentah ada di kedua evidence.
- [x] `make test` dan `make lint` hijau, serta `graphify update .` dijalankan setelah perubahan kode.
  - Bukti: `make lint` LINT_EXIT=0 dan line budget BUDGET_EXIT=0. Target `make test` gagal di `Makefile:92` karena bash tidak menemukan `npm` di PATH Windows (bukan kegagalan test), jadi test dibuktikan langsung: `go test ./...` TEST_EXIT=0 untuk seluruh paket order-service, `npx tsc --noEmit` TSC_EXIT=0, `npx jest src/services/onDemandTracking.test.ts` 9/9 lulus, dan test integrasi PostgreSQL `TestRideSettlement*` PASS. `graphify update .` + export vault dijalankan setelah commit paket.
- [x] Test regresi vertikal lain (paket, makanan, tambal ban, towing, agregator) lolos.
  - Bukti: `ENVIRONMENT=test go test ./... -count=1` di order-service mencakup seluruh paket domain, service, handler, dan repository vertikal lain tanpa kegagalan. Cabang settlement ride hanya aktif untuk `category == ride_hailing` dan `TargetStatus == completed`.
- [x] Nilai yang masih `UNVERIFIED` dan pertanyaan terbuka dicatat di evidence.
  - Bukti: kedua evidence memuat `release_followups` dan bagian `Unproven / Remaining`: komisi 8%, floor 4%, tarif jemput Rp1.000/km, threshold 1,5 km, cap subsidi, promo `used_idr`, asuransi placeholder 0, dan feature flag ride yang masih mati.
- [x] Laporan paket memakai format bagian 9 indeks (tabel status, daftar `UNVERIFIED`, pertanyaan terbuka).
  - Bukti: laporan akhir PAKET 03 dijawab di sesi dengan tabel status RH-005/RH-006, daftar `UNVERIFIED`, dan pertanyaan terbuka.
