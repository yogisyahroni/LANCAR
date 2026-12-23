# BUG-TIMEZONE-PARTITION-MULTIZONE-001 — partisi UTC + zona bisnis IANA

**Status:** DONE (partisi & jadwal menu), PARTIAL (audit sisa `jakartaLoc` dicatat sebagai utang)
**Tanggal:** 2026-12-22
**Area:** `database/migrations`, `backend/order-service`, `backend/admin-service`, `admin-dashboard`

---

## 1. Kebijakan yang ditegakkan

```
Partition = UTC.  Business logic = IANA timezone entitas.  Display = lokal berlabel.
```

Alasan pemisahan ini, bukan sekadar "kurang Asia/Jakarta":

- Indonesia punya tiga zona (WIB `Asia/Jakarta`, WITA `Asia/Makassar`, WIT `Asia/Jayapura`).
- TEMBUS akan multi-negara; tidak ada satu zona lokal yang benar untuk seluruh tabel event.
- Anchor `Asia/Jakarta` hanya menukar satu bug (bergantung session) dengan bug lain
  (Makassar bergeser 1 jam, Jayapura 2 jam), dan langsung salah untuk tenant Singapura/London.
- UTC tidak punya DST, tidak bergantung `SET TIME ZONE`, dan konsisten di lokal, CI, staging, produksi.

Kalender bisnis (jam buka merchant, jadwal menu, settlement harian, analytics per hari,
jadwal order) diturunkan dari `merchants.operating_timezone` (IANA) lewat `AT TIME ZONE`,
bukan dari nama partisi. Partisi adalah detail penyimpanan, bukan kalender bisnis.

### Revisi kebijakan

Rencana awal (anchor global `Asia/Jakarta`) **dibatalkan**. Alasannya bukan ketidaknyamanan
implementasi, tapi karena anchor itu sendiri salah untuk tiga zona Indonesia dan salah total
untuk pasar lain. Tidak ada bagian dari kebijakan lama yang dipertahankan.

---

## 2. Reconnaissance

Perintah yang dijalankan:

```bash
rg -n "tembus_ensure_partitions" database backend .github Makefile
rg -n "jakartaLoc|Asia/Jakarta|Asia/Makassar|Asia/Jayapura" backend -g "*.go"
rg -n "AT TIME ZONE 'Asia/Jakarta'" backend/order-service
rg -n "operating_timezone" database/migrations
rg -n "jakartaLoc|inJakarta|foodMerchantTimezone|OperatingTimezone|operating_timezone" backend/order-service
```

Temuan lokasi:

| Hal | Lokasi |
|---|---|
| Definisi fungsi (versi lama) | `database/migrations/20261125000001_partition_audit_and_proof_tables.sql:462` |
| Pemanggil migrasi | `20261125000001:599`, `scripts/db-maintenance.sh:77` |
| Pemanggil Go | **tidak ada** |
| Fungsi kedua berpola sama | `database/migrations/20260708000003_auto_partition_function.sql:12` |
| Parent terpartisi | `courier_locations`, `courier_gps_logs`, `audit_logs`, `courier_proof_attempts` |
| Pola nama (lama) | `<parent>_YYYY_MM` dari `date_trunc('month', NOW())` sesi |
| Kolom zona bisnis | `merchants.operating_timezone` (migrasi `20260908000014`, default `Asia/Jakarta`) |
| Resolver zona (sudah ada) | `backend/order-service/internal/service/order_service_geo.go:26` `foodMerchantTimezone()` |
| Pelanggaran SQL | `backend/order-service/internal/repository/food_menu_repository.go:43,46,47,49,50,294,295,296` |
| Pelanggaran display | `admin-dashboard/src/components/ActiveOrdersTable.tsx:36` (lama) |
| Sisa `jakartaLoc` | `reservation_service.go:414` (format pesan), `food_order_process_service.go:84` (fallback) |

