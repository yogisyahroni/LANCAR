# Runbook — Menjalankan load test PERF-2026-001

**Skrip:** `scripts/load/perf-2026-001.k6.js`
**Konteks:** ADR 0004 D5 butuh baseline rps + CPU + RSS sebelum rewrite gateway
Rust dapat diputuskan. Tanpa baseline, klaim penghematan tetap ASSUMED.

## 1. Prasyarat

| Item | Cek |
|---|---|
| k6 terpasang | `k6 version` (dipasang lewat `winget install GrafanaLabs.k6`) |
| Stack hidup | `docker ps` → `tembus-gateway`, `tembus-order`, `tembus-db`, `tembus-redis` up |
| Gateway sehat | `curl -o /dev/null -w "%{http_code}" http://127.0.0.1:18080/health` → `200` |
| `pwsh` | `pwsh -v` (PowerShell 5.1 hang pada deteksi proxy, jangan dipakai) |

Port gateway: `API_GATEWAY_HOST_PORT` di `.env` (default `.env` repo ini `18080`,
skrip memakai `http://127.0.0.1:18080` sebagai default).

## 2. Dua jebakan yang menghabiskan waktu

### 2.1 `JWT_SECRET` di `.env` belum tentu yang dipakai container

Container bisa jalan berjam-jam dengan secret dari sesi sebelumnya. Gejalanya:
semua request `401 Invalid or expired token` walau token terbentuk benar.

Bandingkan tanpa mencetak nilainya:

```bash
grep -E '^JWT_SECRET=' .env | cut -d= -f2- | tr -d '\r' | sha256sum | cut -c1-16
docker exec tembus-order printenv JWT_SECRET | tr -d '\r\n' | sha256sum | cut -c1-16
```

Kalau hash berbeda, pakai yang dari container:

```bash
export JWT_SECRET="$(docker exec tembus-order printenv JWT_SECRET | tr -d '\r\n')"
```

### 2.2 Rate limit gateway 100/menit memblokir semua load test

`backend/api-gateway/src/index.ts:451` — `GENERAL_RATE_LIMIT_PER_MINUTE`
default **100**. Pada 5 ping/s bucket habis dalam 20 detik, dan hasilnya
terbaca sebagai ±40% gagal padahal order-service membalas `200` untuk semuanya.

Cek header respons: `ratelimit-policy: 100;w=60` berarti limiter umum aktif.

Naikkan untuk jendela load-test saja. Env shell menang atas `.env`, jadi
file konfigurasi tidak perlu diubah:

```bash
GENERAL_RATE_LIMIT_PER_MINUTE=100000 docker compose up -d --no-deps api-gateway
docker exec tembus-gateway printenv GENERAL_RATE_LIMIT_PER_MINUTE   # -> 100000
```

Pulihkan setelah selesai:

```bash
docker compose up -d --no-deps api-gateway
```

Catatan: kode membatasi override maksimum `100_000` dan menolak nilai < 100
(`index.ts:452`), jadi ini bukan jalan pintas mematikan limiter.

## 3. Smoke test (10 detik keputusan, ~105 detik run)

```bash
export PATH="$PATH:/c/Program Files/k6"
export JWT_SECRET="$(docker exec tembus-order printenv JWT_SECRET | tr -d '\r\n')"

PERF_ONLY=tracking PERF_PING_RPS=5 k6 run scripts/load/perf-2026-001.k6.js
```

Lulus bila `ping 200` = **100%** dan `http_req_failed` = **0.00%**.

Hasil acuan pada stack lokal (2026-12-13): `247` request, `0` gagal,
p95 `34,4 ms`. Angka ini hanya membuktikan jalur dan auth benar — **bukan**
kapasitas, karena bebannya 5 rps.

## 4. Baseline untuk ADR 0004 D5

Dua shell. Tanpa sampler, angka CPU/RSS tidak ada dan baseline tidak sah.

Shell B:
```bash
pwsh -NoProfile -File scripts/load/sample-resources.ps1 \
  -DurationSeconds 140 -OutFile perf-resources.csv
```

Shell A:
```bash
PERF_ONLY=tracking,callback \
  k6 run scripts/load/perf-2026-001.k6.js \
  --summary-export perf-tracking-baseline.json
```

`PERF_ONLY` wajib. Komentar di skrip menjelaskan alasannya: quote dan create
dibatasi kuota maps provider, jadi menggabungkan semua flow membuat flow lambat
mencuri hasil flow lain dan angkanya tidak dapat diatribusikan.

### Yang harus dicatat

- `http_req_duration` p95/p99 per flow
- `http_req_failed` per flow
- dari `perf-resources.csv`: CPU dan RSS `tembus-order` serta `tembus-gateway`
  pada rps yang tercatat
- lock waiter Postgres, connection used, Redis ops

Angka CPU/RSS itulah yang mengisi `averageValue` di
`deploy/k8s/hpa-rps-signals.yaml` (sekarang masih ditandai `UNVERIFIED`).

## 5. Menaikkan beban ke target roadmap

Default skrip adalah angka *rehearsal*, bukan target roadmap:

| Env | Default | Target roadmap |
|---|---|---|
| `PERF_PING_RPS` | 600 | 10.000 |
| `PERF_QUOTE_RPS` | 400 | 2.500 |
| `PERF_CREATE_RPS` | 60 | 250 |
| `PERF_CALLBACK_RPS` | 40 | 5 |

Naikkan bertahap (150 → 300 → 600) sampai `http_req_failed` mulai naik. Titik
itu adalah saturasi yang dicari, bukan kegagalan alat.

Pada laptop, generator k6 sendiri bisa menjadi bottleneck sebelum server.
Kalau CPU `k6` sudah 100% sementara `tembus-order` masih santai, naikkan beban
dari mesin lain atau pakai `k6 cloud`, dan catat itu sebagai batas pengukuran.

## 6. Membersihkan

```bash
rm -f perf-tracking-baseline.json perf-resources.csv
docker compose up -d --no-deps api-gateway   # kembalikan rate limit 100/menit
```

## 7. Batas keabsahan baseline (dibaca sebelum memakai angkanya)

Run 2026-12-13 pada stack lokal (16 vCPU):

| Jalur | Target | Dicapai | p95 | Gagal |
|---|---:|---:|---:|---:|
| `/tracking/location` @ 600 rps | 600 | 84,2 rps | 8,5 s | 0% |
| `/tracking/location` @ 300 rps | 300 | 60,4 rps | 7,3 s | 4,77% |

Puncak sumber daya: Postgres **186%**, gateway 77%, order-service **38%**,
Redis 4%, koneksi DB 41, lock waiter 0.

**Angka ini bukan baseline kapasitas.** `perf-2026-001.k6.js` punya dua cacat
fixture:

1. **Satu `courier_id` untuk semua request** — populasi kurir nyata tidak seperti
   itu.
2. **Koordinat acak** di `trackingFlow` terbaca sebagai teleport oleh deteksi
   anomali, jadi setiap ping memicu jalur antifraud dan menulis
   `courier_gps_violations`. Dalam 2 menit terbentuk 42.764 baris untuk satu
   kurir, lalu `antifake_service.go:65-78` menjalankan tiga `COUNT(*)` per ping
   di atasnya (577 detik total waktu DB).

Yang **sah** disimpulkan dari run ini: beban ada di Postgres, bukan di service Go
(rasio 4,9x). Yang **tidak sah**: menyebut angka rps sebagai kapasitas.

### Baseline yang sah butuh

1. Seed banyak kurir dan sebarkan `courier_id` antar VU.
2. Pergerakan wajar, bukan `Math.random()` — contohnya ada di
   `scripts/load/tracking-ingest.k6.js`.
3. Ukur `/api/v1/tracking/sync` (jalur aplikasi kurir), bukan
   `/tracking/location` (hanya dipakai load test).

## 8. Mengukur dengan fixture yang sah (`tracking-ingest.k6.js`)

Bagian 7 menjelaskan kenapa angka dari `perf-2026-001.k6.js` tidak boleh dipakai
sebagai kapasitas. Skrip `scripts/load/tracking-ingest.k6.js` memperbaiki kedua
cacat itu dan mendukung dua jalur.

### 8.1 Seed pool kurir (sekali)

```bash
docker exec -i tembus-db psql -U postgres -d tembus -v count=500 -f - \
  < scripts/load/seed-tracking-couriers.sql

docker exec tembus-db psql -U postgres -d tembus -t -A -c \
  "SELECT u.id FROM users u JOIN courier_profiles cp ON cp.user_id=u.id \
   WHERE u.phone_number LIKE 'perf-courier-%' \
   ORDER BY (regexp_replace(u.phone_number,'\D','','g'))::int;" \
  > scripts/load/tracking-couriers.txt
```

Seed bersifat idempoten (id deterministik lewat `uuid_generate_v5`) dan membuat
`users` + `courier_profiles` + `courier_availability_state`, semuanya offline
supaya tidak mengganggu dispatch nyata.

Catatan skema yang ditemukan saat menulis seed — semuanya ditegakkan database,
jadi seed yang salah akan ditolak, bukan diam-diam diterima:

| Aturan | Nilai yang sah |
|---|---|
| `vehicle_type` | `bebek`, `matic`, `sport`, `sepeda` |
| `verification_status` | `pending`, `approved`, `rejected`, `suspended` |
| `onboarding_status = 'ACTIVE'` | butuh `is_verified` **dan** `onboarding_checklist->>'passed' = true` |

### 8.2 Reset riwayat pelanggaran sebelum setiap run

```bash
docker exec tembus-db psql -U postgres -d tembus -t -A -c \
  "DELETE FROM courier_gps_violations v USING users u \
   WHERE u.id=v.courier_id AND u.phone_number LIKE 'perf-courier-%';"
```

Wajib. Fix pertama setiap proses k6 baru bisa berbeda posisi dengan fix terakhir
proses sebelumnya, dan itu satu-satunya sumber pelanggaran pada fixture ini.
Tanpa reset, angka p95 run berikutnya bercampur dengan biaya antifraud.

