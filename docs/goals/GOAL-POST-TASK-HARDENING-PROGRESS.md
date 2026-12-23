# GOAL-POST-TASK-HARDENING — progress

**Branch:** `staging`
**Mulai:** 2026-12-22
**Status:** PARTIAL (butir 1, 2, 3 selesai; butir 4 belum)

## Aturan yang dipegang sepanjang goal

- Commit per butir, **push per round** (satu push = satu run CI). Keputusan owner
  2026-12-17 di AGENTS.md §5. Penyimpangan dari kadens "push per butir" dicatat di
  sini sebagai keputusan owner, bukan kelalaian.
- Tidak menurunkan floor coverage, tidak menaikkan `maxSkips`, tidak menambah sqlx
  named query, tidak menyentuh data produksi.
- Setiap perbaikan didahului recon berbasis kode dan dibuktikan dengan test yang
  **gagal dulu**, bukan patch yang langsung hijau.

---

## Butir 1 — Timezone safety: partisi UTC + zona bisnis IANA — DONE

**Kebijakan:** `Partition = UTC. Business logic = IANA timezone entitas. Display = lokal berlabel.`

### Recon
- Fungsi lama: `database/migrations/20261125000001_partition_audit_and_proof_tables.sql:462`.
- Pemanggil: migrasi `:599`, `scripts/db-maintenance.sh:77`; **tidak ada** pemanggil Go.
- Parent terpartisi: `courier_locations`, `courier_gps_logs`, `audit_logs`, `courier_proof_attempts`.
- 59 titik `Asia/Jakarta` di backend; sebagian besar sudah benar lewat
  `foodMerchantTimezone(merchant.OperatingTimezone)`.
- Pelanggaran nyata: 8 perbandingan `NOW() AT TIME ZONE 'Asia/Jakarta'` di
  `food_menu_repository.go`, dan display `ActiveOrdersTable.tsx` yang memakai zona perangkat.

### Keputusan penting: rencana anchor Jakarta DIBATALKAN
Usulan awal meng-anchor ke `Asia/Jakarta`. Itu ditolak karena Indonesia punya tiga
zona (WIB/WITA/WIT) dan produk akan multi-negara — satu zona lokal selalu salah
untuk sebagian tabel. Partisi dipindah ke UTC; kalender bisnis tetap per-entitas.
Tidak ada bagian dari rencana lama yang dipertahankan.

### Bukti dua arah
- DB bersih, sesi UTC: `utc_exit=0`; sesi `Asia/Jakarta`: `jkt_exit=0`.
- Gate regresi: HIJAU `exit=0` di kedua DB, bound identik
  `2031-03-01 00:00:00+00` s/d `2031-04-01 00:00:00+00`.
- Mutation test: MERAH `exit 3` untuk mutasi tanda tangan, dan MERAH `exit 3` untuk
  mutasi anchor dengan gejala aslinya
  (`UTC=2031_03`, `Jakarta=2031_04`, `Jayapura=2031_04`).
- SQL jadwal menu: test penjaga `merah_exit=1` → `hijau_exit=0`; ekspresi diuji pada
  Postgres nyata (Jakarta tetap `17:12`, Makassar menjadi `18:12`).
- Frontend: `tsc_exit=0`, `eslint_exit=0`.

### Terbuka (jujur, bukan selesai)
Filter hari ads di `merchant-service`, bukti numerik end-to-end laporan,
jalur WITA/WIT settlement yang baru terbukti lewat unit test, dan verifikasi
visual browser (`NOT_RUN`).

Sudah tertutup sesudah section ini pertama ditulis: `reservation_service.go:414`
(ronde 30), fallback `food_order_process_service.go:84` (terbantahkan: nilai awal
yang langsung ditimpa), label WIB di `BroadcastComposer.tsx:794` (ronde 31),
dan settlement daily (section di bawah).

### Tambahan: settlement daily memakai zona market kurir

DoD "settlement daily memakai local date yang benar" ditutup di ronde 33-35.
Detail: `docs/bug-sweep/BUG-SETTLEMENT-BATCH-DATE-TZ-001.md`.

