# INDEKS, ATURAN, DAN KEPUTUSAN: Paket Task Tembus Ride-Hailing dan Perbaikan Audit LANCAR

**Repo:** `yogisyahroni/LANCAR` (branch dasar: `staging`)
**Baseline:** audit statis pada commit `ae79849`. Temuan KYC, parity, mobile, dan celah ride-hailing diperiksa pada commit `8f0371c` (29 November 2026).
**Sumber lengkap:** `TASK-MASTER-TEMBUS-RIDE-HAILING-2026.md` — **berkas ini tidak ada di repo**
(diperiksa 2026-12-10: `find . -name "TASK-MASTER-TEMBUS*"` tidak menghasilkan apa pun, dan
tidak ada di riwayat `git log --all --diff-filter=D`). Paket `00`–`11` di direktori ini adalah
turunannya dan menjadi **acuan tertinggi yang dapat ditelusuri** sampai berkas master dipulihkan.

Aturan penyelesaian selisih, berlaku sampai master pulih:

1. Bila paket dan evidence berbeda, **evidence yang berlaku**, karena evidence memuat hasil
   eksekusi sedangkan paket memuat rencana.
2. Bila paket dan audit kode berbeda, **kode yang berlaku**, dan berkas paket disusulkan
   dengan tanggal perubahan.
3. Setiap penyusulan dicatat di tabel status berkas yang bersangkutan, bukan dihapus diam-diam.

Penyusulan yang sudah dilakukan: `06-APLIKASI-CUSTOMER.md` (RH-023/RH-025 → `COMPLETE`),
`05-IDENTITAS-KESELAMATAN-PANGGILAN.md` (checkbox DoD dipisah per task), dan berkas ini.

## Cara memakai

1. Isi tabel keputusan terbuka (bagian 2) lebih dulu. Default tetap berlaku bila kolom dibiarkan kosong.
2. Berikan **satu paket** per agent per waktu, bersama berkas ini dan `AGENTS.md`.
3. Pakai prompt pembuka di bawah. Ganti `<NN>` dengan nomor paket.
4. Setelah paket selesai, tinjau manual (terutama jalur finansial, dispatch, dan identitas), lalu centang statusnya di tabel peta paket.

### Prompt pembuka untuk agent

```
Kerjakan PAKET <NN> dari repo LANCAR (branch dasar: staging).

1. Baca 00-INDEX-ATURAN-DAN-KEPUTUSAN.md, berkas paket <NN>, dan AGENTS.md.
2. Periksa prasyarat paket. Jika ada yang belum COMPLETE, laporkan BLOCKED dan kerjakan
   hal lain yang tidak terblokir.
3. Satu TASK-ID dalam satu waktu: READ, INSPECT, PLAN, IMPLEMENT, VERIFY, EVIDENCE.
   Satu task = satu branch = satu PR.
4. Verifikasi isi file dan path yang disebut di dokumen sebelum mengubah apa pun.
   Dokumen ini berasal dari audit statis dan bisa meleset.
5. Jangan menebak keputusan bisnis atau hukum: pakai default yang tertera, tandai
   UNVERIFIED, dan catat sebagai pertanyaan terbuka.
6. Tulis evidence di docs/task-evidence/<ID>.md dan laporkan sesuai format bagian 9.
```

## Peta paket

| Paket | Berkas | Isi | Task | Blocker untuk | Status |
|---|---|---|---|---|---|
| 01 | `01-PERBAIKAN-AUDIT-INTI.md` | Perbaikan Audit Inti (Fase A dan B) | AUD-001, AUD-002, AUD-003, AUD-004, AUD-005, AUD-006 | Closed Beta. RH-003 dan seterusnya di paket 02 menunggu AUD-001 sampai AUD-003. | 6/6 COMPLETE |
| 02 | `02-FONDASI-RIDE-BACKEND.md` | Fondasi Ride Backend: konfigurasi, katalog, vertikal, tarif (Fase C dan D) | RH-001, RH-002, RH-003, RH-004, RH-013 | Closed Beta. Paket 03, 04, dan 05 bergantung pada paket ini. | 5/5 COMPLETE |
| 03 | `03-DISPATCH-DAN-LEDGER.md` | Dispatch, Snapshot Tawaran, dan Ledger (Fase E) | RH-005, RH-006 | Closed Beta. Paket 07 (tawaran driver) dan 09 (shadow mode) bergantung pada paket ini. | 2/2 COMPLETE |
| 04 | `04-SPEC-UX-API-DAN-ENDPOINT-MOBILE.md` | Spesifikasi UX, Kontrak API, dan Endpoint Mobile (Fase F) | RH-020, RH-021 | Closed Beta. RH-020 sudah disetujui pemilik proyek 2026-12-09, jadi paket 06, 07, dan 08 tidak lagi menunggu persetujuan RH-020. | 2/2 COMPLETE |
| 05 | `05-IDENTITAS-KESELAMATAN-PANGGILAN.md` | Identitas Driver, Keselamatan Penumpang, Panggilan, Batas Jam (Fase G) | RH-010, RH-011, RH-012, RH-014 | Closed Beta. Paket 06 (RH-025), 07 (RH-026, RH-028), dan 08 (RH-030) bergantung pada paket ini. | 3 COMPLETE, 1 PARTIAL |
| 06 | `06-APLIKASI-CUSTOMER.md` | Aplikasi Customer Android (Fase H) | RH-022, RH-023, RH-024, RH-025 | Closed Beta. | 3 COMPLETE, 1 BLOCKED |
| 07 | `07-APLIKASI-DRIVER.md` | Aplikasi Driver Android (Fase I) | RH-026, RH-027, RH-028 | Closed Beta. | 3 PARTIAL |
| 08 | `08-ADMIN-DASHBOARD-DAN-RILIS.md` | Admin Dashboard dan Rilis (Fase J) | RH-030, RH-032 | Closed Beta. | 1 COMPLETE, 1 PARTIAL |
| 09 | `09-ANTIGAMING-ROLLOUT-QA-E2E.md` | Anti-gaming, Rollout, dan QA E2E (Fase K) | RH-007, RH-008, RH-033 | Closed Beta. | 1 COMPLETE, 1 PARTIAL |
| 10 | `10-TAMBAHAN-P1-OPERASIONAL.md` | Tambahan P1 dan Operasional (Fase L) | RH-015, RH-016, RH-017, RH-029, RH-034 | Penumpang eksternal dan Public Rollout. | 2 COMPLETE, 3 PARTIAL |
| 11 | `11-VERIFIKASI-AKHIR-DAN-PERAPIHAN.md` | Verifikasi Akhir dan Perapihan (Fase M dan N) | AUD-007, AUD-008, AUD-009, RH-009, RH-018, RH-031 | Public Rollout. | 3 COMPLETE, 3 PARTIAL |

