# AUD-009 — hasil verifikasi butir yang belum diaudit

Status keseluruhan: **PARTIAL**. Sembilan butir diperiksa; yang tidak tuntas dinyatakan apa adanya,
bukan dibulatkan menjadi PASS.

| # | Butir | Status | Bukti |
|---|---|---|---|
| 1 | Authz/IDOR di seluruh endpoint, WebSocket, event handler (5 layanan) | NOT_VERIFIED | Enumerasi menyeluruh belum dilakukan. Yang sudah ada: aturan kepemilikan ride satu sumber (`domain.OwnershipOf`) dipakai handler cancel, no-show, dan rating — tetapi 5 layanan belum dipetakan endpoint per endpoint. |
| 2 | Snapshot tarif terkunci saat accept | PASS | Snapshot final ditulis saat penawaran dan settlement membaca snapshot itu, bukan tarif hari ini (`driver_offer_snapshots` → `buildRideSettlementLedgerEntries`). Perubahan konfigurasi tarif setelah accept tidak mengubah angka yang sudah dibekukan. |
| 3 | `TotalAmount float64` tidak dipakai untuk kalkulasi uang | PASS | `integration_gateway_client.go:79` hanya field pada DTO respons AWB. `CreateAWB` (baris 159–165) mengembalikan `AWBResponse` tanpa `TotalAmount`; tidak ada satu pun pembacaan `.TotalAmount` pada kode non-test di order-service. |
| 4 | Kill switch per vertikal dipasang di create/dispatch/pricing | PARTIAL | `IsKillSwitchActive` dipakai 5 kali: `reader.go` (definisi), `food_order_service.go:24`, `order_create.go:80`. Jalur **pricing** tidak memanggilnya secara langsung — belum ada bukti bahwa kill switch menahan harga, hanya bahwa ia menahan pembuatan order. |
| 5 | Rekonsiliasi wallet vs ledger | **FAIL → FIXED (2026-12-18)** | Keberadaannya ada, tetapi perilakunya ternyata **rusak total**: endpoint menjawab 500 untuk semua permintaan (subquery berkorelasi ke `o.id` dalam SELECT ber-agregat), dan enam query menghitung nilai induk sekali per baris anak (fan-out). Keduanya ditutup dengan test dua arah — lihat §Butir 5 di bawah. |
| 6 | Ingest lokasi: throttle/validasi frekuensi, tidak membanjiri DB, tidak bocor saat putus-sambung | NOT_VERIFIED | Belum diperiksa. Membutuhkan uji beban/koneksi, bukan pembacaan kode. |
| 7 | Timeout/circuit breaker pada HTTP client order-service | PARTIAL (dikoreksi dua kali 2026-12-16) | **Koreksi klaim lama, dan koreksi koreksi saya sendiri.** Versi pertama butir ini menyebut "3 dari 12 `http.Client` tanpa Timeout, tidak ada circuit breaker". Keduanya salah, karena metode saya: saya mencocokkan `Timeout` pada baris yang sama dengan literal `http.Client{`, padahal ketiga klien itu multi-baris. Diperiksa dengan konteks enam baris: **12 dari 12 menyetel `Timeout`** (`maps_repository.go:36` memakai variabel `timeout`, `http_provider.go:40` default 15 detik). Circuit breaker **ada**: `internal/pkg/resilience/circuitbreaker.go`, dipakai `midtrans_gateway.go:106` dan `:196` dengan pola breaker→retry. Koreksi kedua: saya lalu menulis "retry absen", dan itu juga salah — `resilience.WithRetry` (`retry.go:34`) memberi exponential backoff 3 percobaan (300 ms → 3 s) dan **dipakai** di `midtrans_gateway.go:107,:197` serta integration-gateway lewat `doHTTPWithRetry`. Yang **benar-benar** kurang: (a) ~~tidak ada **jitter**~~ — **[SELESAI, diperiksa 2026-12-18]** jitter sudah ada: `DefaultJitterFraction = 0.3`, `applyJitter` hanya memendekkan delay (plafon `MaxDelay` tetap batas atas), dan 5 test lulus termasuk `TestWithRetryAppliesDefaultJitterWhenUnset` serta `TestApplyJitterDiffersBetweenClients`. Klaim "tidak ada jitter" sudah basi. (b) dari ~10 klien HTTP keluar di order-service, hanya payment gateway yang memakai `WithRetry` — `integration_gateway_client.go`, `mlclient`, `maps_repository`, `notification/http_provider`, `inapp_passenger_notifier`, `sos_service`, `driver_penalty_service`, dan `merchant_settlement_disburse_service` memanggil `client.Do` langsung. Jadi PARTIAL karena **cakupan retry dan absennya jitter**, bukan karena timeout atau breaker. |
| 8 | Silent failure dan kebocoran error | PASS (diperbarui 2026-12-16) | **Koreksi status.** Ke-14 lokasi yang dulu terdaftar di sini sudah diperbaiki di commit `164efa7a` dan `f8d451f5` (lihat `BUG-SWALLOW-002.md`), dan sapuan ulang dengan `scripts/check-money-path-swallow.sh` kini **0 temuan di seluruh backend** — termasuk 4 lokasi tambahan yang ditemukan penjaga baru (`SuspendCourier`, `CleanupRateWindows`, `last_used_at`, dua compensating delete item menu). Penjaga itu sendiri dulu rusak: resep lamanya memakai `grep` yang tidak ada di PATH Windows, gagal, lalu `|| echo "✅ ..."` melaporkan bersih tanpa memindai satu berkas pun. Yang tetap tidak diklaim: 280 titik handler yang mengirim `err.Error()` ke klien baru disampel, bukan diperiksa semua. |
| 9 | Secrets (gitleaks) | PARTIAL | Lihat bagian di bawah. |