Kesimpulan recon: masalahnya **bukan** ketiadaan kolom zona — `operating_timezone` dan
resolver per-merchant sudah ada dan sudah dipakai di jalur quote/order/validasi/reservasi.
Yang tersisa adalah dua tempat yang melewati resolver itu: SQL jadwal menu dan satu format
pesan reservasi, ditambah display dashboard yang menebak dari zona perangkat.

---

## 3. Bukti sebelum patch (MERAH)

### 3a. Partisi bergantung session — repro dua sesi

Instant fisik yang sama `2027-03-31 17:30:00+00` (= `2027-04-01 00:30:00+07`):

```
sesi UTC          -> month_start 2027-03-01 -> partisi *_2027_03
sesi Asia/Jakarta -> month_start 2027-04-01 -> partisi *_2027_04
```

Skema uji sebelum patch:

```
sesi UTC          : SUDAH ADA / nama 2027_03
sesi Asia/Jakarta : MERAH: partition "tzrepro_parent_2027_04" would overlap
                    partition "tzrepro_parent_2027_03"
```

Migrasi database bersih pada sesi Jakarta gagal (bukan bug teoretis):

```
ERROR 20261125000001_partition_audit_and_proof_tables.sql:
  "SELECT * FROM tembus_ensure_partitions(12);":
  ERROR: partition "courier_gps_logs_2027_04" would overlap partition
         "courier_gps_logs_2027_03" (SQLSTATE 42P17)
```

### 3b. SQL jadwal menu memaku zona global

```
$ go test ./internal/repository/ -run TestMenuScheduleSQLMemakaiZonaMerchant
    food_menu_timezone_policy_test.go:34: SQL jadwal menu masih memaku zona global:
      AT TIME ZONE 'Asia/Jakarta' menilai jam buka merchant WITA/WIT dengan jam WIB
    food_menu_timezone_policy_test.go:41: SQL jadwal menu tidak memakai
      timezone(COALESCE(NULLIF(<zona merchant>, ''), ...))
    food_menu_timezone_policy_test.go:45: SQL jadwal menu tidak menyebut operating_timezone
--- FAIL: TestMenuScheduleSQLMemakaiZonaMerchant
merah_exit=1
```

### 3c. Display memakai zona perangkat tanpa label

`formatScheduledTime` lama:

```ts
return format(new Date(iso), 'HH:mm')   // zona peramban admin, tanpa label
```

Order 18:00 WITA tampil 17:00 bagi admin berzona WIB dan 11:00 bagi admin di London,
tanpa penanda apa pun bahwa angkanya zona siapa.

---

## 4. Patch

### 4a. Migrasi partisi UTC

`database/migrations/20261222000001_partition_ensure_utc_anchor.sql`:

- `DROP FUNCTION tembus_ensure_partitions(INT)` lalu `CREATE OR REPLACE FUNCTION
  tembus_ensure_partitions(p_months_ahead INT DEFAULT 6, p_now TIMESTAMPTZ DEFAULT NOW())`.
- Anchor eksplisit: `utc_m := date_trunc('month', p_now AT TIME ZONE 'UTC')`;
  bound `utc_m AT TIME ZONE 'UTC'` dan `(utc_m + INTERVAL '1 month') AT TIME ZONE 'UTC'`.
- Nama: `<parent>_YYYY_MM` dari `to_char(utc_m, 'YYYY_MM')`.
- `EXCEPTION WHEN duplicate_table` → `SUDAH ADA`; `invalid_object_definition | check_violation`
  → `DILEWATI: <SQLERRM>` supaya database lama dengan partisi ber-anchor lain tidak memblokir migrasi.
- `+goose Down`: DROP fungsi 2-parameter, lalu kembalikan definisi 1-parameter lama apa adanya.
  **Tidak ada DROP/DELETE data partisi.**

`p_now` ada **hanya** untuk testability; pemanggil produksi memakai default `NOW()`.

### 4b. Pemanggilan awal dibuat toleran