**Recon membatalkan asumsi saya sendiri.** Sumber zona bukan
`merchants.operating_timezone` - order roadside tidak punya merchant. Rantainya
`payout_records.courier_id` (`users.id`) -> `courier_profiles.user_id` ->
`market_code` -> `courier_market_configs.timezone`. `market_code` tidak konsisten
hurufnya antar tabel, jadi JOIN memakai `LOWER()` di kedua sisi; diverifikasi di
DB lokal: 56 baris cocok.

**Hipotesis terbukti di Postgres, bukan diasumsikan:** instant
`2027-03-31 20:00:00+00` memberi `2027-03-31` di sesi UTC dan `2027-04-01` di
sesi `Asia/Jayapura`.

```
guard test        merah (undefined: settlementBatchDate) -> hijau (11 sub-test WIB/WITA/WIT/UTC/DST)
mutation test     CURRENT_DATE dikembalikan -> merah dengan pesan sebabnya -> dipulihkan hijau
go test ./...     order-service all_test_exit=0 (15 paket)
make lint         lint_exit=0 (510 warning lama, 0 error)
```

Dua kegagalan di tengah dicatat apa adanya: satu dari tabel harapan tes yang
salah hitung (bukan bug kode), satu bug nyata (`time.LoadLocation("")` diam-diam
memberi UTC sehingga fallback tak pernah jalan).

### Tambahan: analytics daily laporan merchant memakai zona entitas

DoD "analytics daily memakai local date yang benar" ditutup di round 39-41.
Detail: `docs/bug-sweep/BUG-MERCHANT-REPORT-TZ-001.md`.

**Recon menemukan dua cacat:** `date_trunc('day', NOW())` (mengikuti session
timezone) **dan** hardcode `AT TIME ZONE 'Asia/Jakarta'` untuk jam tersibuk -
pelanggaran langsung aturan "jangan hardcode Asia/Jakarta sebagai global truth".

**Terbukti di Postgres:** instant `2027-03-31 20:00:00+00` memberi
`2027-03-31 00:00+00` di sesi UTC, `2027-04-01 00:00+09` di Jayapura, dan
`2027-04-01 00:00+08` di Makassar; hari lokal Makassar yang benar adalah
rentang UTC `16:00` sampai `16:00`.

```
go build ./... / go vet / go test ./... (merchant-service)   exit 0 semua (8 paket ok)
make lint                                                    lint_exit=0 (510 warning lama)
literal 'Asia/Jakarta' di postgres_report_repository.go      0
date_trunc('day', NOW()) polos di berkas itu                 0
mutation test (filter dikembalikan ke bentuk lama)           MERAH pada asersi, hijau setelah dipulihkan
```

Mutation test gagal **sebagai bukti** dua kali sebelumnya (build rusak akibat
format string cacat, lalu galat parser PowerShell). Keduanya dicatat sebagai
kesalahan proses, bukan hasil.

Terbuka: bukti numerik end-to-end pada DB berisi, filter hari ads
(`postgres_merchant_ads_repository.go:247-249`), dan preview UI laporan
(`NOT_RUN`).

### Tambahan: jendela harian performance ads ikut zona entitas

Permukaan kedua ditutup di round 43. Tiga filter harian di `Performance`
(`e.created_at`, `o.created_at`, `mse.occurred_at`) memakai
`date_trunc('day', NOW())`, jadi angka iklan dan angka penjualan bisa berasal
dari periode berbeda di halaman yang sama untuk merchant WITA/WIT.

```
patch terpasang / mutasi / dipulihkan   hijau / MERAH pada asersi / hijau
go build + go vet + go test ./...       exit 0 semua (8 paket ok)
make lint                               lint_exit=0 (510 warning lama)
literal 'Asia/Jakarta' di kedua berkas laporan   0
date_trunc('day', NOW()) polos di keduanya       0
```

Bukti numerik pada DB berisi sudah dijalankan (query `SELECT` murni pada 31
order nyata, memakai ekspresi laporan yang sama):