### 8.3 Jalankan

```bash
export PATH="$PATH:/c/Program Files/k6"
export JWT_SECRET="$(docker exec tembus-order printenv JWT_SECRET | tr -d '\r\n')"

# jalur produksi (aplikasi kurir memakai ini), 20 titik per request
PERF_PATH=sync PERF_RPS=50 PERF_BATCH=20 PERF_DURATION=60s \
  k6 run scripts/load/tracking-ingest.k6.js --summary-export perf-sync.json

# jalur lama, 1 titik per request
PERF_PATH=ping PERF_RPS=1000 PERF_DURATION=60s \
  k6 run scripts/load/tracking-ingest.k6.js --summary-export perf-ping.json
```

Jaga **titik/detik** sama saat membandingkan: `sync` 50 rps x 20 = 1.000
titik/detik, `ping` 1.000 rps x 1 = 1.000 titik/detik.

### 8.4 Kriteria fixture bersih

Setelah run, dua hal ini harus benar sebelum angkanya dipakai:

```bash
# 1. tidak ada pelanggaran baru (fixture tidak memicu antifraud)
docker exec tembus-db psql -U postgres -d tembus -t -A -c \
  "SELECT count(*) FROM courier_gps_violations v JOIN users u ON u.id=v.courier_id \
   WHERE u.phone_number LIKE 'perf-courier-%';"

# 2. UPSERT benar-benar menyentuh baris (bukan short-circuit)
docker exec tembus-db psql -U postgres -d tembus -t -A -c \
  "SELECT count(*) FROM courier_profiles cp JOIN users u ON u.id=cp.user_id \
   WHERE u.phone_number LIKE 'perf-courier-%' AND cp.current_location IS NOT NULL;"
```

Hasil validasi 2026-12-13: run 15 detik pada 20 rps x 20 titik → **0% gagal**,
**0 pelanggaran** baru, dua run berurutan sama-sama bersih.

Pergerakan yang dipakai: osilasi amplitudo 0,01 derajat (~1,1 km) periode 100
langkah, sehingga delta antar-fix maksimum ~22 m — jauh di bawah
`GPSVelocityNoiseFloorKM` (100 m) milik `domain.DetectGPSAnomalies`.

### 8.5 Membersihkan pool

```bash
docker exec tembus-db psql -U postgres -d tembus -c "
DELETE FROM courier_availability_state WHERE courier_id IN (
  SELECT cp.id FROM courier_profiles cp JOIN users u ON u.id=cp.user_id
  WHERE u.phone_number LIKE 'perf-courier-%');
DELETE FROM courier_gps_violations WHERE courier_id IN (SELECT id FROM users WHERE phone_number LIKE 'perf-courier-%');
DELETE FROM courier_profiles WHERE user_id IN (SELECT id FROM users WHERE phone_number LIKE 'perf-courier-%');
DELETE FROM users WHERE phone_number LIKE 'perf-courier-%';"

rm -f scripts/load/tracking-couriers.txt
```

### 8.6 Angka acuan (fixture sah, 2026-12-13)

Jalur `sync`, titik/detik sama, 500 kurir, 0 pelanggaran antifraud:

| Binary | Titik/detik | p50 | p95 | p99 | Gagal |
|---|---:|---:|---:|---:|---:|
| per-titik (sebelum) | 400 | 53,8 ms | **93,9 ms** | 172,0 ms | 0% |
| batch (sesudah) | 400 | 23,9 ms | **38,7 ms** | 69,5 ms | 0% |
| batch, beban naik | 1.000 | 24,4 ms | **86,8 ms** | 272,3 ms | 0% |

Sumber daya pada 1.000 titik/detik (16 vCPU): Postgres puncak **123%**
(rata-rata 39%), order-service **24%** (13%), gateway **61%** (28%),
pgbouncer 9%, Redis 3%, koneksi DB 32, lock waiter 0.

Titik saturasi belum ditemukan — 1.000 titik/detik masih 0% gagal. Untuk
menemukannya, naikkan `PERF_RPS` bertahap (`50 -> 75 -> 100` pada batch 20)
sampai `http_req_failed` bergerak, dan catat resource saat itu.

Membandingkan dua binary membutuhkan rebuild:

```bash
docker compose build order-service && docker compose up -d --no-deps order-service
```

## 9. Mencari titik saturasi (hasil 2026-12-13)

Urutan run pada jalur `sync`, 500 kurir, 0 pelanggaran antifraud, 16 vCPU:

| Target titik/detik | Dicapai | p95 | Gagal | Postgres | order | gateway |
|---:|---:|---:|---:|---:|---:|---:|
| 400 | 400 | 38,7 ms | 0% | — | — | — |
| 1.000 | 1.000 | 86,8 ms | 0% | 123% | 24% | 61% |
| 2.000 | 1.303 | 7,57 s | **9,47%** | 115% | 33% | 74% |
| 2.000 (pool 60+60) | 1.493 | 5,60 s | **8,14%** | 138% | 36% | 89% |
| 2.000 (bulkhead 500) | 1.295 | **10,8 s** | 0% | **183%** | 37% | 75% |