### Ringkasan progres (diperbarui 2026-12-14)

Total **42 task**: `AUD-001..009` (9) + `RH-001..034` (33, `RH-019` tidak dipakai).
Status kanonis (dihitung 2026-12-16 dari `status:` pada 42 berkas `docs/task-evidence/`):
**29 `COMPLETE` · 12 `PARTIAL` · 1 `BLOCKED` · 0 belum dimulai**.

Catatan: empat berkas memakai status berkualifikasi (`COMPLETE (server-side) …`) yang dihitung
sebagai `COMPLETE`, dan satu memakai `PARTIAL (server-side complete) …` yang dihitung sebagai
`PARTIAL`. Hitungan ini berasal dari berkas evidence, bukan dari tabel mana pun.

| Paket | Status | Catatan verifikasi |
|---|---|---|
| 01 | 6/6 COMPLETE | AUD-001..006 `COMPLETE`, evidence lengkap. |
| 02 | 5/5 COMPLETE | RH-001/002/003/004/013 `COMPLETE`. Band tarif motor masih fixture Zona II (`UNVERIFIED`). |
| 03 | 2/2 COMPLETE | RH-005/006 `COMPLETE`, termasuk jurnal seimbang 5 subtest. |
| 04 | 2/2 COMPLETE | RH-020/021 `COMPLETE`; kontrak disetujui owner 2026-12-09. |
| 05 | 3 COMPLETE, 1 PARTIAL | RH-012 `PARTIAL` (bukti TURN jaringan seluler ditunda owner, dilacak `docs/DEVICE_TEST_BACKLOG.md` 1.1-1.4). RH-010/011/014 `COMPLETE`. |
| 06 | 3 COMPLETE, 1 BLOCKED | RH-024 `BLOCKED` (2026-12-14): celah kepemilikan status ride ditutup di backend (`ride_status_gate.go`, 13 kasus gate), timeout pencarian ride berakhir `cancelled_no_driver` lewat `TransitionOrder` (2 test worker + 2 test service), `go build`/`go test`/`make lint` hijau; tidak ada pekerjaan kode lokal tersisa. Acuan AC2 (pemulihan ride aktif C16) dan AC3 (perjalanan penuh lewat UI dengan driver uji) menunggu lingkungan uji dengan flag dan zona ride aktif plus driver uji — keputusan pemilik. RH-022/023/025 `COMPLETE`. |
| 07 | 3 PARTIAL | **Dimulai 2026-12-10.** Domain + layar + integrasi selesai: state machine ride (`CourierFlow.kt`, 14 test), kebijakan tawaran (`RideOfferPolicy`, 21 test) + pemetaan payload (6 test), kapabilitas + masking NIK (`RideCapabilityPolicy`, 18 test), dan tiga layar Compose (`RideFlowScreen`, `RideOfferScreen`+dialog, `RideApplicationScreen`) yang diuji di emulator Pixel_5_kurir dengan **22 test instrumentasi, 0 gagal**. Tawaran ride kini punya cabang sendiri di `MainScreenEffects`; kalah balapan bertipe dan tidak lagi jadi banner error. Cacat backend yang ditemukan ikut diperbaiki: gate PIN dulu 500, kini 400/422/423. Terbuka: rekaman dispatch latar belakang nyata, alur kamera/unggah dokumen, dan perilaku izin lokasi — semuanya tertahan gerbang `market eligibility` akun kurir uji, bukan oleh kode. |
| 08 | 1 COMPLETE, 1 PARTIAL | **Diperbarui 2026-12-12.** RH-032 `PARTIAL` (`docs/task-evidence/RH-032.md`): order ride ditahan dari klien yang lebih tua dari rilis ride-hailing, teruji di list dan detail (12 test domain). **Cacat rollback ditemukan dan diperbaiki** (`009ed9b6`): `CreateOrder` menanyakan kill switch dengan model mentah, sehingga switch ber-scope `ride_hailing` tidak pernah mengenai order bermodel `can_ride` — operator menyalakan rollback, konsol bilang aktif, ride tetap dibuat. Kini lookup memakai kunci yang sama dengan feature flag (`domain.FeatureFlagKeyForModel`), dikunci 4 test service termasuk gagal-tertutup saat control plane tidak terbaca. Latihan AC3 kini dapat diulang: `TestRideKillSwitchDrill` mengarm switch terhadap Postgres nyata, membuktikan gate ride menyala, `food_delivery` dan market lain tetap terbuka, lalu melepas dan membuktikan order pulih (bersih: 0 baris sisa). Prosedur stage/kriteria/rollback ada di `docs/runbooks/ride-staged-release-and-rollback.md`. Terbuka semata keputusan owner 2.21: angka minimum versi dan persentase stage. RH-030 `COMPLETE` (`docs/task-evidence/RH-030.md`): konsol tarif ride dengan API admin ber-gate peran, semantik tabel dan scroll region diperbaiki; keempat AC kini tertutup dengan 28 test Playwright lulus dalam satu run chromium — tarif/komisi (9), persetujuan driver `e2e/courier-approval.spec.ts` (6), SOS `e2e/courier-safety-events.spec.ts` (8, termasuk `X-Idempotency-Key`), dan baseline visual `/ride-pricing` light+dark (5). Butir 4 lingkup (halaman katalog kendaraan ride dengan override manual dan audit) kini **selesai** (`060c9a71`): `admin-dashboard/src/pages/VehicleCatalog.tsx` plus route `/vehicle-catalog` dan entri menu, memakai kontrak RH-002 apa adanya (`GET /api/v1/admin/ride/vehicle-catalog`, `POST` dengan `409 ERR_CONFLICT` pada duplikat, `service-class` yang mewajibkan `reason`, serta `verification` dengan `status`), dengan daftar peran tulis disalin dari `rideAdminWriteRoles`. 13 test Playwright lulus dan suite admin penuh 528 lulus; `tsc -b --noEmit` exit 0; nilai tarif resmi tetap `UNVERIFIED` (keputusan 2.5 milik pemilik). |
| 09 | 1 COMPLETE, 1 PARTIAL | **RH-007 `COMPLETE`** 2026-12-10 (`docs/task-evidence/RH-007.md`): load test terdokumentasi, gate insentif integritas GPS + 9 test, test kebocoran reconnect, dan **defect Redis GEO ditutup** (ingest kini menulis `courier_profiles.id` ke `courier_locations`, dibuktikan lewat HTTP ingest nyata). Follow-up performa: p95 476,9 ms pada 200 driver menembus target 400 ms. RH-008 (shadow mode) dan RH-033 (skenario dua pihak) belum. |
| 10 | 3 COMPLETE, 2 PARTIAL | **Diperbarui 2026-12-14.** RH-016 `PARTIAL` (`docs/task-evidence/RH-016.md`): aturan fraud ride (trip pendek berulang, pasangan akun sama, GPS palsu pada trip berinsentif, panen insentif jemput) **kini dipanggil di jalur dispatch** — `rideFraudAssessment` berjalan sebelum gate RH-007 menolkan flag, dan riwayat trip dibaca lewat `ListRecentTripsByCourier`. 21 test domain + 3 test dispatch hijau; gate terbukti menyala (`signals=[short_trip_repeat pickup_incentive_harvest]`, `PickupIncentiveIDR=0`, tarif tetap 30000, order tetap terpanggil). Builder jurnal juga menghilangkan leg insentif saat di-hold, dan sejak `e8b03a13` **repositori settlement memanggil builder itu** (`buildRideSettlementLedgerEntries` hanya memetakan hasilnya ke kolom mata uang), dibuktikan 4 test terjemahan + test integrasi Postgres nyata pada lima dispatch mode. Ketiga AC terbukti; terbuka: sinyal PIN gagal RH-011 dan deviasi rute, kalibrasi ambang 500 m/3/24 jam, operator view dan metrik hold. RH-017 `PARTIAL` (`docs/task-evidence/RH-017.md`): aturan pembatalan, no-show, dan eskalasi abuse terbukti dengan 17 test; **cancel dan no-show kini ter-wire DAN terbukti di stack hidup** — cancel dievaluasi di setiap cabang yang bisa dicapai (dalam jendela gratis dengan `assigned_at` asli, luar jendela dengan biaya nol, ditolak saat final/driver tiba/dipanggil kurir) dan no-show dilayani penuh (409 NOT_ARMED → NOT_YET 295s → CONFIRMED setelah 300s → ABOARD setelah PIN boarding). **Cacat hidup ditemukan dan diperbaiki**: transisi `accepted` tidak pernah men-stamp `orders.assigned_at` sehingga aturan jendela gratis selalu gagal-terbuka — kini di-stamp dan dikunci test integrasi Postgres nyata. Cacat tercatat tanpa perbaikan: penugasan kurir ride tidak pernah bertahan (gap keputusan RH-024, uji hidup memakai leg seed), `GetActiveCourierOrder` menanyakan kolom `orders.courier_id` yang tidak ada, dan worker timeout menulis transisi `searching -> no_courier_found` yang ditolak lifecycle guard. Nominal biaya nol adalah keputusan brief 2.9, bukan nilai yang belum diputuskan. **Abuse ladder kini punya pemanggil dan jalur banding** (`821e25f9`): `POST /api/v1/ride/abuse/escalations` menjalankan `EvaluateRideAbuseEscalation` dan menyimpan basis keputusan (jumlah kasus + jendela), `POST /api/v1/ride/abuse/escalations/{id}/appeal` mencatat banding `SUBMITTED`, dan keduanya terbukti di stack hidup dengan 8 cabang diamati (200 NONE tanpa baris, 201 REFER_TO_REVIEW, 201 banding, 409 duplikat, 400 alasan pendek, 201 WARN, 422 tidak dapat dibanding, 404 milik orang lain, 401 tanpa token) serta baris nyata di Postgres. Terbuka: belum ada antrean operator yang menampilkan banding — adjudikasi jalan lewat HTTP tetapi reviewer perlu id dari luar; itu keputusan UI, bukan kode backend yang hilang. Pengiriman FCM nyata untuk notifikasi barang tertinggal dan rating dua arah juga belum. RH-015 `PARTIAL` — **dikoreksi 2026-12-18**: indeks ini sebelumnya menyebutnya `COMPLETE` dengan alasan "AC3 keputusan legal terdokumentasi", padahal evidence-nya berbunyi `status: PARTIAL` dan menyatakan sendiri bahwa keputusan legal atas **nominal premi, cakupan, dan penyedia asuransi belum ada**. Seluruh kode dan ketiga AC teknisnya terpenuhi, dan sejak 2026-12-18 parameter angkanya dinamis (hari pengingat kedaluwarsa polis, nama penyedia) sehingga tidak perlu deploy untuk berubah; yang tersisa murni keputusan pemilik/legal. Menaikkan statusnya ke `COMPLETE` tanpa keputusan itu adalah persis yang dilarang aturan indeks. RH-034 `COMPLETE` (ketiga AC terbukti, AC3 ditinjau agen atas delegasi pemilik 2026-12-14), dan RH-029 `COMPLETE` (`docs/task-evidence/RH-029.md`): angka dompet driver sama dengan jurnal fixture RH-005/RH-006 dan insentif yang di-hold terbaca "Ditahan" tanpa masuk saldo, dibuktikan test integrasi Postgres nyata plus lima unit test tampilan Android. |
| 11 | 3 COMPLETE, 3 PARTIAL | AUD-007 `COMPLETE`. AUD-008 `COMPLETE` — fallback `courier_wallets` kini hanya terjadi saat 0 baris, lima test regresi (`BUG-AUD008.md`, `docs/task-evidence/AUD-008.md`). RH-031 `COMPLETE` — order ride tampil di riwayat web, 4 test render, pemesanan web tetap ditunda (keputusan 2.20). AUD-009 `PARTIAL` — sembilan butir berstatus, dua klaim dikoreksi. RH-009 `PARTIAL` — authz order-service tuntas (0/33 rute admin tanpa guard), gitleaks 19/19 ditriase. RH-018 `PARTIAL` — memo keputusan selesai, menunggu tinjauan legal. |