```
beda_vs_jakarta=0  beda_vs_makassar=0  beda_vs_jayapura=0  beda_vs_utc=15/31
```

48% order berpindah hari kalau dipotong UTC, sementara selisih nol untuk
WITA/WIT dijelaskan oleh dataset (semua merchant `Asia/Jakarta`, order hanya
tersebar 00:54-10:30 lokal) - dicatat sebagai keterbatasan data, bukan kelulusan.
Determinisme batas dibuktikan dengan sesi `Asia/Jayapura`: instant sama ->
WIB/WITA/WIT `2027-04-01`, UTC `2027-03-31`, partisi `2027-03-01`.

Validasi frontend untuk permukaan laporan sudah dijalankan. Recon menemukan satu
label zona hardcode di `merchant-web` ("Jam tersibuk" selalu mencetak `WIB`);
kini label diturunkan dari `financial_context.timezone` lewat
`src/lib/timezone-label.ts`, dan halaman laporan menyebut zona tokonya.

```
npx tsc -b    exit 0      npx vite build   exit 0 (2032 modules)
npx eslint    exit 0 (1 warning lama)     literal WIB/WITA/WIT: hanya di tabel
```

Guard label zona sudah ada dan terbukti menggigit:
`merchant-web/scripts/timezone-label.test.mjs` terdaftar di skrip `test`
(`node --test`, Node 22 - tanpa dependensi baru).

```
test label zona           6 pass, fail 0          tz_test_exit=0
mutasi "WIB" hardcode     not ok 6 (asersi)       mutasi_exit=1
setelah dipulihkan        6 pass, fail 0          pulih_exit=0
npm test merchant-web     16 pass, fail 0         npm_test_exit=0
```

CI untuk `c8701538`: `CI/CD Staging` run `51118014296` sempat `failure` karena
job `Notification` mati dalam 3 detik (`curl` ke Telegram, `exit code 35`) -
bukan kegagalan test; setelah re-run menjadi `success` (attempt 2, 34 success /
3 skipped / 0 failure), dan ketiga workflow lain juga success.

Yang masih terbuka: pemisahan WIB vs WITA vs WIT pada data nyata (belum ada
merchant non-Jakarta di dataset), render browser sungguhan, dan fakta bahwa
matrix CI `merchant-web` hanya menjalankan `npm run build` - jadi `npm test`
perlu ditambahkan ke workflow agar guard ini benar-benar dieksekusi CI.

### Scheduled order WITA/WIT

Recon membantah dua utang yang lama tercatat: `jakartaLoc` di
`food_order_process_service.go:84` dan `reservation_service.go:414` hanya nilai
awal yang langsung ditimpa `foodMerchantTimezone`, dan jalur produksi memang
memanggil `validateScheduledAtForMerchant`. Yang kosong hanya bukti, jadi
ditambahkan `scheduled_order_timezone_test.go` dengan kasus yang sengaja berbeda
hasil antara WIB dan zona merchant.

```
kode saat ini                     5 subtest PASS
mutasi: zona merchant diabaikan   3 subtest FAIL pada asersi
setelah dipulihkan                ok, berkas produksi bersih
go build / vet / go test ./...    exit 0
make lint                         0 error (510 warning lama)

CI a6d8773d: CI/CD Staging run 51133330482 success
             35 success / 3 skipped by design / 0 failure
             Task Evidence Gate, Coverage Gate, Security Scan - success
```

### Guard `merchant-web` akhirnya dieksekusi CI

Celah yang tersisa dari putaran sebelumnya sudah ditutup. Recon membuktikan
`staging.yml` tidak punya job dengan `working-directory: ./merchant-web`:
`npm run test` di baris 143-145 milik `frontend`, `npm test` di baris 266-268
milik `backend/admin-service`, dan Dockerfile `merchant-web` hanya `npm ci` +
`npm run build`. Artinya `scripts/timezone-label.test.mjs` hijau hanya lokal.

Job `Merchant Web Unit Test` ditambahkan (node 22, `npm ci`, `npm test`).
Baseline lokal 16 pass / 0 fail; YAML divalidasi parser (28 job, job baru
terbaca); validator PASSED. Tidak ada kode aplikasi yang berubah.