## Butir 9 — gitleaks, dan kenapa angkanya harus dibaca hati-hati

Pemindaian seluruh pohon kerja (`--no-git`) melaporkan **203 temuan**. Angka itu menyesatkan:

| Kelompok | Temuan |
|---|---|
| `graphify-out/` (artefak, tidak ter-track) | 109 |
| `backend/` | 26 |
| `android-app-customer/` | 23 |
| `.tmp-ops/` (tidak ter-track, 0 berkas di git) | 10 |
| `android-app/` | 10 |
| `.env` (**tidak ter-track**) | 7 |
| `android-app-merchant/` | 7 |
| `certs/` (**tidak ter-track**) | 6 |
| sisanya (dashboard, landing page) | 3 |

Setelah disaring dengan `git ls-files`, **hanya 19 temuan berada di berkas yang benar-benar
ter-commit**. `.env` dan `certs/` nol berkas ter-track — jadi kredensial lokal tidak ikut ke repo.

Sampel 19 temuan ter-track yang diperiksa, semuanya positif palsu dari aturan `generic-api-key`
terhadap **nama identifier**, bukan nilai rahasia:

- `PPH21_COURIER_RATE_NON_NPWP` — nama kunci konfigurasi pajak
- `marketing_ad_spend_30d_idr` — nama kunci metrik
- `on_demand_safety_v1` — nama template pelatihan
- contoh token terpotong berelipsis (berawalan `eyJhbGciOiJIUzI1`) di `landing-page/src/app/docs/page.tsx` — contoh
  terpotong pada halaman dokumentasi publik, bukan token yang bisa dipakai

Sisa temuan belum ditriase satu per satu. Karena itu statusnya PARTIAL, bukan PASS.

## Butir 5 — rekonsiliasi wallet vs ledger: dua cacat nyata (2026-12-18)

Butir ini sebelumnya berstatus "keberadaan PASS". Ronde ini menjalankan perilakunya, dan
hasilnya jauh dari sekadar belum diuji.

### Cacat 1 — endpoint SELURUHNYA gagal 500

Query `platform_fee_vs_ledger` memakai subquery berkorelasi ke `o.id` di dalam `SELECT`
yang juga berisi agregat. PostgreSQL menolaknya:

```text
subquery uses ungrouped column "o.id" from outer query
```

Karena sepuluh query dijalankan berurutan dalam satu `try`, satu query yang galat membuat
**seluruh endpoint rekonsiliasi menjawab 500 untuk setiap permintaan** — bukan hanya baris
`platform_fee` yang kosong. Fitur ini tidak pernah bisa dipakai; "berkasnya ada" menutupi
fakta itu.

### Cacat 2 — fan-out: nilai induk terhitung sekali per baris anak

Enam query mem-SUM kolom induk dan kolom anak dalam satu hasil join. Reproduksi SQL langsung,
satu order 100000 dengan dua baris pembayaran:

```text
--- query lama (SUM induk + LEFT JOIN anak) ---
 expected_idr | actual_idr
       200000 |     100000        <- selisih palsu 100000

--- agregasi anak lebih dulu ---
 expected_idr | actual_idr
       100000 |     100000
```

Dampaknya bukan hanya alarm palsu: selisih **negatif** palsu dapat menutupi selisih
**positif** nyata pada order lain, karena yang dibandingkan adalah jumlah agregat.

Bentuk data ini nyata di basis uji: **111 order** punya lebih dari satu baris pembayaran
(`order` + `service_adjustment`), dan `voucher_usages` hanya unik per
`(voucher_id, order_id)` sehingga satu order boleh memakai beberapa voucher.