**Task `COMPLETE` (27):** AUD-001..007, RH-001..007, RH-010, RH-011, RH-013, RH-014, RH-015, RH-020, RH-021, RH-022, RH-023, RH-025, RH-029, RH-030, RH-034.

**Task `PARTIAL` (11):** RH-016 (AC1-AC3 terbukti: hold tidak pernah masuk jurnal, gate fraud menyala di jalur dispatch, builder jurnal menghilangkan leg insentif; terbuka: sinyal PIN gagal RH-011 dan deviasi rute, kalibrasi ambang 500 m/3/24 jam, operator view dan metrik hold), RH-008 (shadow mode teruji, dashboard Grafana 7 panel tersedia dan ter-mount, gerbang zona beta kini ditegakkan di `CreateOrder` untuk order ride dengan 8 test domain + 6 test service; terbuka: biaya tulis tabel shadow pada trafik puncak menunggu beban nyata RH-007), RH-009 (aturan otorisasi satu sumber teruji; rekonsiliasi saldo wallet terhadap jurnal kini terbukti lewat `TestRideSettlementReconcilesWalletAgainstJournal` yang menurunkan pembanding dari baris jurnal, bukan aritmetika uji — 4 varian, 5/5 run deterministik; terbuka: RH-018 belum punya evidence karena task-nya belum dikerjakan, target `make test` masih mencakup 4 dari 15 layanan sementara `make test` sendiri sudah hijau 2026-12-14, dan permukaan frontend/merchant-web/Android belum diukur di butir 9), RH-012 (TURN seluler), RH-017 (pembatalan/no-show/abuse terbukti, cancel+no-show ter-wire dan teruji di stack hidup, abuse ladder kini punya pemanggil + jalur banding `SUBMITTED` + adjudikasi `POST /api/v1/ride/abuse/appeals/{id}/review` yang terbukti hidup dengan baris `UPHELD`/`REVERSED` di Postgres, dan `GET /api/v1/ride/abuse/appeals/pending` melayani antrean; terbuka: layar konsol admin yang memanggil endpoint itu, rating dua arah, jalur aksi no-show, dan kalibrasi ambang; nominal biaya 0 adalah keputusan 2.9), RH-026 (aturan kapabilitas + NIK teruji, layar pengajuan belum), RH-027 (kebijakan tawaran teruji, layar tawaran + bukti emulator belum), RH-028 (state machine ride teruji, layar perjalanan + bukti emulator belum), RH-031 (customer web read-only, pemesanan ditunda), RH-032 (gerbang versi klien teruji di list dan detail; kill switch rollback kini benar-benar mengenai order ride setelah cacat model-mentah diperbaiki, dan latihan AC3 dapat diulang lewat `TestRideKillSwitchDrill`; terbuka: angka minimum versi dan persentase stage menunggu keputusan 2.21), RH-033 (flow Maestro ada, skenario dua pihak & ketahanan belum).