### Butir 2, 3, 4 goal ditutup dengan bukti, bukan patch

Diperiksa ulang terhadap kode hari ini, bukan terhadap catatan lama:

- **Butir 2** `agreement_repo.go` (auth-service, bukan order-service) sudah
  memakai tiga `defer func() { _ = rows.Close() }()` dan tiga `rows.Err()`;
  test regresi `agreement_repo_rows_err_test.go` hijau 3/3.
- **Butir 3** angka `DX-2026-003` diukur ulang lewat `countSwallowed()`:
  `total_pemanggilan=148`, `jumlah_berkas=38` - sama dengan yang tertulis.
- **Butir 4** assertion DSN di kedua step dan policy skip lokal sudah ada,
  tetapi tidak ada yang menjaganya. Guard baru
  `scripts/ci/dsn-second-run-guard.mjs` memeriksa keduanya untuk kedua step dan
  disambungkan ke step PREPARE. Mutasi pada workflow asli (hapus baris 312)
  membuat `9 pass` menjadi `8 pass / 1 fail`; setelah dipulihkan kembali
  `9 pass / 0 fail`.

CI `ba3849c1`: Coverage Gate `51146596134` success dengan log guard terbaca
(`node --test .../dsn-second-run-guard.test.mjs`, `# pass 9`, `# fail 0`),
CI/CD Staging `51146596260` success 36/3/0, Task Evidence Gate dan Security Scan
juga success.

### Gate lokal penuh

Dijalankan setelah semua perubahan masuk `staging`, jadi yang diukur adalah
keadaan yang benar-benar dikirim:

```
make test    suite penuh, seluruh layanan            test_exit=0
make lint    510 problems (0 errors, 510 warnings)   lint_exit=0
validator    TASK EVIDENCE GATE PASSED               validator_exit=0
```

Seluruh 510 warning lint sudah ada sebelum ronde ini; tidak ada error baru.

---

## Butir 2 — Triase `defer rows.Close()` — DONE (real bug)

**Koreksi lokasi:** berkas ada di `backend/auth-service`, bukan order-service.

**Klasifikasi:** `rows.Err()` tidak dibaca = **real bug**. `errcheck` pada
`defer rows.Close()` = true positive tetapi bukan bug perilaku (diselesaikan dengan
pengabaian eksplisit). CI memakai `golangci-lint@latest` tanpa pin = **drift nyata**,
dicatat terpisah.

**Bukti:** tanpa patch 3/3 FAIL (`merah_exit=1`), dengan patch 3/3 PASS
(`hijau_exit=0`), dan tiga temuan `errcheck` di berkas itu hilang.

Catatan proses: versi pertama driver palsu selalu menggagalkan `Next()` sehingga
`List()` berhenti di `COUNT(*)` dan test-nya lolos tanpa membuktikan apa pun.
Driver diperbaiki; bukti hijau yang salah alasan tidak dipakai.

---

## Butir 3 — Sinkronisasi `DX-2026-003.md` — DONE

148 pemanggilan / 38 berkas, tabel bentuk pemanggilan diselaraskan
(28 + 120 + 0 = 148), catatan penurunan 153/39 → 148/38 ditambahkan. Validator PASSED.

---

## Butir 4 — Regression gate CI second-run DSN + local skip policy — DONE (sebagian terbantahkan)

### Recon yang membalik premis

Dua dari empat risiko yang ditulis di goal ternyata tidak ada:

1. Step run **pertama** sudah punya assertion `: "${VAR:?}"` *dan* probe
   `dsnprobe`. Yang benar-benar tanpa penjaga hanya step run **kedua** — ia
   membawa DSN di `env:` tetapi tidak memeriksanya.
2. `t.Fatalf` unconditional pada DSN kosong **tidak ditemukan**. Enam berkas yang
   diperiksa sudah memakai pola CI-fatal / lokal-skip; dari 482 berkas test, 58
   membaca DSN dan mayoritas `t.Skip` berpesan jelas.