`20261125000001:599` membungkus `PERFORM * FROM tembus_ensure_partitions(12);` dalam blok
`DO ... EXCEPTION WHEN OTHERS THEN RAISE NOTICE ...`. Headroom 12 bulan diisi ulang oleh
migrasi UTC di atas, jadi tidak ada cakupan yang hilang; hanya kegagalan yang tidak lagi
membatalkan seluruh rantai migrasi.

### 4c. SQL jadwal menu memakai zona merchant

`food_menu_repository.go` (dua situs, delapan perbandingan) diganti:

```sql
timezone(COALESCE(NULLIF((SELECT operating_timezone FROM merchants
                          WHERE merchants.id = merchant_menu_items.merchant_id), ''),
                  'Asia/Jakarta'), NOW())
```

Fallback `Asia/Jakarta` dipertahankan **hanya** untuk baris lama yang zonanya kosong, diberi
komentar eksplisit sebagai jalur fallback, bukan kebenaran global. Subquery (bukan JOIN)
dipilih agar tidak mengubah kardinalitas hasil.

### 4d. Display layer

- `backend/admin-service/src/controllers/orders.controller.ts`: tambah kolom
  `(SELECT m.operating_timezone FROM merchants m WHERE m.id = o.merchant_id) AS operating_timezone`.
  `withCanonicalOrderContract` memakai spread `...row`, jadi kolom lolos ke respons.
- `admin-dashboard/src/components/ActiveOrdersTable.tsx`: `formatScheduledTime(iso, timezone)`
  memformat jam di zona entitas dengan `Intl.DateTimeFormat({ timeZone })` dan menambahkan label
  `WIB`/`WITA`/`WIT`; bila zona entitas kosong atau tidak dikenal, hasilnya ditandai `(lokal)`
  alih-alih diam-diam tampil seolah jam merchant.

---

## 5. Bukti sesudah patch (HIJAU)

### 5a. Migrasi database bersih, dua sesi

```
sesi UTC,          DB tembus_utc_a: goose: successfully migrated to version 20261222000001   utc_exit=0
sesi Asia/Jakarta, DB tembus_utc_b: goose: successfully migrated to version 20261222000001   jkt_exit=0
```

Sebelum patch, skenario Jakarta gagal; sesudah patch, kedua sesi menghasilkan versi migrasi
yang sama.

### 5b. Regresi partisi (WIB / WITA / WIT)

```
=== tembus_utc_a ===
NOTICE: HIJAU: partisi courier_gps_logs_2031_03 ber-anchor UTC
  (FOR VALUES FROM ('2031-03-01 00:00:00+00') TO ('2031-04-01 00:00:00+00'))
  dan identik lintas session WIB/WITA/WIT
exit=0
=== tembus_utc_b ===
NOTICE: HIJAU: partisi courier_gps_logs_2031_03 ber-anchor UTC
  (FOR VALUES FROM ('2031-03-01 00:00:00+00') TO ('2031-04-01 00:00:00+00'))
  dan identik lintas session WIB/WITA/WIT
exit=0
```

Skrip memeriksa: fungsi ber-`p_now`, nama identik pada session `UTC`/`Asia/Jakarta`/`Asia/Jayapura`,
nama mengikuti bulan UTC, bound fisik `00:00 UTC`, boundary WITA/WIT mendarat di bulan UTC sama,
dan tanggal bisnis lokal WIB/WITA/WIT ketiganya `2031-04-01` (sengaja berbeda dari bulan partisi —
itu justru pemisahan yang ditegakkan).

### 5c. Mutation test (dua arah)

Mutasi 1 — fungsi dikembalikan ke 1-parameter tanpa `p_now`:

```
ERROR: MERAH: tembus_ensure_partitions masih 1-parameter tanpa p_now;
        tidak bisa diuji lintas session
mutasi_exit=3
```

Mutasi 2 — `p_now` **dipertahankan**, hanya `AT TIME ZONE 'UTC'` dicabut:

```
ERROR: MERAH: nama partisi berbeda antar session
  (UTC=courier_gps_logs_2031_03, Jakarta=courier_gps_logs_2031_04,
   Jayapura=courier_gps_logs_2031_04)
mutasi2_exit=3
```