**Task `BLOCKED` (1):** RH-024 (ride sampai `COMPLETED` di perangkat). Seluruh pekerjaan kode lokal selesai pada 2026-12-14: gate kepemilikan status ride (`backend/order-service/internal/handler/ride_status_gate.go`, 13 kasus), timeout pencarian ride berakhir `cancelled_no_driver` lewat `TransitionOrder` (worker + service, 4 test). Pekerjaan tersisa butuh lingkungan uji dengan flag dan zona ride aktif serta driver uji — aktivasi adalah keputusan pemilik.

**Task belum dimulai (0).** AUD-007, RH-015, RH-029, dan RH-034 sudah `COMPLETE` per 2026-12-14.
Sejak itu AUD-008 juga `COMPLETE` (evidence baru `docs/task-evidence/AUD-008.md`, diisi
2026-12-16 karena sebelumnya task ini disebut selesai tanpa berkas evidence — lihat catatan di
berkas tersebut). AUD-009 dan RH-018 berstatus `PARTIAL` dengan evidence dan alasan tertulis:
AUD-009 menunggu enumerasi authz lima layanan dan pemindaian riwayat git; RH-018 menunggu tinjauan
legal atas tiga butir (consent audio, preferensi gender, lingkup fitur kendaraan).

Catatan 2026-12-10: RH-007 selesai `COMPLETE`. Defect Redis GEO yang ditemukan di tengahnya
(ingest tidak mengisi `courier_locations`, sehingga `FindNearbyCouriers` selalu kosong)
sudah **ditutup dan diverifikasi end-to-end**, jadi hambatan teknis untuk **RH-027**
(driver menerima tawaran) hilang. Bukti: `docs/task-evidence/RH-007.md` §5.

Catatan: angka di atas adalah hasil pemeriksaan kode dan evidence pada 2026-12-09, bukan salinan dokumen paket. Kalau ada selisih dengan berkas paket, tabel ini yang terbaru dan berkas paket yang harus disusulkan.

Urutan dan ketergantungan:

```
Fase 0 (keputusan, bagian 2 indeks)
   |
   +--> 01 Perbaikan Audit Inti
   |        |
   |        +--> 02 Fondasi Ride Backend (RH-001, RH-002 boleh paralel dengan 01)
   |                 |
   |                 +--> 03 Dispatch dan Ledger
   |                 |        |
   |                 +--------+--> 04 Spesifikasi UX, API, Endpoint Mobile
   |                 |                    |
   |                 +--> 05 Identitas, Keselamatan, Panggilan, Batas Jam
   |                                      |
   |        04 + 05 + 03 -----------------+--> 06 Aplikasi Customer
   |                                      +--> 07 Aplikasi Driver
   |                                      +--> 08 Admin Dashboard dan Rilis
   |        03 + 06 + 07 ----------------------> 09 Anti-gaming, Rollout, QA E2E
   |        (Closed Beta setelah 01-09)
   |
   +--> 10 Tambahan P1 dan Operasional (penumpang eksternal / Public)
   +--> 11 Verifikasi Akhir dan Perapihan (terakhir)
```

Catatan: syarat RH-015 (paket 10) untuk Closed Beta sudah terpenuhi 2026-12-14. Closed Beta tetap hanya dengan driver terdaftar dan penumpang undangan/internal sampai syarat Closed Beta lain di bagian 10 terpenuhi.

---

## 0. ATURAN KERJA UNTUK AGENT (WAJIB)