**Perbaikan.** Enam query mengagregasi anak lebih dulu (`GROUP BY`) lalu join ke induk:
`payment_vs_order`, `merchant_settlement_vs_release`, `provider_cost_vs_invoice`,
`promo_subsidy_vs_redemption`, `voucher_discount_vs_usage`, `refund_vs_ledger`. Query
`platform_fee_vs_ledger` memakai pra-agregasi (`WITH fee_ledger`) menggantikan subquery
berkorelasi.

**Keputusan pada `refund_vs_ledger`:** join lama memetakan jurnal refund ke order lewat
`j.reference_id = o.id`, padahal jurnal refund memakai id **refund**, sehingga cabang itu
praktis tidak pernah cocok. Kini dipetakan lewat `payments` → `order_id`, sama seperti dua
query lain di berkas ini.

### Bukti test — dua arah, terhadap Postgres nyata

Test baru menjalankan **query asli** controller dalam transaksi yang selalu di-rollback.
Mock sengaja tidak dipakai: cacatnya berada di SQL, dan klien palsu tidak akan menangkapnya.
Test aktif hanya bila `ADMIN_SERVICE_TEST_DATABASE_URL` diisi — **melewatinya berarti bukti
belum ada, bukan lulus**.

```text
# KODE LAMA (perbaikan di-stash) — harus gagal
× dua voucher pada satu order tidak melipatgandakan nilai expected
× penggandaan tidak kembali saat pemakaian voucher bertambah jadi tiga
× selisih nyata tetap terdeteksi, bukan ikut tertutup perbaikan
Tests: 3 failed, 3 total

# KODE BARU
√ dua voucher pada satu order tidak melipatgandakan nilai expected (357 ms)
√ penggandaan tidak kembali saat pemakaian voucher bertambah jadi tiga (174 ms)
√ selisih nyata tetap terdeteksi, bukan ikut tertutup perbaikan (167 ms)
Tests: 3 passed, 3 total

npx tsc -b --noEmit → exit 0
```

Test kedua memakai **tiga** baris anak, bukan dua: perbaikan yang hanya menambal kasus dua
baris akan menggandakan lagi di tiga baris, dan test itu yang menangkapnya.

### Batas yang tidak diklaim

- **Angka absolut tidak diuji.** Endpoint menjumlahkan seluruh database, jadi asersi memakai
  selisih terhadap baseline dalam transaksi yang sama. Yang dibuktikan adalah invariannya.
- **Enam query lain tidak punya test fan-out sendiri.** Perbaikannya sejenis dan diterapkan,
  tetapi hanya `voucher_discount_vs_usage` yang diuji perilakunya per-baris.
- **Butir 6 (ingest lokasi) tetap NOT_VERIFIED** — butuh uji beban dan putus-sambung jaringan.

## Kesimpulan (ditulis ulang 2026-12-16)

Versi pertama kesimpulan ini mendaftar tiga hal yang, setelah dikerjakan, ternyata **tidak lagi benar**
dan dua di antaranya bahkan **tidak pernah** benar:

| Klaim lama | Keadaan sekarang |
|---|---|
| 14 tulisan DB masih menelan error | **0** di seluruh backend; penjaganya sendiri dulu rusak dan sudah diperbaiki (`BUG-SWALLOW-002.md`) |
| 3 HTTP client tanpa timeout eksplisit | **Salah sejak awal**: 12 dari 12 punya `Timeout`; kesalahan saya karena mencocokkan satu baris |
| 19 temuan gitleaks baru disampel | **19/19 ditriase**: semuanya positif palsu (§2.13 di `RH-009.md`) |

**Jitter sudah ditambahkan (2026-12-16).** Sebelumnya `RetryConfig` deterministik: backoff naik
300 ms → 3 s tanpa dispersi, sehingga percobaan ulang dari banyak klien bergerak serempak. Sekarang
`Jitter` (default 0.3) memendekkan delay secara acak ke 70–100% nilai backoff; hanya memendekkan,
tidak pernah melewati `MaxDelay`. Diterapkan di **kedua** paket resilience (order-service dan
`backend/pkg/resilience`), karena keduanya dipakai konsumen berbeda.

Bukti: `retry_jitter_test.go` di kedua paket — `TestApplyJitterSpreadsDelays` (delay penuh pada
random 0, batas bawah pada random 1), `TestApplyJitterDiffersBetweenClients` (dua klien → delay
berbeda, sifat yang memecah sinkronisasi), `TestApplyJitterNeverExceedsInput`,
`TestDefaultRetryConfigEnablesJitter`. Test-nya deterministik dengan sumber acak disuntikkan, bukan
mengukur waktu.

Yang **benar-benar** masih terbuka, dan sudah diverifikasi dengan kode:

1. **Cakupan retry sempit.** Dari klien HTTP keluar di order-service, hanya payment gateway yang
   memakai `WithRetry`; `integration_gateway_client`, `mlclient`, `maps_repository`,
   `notification/http_provider`, `inapp_passenger_notifier`, `sos_service`, `driver_penalty_service`
   dan `merchant_settlement_disburse_service` memanggil `client.Do` langsung.
2. **Authz baru terenumerasi untuk order-service** (0 dari 33 rute admin tanpa guard). payment,
   merchant, auth, dan admin-service belum dipetakan endpoint per endpoint.
3. ~~**Gitleaks riwayat git** (`detect --git`) belum dijalankan penuh; yang ditriase adalah pohon kerja.~~ **Dijalankan 2026-12-18.** `gitleaks detect --source . --redact` memindai **2.635 commit / 168,09 MB** dan menemukan **5 temuan**, semuanya aturan `generic-api-key`:
   - 2 di `backend/auth-service/internal/service/google_tx_persistence_test.go` — `t.Setenv("JWT_SECRET", "test-secret-untuk-transaksi-sosial-32ch")`. Fixture test yang jelas bukan kredensial, dan diset lewat `t.Setenv` sehingga tidak pernah menjadi konfigurasi lingkungan nyata.
   - 2 di `docs/task-evidence/RH-009.md` — justru **baris tabel triase ini sendiri** (nama kunci `system_configs`, idempotency key fixture, contoh token terpotong). Aturan itu menandai dokumentasi tentang dirinya sendiri.
   - 1 di `docs/bug-sweep/BUG-AUD009.md` — contoh contoh token terpotong berelipsis (berawalan `eyJhbGciOiJIUzI1`) yang terpotong dengan elipsis.

   Tidak ada temuan yang belum tercatat dari triase pohon kerja: pemindaian riwayat **tidak menemukan kebocoran baru**. Yang berubah hanyalah keyakinan — sebelumnya "riwayat belum diperiksa", sekarang "riwayat diperiksa dan bersih dari kredensial yang bisa dipakai".

   Batas yang dinyatakan: `--redact` menyembunyikan nilai pada laporan, dan 5 temuan ini saya klasifikasikan dengan membaca potongan baris pada commit aslinya (`git show <sha>:<path>`), bukan pada HEAD — baris di HEAD sudah bergeser karena dokumennya bertambah.

Catatan metode yang saya bawa dari ronde ini: dua klaim audit saya sendiri salah karena **cara
memeriksa**, bukan karena kode. Mencocokkan pola pada satu baris untuk konstruksi multi-baris, dan
menyimpulkan "tidak ada" dari pencarian yang berisik, keduanya menghasilkan temuan palsu. Angka
dalam dokumen ini sekarang menyebut bagaimana ia diperoleh.

## Triase lengkap 22 temuan tracked (2026-12-19)

Pemindaian `gitleaks detect --no-git` atas pohon kerja menghasilkan 217 temuan, tetapi
hanya **22 yang berada di berkas tracked**. Sebelumnya 19 yang ditriase sebagian; dengan
`git ls-files` sebagai filter, seluruh 22 dibaca barisnya satu per satu dan **semuanya
positif palsu** aturan `generic-api-key`.

| Kategori | Jumlah | Contoh |
|---|---|---|
| Nama kunci konfigurasi (bukan rahasia) | 5 | `PPH21_COURIER_RATE_NON_NPWP`, `PPH21_COURIER_RATE_NPWP` (kode produksi `roadside_settlement_tax_snapshot.go`), `marketing_ad_spend_30d_idr`, `on_demand_safety_v1` |
| Idempotency key fixture test | 14 | `topup-550e8400-…`, `withdraw-550e8400-…`, `idem-1234567890`, `proposal-key-12345`, `decision-key-12345`, `order-abc-promo-hemat10` |
| Token contoh terpotong dengan elipsis | 1 | contoh token terpotong berelipsis (berawalan `eyJhbGciOiJIUzI1`) di `landing-page/src/app/docs/page.tsx` — halaman dokumentasi publik |
| Respons API E2E lokal | 1 | `scripts/e2e/parity009/proof.txt:47` — artefak run terhadap `127.0.0.1:18083`, bukan kredensial layanan nyata |
| Dokumentasi triase itu sendiri | 3 | `BUG-AUD009.md` baris 43, 166, 168 — aturan menandai dokumentasi tentang dirinya |

Tidak ada kredensial yang bisa dipakai. Yang perlu dicatat: temuan di
`roadside_settlement_tax_snapshot.go` — satu-satunya di kode produksi — adalah nama kolom
`system_configs`, dan justru bukti bahwa tarif PPh21 dibaca dari konfigurasi, bukan literal.