Mutasi 2 inilah yang membuktikan penjaga benar-benar menegakkan kebijakan, bukan hanya
memeriksa bentuk tanda tangan fungsi.

### 5d. SQL jadwal menu

```
$ go test ./internal/repository/ -run TestMenuScheduleSQLMemakaiZonaMerchant
--- PASS: TestMenuScheduleSQLMemakaiZonaMerchant
ok  tembus/order-service/internal/repository    0.179s
hijau_exit=0

$ go build ./...
build_exit=0
```

Bukti ekspresi pada Postgres nyata (data merchant sungguhan, satu diubah ke WITA dalam transaksi):

```
                  id                  | operating_timezone |  jam_bisnis   | jam_wib_lama
--------------------------------------+--------------------+---------------+--------------
 40c418c3-04a5-4a69-8364-391a363da3a0 | Asia/Jakarta       | 17:12:06.5412 | 17:12:06.5412
 b8000000-0000-4000-8000-00000000b801 | Asia/Makassar      | 18:12:06.5412 | 17:12:06.5412
```

Merchant WIB tetap sama dengan cara lama (tidak ada regresi untuk mayoritas merchant);
merchant WITA kini dinilai 1 jam lebih maju, sesuai zonanya.

### 5e. Display layer

```
$ npx tsc -b
tsc_exit=0

$ npx eslint src/components/ActiveOrdersTable.tsx
✖ 36 problems (0 errors, 36 warnings)    # seluruhnya warning `no-explicit-any` yang sudah ada
eslint_exit=0
```

**Tidak dijalankan:** verifikasi visual di browser (halaman order terjadwal di
admin-dashboard). Bukti yang ada bersifat tipe + lint, bukan tangkapan layar. Dicatat sebagai
`NOT_RUN` agar tidak terbaca sebagai sudah dilihat.

---

## 6. Rollback plan

1. `goose -dir database/migrations postgres "$DSN" down` → migrasi `20261222000001`
   mengembalikan definisi 1-parameter lama dan menghapus fungsi 2-parameter. **Tidak ada data
   yang disentuh** oleh Down.
2. Bila rollback perlu segera tanpa goose: `DROP FUNCTION tembus_ensure_partitions(INT, TIMESTAMPTZ);`
   lalu jalankan ulang definisi lama dari `20261125000001`. Partisi yang sudah dibuat tetap ada
   dan tetap valid — ia hanya tidak akan diperbarui sampai fungsi baru dipasang kembali.
3. Partisi lama yang bound-nya bergeser (dibuat dari sesi non-UTC) **tidak** diubah oleh migrasi
   ini. Bulan yang bertabrakan dilaporkan sebagai `DILEWATI: <SQLERRM>` dan tetap tercakup
   partisi lama. Bila suatu saat perlu dirapikan, urutannya
   `DETACH PARTITION` → rename → `ATTACH PARTITION` pada salinan DB staging lebih dulu,
   dan itu pekerjaan terpisah dengan dry-run sendiri — belum dilakukan.
4. Rollback frontend bersifat murni kode: `git revert` pada commit display layer.

---

## 7. Sisa pekerjaan (utang tercatat, bukan diselesaikan diam-diam)

