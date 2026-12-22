# BUG-SETTLEMENT-BATCH-DATE-TZ-001 — `batch_date` payout mengikuti session timezone PostgreSQL

**Status:** FIXED (lokal terverifikasi, CI menunggu)
**Ditemukan:** round 32 goal `GOAL-POST-TASK-HARDENING`
**Terkait:** `BUG-TIMEZONE-PARTITION-MULTIZONE-001.md` (kebijakan tiga lapis)

## Ringkasan

`FinalizeRoadsideSettlement` menulis `payout_records.batch_date` dengan
`CURRENT_DATE`. `CURRENT_DATE` mengikuti `TimeZone` sesi PostgreSQL, bukan zona
bisnis entitas. Payout yang sama karena itu masuk batch harian berbeda
tergantung siapa yang menjalankan prosesnya.

## Bukti sebelum patch

Diukur langsung pada PostgreSQL 16 (bukan diasumsikan):

```sql
SET TIME ZONE 'UTC';
SELECT CURRENT_DATE::text;            -- 2026-12-22
SET TIME ZONE 'Asia/Jayapura';
SELECT CURRENT_DATE::text;            -- 2026-12-22 (instant yang sama)
SELECT (timestamptz '2027-03-31 20:00:00+00')::date::text;
-- sesi UTC        -> 2027-03-31
-- sesi Asia/Jayapura -> 2027-04-01
```

Instant fisik `2027-03-31 20:00:00+00` adalah satu titik waktu; yang berbeda
hanya sesi. Untuk kurir di market WIT, batch hariannya bisa mundur satu hari
terhadap kalender bisnisnya sendiri, dan untuk laporan harian angka bisa
berbeda antara lokal dan CI.

## Akar masalah

Ini bukan "kurang `Asia/Jakarta`". Ini pelanggaran kebijakan tiga lapis:
tanggal bisnis dihitung di lapisan database dari session timezone, bukan dari
zona IANA entitas.

## Sumber zona yang benar

Order roadside tidak punya merchant, jadi zona merchant bukan pilihan. Rantai
yang dipakai:

```
payout_records.courier_id          (merujuk users.id)
  -> courier_profiles.user_id
  -> courier_profiles.market_code
  -> courier_market_configs.timezone   (IANA name, multi-negara by design)
```

`market_code` **tidak** konsisten hurufnya antar tabel (lihat
`MARKET-CODE-AUDIT.md`), jadi JOIN memakai `LOWER()` di kedua sisi. Tanpa
normalisasi itu, query mencocokkan nol baris dan bug tersembunyi di balik
fallback — pola yang sudah pernah terjadi di repo ini.

Diverifikasi pada database lokal: query join mengembalikan **56 baris**
`courier_profiles` yang cocok ke `courier_market_configs`. Katalog saat ini
berisi `id | Asia/Jakarta`; jalur WITA/WIT terbukti lewat unit test, bukan
lewat data seed, sampai ada market WITA/WIT nyata.

## Patch

| Berkas | Perubahan |
|---|---|
| `backend/order-service/internal/repository/settlement_batch_date.go` | Baru. `settlementBatchDate(now, timezone)` + `resolveBatchDateLocation` + `loadCourierMarketTimezone(ctx, tx, courierUserID)`. |
| `backend/order-service/internal/repository/roadside_settlement_finalizer.go` | `CURRENT_DATE` diganti `$7` yang diisi `settlementBatchDate(time.Now(), courierTimezone)`. |
| `backend/order-service/internal/repository/roadside_settlement_batch_date_policy_test.go` | Baru. Guard sumber + 11 sub-test zona + guard fallback. |

Kolom tetap `DATE`. Tidak ada migrasi, tidak ada perubahan skema, tidak ada
perubahan perilaku bisnis selain asal tanggalnya.

### Fallback yang jujur

`resolveBatchDateLocation` menolak string kosong **secara eksplisit**:
`time.LoadLocation("")` mengembalikan UTC tanpa error, dan itu sempat membuat
kasus zona kosong menghasilkan tanggal UTC (terbukti merah di test sebelum
dipatch). Fallback terakhir adalah zona market default repo, bukan zona server.
Ini **utang teknis yang tercatat**, bukan solusi: kurir tanpa
`courier_market_configs` aktif akan memakai zona default, dan itu terlihat di
kode sebagai konstanta bernama, bukan tersembunyi.

## Test

Merah dulu (fungsi belum ada):

```
internal\repository\roadside_settlement_batch_date_policy_test.go:55:10: undefined: settlementBatchDate
FAIL	tembus/order-service/internal/repository [build failed]
```

Merah kedua — fungsi ada tetapi fallback belum menolak string kosong:

```
zona Asia/Jakarta: batch_date = 2027-04-01, mau 2027-03-31
fallback zona kosong = 2027-03-31, mau 2027-04-01 (zona bisnis default)
```

Dua kegagalan itu **bukan** bug kode: tabel harapan tes saya sendiri yang salah
hitung (pukul 20:00 UTC memang sudah 1 April di WIB), dan satu kegagalan nyata
pada fallback. Keduanya dibedakan sebelum patch berikutnya.

Hijau sesudah patch:

```
--- PASS: TestRoadsidePayoutBatchDateDoesNotUseSessionDate
--- PASS: TestSettlementBatchDateFollowsEntityZone (11 sub-test)
--- PASS: TestSettlementBatchDateFallsBackWhenZoneMissing
ok  	tembus/order-service/internal/repository	0.165s
```

Sub-test mencakup WIB, WITA, WIT pada dua instant pembeda, UTC, dan dua market
DST (`Europe/London`, `America/New_York`) sebagai bukti multi-negara.

## Mutation test

Guard membaca teks sumber, jadi harus dibuktikan menggigit. `$7` dikembalikan
sementara menjadi `CURRENT_DATE`:

```
--- FAIL: TestRoadsidePayoutBatchDateDoesNotUseSessionDate
    batch_date payout tidak boleh memakai CURRENT_DATE (session timezone); hitung dari zona market kurir
mutasi_exit=1
```

Sesudah dipulihkan: `ok ... 0.178s`, dan sisa `CURRENT_DATE)` di kode **0**.
Komentar penjelas di source diabaikan guard (hanya baris `//` yang dibuang),
supaya dokumentasi bug tidak memicu tes palsu.

## Gate

```
go test ./... (order-service)   all_test_exit=0   (15 paket ok, repository 2.021s)
make lint                       lint_exit=0       510 warnings / 0 errors (sama dengan baseline)
```

## Rollback plan

Tidak ada migrasi dan tidak ada data yang dihapus. Rollback = revert commit;
`batch_date` yang sudah tertulis tetap bernilai tanggal yang benar untuk
market masing-masing, dan tidak ada partisi atau tabel yang dibuang.

## Yang belum dibuktikan

- Jalur WITA/WIT lewat integrasi DB: katalog market baru berisi pasar `id`,
  jadi belum ada kurir bermarket WITA/WIT nyata untuk diuji end-to-end.
- CI untuk commit patch ini belum dijalankan saat file ini ditulis.