### 9.1 Kegagalan di 2.000 titik/detik BUKAN kapasitas

861 respons `503` dari gateway, `ERR_BULKHEAD_FULL`. Penyebabnya
`backend/api-gateway/src/resilience/bulkhead.ts` — default **100** request
bersamaan per upstream. Itu load shedding yang disengaja, bukan kehabisan
tenaga. Pool DB dinaikkan ke 60+60 hanya menaikkan throughput 15%, jadi pool
bukan pengikatnya.

Sampai 2026-12-13 knob itu **tidak dideklarasikan di compose**, jadi operator
tidak bisa mengaturnya tanpa mengedit sumber. Sekarang
`UPSTREAM_BULKHEAD_LIMIT` dan `<SERVICE>_BULKHEAD_LIMIT` ada di kedua compose
file dengan default 100 (perilaku tidak berubah bila tidak diset).

### 9.2 Pengikat sebenarnya di atas 1.000 titik/detik: Postgres

Dengan bulkhead dinaikkan, kegagalan hilang tetapi p95 menjadi 10,8 detik dan
Postgres mencapai **183%** sementara order-service tetap **37%**. Query teratas
`pg_stat_statements`:

| Query | calls | mean | total |
|---|---:|---:|---:|
| `INSERT INTO courier_gps_logs` (batch) | 17.230 | 31,11 ms | 536 s |
| `COUNT(*) courier_gps_violations` (sisa run lama) | 36.510 | 15,82 ms | 578 s |
| `WITH updated_profile AS (UPDATE courier_profiles ...)` | 36.003 | 6,66 ms | 240 s |
| `SELECT ST_Y(location::geometry) ...` | 36.003 | 2,89 ms | 104 s |

**Kesimpulan untuk keputusan bahasa:** service Go tidak pernah melewati 37% CPU
pada beban yang membuat Postgres 183%. Rewrite `order-service` ke Rust tidak akan
memindahkan dinding itu.

### 9.3 Temuan yang bisa langsung diperbaiki: subquery leg di batch insert

`SaveGPSLogBatch` masih menyertakan subquery `(SELECT id FROM order_legs WHERE
order_id = $n ... LIMIT 1)` per baris. Diukur langsung pada tabel nyata:

| Bentuk INSERT 20 baris | Waktu |
|---|---:|
| dengan subquery leg (kode sekarang) | 39,8 ms |
| tanpa subquery | 26,7 ms |

Subquery itu memakan **~33% waktu batch insert**. Menghapusnya berarti
melakukan resolusi leg sekali per batch (ADR 0004 D3).

**Belum dikerjakan**, dan alasannya bukan teknis: tidak ada constraint yang
menjamin satu leg aktif per order. Yang ada hanya unique `(order_id,
leg_number)`, dan saat ini 0 order memiliki lebih dari satu leg aktif. Itu
**data**, bukan **jaminan**. Mengubahnya menuntut keputusan apakah leg yang
dipilih boleh berubah, karena `LIMIT 1` sekarang pun tidak deterministik.

### 9.4 Batas keabsahan pengukuran ini

Mesin uji adalah Docker Desktop di Windows dengan 16 vCPU. Angka absolutnya
tidak mewakili produksi: perbandingan sebelum/sesudah tetap sah (disk sama),
tetapi "kapasitas N titik/detik" tidak boleh dikutip keluar dari konteks ini.

Satu pemeriksaan yang sudah dilakukan: disk bukan penyebabnya. `dd` 200 MB
mencapai 313 MB/s dan INSERT baris tunggal 0,56 ms setelah warmup.

### 9.5 D3 dikerjakan: subquery leg dihapus, hasilnya

`SaveGPSLogBatch` sekarang me-resolve `order_leg_id` sekali per batch
(`resolveOrderLegIDs`, satu query `DISTINCT ON (order_id)` untuk seluruh batch)
alih-alih subquery berkorelasi per baris.

Bukti bahwa ini aman: `order_legs` bersifat single-leg karena constraint, bukan
karena konvensi — `CHECK (leg_number = 1)` + `UNIQUE (order_id, leg_number)`
menjamin paling banyak satu leg per order. Jadi tidak ada pertanyaan "leg mana
yang dulu dipilih `LIMIT 1`" yang perlu dipertahankan.

Efek pada insert itu sendiri (`pg_stat_statements`, batch 20 baris):

| Bentuk | calls | mean |
|---|---:|---:|
| dengan subquery leg | 17.230 | **31,11 ms** |
| tanpa subquery leg | 1.201 | **2,74 ms** |

**11x lebih cepat per batch.** Tapi itu tidak terlihat pada beban 400
titik/detik (p95 38,7 -> 42,1 ms, dalam noise): pada beban yang belum saturasi
insert bukan penentu latency. Yang berubah adalah **titik saturasinya**:

| 2.000 titik/detik | Sebelum D3 | Sesudah D3 |
|---|---:|---:|
| Titik/detik tercapai | 1.295 | **1.844** |
| p95 | 10,8 s | **3,34 s** |
| p99 | 13,4 s | 4,65 s |
| Gagal | 0% | 0% |
| Request | 4.066 | 5.709 |