3. `validate_task_evidence.py` **tidak pernah** mem-parse keluaran test. `SKIP`
   tidak muncul di berkas itu; `ALLOWED_GATE` adalah status field evidence
   dokumen. Kebijakan skip yang sebenarnya ada di `coverage-gate.mjs` +
   `go-skip-count.py`, dikunci `coverage-gate.behavior.test.mjs`.

### Yang dikerjakan

Assertion kehadiran DSN + probe konektivitas `dsnprobe` ditambahkan di awal step
run kedua (`coverage-gate.yml:314-330`), diduplikasi dari run pertama secara
sengaja: job-level `env:` pernah membuat fixture merchant menyala di paket yang
salah dan gate merah karena alasan yang tidak berhubungan (run 50600564645).

Tidak ada berkas test Go yang diubah — menambah `requireDSN` di sana justru akan
melonggarkan aturan "DSN kosong di CI harus FAIL" yang sudah ditegakkan.

### Bukti dua arah

```
DSN kosong -> "...DSN TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL tidak diset di run kedua"   merah_exit=1
DSN terisi -> "GUARD LULUS: kedua DSN tersedia"                                         hijau_exit=0
YAML sesudah patch -> yaml_ok jobs=1                                                    yaml_exit=0
```

---

## Gate

| Gate | Hasil |
|---|---|
| Migrasi DB bersih (UTC / Jakarta) | PASS (`exit=0` keduanya) |
| Gate regresi partisi | PASS (HIJAU di dua sesi) |
| Mutation test | PASS (MERAH pada dua mutasi) |
| Test penjaga SQL jadwal menu | PASS (merah→hijau) |
| Test regresi `rows.Err()` | PASS (merah→hijau) |
| `go build ./...` order-service | PASS |
| `tsc -b` + `eslint` admin-dashboard | PASS |
| `validate_task_evidence.py` | PASS |
| Guard DSN run kedua (dua arah) | PASS (merah→hijau) |
| `make lint` | PASS (`lint_exit=0`, 0 error, 510 warning lama) |
| `make test` | PASS (`test_exit=0`, seluruh suite) |
| CI untuk `6b788d59` | PASS (`Coverage Gate`, `Security Scan Pipeline`, `Task Evidence Gate`, `CI/CD Staging` semuanya success) |
| Guard batch_date settlement (merah→hijau + mutation test) | PASS |
| CI untuk `86943bec` | PASS (keempat workflow success) |
| CI untuk `963418ca` | PASS (keempat workflow success; `CI/CD Staging` run `51088830756`, 39 job 0 gagal) |
| CI untuk `c3f79446` | PASS (keempat workflow success; `CI/CD Staging` run `51311608211`, 39 job 0 gagal, 3 job `skipped`: k6, Auth Core Part A, E2E Browser) |
| Bukti integrasi DB berisi (Postgres nyata) | PASS (run `51311608211`, job `Migration Test` `158512359595` success; log memuat `connected to database "tembus_ci"` dan `CREATE EXTENSION`) |
| Ratchet errcheck | 376 → **346** (`96e067c2` order-service 20 rollback, `c3f79446` gateway 8 encode, `ea74bf43` merchant-service 2 pembersihan). Tidak ada plafon dinaikkan |
| `scripts/check-lint.sh` di CI Linux | **BARU DIEKSEKUSI** oleh job `errcheck-ratchet` (run `51324220015`, job `158554842002`). Sebelum ini skrip tidak pernah dipanggil workflow mana pun — CI hanya menjalankan `check-lint-target-coverage.sh`. Status pada saat catatan ini ditulis: `in_progress`, **bukan** diklaim PASS |

CI dibaca hanya setelah `git rev-parse HEAD` dan `git rev-parse origin/staging`
dipastikan sama, sehingga run yang dinilai memang milik commit yang dimaksud.

Catatan proses: listing run sempat menampilkan `CI/CD Staging` sebagai
`in_progress` padahal run sudah selesai; status akhir diambil dari run id
langsung ditambah hitungan job gagal, bukan dari listing.