1. **Verifikasi dulu, baru ubah.** Path file berasal dari audit statis (baca kode dan grep, tanpa menjalankan test). Buka tiap file, konfirmasi isinya, baru kerjakan. Jika tidak cocok, catat di evidence dan sesuaikan. Hitungan grep hanya indikator, bukan bukti final.
2. **Dilarang menulis "aman", "sudah sesuai", atau "berfungsi baik"** tanpa bukti: lokasi file/fungsi, test yang dijalankan, dan edge case yang diperiksa.
3. **Status temuan verifikasi:** `PASS`, `FAIL`, `PARTIAL`, atau `NOT_FOUND`. Status penyelesaian task mengikuti `AGENTS.md` (aturan 14).
4. **Satu task = satu branch = satu PR** ke `staging`. Nama branch: `fix/audit-<ID>-<slug>` untuk AUD-*, `feat/rh-<ID>-<slug>` untuk RH-*.
5. **Ledger append-only.** Koreksi hanya lewat jurnal reversal. Jangan menonaktifkan trigger `trg_prevent_ledger_*` maupun `trg_check_journal_balance`.
6. **Uang selalu `int64` minor unit (Rupiah utuh).** Persentase diterapkan lewat `domain.Money.MultiplyPercent` (`big.Rat`, round half up). Dilarang memakai `float64` untuk menghitung nominal. Jarak boleh `float64`, dibulatkan dengan aturan terdefinisi sebelum masuk rumus uang.
7. **Zero trust ke klien.** Klien tidak boleh mengirim tarif, jarak, komisi, insentif, atau status. Semua dihitung di server.
8. **Data pribadi minimal.** NIK mentah tidak boleh ada di kolom DB, log, respons API, atau backup. Pakai bentuk termask atau HMAC berkunci (lihat 2.14).
9. **Tiap PR wajib menyertakan:** test baru yang gagal sebelum perubahan dan lolos sesudahnya, file evidence di `docs/task-evidence/<ID>.md` (ikuti format evidence yang sudah ada), dan centang di `task-enterprise-grade-hardening-2026.md` hanya bila acceptance criteria benar-benar terpenuhi.
10. **Sebelum PR:** `go vet ./...`, `go test ./...` pada service yang disentuh, `npm test` bila menyentuh TypeScript, dan coverage gate CI yang sudah ada.
11. **Jangan menebak keputusan bisnis atau hukum.** Semua nilai pada bagian 2 dijadikan konfigurasi berversi dengan default konservatif, ditandai `UNVERIFIED` bila belum dikonfirmasi, dan dicatat sebagai pertanyaan terbuka di evidence.
12. **Fitur ride-hailing dikunci feature flag dan default MATI** di semua lingkungan. Vertikal lain (paket, makanan, tambal ban, towing, agregator) tidak boleh berubah perilakunya. Setiap task wajib punya test regresi untuk itu.
13. **Jangan menduplikasi yang sudah ada.** Repo sudah punya SOS kurir, tabel safety, asuransi kargo, tip, chat, rating, KYC KTP (OPS-2026-004), dan batas surge. Perluas yang ada, jangan buat paralel.
14. **Ikuti `AGENTS.md`** (kontrak eksekusi agent di root repo): satu TASK-ID dalam satu waktu, dengan alur READ, INSPECT, PLAN, IMPLEMENT, VERIFY, EVIDENCE. Status penyelesaian kanonis adalah `PARTIAL`, `BLOCKED`, atau `COMPLETE`. `PARTIAL` dan `BLOCKED` bukan kondisi berhenti: selesaikan semua yang bisa dikerjakan secara lokal dan dokumentasikan blocker yang benar-benar eksternal sesuai kontrak itu.
15. **Evidence** memakai frontmatter yang sama dengan `docs/task-evidence/OPS-2026-004.md` (`task_id`, `status`, `tests`, `e2e`, `migration`, `observability`, `security_privacy`, `rollback_recovery`, `unproven_requirements`, `known_blockers`, `owner_action_required`, dan seterusnya).
16. **Verifikasi perangkat:** bila emulator atau tooling Android tersedia, wajib dipakai (`AGENTS.md` bagian 17). Dilarang menulis "perlu perangkat" tanpa memeriksa tooling lebih dulu. Jalankan `make test` dan `make lint` bila berlaku, serta `graphify update .` setelah mengubah kode (`CLAUDE.md`).
17. **UI dan copy:** muat skill antislop sesuai `CLAUDE.md`, ikuti `DESIGN.md`, `design-tokens/`, dan `ui/designsystem`. Tanyakan pemilik kapan antislop diterapkan (selama atau sesudah pekerjaan).
18. **Arsitektur:** `CourierFlow.kt` tetap state machine kurir yang kanonis, dan kebenaran transaksi tetap server-authoritative. Perluas pola yang ada, jangan membuat arsitektur kedua.

---

## 2. KEPUTUSAN TERBUKA (ISI SEBELUM DIEKSEKUSI)

Agent: bila kolom "Keputusan" kosong, pakai **Default** dan tandai `UNVERIFIED` di evidence.