| Sisa | Dampak | Status |
|---|---|---|
| `reservation_service.go:414` memformat pesan reservasi dengan `jakartaLoc` | merchant WITA/WIT melihat jam pesan reservasi bergeser 1–2 jam | **DITUTUP** (GOAL-ARCHITECTURE-GAPS B.1, commit `ffd203e2`): fallback dipindah ke `platformDefaultLocation()` yang membaca `PLATFORM_DEFAULT_TIMEZONE`; zona merchant tetap menang |
| `food_order_process_service.go:84` jatuh ke `jakartaLoc` | hanya saat `operating_timezone` kosong (fallback terlabel) | **DITUTUP** (B.1): `activationLocation` kini `platformDefaultLocation()`; test merchant kosong + zona tidak valid ada di `platform_timezone_test.go` |
| `food_merchant_repository.go:35,38,41` masih memakai fallback literal `'Asia/Jakarta'` | benar untuk baris berzona; salah hanya untuk baris kosong | tercatat |
| Partisi lama ber-anchor +00 dari `20261001000002` | tercakup, tidak tabrakan | tidak diubah (sesuai larangan) |
| `BroadcastComposer.tsx` memaku label "WIB" di baris 794 | jadwal broadcast ditampilkan seolah selalu WIB | **DITUTUP** (B.2): label kini dari `Intl.DateTimeFormat().resolvedOptions().timeZone` dan `timeZone: browserZoneName`. Nomor baris 794 sudah tidak berlaku — label ada di `:38-55`, format jam di `:60-69`, dan satu-satunya "WIB" tersisa adalah komentar di `:34`. Dikunci `admin-dashboard/scripts/broadcast-timezone.test.mjs` (`npm test`, 5 test, dieksekusi job `admin-dashboard-a11y`) |
| Settlement/analytics daily per zona merchant | belum diaudit | belum diperiksa |
| Verifikasi visual browser | belum | `NOT_RUN` |

Sisa-sisa ini **tidak** menghalangi staging lock untuk bagian partisi (production blocker
sesungguhnya sudah tertutup), tetapi harus dibaca sebagai pekerjaan terbuka, bukan selesai.

---

## 8. Gate

| Gate | Hasil |
|---|---|
| Migrasi DB bersih sesi UTC | PASS (`utc_exit=0`) |
| Migrasi DB bersih sesi Asia/Jakarta | PASS (`jkt_exit=0`) |
| Regresi partisi dua sesi | PASS (`exit=0` keduanya) |
| Mutation test | PASS (MERAH pada dua mutasi berbeda) |
| Test penjaga SQL jadwal menu | PASS (merah→hijau) |
| `go build ./...` order-service | PASS |
| `tsc -b` admin-dashboard | PASS |
| `eslint` berkas yang diubah | PASS (0 error) |
| `make test` | lihat `docs/task-evidence/DX-2026-005.md` |
| `make lint` | lihat `docs/task-evidence/DX-2026-005.md` |
| `validate_task_evidence.py` | lihat `docs/task-evidence/DX-2026-005.md` |
| CI | lihat `docs/task-evidence/DX-2026-005.md` |

---

## 9. Gate CI yang ditambahkan

`.github/workflows/coverage-gate.yml`, tepat setelah langkah migrasi:

```yaml
- name: Partition timezone regression (Asia/Jakarta vs UTC)
  run: |
    set -euo pipefail
    psql "$DSN" -v ON_ERROR_STOP=1 -q -f scripts/ci/check-partition-timezone.sql
```

Skrip berjalan di dalam transaksi `BEGIN ... ROLLBACK`, jadi tidak meninggalkan partisi uji
di database yang diperiksa.


## Tambahan ronde ini: notifikasi reservasi dine-in

Recon di awal goal mencatat `reservation_service.go:414` sebagai "sisa utang".
Sesudah diperiksa, itu bukan utang kosmetik melainkan cacat yang bisa dilihat
pelanggan.

### Recon

| Titik | Temuan |
|---|---|
| `reservation_service.go:414` | `reservation.SlotStart.In(jakartaLoc)` - zona global, **cacat nyata** |
| `food_order_process_service.go:84` | `jakartaLoc` hanya nilai awal, langsung ditimpa `foodMerchantTimezone(merchant.OperatingTimezone)` di baris 86 - **bukan cacat** |
| `food_menu_repository.go` | sudah memakai `COALESCE(NULLIF(operating_timezone,''),'Asia/Jakarta')` sejak ronde sebelumnya - **bukan cacat** |

`reservation_service.go:414` ada di `CreateDineInOrder`. Merchant sudah diambil di
baris 344 dan `foodMerchantTimezone` sudah ada di `order_service_geo.go:26`, jadi
zonanya tersedia tanpa query tambahan.