Sesudah D3 berjalan dengan pool **25+25** (default), bukan 60+60, dan tetap lebih
baik. Catat bahwa resolver tidak terpanggil sama sekali bila batch tidak memuat
`order_id` — itu terlihat dari `pg_stat_statements` (0 kemunculan query
resolver), jadi jalur ini tidak menambah round trip pada beban tanpa order.

**Cacat terpisah yang ditemukan, belum diperbaiki:** daftar status leg aktif yang
dipakai penulis GPS adalah `pending, assigned, accepted, picked_up, in_progress,
in_transit`, sementara kosakata status leg yang sebenarnya (lihat
`internal/domain/leg_reconciliation.go`) adalah `assigned, picked_up, in_transit,
delivering, handed_over`. Artinya `delivering` dan `handed_over` **tidak
tercakup**, dan saat uji ini ada 93 leg berstatus `delivering`. Fix GPS pada
pengiriman yang sedang berjalan karena itu tersimpan dengan `order_leg_id` NULL —
audit trail kehilangan tautan leg justru pada saat paling penting. `in_progress`
sebaliknya bukan status leg sama sekali. Ini perubahan perilaku, jadi tidak
disentuh tanpa keputusan.

## 10. Penjaga timestamp ingest GPS (temuan §9.4 lanjutan)

Partisi `courier_gps_logs` punya DEFAULT partition. PostgreSQL harus memindai
DEFAULT partition sebelum bisa `ATTACH` partisi rentang baru, dan ia menolak
attach bila ada baris yang jatuh di rentang baru. Baris tanpa tanggal membuat
pembuatan partisi berikutnya gagal - artinya ingest mati di pergantian bulan.

Tiga baris seperti itu memang ada (`recorded_at = 0001-01-01`), berasal dari
payload seluler tanpa `timestamp`: Go mengisi `time.Time{}` dan
`validate:"required"` tidak menangkap zero value itu.

### Yang diperbaiki

| Lapisan | Perubahan |
|---|---|
| Data | 3 baris tak bertanggal dihapus (tidak bisa ditaruh di timeline, tidak bisa dipetakan ke leg, tidak bisa dipakai detektor anomali) |
| Skema | `CHECK (recorded_at >= '2000-01-01' AND recorded_at < '2100-01-01')` pada tabel induk, menyebar ke 21 relasi. Batasnya lebar dengan sengaja: tujuannya menolak nilai nol, bukan menegakkan kebijakan kesegaran |
| Aplikasi | `domain.ClassifyGPSLocation` - yang sudah ada dan sudah memuat seluruh kebijakan (`timestamp_missing`, `timestamp_in_future` dengan toleransi clock skew 5 menit, `location_expired`, `poor_accuracy`) - kini benar-benar dipanggil di jalur ingest |

Kebijakan kesegaran **tidak** ditegakkan di ingest: perangkat yang offline
sah mengunggah fix berjam-jam. Yang ditolak hanya data yang tidak akan pernah
menjadi valid.

### Perilaku API

| Permintaan | Respons |
|---|---|
| `POST /tracking/location` tanpa timestamp | `400 ERR_GPS_INVALID_FIX` (`timestamp_missing`) |
| `POST /tracking/location` valid | `200` |
| `POST /tracking/sync` 2 valid + 1 tanpa timestamp | `200`, `accepted_count: 2`, `rejected_count: 1` |
| `POST /tracking/sync` semua invalid | `400 ERR_GPS_INVALID_FIX` |

Satu fix buruk tidak menggugurkan seluruh batch: menolak 19 fix yang benar untuk
membuang 1 yang salah lebih buruk daripada melaporkan jumlah yang dibuang.
`synced_count` dipertahankan untuk klien lama dan sekarang berarti "diterima".

Semua empat perilaku di atas diverifikasi lewat HTTP pada stack hidup, dan
`INSERT` bertanggal nol ditolak database sebagai lapisan kedua.

## 11. Satu allow-list status leg, lima gejala

`order_legs.status` **tidak punya CHECK constraint** (diverifikasi lewat
`pg_constraint`). Kosakatanya ditentukan penulis transisi, jadi allow-list hanya
lengkap secara kebetulan. Daftar yang dipakai enam query berbunyi
`pending, assigned, accepted, picked_up, in_progress, in_transit` — tidak memuat
`delivering`, `handed_over`, `on_trip`, maupun `driver_arrived`.

Dampaknya bukan satu bug, tapi lima, karena daftar itu dipakai di enam tempat:

| Query | Gejala |
|---|---|
| `SaveGPSLog` / `SaveGPSLogBatch` | `order_leg_id` NULL selama pengantaran → rantai bukti hilang di fase paling diaudit |
| `GetActiveCourierForOrder` | tracking pelanggan **kehilangan kurir tepat saat mengantar** |
| `CheckGeofence` | jatuh ke default aman, geofencing tidak berjalan |
| riwayat zona | kosong selama pengantaran |
| `sos_repo` kolam IDLE | kurir yang sedang `delivering` dianggap **menganggur**, lalu ditawari order darurat sambil membawa paket |