| # | Pertanyaan | Default sementara | Keputusan |
|---|---|---|---|
| 2.1 | Batas komisi platform untuk motor | `commission_rate_motor <= 8%` (validasi keras di config) | Angka **tidak dikunci** sekarang. Batas `<= 8%` tetap validasi keras di config, nilai berlaku dikelola admin sebagai konfigurasi ber-versi (`PublishPolicy` dengan actor dan alasan). Nilai final tetap `UNVERIFIED` sampai dasar hukum dikonfirmasi. Keputusan pemilik 2026-12-06. Endpoint admin HTTP dan UI untuk mengubah config ini belum ada (baru lapisan repository/service); masuk paket 08. |
| 2.2 | Komisi untuk mobil | Konfigurasi terpisah, **tanpa** asumsi 8%. Wajib dicek hukum | Konfigurasi terpisah per kelas mobil, tanpa asumsi 8%. Batas keras 8% hanya berlaku untuk motor; kelas mobil tidak aktif di MVP sehingga belum ada nominal yang perlu diputuskan. Nilai final `UNVERIFIED` sampai ada dasar hukum untuk mobil. Keputusan agen atas delegasi pemilik 2026-12-14. |
| 2.3 | Apakah tarif resmi per km (batas bawah/atas) sudah **termasuk** biaya aplikasi atau belum | Flag `tariff_includes_app_fee=false`. Bila false, tarif customer = `net / (1 - commission_rate)` dibulatkan half up | `tariff_includes_app_fee=false` dipertahankan. Tarif customer dihitung server sebagai `net / (1 - commission_rate)` dibulatkan half up, dan persentase mengikuti policy admin ber-versi. Angka persentase final `UNVERIFIED` sampai teks tarif resmi diperoleh. Keputusan agen atas delegasi pemilik 2026-12-14. |
| 2.4 | Zona dan kota beta pertama | Zona II (Jabodetabek) sebagai fixture saja. Kota final belum ditentukan | Zona II (Jabodetabek) dipakai sebagai zona fixture dan acuan uji. Operasi komersial menunggu izin Dinas Perhubungan setempat dan kota final diputuskan pemilik sebelum rilis. Status perizinan `UNVERIFIED`. |
| 2.5 | Nilai tabel tarif resmi (lihat 3.3) | Nilai fixture bertanda `UNVERIFIED`, wajib diganti dari dokumen resmi Kemenhub terbaru sebelum Closed Beta | Nilai tabel 3.3 tetap fixture `UNVERIFIED` dan hanya untuk test. Sebelum Closed Beta, `PublishPolicy` wajib diisi dari lampiran Kepmenhub terbaru dengan actor dan alasan; server tidak menerima policy tanpa metadata itu. |
| 2.6 | Sumber dana bonus jemput | `PROMO_BUDGET` dengan cap bulanan. `CUSTOMER_SURCHARGE` **tidak** diaktifkan | `PROMO_BUDGET` dengan cap bulanan yang diatur admin ber-versi (`SetPromoBudget`). `CUSTOMER_SURCHARGE` tidak diaktifkan. Tarif jemput tidak dikunci, tetap `UNVERIFIED`. Keputusan pemilik 2026-12-06. Pencatatan pemakaian `ride_promo_budgets.used_idr` dijadwalkan ke paket berikutnya. |
| 2.7 | Komisi tak boleh di bawah floor: berlaku pada komisi yang diakui, atau pada komisi dikurangi biaya promo | Pada **komisi yang diakui** (promo adalah pos beban terpisah dengan cap anggaran) | Berlaku pada **komisi yang diakui**; promo tetap pos beban terpisah dengan cap anggaran. Keputusan pemilik 2026-12-06. |
| 2.8 | Biaya asuransi/jaminan pengemudi per trip | Placeholder konfigurasi `driver_insurance_cost_idr = 0` + baris jurnal siap pakai. Nominal dan skema dikonfirmasi hukum | Placeholder `driver_insurance_cost_idr = 0` dipertahankan. Leg jurnal `driver_insurance_cost` sudah siap dan hanya muncul bila nilai lebih dari 0. Perpres 27/2026 menempatkan jaminan sosial dalam Perjanjian Kemitraan, tetapi teks primernya belum diperoleh; rujukan yang dipegang baru laman Kemenhub dan pemberitaan Hukumonline, jadi nominal dan skema tetap `UNVERIFIED`. Tidak ada angka sebelum 2.17 diputuskan. Keputusan agen atas delegasi pemilik 2026-12-14. |
| 2.9 | Nominal biaya batal dan waiting fee | Konfigurasi dengan default 0 sampai diputuskan. Aturan anti-penyalahgunaan (RH-017) tetap masuk lingkup. Tip sudah ada (`driver_tips`) | Nominal batal, no-show, dan waiting fee tetap 0 di MVP. Jendela gratis 2 menit sejak driver accept dipertahankan (`DefaultRideCancellationPolicy`). Penalti tidak menonaktifkan driver; ia hanya memicu review (RH-017). Tarif batal berbasis jarak atau penalti tidak diaktifkan tanpa dasar tarif resmi, jadi angka final `UNVERIFIED`. Nilai bisa dipublikasikan admin ber-versi setelah ada dasar hukum. Keputusan agen atas delegasi pemilik 2026-12-14. |
| 2.10 | Fitur keselamatan penumpang (SOS, share trip, PIN) | **Masuk lingkup** sebagai P0: lihat RH-011 | Masuk lingkup P0 dan sudah diimplementasikan (RH-011): SOS, share trip, dan PIN naik. Tidak ada perubahan keputusan. |
| 2.11 | Driver kelas atas boleh menerima order kelas bawah | `false` secara default. Konfigurasi opt-in per driver | `false` secara default. Opt-in per driver tidak diaktifkan di MVP; bila nanti dibutuhkan, nilainya konfigurasi admin ber-versi, bukan bawaan. Keputusan agen atas delegasi pemilik 2026-12-14. |

> Catatan hukum: cakupan Perpres 27/2026 (batas komisi) harus dikonfirmasi ke teks resmi dan konsultan hukum, termasuk apakah ia menyentuh layanan kurir/logistik yang sudah berjalan. Dokumen ini bukan nasihat hukum.

---
| 2.12 | Jalur verifikasi Dukcapil | Lewat Verihubs (sudah dipilih di repo). Akses langsung Dukcapil hanya setelah berstatus lembaga pengguna dan punya perjanjian kerja sama | Lewat Verihubs sampai akses langsung Dukcapil diberikan. Adapter provider dipisah dari domain verifikasi supaya jalur bisa berganti tanpa mengubah alur order. Kredensial dan kontrak Verihubs belum ada, jadi integrasi nyata `UNVERIFIED`. Keputusan agen atas delegasi pemilik 2026-12-14. |
| 2.13 | Pencocokan wajah selfie ke foto KTP | **Wajib.** Default: face compare dari provider. Alternatif: face recognition Dukcapil. Harga dikonfirmasi ke vendor | **Wajib** face compare lewat provider (Verihubs) sebagai default. Face recognition Dukcapil hanya alternatif setelah akses resmi dan biaya dikonfirmasi. Bila provider tidak tersedia, verifikasi berhenti di review manual, bukan lolos otomatis. Harga per panggilan `UNVERIFIED`. Keputusan agen atas delegasi pemilik 2026-12-14. |
| 2.14 | Pseudonimisasi NIK untuk deteksi akun ganda | HMAC-SHA256 berkunci (kunci di secrets manager). NIK mentah tidak pernah disimpan. Wajib disetujui legal | HMAC-SHA256 berkunci, kunci di secrets manager, NIK mentah tidak pernah disimpan. Implementasi sudah fail-closed di produksi tanpa `NIK_HASH_PEPPER`; nama env final masih `UNVERIFIED`. Persetujuan legal tertulis untuk biometrik dan Dukcapil belum ada, jadi verifikasi identitas tetap di belakang review manual sampai memo keluar. Keputusan agen atas delegasi pemilik 2026-12-14. |
| 2.15 | Batas percobaan verifikasi identitas per driver | 3 percobaan, lalu review manual | 3 percobaan, lalu review manual. Setelah 3 gagal tidak ada blokir permanen dan tidak ada percobaan tambahan otomatis; driver masuk antrean review. Keputusan agen atas delegasi pemilik 2026-12-14. |
| 2.16 | Batas jam online/mengemudi dan jeda wajib | Konfigurasi dengan default konservatif bertanda `UNVERIFIED` (tidak ada angka regulasi yang diverifikasi) | Konfigurasi default konservatif bertanda `UNVERIFIED`; tidak ada angka regulasi jam mengemudi yang berhasil diverifikasi. Batas hanya mempengaruhi dispatch (`ok`, `warning`, `active_trip_protected`) dan tidak memaksa logout di tengah trip. Angka final menunggu teks resmi. Keputusan agen atas delegasi pemilik 2026-12-14. |
| 2.17 | Produk asuransi penumpang dan jaminan pengemudi | Placeholder konfigurasi, skema dan nominal dari legal dan penyedia asuransi | Placeholder dipertahankan: `ride_passenger_insurance_declared_value_idr = 0` berarti tidak ada polis, tidak ada leg premi, dan tidak ada tagihan ke penumpang. Hook polis dan klaim (RH-015) sudah siap. Cakupan, penyedia, penanggung, dan nominal tetap `UNVERIFIED`; tidak ada angka yang dikarang. Keputusan agen atas delegasi pemilik 2026-12-14 dengan catatan produk belum boleh diaktifkan. |
| 2.18 | Rekaman audio perjalanan, preferensi gender, fitur aksesibilitas kendaraan | Tidak ada kode sebelum memo keputusan legal dan privasi disetujui | Tidak ada kode untuk ketiga fitur ini di MVP. Rekaman audio dan preferensi gender menunggu memo legal dan privasi tertulis; aksesibilitas kendaraan menunggu katalog atribut kendaraan. Keputusan agen atas delegasi pemilik 2026-12-14. |
| 2.19 | Sumber desain UX ride-hailing | Belum ada desain di repo. Agent menyusun spesifikasi alur dan state (RH-020) dan menunggu persetujuan pemilik sebelum membuat UI. Visual mengikuti `DESIGN.md` dan design system yang ada | Disetujui pemilik proyek 2026-12-09 dengan catatan parameter ekonomi wajib dinamis via admin dan kontrak mengikuti best practice standar industri global. RH-020 COMPLETE. |
| 2.20 | Cakupan platform | Android customer, Android driver, dan admin dashboard. Web customer hanya memastikan tidak rusak (RH-031). Tidak ada klien iOS di repo ini, jadi di luar lingkup | Android customer, Android driver, dan admin dashboard. Web customer read-only dan hanya dipastikan tidak rusak (RH-031). Tidak ada iOS. Keputusan agen atas delegasi pemilik 2026-12-14. |
| 2.21 | Versi aplikasi minimum dan persentase rilis bertahap | Versi minimum diset setelah RH-032. Rilis bertahap mulai dari jalur internal testing, lalu persentase kecil | Versi minimum ditetapkan setelah RH-032. Rilis bertahap: internal testing dulu, lalu persentase kecil, dengan kill switch `ride_hailing_enabled` default mati dan rollback ke build sebelumnya. Persentase awal `UNVERIFIED` sampai RH-032 selesai. Keputusan agen atas delegasi pemilik 2026-12-14. |
| 2.22 | Tujuan perjalanan ditampilkan ke driver sebelum accept | Tampilkan jarak dan area saja, alamat lengkap setelah accept. Putuskan sesuai praktik dan kebijakan privasi | Mengikuti praktik industri dan prinsip minimisasi data: sebelum accept driver hanya melihat jarak dan estimasi; alamat lengkap dan area ditampilkan setelah accept. `RideOfferSnapshot` belum punya field area atau alamat, jadi MVP menampilkan jarak saja, dan penambahan field area serta alamat menjadi follow-up RH-027. Alamat lengkap tidak pernah masuk payload tawaran. Keputusan agen atas delegasi pemilik 2026-12-14. |