### Test penjaga (gagal dulu)

`TestCreateDineInOrderNotificationUsesMerchantTimezone` memakai `recNotif`
(stub baru yang merekam pesan, karena `stubNotification` bawaan membuangnya) dan
merchant `Asia/Makassar` dengan slot `2027-04-01 23:30 WITA`:

```text
--- FAIL: TestCreateDineInOrderNotificationUsesMerchantTimezone
    reservation_service_test.go:580: notifikasi harus memakai jam zona merchant
    (WITA = 23:30), dapat "Meja T-table-1 untuk 2 tamu pada 01 Apr 22:30"
merah_exit=1
```

Jam 22:30 itu WIB. Pelanggan Makassar menerima jam satu jam lebih awal daripada
slot yang ia pilih sendiri - dan tidak ada test yang menangkapnya sebelumnya
karena jalur notifikasi selalu berjalan dengan `notificationSvc` nil di test lama.

### Patch

`reservation_service.go` memakai `foodMerchantTimezone(merchant.OperatingTimezone)`
dengan `jakartaLoc` hanya sebagai fallback bila merchant nil, disertai komentar
alasannya. Bentuk pesan tidak berubah, jadi tidak ada perubahan kontrak.

### Sesudah patch

```text
go build ./...                              build_exit=0
go vet ./internal/service/                  vet_exit=0
go test ./internal/service/  -count=1       ok  svc_test_exit=0
go test ./... -count=1 (order-service)      ok  all_test_exit=0  (15 paket)
```

Kebijakan tiga lapis kini berlaku tanpa pengecualian global yang tidak
terdokumentasi: partisi UTC, business logic memakai IANA zona entitas, display
memakai zona entitas + label.


## Tambahan ronde ini: label zona pada penjadwal broadcast

### Recon

Titik yang sempat dicatat sebagai utang ternyata bukan di
`admin-dashboard/src/components/BroadcastComposer.tsx` (berkas itu tidak ada),
melainkan `admin-dashboard/src/pages/broadcasts/BroadcastComposer.tsx:794`.

Semantik yang ditemukan:

| Bukti | Isi |
|---|---|
| `BroadcastComposer.tsx:264` | `new Date(scheduledAtLocal).toISOString()` - jam dinding input ditafsirkan di zona PERAMBAN |
| `BroadcastComposer.tsx:815, 991` | `new Date(...).toLocaleString('id-ID')` - tampil tanpa nama zona |
| `broadcast.service.ts:172-179` | backend hanya memvalidasi instant masa depan; tidak menafsirkan jam dinding |
| `20260825000001_create_broadcasts.sql:26` | `scheduled_at TIMESTAMPTZ`; tabel `broadcasts` TIDAK punya kolom zona |
| migrasi & admin-service | pencarian `timezone`/`time_zone` pada broadcast: tidak ada hasil |

Kesimpulan: label "WIB" itu salah, karena instant yang benar-benar terbentuk
mengikuti zona peramban admin. Tidak ada zona entitas yang bisa dipakai sebagai
ganti, jadi memperbaiki labelnya menjadi jujur adalah satu-satunya patch yang
tidak mengubah perilaku penjadwalan.

### Patch

`BroadcastComposer.tsx` menambah `browserZoneName` (IANA dari
`Intl.DateTimeFormat().resolvedOptions().timeZone`), `browserZoneShortLabel`,
dan `formatScheduleWallClock` yang menyertakan nama zona. Label input jadwal,
ringkasan, dan dialog konfirmasi memakai ketiganya. Semantik payload
(`new Date(...).toISOString()`) TIDAK diubah, dan backend tidak disentuh.

### Bukti - dan batasnya

```text
npx tsc -b                                    tsc_exit=0
npx eslint src/pages/broadcasts/BroadcastComposer.tsx
   0 errors, 1 warning lama (baris 600, bukan dari perubahan ini)   eslint_exit=0
npx vite build                                build_exit=0
make lint (repo)                              0 errors, 510 warnings lama   lint_exit=0
make test (repo)                              test_exit=0
validate_task_evidence.py                     TASK EVIDENCE GATE PASSED
```

