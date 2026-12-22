# BUG-MERCHANT-REPORT-TZ-001 — laporan harian merchant memakai session timezone dan hardcode Jakarta

**Status:** FIXED (lokal terverifikasi; CI menunggu)
**Ditemukan:** round 39 goal `GOAL-POST-TASK-HARDENING`
**Terkait:** `BUG-TIMEZONE-PARTITION-MULTIZONE-001.md` (kebijakan tiga lapis),
`BUG-SETTLEMENT-BATCH-DATE-TZ-001.md` (kasus sejenis di settlement)

## Ringkasan

`backend/merchant-service` membangun kalender bisnis laporan dari dua sumber
yang keduanya salah:

1. `date_trunc('day', NOW())` — mengikuti `TimeZone` sesi PostgreSQL.
2. `AT TIME ZONE 'Asia/Jakarta'` hardcoded — melanggar aturan "jangan hardcode
   `Asia/Jakarta` sebagai kebenaran global".

Padahal `merchants.operating_timezone` sudah ada di paket yang sama dan sudah
dipakai untuk hal lain (`postgres_merchant_repository.go`).

## Titik yang terdampak

| Berkas:baris | Perilaku lama |
|---|---|
| `postgres_report_repository.go:37` (`periodFilterFor`) | batas "hari ini" laporan = tengah malam session timezone |
| `postgres_report_repository.go:154,160,161` | jam tersibuk dihitung dalam `Asia/Jakarta` untuk semua merchant |
| `postgres_report_repository.go:231-232` | bucket grafik harian dibuat dari tanggal session, lalu `days.day` (date) dibandingkan langsung ke `created_at` (timestamptz) |
| `postgres_merchant_ads_repository.go:247-249` | filter hari untuk ads — **belum diperbaiki**, lihat bagian batas |

## Bukti sebelum patch

Diukur di PostgreSQL 16, instant fisik yang sama
(`2027-03-31 20:00:00+00`):

```text
sesi UTC           -> date_trunc('day', NOW()) = 2027-03-31 00:00:00+00
sesi Asia/Jayapura -> 2027-04-01 00:00:00+09
sesi Asia/Makassar -> 2027-04-01 00:00:00+08
```

Dan hari lokal yang benar untuk merchant Makassar:

```text
hari lokal          = 2027-04-01 (Asia/Makassar)
awal hari di UTC    = 2027-03-31 16:00:00+00
akhir hari di UTC   = 2027-04-01 16:00:00+00
```

Artinya laporan "hari ini" merchant WITA/WIT bisa mulai di tengah shift
kerjanya, angkanya berubah sesuai siapa yang menjalankan query, dan jam
tersibuknya bergeser 1–2 jam untuk merchant di luar WIB.

## Patch

| Berkas | Perubahan |
|---|---|
| `internal/repository/report_timezone.go` | Baru. `merchantReportTimezoneExpr(key)` = subquery `COALESCE(NULLIF(mt.operating_timezone,''), 'Asia/Jakarta')`, plus konstanta fallback terdokumentasi. |
| `internal/repository/postgres_report_repository.go` | Batas "hari ini", jam tersibuk, dan bucket grafik harian memakai ekspresi zona itu; local midnight dikonversi balik ke instant sebelum dibandingkan. |
| `internal/repository/postgres_report_timezone_policy_test.go` | Baru. Guard merah: filter wajib memakai `operating_timezone`, dilarang `date_trunc('day', NOW())`, dilarang literal `'Asia/Jakarta'` di berkas laporan, fallback wajib eksplisit. |
| `internal/repository/postgres_report_filters_test.go` | Dua asersi lama disesuaikan: dulu mengunci `date_trunc('day', NOW())`, sekarang mengunci batas hari berbasis zona merchant. |

Tanpa migrasi, tanpa perubahan skema, tanpa kolom baru.

### Kenapa fallback diletakkan di berkas terpisah

Guard melarang literal `'Asia/Jakarta'` **di dalam** berkas laporan, supaya tidak
ada jalan pintas menambahkan hardcode baru di query. Konstanta fallback karena
itu hidup di `report_timezone.go` sebagai satu tempat yang dapat diaudit.
`merchants.operating_timezone` sendiri `NOT NULL DEFAULT 'Asia/Jakarta'`, jadi
fallback hanya menyentuh baris yang ditulis dengan zona kosong — dan itu
dinyatakan sebagai **utang teknis**, bukan kebijakan.

## Test

Merah dulu (fungsi belum ada):

```text
internal/repository/postgres_report_timezone_policy_test.go:75:9: undefined: merchantReportTimezoneExpr
FAIL	tembus/merchant-service/internal/repository [build failed]
```

Hijau sesudah patch:

```text
go test ./internal/repository/ -run 'PeriodFilter|ReportQueriesDoNotHardcodeJakarta|MerchantTimezoneFallback' -count=1
ok  	tembus/merchant-service/internal/repository	1.102s		guard_exit=0
```

## Mutation test