---

## 3. DEFINISI DOMAIN

### 3.1 Kelas layanan (`service_class`)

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

### 3.2 Aturan penting tarif

- **Motor:** harga terkunci dalam rentang sempit per zona. Diferensiasi antar kelas motor lewat **posisi tarif** dan **layanan**, bukan pengali besar.
- **Mobil:** rentang lebar, diferensiasi harga lebih leluasa.
- `per_km = min_per_km + (max_per_km - min_per_km) * position_pct` (hitung dengan `big.Rat`, bulatkan half up ke Rupiah).
- Tarif minimal untuk 4 km pertama juga berupa rentang. Posisi yang sama dipakai untuk memilih nilainya.
- Quote **ditolak** bila hasil akhir berada di luar rentang tabel tarif.

### 3.3 Tabel tarif (`tariff_bands`), nilai fixture

Semua nilai berikut **`UNVERIFIED`**. Berasal dari pemberitaan tentang KP 667/2022. Sumber lain menyebut Zona II Rp2.650–2.750/km, sehingga wajib diganti dari dokumen resmi Kemenhub terbaru (termasuk bila sudah ada revisi).

| `vehicle_type` | Zona | `min_per_km` | `max_per_km` | Biaya minimal 4 km pertama |
|---|---|---|---|---|
| MOTOR | I (Sumatera, Bali, Jawa non-Jabodetabek) | 2000 | 2500 | 8000–10000 |
| MOTOR | II (Jabodetabek) | 2550 | 2800 | 10200–11200 |
| MOTOR | III (Kalimantan, Sulawesi, Nusa Tenggara, Maluku, Papua) | 2300 | 2750 | 9200–11000 |
| CAR | (belum ada angka resmi tervalidasi) | | | wajib diisi dari dokumen resmi |

Kolom wajib: `effective_from`, `effective_to`, `source_ref` (URL/nomor keputusan), `verified_by`, `verified_at`.

---

## 8. CATATAN KYC, DUKCAPIL, DAN CHECKLIST HUKUM

### 8.1 Biaya verifikasi Dukcapil (untuk dasar keputusan 2.12 sampai 2.15)

| Item | Fakta | Catatan |
|---|---|---|
| Verifikasi NIK | Rp1.000 per NIK (PP 10/2023) untuk lembaga pengguna berorientasi profit | Pengecualian: instansi pemerintah, BPJS, koperasi, usaha mikro dan kecil |
| Verifikasi biometrik wajah | Rp3.000 per akses (dilaporkan September 2026; asosiasi telekomunikasi mengusulkan penurunan) | Angka bisa berubah, cek ulang saat kontrak |
| Pembayaran | Di muka (voucher/kuota) untuk lembaga profit | |
| Percobaan gagal | Satu sumber menyebut tarif dikenakan per percobaan akses | Karena itu ada batas percobaan dan cache di RH-010 |
| Jalur di repo | Verihubs: OCR KTP, lalu pencocokan Dukcapil (dua panggilan) | Harga per verifikasi Verihubs **belum dikonfirmasi** (`docs/kyc/provider-evaluation.md`) |

Implikasi:
- Biaya kira-kira Rp1.000 untuk NIK ditambah Rp3.000 bila face recognition Dukcapil, belum termasuk markup vendor. Kecil dibanding risiko keselamatan, tetapi batasi percobaan dan jangan verifikasi ulang NIK yang sama.
- Akses langsung Dukcapil membutuhkan status lembaga pengguna dan perjanjian kerja sama. Jalur melalui vendor lebih praktis untuk perusahaan baru.
- Pengecualian usaha mikro/kecil melekat pada lembaga pengguna. Bila lewat vendor, vendorlah yang menjadi lembaga pengguna, sehingga pembebasan belum tentu diteruskan. Tanyakan ke Dukcapil dan vendor.
- Tidak ditemukan aturan eksplisit yang mewajibkan platform ride-hailing memverifikasi ke Dukcapil. Verifikasi menjadi standar de facto karena keselamatan penumpang. Konfirmasi ke legal.