Pengukuran pada DB hidup sebelum perbaikan:

```
cocok_daftar_lama = 364
cocok_daftar_baru = 483
leg_yang_dulu_hilang = 119
```

119 leg tidak terlihat oleh keenam query. Perbaikannya bukan menambah
`delivering` ke daftar — itu hanya memindahkan bug ke status berikutnya. Yang
dipakai sekarang adalah **daftar terminal**, sama dengan yang dipakai penulis
lifecycle (`UpdateLegsStatus` dan migrasi `20261211000003`):
`delivered, completed, cancelled, failed, rejected`. Status baru otomatis
dianggap aktif sampai terbukti selesai, jadi pekerjaan baru tetap punya jejak.

Dibuktikan lewat Postgres sungguhan (`tracking_leg_status_integration_test.go`):
`pending`, `assigned`, `accepted`, `picked_up`, `in_transit`, `delivering`,
`handed_over`, `on_trip` semuanya memasang `order_leg_id` pada kedua penulis.

## 12. Gateway CPU: dua hipotesis gugur, satu berdiri

Target awalnya "tutup tiga kebocoran CPU gateway". Diukur, bukan ditebak — dan
dua dari tiga tidak terbukti.

Harness: `scripts/load/gateway-cpu-ab.sh`. Beban 400 titik/detik
(`PERF_RPS=20` × `PERF_BATCH=20`), 60 detik, 0% gagal, p95 31,7 ms.

| Variant | Gateway CPU | Order-service CPU |
|---|---|---|
| `REDIS_URL` aktif (wiring produksi) | 14,83% | 7,40% |
| `REDIS_URL` dikosongkan (MemoryStore) | 14,05% | 8,25% |

Selisihnya 0,78 poin persentase ≈ **5% CPU gateway**, di dalam noise antar-run.
`REDIS_URL` hanya dibaca `redisRateLimitStore.ts` (diverifikasi), jadi A/B ini
mengisolasi tepat satu variabel: satu `EVAL` per request ternyata bukan biaya
yang berarti. Isolasi ini juga tidak bisa dikirim ke produksi — MemoryStore
membuat bucket per-instance, sehingga limit efektif berlipat sebanyak replika.

`OTEL_ENABLED` default produksi `false` (`docker-compose.prod.yml`), dan
instrumentasi hanya dimuat di dalam `if (isTracingEnabled())`. Jadi
auto-instrumentation **bukan** biaya pada konfigurasi default; ia hanya perlu
diukur kalau tracing memang dinyalakan.

Yang berdiri:

```
gateway idle         0,48% core   (bukan overhead diam)
gateway @ 20 req/s  14,83% core   -> 7,4 mcore/request
prod reservation    cpus: "1.50"
cluster/worker_threads             tidak ada sama sekali
```

Proses Node single-thread, jadi dari 1,50 core yang dipesan, ~0,5 core per
replika dibayar dan **mustahil dipakai**. Ini tidak bisa diperbaiki dengan
menambah core; hanya dengan menjalankan lebih dari satu proses.

Interaksi yang perlu dicatat: clustering mewajibkan store Redis tetap ada
(bucket bersama antar-worker). Jadi temuan §12 tidak berarti "buang Redis" —
artinya "Redis dipertahankan, biayanya 5%, dan cluster di atasnya baru
menambah kapasitas".

## 13. Sisi Postgres: 41% CPU-nya tidak pernah terlihat

Pengikat sebenarnya di 1.000+ titik/detik adalah database (183%), jadi di sinilah
pekerjaan yang menghasilkan. Urutannya: ukur dulu siapa yang memakan waktu, baru
sentuh.

### 13.1 Planning tidak pernah tercatat

`pg_stat_statements.track_planning` mati, sehingga `total_exec_time` hanya
menampilkan sebagian biaya. Setelah dinyalakan, gambaran berubah total:

| Statement | calls | exec ms | **plan ms** | plan total |
|---|---:|---:|---:|---:|
| INSERT courier_gps_logs | 2.948 | 13,02 | 1,27 | 3.746 |
| **GetLatestLocation** | 2.948 | **1,14** | **8,39** | **24.739** |
| UPDATE courier_profiles | 2.948 | 3,20 | 2,75 | 8.118 |

Query termurah di seluruh service adalah **biaya database terbesar**. Planning
menyumbang ~41% CPU database dan sama sekali tidak terlihat sebelumnya. Karena
itu `pg_stat_statements.track_planning = on` sekarang ada di
`database/postgres-tuning.conf`.

Kontrol yang membuktikan angkanya bukan artefak: `EXPLAIN SELECT 1` = 0,13 ms,
`EXPLAIN SELECT id FROM users LIMIT 1` = 1,74 ms, `EXPLAIN SELECT count(*) FROM
orders` = 11,71 ms. Planning di DB ini memang mahal per relasi yang terlibat.

### 13.2 Dua indeks yang dibayar setiap insert tapi tidak pernah dibaca

`courier_gps_logs` punya 5 indeks per partisi (20 partisi). Dua di antaranya:

| Indeks | Scan |
|---|---|
| `courier_id_recorded_at_idx1` (partial risk_level) | **0** |
| `risk_level_idx` (partial risk_level) | **0** |

Nol scan di dua periode pengamatan terpisah (sejak DB dibuat, dan sejak statistik
direset tepat sebelum beban). Satu-satunya query yang memfilter `risk_level`
(`antifake_repo.go`, `CountViolationsInWindows`) menembak `courier_gps_violations`,
bukan `courier_gps_logs`.

Biayanya: tiap batch 20 baris memelihara 5 indeks = 100 penyisipan, 40% di
antaranya untuk pembacaan yang tidak pernah terjadi.

Migrasi `20261213000003_drop_unused_courier_gps_logs_indexes.sql` menghapus
keduanya. Hasil terukur pada 1.000 titik/detik:

| | sebelum | sesudah |
|---|---:|---:|
| `INSERT` mean | 19,15 ms | **7,53 ms** |
| p95 request | 1,11 s | **338 ms** |
| rata-rata | 204 ms | **85 ms** |

### 13.3 GetLatestLocation tidak bisa memangkas partisi

```sql
WHERE courier_id = $1 ORDER BY recorded_at DESC LIMIT 1
```

Tanpa predikat `recorded_at`, planner tidak bisa membuang partisi dan harus
merencanakan seluruh 20 partisi plus DEFAULT. Dengan **batas bawah saja**
(`>= NOW() - 30 days`) subplan yang dibuang hanya 6 dari 20 — karena semua
partisi **masa depan** juga memenuhi `>=`. Dengan batas bawah **dan** batas atas
(`< NOW() + 1 hour`) subplan yang dibuang 18, menyisakan partisi bulan berjalan
dan sebelumnya.

| | sebelum | sesudah |
|---|---:|---:|
| `GetLatestLocation` exec | 1,14 ms | **0,21 ms** |
| `GetLatestLocation` plan | 8,39 ms | **5,09 ms** |
| p95 request | 904 ms | **491 ms** |

Batas 30 hari / 1 jam dipilih lebar dengan sengaja supaya tidak mengubah perilaku:
fix lebih dari 30 hari diperlakukan sebagai "tidak ada fix sebelumnya" (pembacaan
yang lebih aman untuk pemeriksaan integritas), dan fix lebih dari 1 jam ke depan
memang sudah ditolak ingest sebagai `timestamp_in_future`.

### 13.4 Temuan yang belum dikerjakan: Postgres produksi tidak di-tuning

`docker-compose.prod.yml` menjalankan `db` **tanpa** `config_file` dan tanpa
`shared_preload_libraries`, artinya:

- `postgres-tuning.conf` (dengan `shared_buffers`, `work_mem`, `pg_stat_statements`)
  hanya dipakai di dev — produksi berjalan dengan default bawaan PostgreSQL;
- `pg_stat_statements` tidak dimuat, jadi seluruh pengukuran di §13 ini tidak akan
  tersedia di produksi;
- `shared_buffers` default 128 MB untuk container dengan `cpus: "4.00"` dan
  `memory: 2G`.

Ini sengaja **tidak** diubah di sini: `postgres-tuning.conf` mengasumsikan VPS
4 GB sesuai komentarnya sendiri, sementara container produksi dibatasi 2 GB.
Memasang profil memori yang salah lebih berbahaya daripada default. Yang
dibutuhkan adalah keputusan pemilik tentang RAM host, lalu profil terpisah untuk
produksi.

## 14. Biaya planning dihapus dari jalur ingest

§13 menemukan `GetLatestLocation` menghabiskan 94 detik CPU planner dalam 60 detik
beban, untuk query yang eksekusinya 1,9 ms. Akarnya bukan partisi yang lolos
pruning, tapi kenyataan bahwa **plan-time pruning tetap memperluas seluruh
partisi**. Diukur berulang pada tabel 20 partisi:

| Jalur query | Planning |
|---|---:|
| lewat induk (ter-prune jadi 2 partisi) | **14–27 ms** |
| langsung ke satu partisi | **1,0–1,2 ms** |

Sekitar 0,73 ms per partisi. Jadi memperbanyak partisi ke depan membebani setiap
SELECT, bukan hanya yang menyentuh partisi itu.

### Perbaikannya: baca fakta yang dibutuhkan, dari tabel yang tepat

`domain.DetectGPSAnomalies` hanya memakai **latitude, longitude, timestamp** dari
fix sebelumnya — tidak accuracy, speed, maupun heading. Dan
`UpdateCourierLocation` sudah menulis ketiganya ke `courier_profiles` pada setiap
fix yang diterima.

Jadi `GetPreviousFix` membaca profil satu baris, bukan log terpartisi. Hasil
terukur pada 1.000 titik/detik:

| Statement | sebelum | sesudah |
|---|---:|---:|
| `GetLatestLocation` (20 partisi) | plan **20,02 ms** · total **94.303 ms** | dihapus dari jalur panas |
| `GetPreviousFix` (1 tabel) | — | plan **0,31 ms** · total **936 ms** |
| `INSERT courier_gps_logs` | exec 13,02 ms | **5,50 ms** |
| `UPDATE courier_profiles` | exec 3,20 ms | **1,48 ms** |

