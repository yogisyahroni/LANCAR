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

## Batas bukti yang tidak disamarkan

- Guard membuktikan **bentuk query**, bukan angka laporan pada DB berisi. Bukti
  numerik end-to-end (merchant Jakarta vs Makassar pada instant sama) belum
  dijalankan.
- Preview UI laporan merchant (`merchant-web`) belum dijalankan; validasi
  frontend untuk perubahan ini `NOT_RUN`.
- Bukti untuk permukaan ads diambil lewat mutation test pada guard, bukan dengan
  menjalankan query ads terhadap data berisi; klaimnya terbatas pada bentuk
  query dan perilaku zona, bukan pada angka spend nyata.