**Bukti merah-dulu untuk perubahan ini `NOT_RUN`, dan itu bukan kelalaian yang
disamarkan.** `admin-dashboard` tidak punya test runner unit: nol berkas
`*.test.ts(x)` di `src`, tanpa `vitest`/`jest` di devDependencies, dan
`package.json` hanya punya `dev`, `build`, `lint`, dan dua skrip Playwright.
Menulis test penjaga di paket ini berarti menambah dependensi uji baru, yang di
luar cakupan empat butir goal. Utangnya dicatat: **test runner unit untuk
`admin-dashboard` belum ada**, dan sampai itu ditambahkan, perubahan UI di paket
ini hanya bisa dibuktikan lewat `tsc` + `eslint` + `vite build`.

## Tambahan ronde ini: settlement daily memakai zona market kurir

Ini menutup DoD "settlement daily memakai local date yang benar" untuk jalur
payout roadside. Detail lengkap ada di
`BUG-SETTLEMENT-BATCH-DATE-TZ-001.md`; ringkasannya di bawah.

### Recon

Audit lama berhenti pada `CURRENT_DATE` di
`roadside_settlement_finalizer.go:193`. Setelah dibaca, ternyata itu satu-satunya
penulis `payout_records.batch_date`:

| Bukti | Isi |
|---|---|
| `00008_missing_tables.sql:131` | `batch_date DATE` - nilai tanggal tanpa zona |
| `roadside_settlement_finalizer.go:193` | `... 'pending', CURRENT_DATE` |
| `payout_repo.go:35,41` | kolom dibaca/ditulis terpisah, tanpa perhitungan tanggal |
| `roadside_settlement_source*` | `RoadsideSettlementSource` tidak membawa zona apa pun |
| `courier_profiles.market_code` -> `courier_market_configs.timezone` | satu-satunya rantai zona IANA yang tersedia untuk order roadside (tidak ada merchant) |

Diukur di PostgreSQL 16: instant `2027-03-31 20:00:00+00` menghasilkan
`2027-03-31` pada sesi UTC dan `2027-04-01` pada sesi `Asia/Jayapura`. Jadi
hipotesis "batch harian bergantung session timezone" **terbukti**, bukan
diasumsikan.

### Patch

`settlement_batch_date.go` (baru) memuat `settlementBatchDate` +
`resolveBatchDateLocation` + `loadCourierMarketTimezone`. Finalizer mengirim
tanggal itu sebagai parameter `$7`; `CURRENT_DATE` hilang dari SQL. JOIN memakai
`LOWER()` di kedua sisi `market_code` karena kolom itu tidak konsisten hurufnya
antar tabel (`MARKET-CODE-AUDIT.md`) - tanpa normalisasi, query mencocokkan nol
baris dan bug tersembunyi di balik fallback. Diverifikasi pada database lokal:
56 baris `courier_profiles` cocok.

Kolom tetap `DATE`, tanpa migrasi, tanpa perubahan skema.

### Bukti

```text
go test ./internal/repository/ -run 'RoadsidePayoutBatchDate|SettlementBatchDate'
    --- PASS: TestRoadsidePayoutBatchDateDoesNotUseSessionDate
    --- PASS: TestSettlementBatchDateFollowsEntityZone (11 sub-test: WIB/WITA/WIT/UTC/DST)
    --- PASS: TestSettlementBatchDateFallsBackWhenZoneMissing
    ok  	tembus/order-service/internal/repository	0.165s

mutation test (CURRENT_DATE dikembalikan sementara)
    --- FAIL: ... batch_date payout tidak boleh memakai CURRENT_DATE   mutasi_exit=1
    setelah dipulihkan: ok 0.178s

go test ./... (order-service)   all_test_exit=0   (15 paket)
make lint                       lint_exit=0       510 warnings / 0 errors (baseline)
```

### Batas bukti yang tidak disamarkan