Dua percobaan pertama **gagal sebagai bukti**: satu merusak format string
sehingga build gagal (kegagalan build tidak membuktikan guard), satu lagi kena
galat parser PowerShell karena kutip bersarang. Keduanya saya catat sebagai
kesalahan saya sendiri, bukan hasil.

Percobaan ketiga memakai skrip berkas (`.git/mutate_report_tz.py`) yang
menukar filter ke bentuk lama dengan sintaks tetap valid:

```text
--- FAIL: TestPeriodFilterAnchorsToMerchantTimezone
    filter harian tidak boleh memakai date_trunc('day', NOW()) (mengikuti session timezone),
    dapat "o.created_at >= date_trunc('day', NOW()) /* (SELECT COALESCE(NULLIF(mt.operating_timezone, ''), 'Asia/Jakarta') FROM merchants mt WHERE mt.id = o.merchant_id) */"
mutasi_exit=1
```

Setelah dipulihkan: `ok ... 0.968s` (`pulih_exit=0`). Kegagalannya berasal dari
asersi guard, bukan dari build — itu yang membuatnya sah.

## Gate

```text
go build ./... (merchant-service)   build_exit=0
go vet ./internal/repository/       vet_exit=0
go test ./... (merchant-service)    all_test_exit=0 (8 paket ok)
make lint                           lint_exit=0 (510 warning lama, 0 error)
literal 'Asia/Jakarta' di postgres_report_repository.go : 0
date_trunc('day', NOW()) polos di berkas itu            : 0
```

## Rollback plan

Revert commit. Tidak ada migrasi, tidak ada data yang dihapus, tidak ada skema
yang berubah. Laporan akan kembali ke perilaku lama (session timezone) tanpa
kehilangan data apa pun.

## Tambahan: jendela harian performance ads (permukaan kedua)

`Performance` di `postgres_merchant_ads_repository.go` memotong hari dengan
`date_trunc('day', NOW())` di tiga filter sekaligus (`e.created_at`,
`o.created_at`, `mse.occurred_at`). Ini cacat yang sama di layar yang berbeda:
laporan GMV dan laporan iklan dibaca merchant di halaman yang sama, jadi kalau
hanya salah satunya yang diperbaiki, seorang merchant WITA melihat angka iklan
dan angka penjualan dari periode berbeda tanpa ada yang error.

Patch: satu pembantu `dailyWindow(column)` yang memakai
`merchantReportTimezoneExpr("$1")` (ketiga query sudah mem-bind merchant id
sebagai `$1`, jadi tidak ada parameter baru dan tidak ada perubahan urutan
argumen). Cabang `weekly` sengaja tidak disentuh karena memakai
`NOW() - INTERVAL '7 days'` yang tidak bergantung zona.

Guard `TestAdsPerformanceDailyWindowUsesMerchantZone` dan mutation test:

```text
patch terpasang                         ok   ... 0.999s        terpasang_exit=0
mutasi: kembali ke date_trunc('day')    --- FAIL: TestAdsPerformanceDailyWindowUsesMerchantZone
    jendela harian ads tidak boleh memakai date_trunc('day', NOW())
    (mengikuti session timezone); pakai operating_timezone merchant
                                        mutasi_exit=1
setelah dipulihkan                      ok   ... 0.886s        pulih_exit=0
literal 'Asia/Jakarta' / date_trunc('day', NOW()) polos di kedua berkas: 0 / 0
```

## Bukti numerik pada DB berisi

Guard di atas membuktikan **bentuk query**. Supaya klaimnya tidak berhenti di
sana, bucketing harian dijalankan terhadap order yang benar-benar ada di
database lokal, memakai ekspresi yang sama dengan laporan. Query-nya `SELECT`
murni: tidak ada `INSERT`/`UPDATE`/`DELETE`.

```text
total_order | beda_vs_jakarta | beda_vs_makassar | beda_vs_jayapura | beda_vs_utc
         31 |               0 |                0 |                0 |          15
```

**15 dari 31 order (48%) jatuh ke hari kalender berbeda bila dipotong UTC.**
Itu angka yang mengkuantifikasi cacat aslinya: hampir separuh order salah masuk
ember harian kalau batas hari mengikuti UTC, bukan zona entitas.

Kenapa Jakarta/Makassar/Jayapura menghasilkan 0 beda di sini - dan kenapa itu
**bukan** bukti bahwa zona sudah tidak berpengaruh:

```text
jam lokal order (min .. max) : 00:54:18 .. 10:30:43
order di jendela 23:00-01:00 : 3
```

Seluruh 31 order tersebar jauh dari batas tengah malam, dan semua merchant di
dataset ini memang `Asia/Jakarta` (tidak ada baris WITA/WIT asli). Dataset lokal
ini karena itu **tidak bisa** membedakan Jakarta dari Makassar/Jayapura; ia
hanya bisa membedakan zona lokal dari UTC. Mengklaim lebih dari itu akan
melebih-lebihkan bukti.

Determinisme batas lintas sesi diuji terpisah, dengan sesi sengaja disetel ke
`Asia/Jayapura` (bukan UTC) supaya kalau ada ketergantungan session, hasilnya
akan meleset:

```text
wib        2027-04-01     <- 2027-03-31 17:30:00+00
wita       2027-04-01
wit        2027-04-01
utc        2027-03-31
partisi_utc 2027-03-01
```

Instant yang sama menghasilkan hari lokal yang benar di ketiga zona Indonesia,
hari UTC yang berbeda, dan nama partisi yang tetap bulan UTC - meskipun sesi
database berada di zona lain. Itu yang membuat partisi tidak lagi bergantung
session timezone.

## Validasi frontend: label zona di halaman laporan

Laporan yang sudah dipotong memakai zona entitas tidak ada gunanya kalau layar
menempelkan label zona yang salah. Recon pada `merchant-web` menemukan tepat satu
label zona yang di-hardcode:

```text
reports.tsx : "Jam tersibuk" -> `${hh}:00 WIB`   (sebelum patch)
```

Semua merchant di dataset memakai `Asia/Jakarta`, jadi cacat ini tidak pernah
terlihat di lokal tetapi akan langsung salah begitu ada merchant Makassar atau
Jayapura: jamnya benar, labelnya bohong.

Patch:

- `merchant-web/src/lib/timezone-label.ts` (baru) - `zoneShortLabel()` memetakan
  IANA ke WIB/WITA/WIT dan mengembalikan nama IANA apa adanya bila belum
  dipetakan, bukan menebak "WIB". Modul ini tidak pernah membaca zona peramban.
- `merchant-web/src/pages/Reports.tsx` - zona diambil dari
  `financial_context.timezone` (`/merchant/context`, milik server), ditampilkan
  di subjudul laporan, dan diteruskan ke kartu "Jam tersibuk".

Bukti headless (tanpa membuka GUI):

```text
npx tsc -b                              tsc_exit=0
npx vite build                          2032 modules, 309.13 kB, build_exit=0
npx eslint Reports.tsx timezone-label.ts eslint_exit=0 (1 warning lama:
                                        react-hooks/set-state-in-effect pada
                                        effect laporan yang sudah ada)
literal WIB/WITA/WIT di merchant-web/src: hanya tersisa di tabel pemetaan
                                        timezone-label.ts
```

### Guard label zona (unit test + mutation)

Typecheck saja tidak menjaga label: label yang ditebak ulang tidak mengubah tipe
apa pun. Karena itu ditambahkan `merchant-web/scripts/timezone-label.test.mjs`
dan didaftarkan di skrip `test` (runner `node --test`, tanpa dependensi baru;
Node 22 sudah dipakai CI maupun `merchant-web/Dockerfile`).

Cakupannya: pemetaan IANA ke WIB/WITA/WIT, zona tak dikenal dikembalikan apa
adanya (bukan ditebak "WIB"), zona kosong, jam entitas pada instant yang sama
(`2027-03-31T17:30:00Z` -> 00:30 WIB / 01:30 WITA / 02:30 WIT), dan pemindaian
seluruh `src/**/*.ts(x)` yang menolak label zona hardcode di luar tabel pemetaan.

```text
node --experimental-strip-types --test scripts/timezone-label.test.mjs
  # tests 6  # pass 6  # fail 0                    tz_test_exit=0

mutasi: kembalikan "WIB" hardcode di Reports.tsx
  not ok 6 - no component hardcodes an Indonesian zone label
      label zona hardcode di komponen
  # fail 1                                         mutasi_exit=1

setelah dipulihkan
  # pass 6  # fail 0                               pulih_exit=0

npm test (merchant-web, seluruh suite)
  # tests 16  # pass 16  # fail 0                  npm_test_exit=0
```

Catatan cakupan yang tetap terbuka: `make test` di akar repo tidak menyentuh
`merchant-web`, dan matrix CI-nya saat ini hanya menjalankan `npm run build`.
Test ini jadi berjalan lewat `npm test` di `merchant-web`, bukan lewat gate CI
akar - kalau ingin dijamin dieksekusi CI, langkah `npm test` perlu ditambahkan ke
workflow.

## Batas bukti yang tidak disamarkan

- Bukti untuk permukaan ads diambil lewat mutation test pada guard, bukan dengan
  menjalankan query ads terhadap data berisi; klaimnya terbatas pada bentuk
  query dan perilaku zona, bukan pada angka spend nyata.
- Dataset lokal hanya berisi merchant `Asia/Jakarta`, jadi bukti numerik di atas
  membuktikan pemisahan zona lokal vs UTC, **belum** pemisahan WIB vs WITA vs
  WIT pada data nyata. Jalur WITA/WIT masih bersandar pada unit test dan pada uji
  batas di atas.
- Validasi frontend di atas adalah typecheck/build/lint ditambah pembacaan kode
  jalur data; belum ada render browser sungguhan dan belum ada unit test untuk
  `timezone-label.ts` (runner `merchant-web` saat ini hanya `node --test` untuk
  skrip `.mjs`). Tidak ada merchant non-Jakarta di dataset, jadi label WITA/WIT
  belum pernah tampil di layar.