Planning turun dari ~22 s menjadi ~5 s per menit beban (≈100x lebih kecil untuk
query itu sendiri).

`GetLatestLocation` **tetap ada** untuk permukaan tracking pelanggan, yang
menampilkan accuracy — kolom yang tidak disimpan profil. Permukaan itu dipanggil
saat pelanggan melakukan polling, bukan per titik GPS.

### Kurva saturasi setelah perbaikan

| Tahap | titik/s tercapai | p95 | Postgres | gateway |
|---|---:|---:|---:|---:|
| awal | 1.295 | 10,8 s | 183% | 75% |
| + drop 2 indeks mati | 1.461 | 10,71 s | 93–127% | 81% |
| + perbaikan planning | **1.729** | **5,43 s** | 47–93% | 59–**119%** |

Pada 1.000 titik/detik: p95 **1,11 s → 153 ms**.

**Pengikatnya berpindah.** Untuk pertama kali gateway (119%) melampaui Postgres
(93%). Artinya pekerjaan database berhasil, dan pengikat berikutnya adalah jumlah
proses gateway — bukan bahasanya (§12) dan bukan CPU host.

## 15. Proyeksi KVM 8

`scripts/ops/kvm8-capacity-model.py` memakai biaya CPU per request yang terukur
dan cap container dari `docker-compose.prod.yml`. Yang diproyeksikan hanya
"muat atau tidak"; latency absolut tidak bisa diproyeksikan karena disk dan
jaringan VPS berbeda dari WSL2.

Biaya terukur: **0,98 mcore per titik GPS** (19,6 mcore per request sync 20 titik).

| Target | Core dibutuhkan | 8 vCPU | Catatan |
|---:|---:|---|---|
| 5.000 titik/s | 4,90 | MUAT (sisa 3,10) | db butuh 2,08 core dari 4,00 |
| 7.000 titik/s | 6,86 | MUAT (sisa 1,14) | |
| 8.000 titik/s | 7,84 | MUAT (sisa 0,16) | batas praktis |
| 10.000 titik/s | 9,80 | **TIDAK MUAT** (kurang 1,80) | db butuh 4,15 dari cap 4,00 |

Jadi KVM 8 memuat sekitar **8.000 titik/detik**, sedikit di bawah target 10.000.
Yang mengikat pada 10.000 bukan RAM host 32 GB, melainkan **cap CPU `db` 4,00** —
Postgres sendiri butuh 4,15 core. Menambah vCPU tidak menolong selama cap
container-nya tidak dinaikkan.

Dua hal yang harus diselesaikan sebelum pindah ke KVM 8:

1. `db` dibatasi `cpus: "4.00"` dan `memory: 2G`. Pada host 32 GB, memori itulah
   yang mengikat dan 30 GB menganggur. Butuh keputusan pemilik.
2. Gateway perlu **3 container** untuk 10.000 titik/s (masing-masing cap 1,50
   core). Satu proses Node tidak cukup — ini soal jumlah proses, bukan bahasa.

## 16. Bukti langsung: gateway yang mengikat, bukan database

§14 menyimpulkan pengikat berpindah ke gateway berdasarkan angka CPU. Itu bisa
dibuktikan tanpa menebak: jalankan beban yang sama sambil **melewati gateway**.

Harness memakai `PERF_BASE_URL` (bukan `GATEWAY_URL` — nama itu diabaikan dan
percobaan pertama tanpa sengaja mengukur jalur yang sama dua kali).

Target 2.000 titik/detik, 60 detik, batch 20:

| | lewat gateway (18080) | langsung order-service (18083) |
|---|---:|---:|
| titik/detik tercapai | 1.729 | **1.982** (target penuh) |
| p95 | **5,43 s** | **321 ms** |
| gagal | 0% | 0% |
| Postgres | 47–93% | 61–100% |
| order-service | 18–40% | 35–46% |
| gateway | 59–119% | 0,65–1,12% |

Order-service dan Postgres **sudah memenuhi target**. Gateway adalah satu-satunya
yang menghalangi, dan harganya bukan throughput (hanya −12,8%) melainkan **latency:
p95 17x lebih buruk (321 ms → 5,43 s)**. Itu tanda antrean, bukan kekurangan
kapasitas CPU: satu proses Node menerima 100 koneksi bersamaan lalu mengantrekannya.

Inilah alasan §12 menyimpulkan "jangan cluster di dalam container" tetap benar
sekaligus tidak cukup: menambah **proses** adalah jawabannya, tetapi harus lewat
replika di belakang load balancer, bukan `node:cluster` di dalam satu container.

Catatan batas pengukuran di laptop: tidak ada load balancer di depan gateway, jadi
penskalaan replika **tidak bisa** diuji di sini. Yang bisa diuji — dan sudah —
adalah bahwa order-service + Postgres memenuhi target, dan gateway yang
menghalangi. Uji replika termasuk ke deployment KVM 8.