- Jalur WITA/WIT baru terbukti lewat unit test. Katalog `courier_market_configs`
  saat ini hanya berisi `id | Asia/Jakarta`, jadi belum ada kurir bermarket
  WITA/WIT untuk diuji end-to-end.
- Sisa `CURRENT_DATE` di backend lain **bukan** agregasi analytics:
  `halal_expiry_date` dan `valid_until` adalah pembanding tanggal kedaluwarsa,
  dan keduanya belum ditriase di bawah goal ini.
- Agregasi harian yang benar-benar memakai session timezone ditemukan di
  `merchant-service` (`postgres_report_repository.go:37,231-232`,
  `postgres_merchant_ads_repository.go:247-249`) dan `ads-service`
  (`postgres_repository.go:456` - yang ini sudah memakai `AT TIME ZONE $2`,
  jadi lebih benar). Keduanya **belum diperbaiki**; dicatat sebagai temuan
  terbuka untuk putaran terpisah, karena menyentuh laporan merchant dan scope-nya
  lebih luas dari satu titik.

**Koreksi terhadap dua butir di atas** (ditambahkan kemudian, bukan menimpa
catatan aslinya): agregasi harian `merchant-service` **sudah diperbaiki** di
putaran 39-43 — `postgres_report_repository.go` dan
`postgres_merchant_ads_repository.go` kini memakai `operating_timezone` merchant,
dengan bukti mutation test dan bukti numerik pada DB berisi di
`BUG-MERCHANT-REPORT-TZ-001.md`. Bacaan "belum diperbaiki" di atas adalah
keadaan saat catatan itu ditulis.

## Celah bukti scheduled order WITA/WIT (ditutup)

Butir DoD "scheduled order memakai timezone merchant" sebelumnya hanya
dibuktikan di WIB. Recon putaran ini menjawab dua hal sekaligus:

1. **Jalur produksi sudah benar.** `food_quote_service.go:77` dan
   `food_order_service.go:89` memanggil
   `validateScheduledAtForMerchant(..., merchant.OperatingTimezone, ...)`.
   Versi WIB (`validateScheduledAt`) hanya tersisa dipakai test.
2. **Dua "utang" yang tercatat ternyata bukan cacat.**
   `food_order_process_service.go:84` dan `reservation_service.go:414` memakai
   `jakartaLoc` hanya sebagai nilai awal yang **langsung ditimpa**
   `foodMerchantTimezone(merchant.OperatingTimezone)` sebelum dipakai.

Yang benar-benar kosong adalah bukti, jadi ditambahkan
`scheduled_order_timezone_test.go` dengan kasus yang sengaja **berbeda hasil**
antara WIB dan zona merchant (kasus yang lolos di kedua zona tidak membuktikan
apa pun):

```text
dengan kode saat ini
  --- PASS: TestValidateScheduledAt_MerchantTimezoneWITA_WIT (5 subtest)   hijau_exit=0

mutasi: zona merchant diabaikan, validasi kembali ke WIB
  --- FAIL: .../wita_02:10_ditolak_karena_lewat_tutup
      harus ditolak (02:10 WITA > tutup 02:00, sedangkan di WIB masih 01:10),
      tapi lolos
  --- FAIL: .../wit_02:10_ditolak_karena_lewat_tutup
  --- FAIL: .../wita_lintas_tengah_malam_tetap_hari_yang_sama
  FAIL

setelah dipulihkan: ok 0.199s ; berkas produksi bersih (tidak ada diff)

go build ./...                        build_exit=0
go vet ./internal/service/            vet_exit=0
go test ./... (order-service)         all_test_exit=0
make lint                             lint_exit=0 (510 warning lama, 0 error)
```

Catatan kejujuran proses: skrip mutasi sempat mencetak `mutasi_exit=0` karena
`$LASTEXITCODE` di PowerShell tertimpa `Select-String` di pipeline. Bukti
sahihnya adalah keluaran `--- FAIL` beserta pesan asersinya, bukan angka exit
yang tercetak itu.