### 8.2 Checklist hukum (untuk pemilik produk dan konsultan hukum, bukan agent)

- [ ] Cakupan Perpres 27/2026: batas komisi motor 8%, dan apakah menyentuh layanan kurir/logistik yang sudah berjalan (sejumlah pemberitaan menyebut kurir-kargo dalam hubungan kemitraan ikut diatur).
- [ ] Apakah batas 8% berlaku untuk mobil (pemberitaan menyebut fokusnya roda dua).
- [ ] Tarif batas bawah/atas resmi terbaru per zona dan apakah sudah termasuk biaya aplikasi (2.3, 2.5).
- [ ] Persyaratan izin, dokumen, dan kendaraan untuk motor dan terutama mobil penumpang.
- [ ] Pendaftaran penyelenggara sistem elektronik dan kewajiban pelaporan data mitra ke regulator.
- [ ] Kewajiban UU PDP untuk NIK dan biometrik: dasar pemrosesan, klausul consent, DPA vendor, retensi, notifikasi insiden.
- [ ] Skema asuransi penumpang dan jaminan pengemudi (2.17).

---

## 9. LAPORAN AKHIR YANG DIMINTA DARI AGENT

1. **Executive Verdict:** `READY FOR LIMITED BETA` atau `NEEDS FIXES BEFORE RELEASE`, dengan maksimal 5 risiko tersisa.
2. **Tabel status task:** `ID | Status | PR | File & fungsi | Test yang ditambahkan | Catatan`, untuk seluruh AUD-001 sampai AUD-009 dan RH-001 sampai RH-034.
3. **Daftar nilai `UNVERIFIED`** (tarif, komisi mobil, asuransi, batas jam, harga vendor, dokumen) yang masih memakai default.
4. **Pertanyaan terbuka** (bagian 2) yang belum dijawab.
5. **Go-Live Checklist** yang sudah dicentang berdasarkan bukti.

## 10. GO-LIVE CHECKLIST

**Sebelum Closed Beta (driver terdaftar, penumpang undangan/internal)**
- [ ] Fase 0: keputusan terbuka (bagian 2) terisi atau default tercatat
- [ ] AUD-001 sampai AUD-006 selesai dan teruji
- [ ] RH-001 sampai RH-008 selesai dan teruji
- [ ] RH-010 sampai RH-014 selesai dan teruji (identitas, keselamatan, panggilan, clamp surge, batas jam)
- [ ] RH-020 sampai RH-028, RH-030, RH-032, dan RH-033 selesai (spesifikasi, API, aplikasi customer dan driver, admin, rilis, QA E2E)
- [ ] Bukti emulator untuk alur customer dan driver, termasuk process death dan offline
- [ ] Deklarasi toko (lokasi latar belakang, foreground service, full-screen intent, keamanan data) diajukan dan disetujui
- [ ] Versi minimum aplikasi diset dan klien lama terbukti aman
- [ ] Tabel tarif diisi dari dokumen resmi terbaru dan `verified_by` terisi
- [ ] Kontrak dan harga vendor KYC dikonfirmasi, DPA ditandatangani, klausul consent terpasang
- [ ] Cakupan Perpres 27/2026 dan syarat mobil dikonfirmasi legal
- [ ] Load test RH-007 lolos, shadow mode RH-008 berjalan tanpa selisih
- [ ] Hanya `RH_MOTOR_HEMAT` dan `RH_MOTOR_NYAMAN` aktif, dalam satu geofence
- [ ] Semua test dan coverage gate CI hijau

**Sebelum penumpang eksternal dan Public Rollout**
- [ ] RH-015, RH-016, RH-017, RH-029, dan RH-034 selesai (3 dari 5 `COMPLETE` per 2026-12-14: RH-015, RH-029, RH-034; RH-016 `PARTIAL`: sinyal PIN gagal RH-011 dan deviasi rute, kalibrasi ambang 500 m/3/24 jam, operator view dan metrik hold; RH-017 `PARTIAL`: layar konsol banding, rating dua arah, jalur aksi no-show, dan kalibrasi ambang masih terbuka. Nominal biaya 0 adalah keputusan 2.9, bukan sisa pekerjaan.)
- [ ] AUD-007 dan AUD-008 selesai
- [ ] AUD-009 dan RH-009 selesai tanpa `FAIL` terbuka
- [ ] RH-018 memo keputusan disetujui, RH-031 selesai atau ditunda secara tertulis
- [ ] Checklist hukum 8.2 selesai
- [ ] Kelas tambahan (EV, mobil) diaktifkan satu per satu setelah metrik beta stabil
- [ ] Review manual kode hasil agent pada jalur finansial, dispatch, dan identitas

## 11. SUMBER

- Perpres 27/2026 dan batas komisi 8%: https://www.jpnn.com/news/grab-indonesia-merespons-perpres-baru-soal-aturan-komisi-ojol-maksimal-8-persen , https://www.hukumonline.com/berita/a/aturan-potongan-komisi-8-persen-untuk-ojol--gojek-dan-grab-bakal-berlakukan-1-juli-2026-lt6a3b7b353ff0e/ , https://katadata.co.id/digital/startup/69f82d3c6f7b9/dampak-komisi-aplikator-jadi-8-ke-penghasilan-driver-ojol-dan-diskon-penumpang
- Tarif ojol per zona (nilai fixture, `UNVERIFIED`): https://nu.or.id/nasional/tarif-ojol-resmi-naik-mulai-besok-ini-rincian-tarifnya-iKNll , https://katadata.co.id/amp/foto/6867c9b577ac0/foto-kemenhub-berencana-naikkan-tarif-ojol-hingga-15/
- Tarif akses Dukcapil: https://katadata.co.id/amp/finansial/makro/642eb3d1c998b/akses-data-nik-kini-dikenakan-tarif-rp-1000-ini-kata-kemenkeu , https://teknologi.bisnis.com/read/20260929/101/2008067/atsi-usul-tarif-verifikasi-biometrik-turun-dari-rp3000-jadi-rp600 , https://teknologi.bisnis.com/read/20230401/101/1642826/akses-data-nik-dipungut-tarif-dukcapil-operator-seluler-sudah-mendapatkan-sosialisasi , https://teknologi.bisnis.com/read/20230412/101/1646351/akses-nik-kena-biaya-industri-telekomunikasi-bisa-boncos-rp240-miliar-per-tahun
- Peringatan YLKI soal biaya penumpang: https://economy.okezone.com/read/2026/10/11/320/3247189/tarif-berpeluang-naik-usai-perpres-ojol-terbit-ylki-ingatkan-aplikator-jangan-bebani-penumpang
