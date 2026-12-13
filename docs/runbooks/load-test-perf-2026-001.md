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
