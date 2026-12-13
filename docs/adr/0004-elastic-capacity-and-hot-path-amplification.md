# ADR 0004: Elastic Capacity dan Penghapusan Amplifikasi Hot Path

## Status
Accepted — 2026-12-13

## Context

LANCAR menargetkan profil puncak nasional yang sudah tertulis di
`docs/scaling-1m-orders-roadmap.md`:

| Jalur | Target puncak |
|---|---|
| Create order | 250 req/s |
| Quote / pricing | 2.500 req/s |
| **Tracking ping** | **10.000 req/s** |
| Realtime concurrent | 100.000 koneksi |

Terhadap target itu, kondisi terukur dari `docs/task-evidence/RH-007.md` adalah
**56,2 req/s dengan p95 ingest 476,9 ms** — yaitu 0,56% dari target, dan melewati
ambang engineering 400 ms yang ditetapkan sendiri.

Tiga temuan yang membentuk keputusan ini.

### Temuan 1 — Amplifikasi query, bukan kekurangan CPU

`CourierTrackingServiceImpl.UpdateLocation`
(`backend/order-service/internal/service/tracking_service.go`) mengerjakan
**empat round-trip Postgres + satu Redis untuk setiap satu ping GPS**:

1. `GetLatestLocation` — SELECT
2. `SaveGPSLog` — INSERT per titik ke tabel partisi `courier_gps_logs`
3. `UpdateCourierLocation` — UPDATE dengan dua CTE, termasuk subquery
   `ST_Covers(zones.polygon)` untuk resolusi zona
4. Redis `GEOADD` — indeks proksimiti dispatch
5. `CheckGeofence` — SELECT dengan `ST_Contains`

Pada target 10.000 ping/s, angka itu menjadi **40.000–50.000 operasi Postgres per
detik**. Satu instance Postgres 16 vCPU yang di-tuning baik melayani sekitar
5.000–15.000 operasi sederhana per detik; `ST_Covers` dan `ST_Contains` jauh di
bawah itu. Artinya bottleneck berada di **jumlah round-trip dan biaya spatial
query**, bukan pada bahasa pemrograman service.

`SyncLocations` sudah ada sebagai jalur batch, tetapi tetap memanggil
`SaveGPSLog` di dalam loop — sehingga N titik tetap menjadi N INSERT.

### Temuan 2 — Gateway adalah biaya per-request yang konstan

`backend/api-gateway` berjalan di Express 5 dengan `http-proxy-middleware` dan
**OTel auto-instrumentation Node** (`@opentelemetry/auto-instrumentations-node`).
Gateway dilewati oleh setiap request (57 entri di `routeAuthMatrix.ts`) dan
menyimpan alokasi heap per request in-flight. Ini biaya CPU dan memori yang
dibayar berulang pada setiap rps, tanpa ada logika bisnis di dalamnya.

### Temuan 3 — Kapasitas dibayar dua kali karena tidak elastis

`docker-compose.prod.yml` mendefinisikan **satu** blok `deploy:` untuk lebih dari
20 service. Tanpa `requests`/`limits`, setiap node harus di-*size* untuk
worst-case seluruh service sekaligus. Kapasitas puncak dibayar sepanjang hari,
termasuk pada jam sepi, dan satu service yang bocor memori menumbangkan
tetangganya pada node yang sama.

## Decision

### D1 — Penghematan berasal dari elastisitas, bukan dari mengurangi komputasi

Kapasitas puncak **tidak boleh diturunkan**. Penghematan diambil dari tiga
sumber yang tidak mengurangi hasil hitung:

1. **Menghapus pekerjaan yang sia-sia** (round-trip berulang untuk data yang
   sama) — throughput naik, biaya per request turun.
2. **Membayar kapasitas mengikuti beban** (scale-to-fit) — kapasitas puncak tetap
   tersedia saat dibutuhkan, tetapi tidak dibayar saat idle.
3. **Menghapus duplikasi di depan hot path** — bukan memotong fitur.

Dilarang sebagai bentuk penghematan: menurunkan `maxReplicas`, mematikan
fitur, memperkasar sampling GPS di bawah kebutuhan audit, memotong retensi data
yang diwajibkan regulasi, atau menurunkan SLA.

### D2 — Batch write untuk GPS log (bukan sampling)

`SaveGPSLogBatch` menulis N titik dalam **satu** statement multi-row. Semua titik
tetap tersimpan; yang dihapus hanya N-1 round-trip jaringan dan N-1 parse/plan.
Ini menaikkan kapasitas, bukan menurunkannya.

Tidak dipilih: sampling GPS, karena memotong bukti audit yang dipakai antifraud
(`ride_incentive_fraud.go`, `tracking_anomaly.go`) dan sengketa.

### D3 — Resolusi `order_leg_id` dilakukan sekali per batch

Query batch me-resolve leg untuk tiap `order_id` yang berbeda di dalam batch
menggunakan satu klausa `IN`, bukan N subquery berkorelasi. Ini menghapus
subquery per baris yang saat ini ada di `SaveGPSLog`.

### D4 — Autoscaling berbasis sinyal beban, bukan hanya CPU

HPA menggunakan sinyal yang berkorelasi langsung dengan biaya:

| Service | Sinyal utama | Alasan |
|---|---|---|
| `order-service` (tracking) | rps per pod + utilisasi pool DB | CPU tertinggal dari beban I/O-bound |
| `api-gateway` | rps per pod + koneksi aktif | gateway CPU-bound per request |
| `admin-service` | CPU + memori (sudah ada) | beban operator, bursty |

`requests` diisi rendah (kapasitas baseline), `limits` diisi pada kepala
puncak. Rasio limits/requests sengaja lebar agar pod dapat memakai burst
capacity saat puncak tanpa crash, dan HPA yang menambah replika.

### D5 — Gateway Rust ditunda, diukur dulu

Rewrite `api-gateway` ke Rust (axum/hyper) adalah kandidat penghematan terbesar
kedua, tetapi **belum diputuskan** di ADR ini. Prasyaratnya adalah baseline
terukur dari `scripts/load/perf-2026-001.k6.js` (CPU dan RSS gateway pada rps
yang diketahui). Tanpa baseline, klaim penghematan tidak dapat dibuktikan dan
tidak boleh dijadikan dasar keputusan.

`order-service`, `payment-service`, `auth-service`, dan `admin-service`
**dinyatakan di luar cakupan** rewrite Rust: ketiganya DB-bound atau
berpermukaan besar (762 endpoint), sehingga biaya rewrite melampaui penghematan
dan menambah risiko pada jalur uang.

## Consequences

### Positif
- Kapasitas ingest naik tanpa menambah node Postgres, karena round-trip per titik
  turun dari 4 menjadi ~1.
- Biaya idle turun lewat HPA; kapasitas puncak tetap tersedia.
- Node tidak lagi di-*size* untuk worst-case semua service.

### Negatif / risiko
- Batch insert mengubah pola kegagalan: satu INSERT multi-row bersifat atomik,
  sehingga kegagalan sebagian tidak mungkin. Ini **lebih** baik daripada loop
  yang menelan error per baris (perilaku `SyncLocations` saat ini, yang hanya
  mencetak `Sync ERROR` lalu lanjut). Namun kegagalan batch sekarang menggagalkan
  seluruh batch dan harus di-retry oleh klien.
- HPA bereaksi terhadap sinyal yang datang dengan lag; perlu `stabilizationWindow`
  yang benar agar tidak berosilasi.
- `limits` yang terlalu ketat menyebabkan OOMKill. Nilai awal di ADR ini adalah
  titik mulai dan wajib direvisi setelah pengukuran.

### Tindak lanjut (di luar ADR ini)
- Baseline gateway Rust (D5) — butuh hasil k6.
- Sharding Postgres untuk `courier_gps_logs` bila retensi > 1 tahun.
- Penghapusan OTel auto-instrumentation penuh pada gateway bila sampling 10%
  sudah cukup.

## Status implementasi

| Butir | Status | Bukti |
|---|---|---|
| ADR ditulis | **DONE** | berkas ini |
| D2 — batch write GPS log | **DONE** | `SaveGPSLogBatch` + `buildGPSLogBatchQuery` di `backend/order-service/internal/repository/tracking_repo.go`; dipakai `SyncLocations` lewat `persistGPSLogs` |
| D3 — resolusi leg per batch | **PARTIAL** | subquery per baris masih dipertahankan agar semantik `LIMIT 1` tidak berubah; yang dihapus adalah round-trip per titik. Menghapus subquery menuntut bukti bahwa `order_legs` benar-benar satu leg aktif per order — **belum diverifikasi** |
| D4 — resource bounds di compose | **DONE** | 19 service mendapat `limits` + `reservations`; `docker compose --env-file <dummy> config -q` exit 0 |
| D4 — HPA dinamis | **DONE (manifest)** | `deploy/k8s/{order-service,api-gateway}.yaml`, `hpa-order-service.yaml`, `hpa-api-gateway.yaml`, `hpa-rps-signals.yaml` |
| D4 — sinyal autoscaling | **DONE (recording rules)** | group `tembus-autoscaling-signals` di `deploy/observability/prometheus-rules.yaml` |
| Amplifikasi antifraud (temuan load test) | **DONE** | `CountViolationsInWindows` menggantikan tiga `COUNT(*)` terpisah di `antifake_service.go:65-78`; hasil identik (0/30601/30601), 35,4 ms → 20,7 ms per pelanggaran, 3 round trip → 1 |
| Cache window count per kurir | **NOT STARTED** | butuh keputusan tersendiri karena mengubah semantik; lihat catatan di bawah |
| D5 — gateway Rust | **NOT STARTED** | sengaja; menunggu baseline k6 (lihat di bawah) |

### Verifikasi yang benar-benar dijalankan

```text
cd backend/order-service
go build ./...                                    -> OK
gofmt -l internal/repository internal/service internal/domain -> bersih
go vet ./internal/repository/... ./internal/service/... -> OK
go test ./internal/service/... ./internal/repository/... ./internal/domain/... -> ok (3 paket)

_tests baru:_ TestSyncLocationsWritesOneBatchForAllPoints,
              TestSyncLocationsFallsBackToPerPointWrites,
              TestSyncLocationsSurfacesBatchFailure,
              TestBuildGPSLogBatchQueryPlaceholdersMatchArguments,
              TestBuildGPSLogBatchQueryKeepsPointOrder,
              TestBuildGPSLogBatchQueryHandlesMissingOrderID

docker compose --env-file <dummy> -f docker-compose.prod.yml config -q -> exit 0
python3 -c "yaml.safe_load_all(deploy/k8s/*.yaml)"          -> 7 berkas valid, 4 group prometheus
```

### Verifikasi yang **TIDAK** dijalankan (jangan dianggap terbukti)

- `kubectl apply --dry-run=server` — **tidak ada cluster** pada sesi ini. Manifest
  hanya tervalidasi sebagai YAML dan mengikuti bentuk `admin-service.yaml` yang
  sudah ada. Status: **NOT_RUN**.
- Pengukuran sebelum/sesudah insert per titik terhadap Postgres nyata untuk
  endpoint **`/tracking/sync`** (jalur yang diubah ADR ini). Status: **NOT_RUN**.

### Koreksi: baseline k6 yang sudah dijalankan TIDAK sah sebagai angka kapasitas

Pada 2026-12-13 `scripts/load/perf-2026-001.k6.js` dijalankan pada stack lokal
(16 vCPU) dengan `PERF_ONLY=tracking`. Angkanya:

| Jalur | Target | Dicapai | p95 | Gagal |
|---|---:|---:|---:|---:|
| `/tracking/location` @ `PERF_PING_RPS=600` | 600 | **84,2 rps** | 8,5 s | 0% |
| `/tracking/location` @ `PERF_PING_RPS=300` | 300 | **60,4 rps** | 7,3 s | 4,77% |

Sumber daya puncak: **Postgres 186%**, gateway 77%, order-service **38%**,
Redis 4%, koneksi DB 41, lock waiter 0.

Angka-angka ini **tidak boleh** dipakai sebagai baseline kapasitas, karena dua
cacat fixture di skrip load test — bukan cacat server:

1. **Satu `courier_id` untuk semua request.** Semua tulisan menuju baris yang
   sama; populasi kurir nyata tidak seperti ini.
2. **Koordinat acak** (`Math.random()` di `trackingFlow`) terbaca sebagai
   teleport oleh deteksi anomali, sehingga **setiap** ping memicu jalur
   antifraud. Akibatnya dalam 2 menit terbentuk 42.764 baris
   `courier_gps_violations` untuk satu kurir.

Konsekuensinya, query teratas di `pg_stat_statements` bukan jalur ingest:

```text
SELECT COUNT(*) FROM courier_gps_violations WHERE courier_id = $1 AND created_at >= $2
  calls 36.480   mean 15,83 ms   total 577.502 ms
```

`antifake_service.go:65-78` menjalankan **tiga** agregat itu (24 jam, 7 hari,
30 hari) pada setiap pelanggaran, di dalam hot path ping. Itu temuan nyata dan
layak diperbaiki (hitung sekali, simpan sebagai counter, atau cache), tetapi ia
**bukan** penyebab utama lambatnya ingest dalam kondisi normal, dan ia membuat
angka throughput di atas tidak dapat diatribusikan ke desain ingest.

### Tindak lanjut yang sudah dikerjakan: agregat antifraud

Tiga `COUNT(*)` terpisah (24 jam, 7 hari, 30 hari) diganti satu query dengan
`COUNT(*) FILTER (...)`, dan `CountViolations` lama dihapus dari
`domain.AntiFakeGPSRepository` sehingga tidak ada dua jalur hitung yang hidup
berdampingan.

Diverifikasi terhadap Postgres nyata pada kurir dengan 30.601 pelanggaran:

| | Hasil | Waktu |
|---|---|---|
| 3 query lama | 0 / 30601 / 30601 | 10,1 + 12,9 + 12,5 = **35,4 ms** |
| 1 query baru | 0 / 30601 / 30601 | **20,7 ms** |

`EXPLAIN ANALYZE` menunjukkan **Seq Scan**, dan itu keputusan planner yang benar:
kurir uji memiliki 71% baris tabel, jadi index range scan + heap fetch untuk
`risk_level` (tidak ada di index) kalah. Menambah index karena temuan ini akan
salah sasaran.

Yang **belum** dikerjakan dan sengaja ditunda: cache window count per kurir
(TTL pendek, di memori per pod). Itu akan memotong jalur ini dari ribuan query
per menit menjadi beberapa saat satu device membanjiri endpoint, tetapi ia
mengubah semantik (hitungan bisa tertinggal sampai TTL, dan berbeda antar pod).
Itu keputusan tersendiri, bukan bagian dari perbaikan query.

**Akibat yang harus diakui:** rasio DB:order-service sebesar 4,9x tetap
menunjukkan bahwa beban ada di database dan bukan di service Go, sehingga
kesimpulan D1 dan penilaian D5 (rewrite `order-service` tidak menghemat) tetap
berdiri. Tetapi klaim "kapasitas ingest saat ini N rps" **belum terbukti** dan
tidak boleh ditulis di dokumen mana pun sampai fixture diperbaiki.

Perbaikan fixture yang dibutuhkan sebelum baseline sah — **sudah dikerjakan
2026-12-13**:

1. **DONE** — `scripts/load/seed-tracking-couriers.sql` menyemai 500 kurir
   (200 `users` + `courier_profiles` + `courier_availability_state`, id
   deterministik lewat `uuid_generate_v5`, offline agar tidak mengganggu
   dispatch).
2. **DONE** — `scripts/load/tracking-ingest.k6.js` menyebarkan `courier_id` per
   VU dari pool dan memakai osilasi halus (~22 m antar-fix, di bawah noise floor
   100 m `GPSVelocityNoiseFloorKM`) sehingga `DetectGPSAnomalies` tidak menandai
   sampel.
3. **DONE** — skrip yang sama mendukung `PERF_PATH=sync|ping`, jadi jalur
   produksi dan jalur lama dapat diukur pada titik/detik yang sama.

Validasi fixture: dua run 15 detik pada 20 rps x 20 titik menghasilkan **0%
 gagal** dan **0 pelanggaran** baru, dengan `courier_profiles.current_location`
benar-benar terisi (UPSERT menyentuh baris, bukan short-circuit).

Satu jebakan yang tercatat di runbook: fix pertama setiap proses k6 baru dapat
berbeda posisi dari fix terakhir proses sebelumnya, dan itu satu-satunya sumber
pelanggaran. Riwayat pelanggaran pool harus di-reset sebelum setiap run
(`docs/runbooks/load-test-perf-2026-001.md` §8.2).

### Hasil A/B pada fixture yang sah (2026-12-13)

Diukur pada 500 kurir, pergerakan kontinu, 0 pelanggaran antifraud, gateway rate
limit dinaikkan untuk jendela uji. Jalur `sync`, titik per detik sama.

| Binary | Titik/detik | p50 | p95 | p99 | Gagal |
|---|---:|---:|---:|---:|---:|
| Sebelum (per-titik `SaveGPSLog`) | 400 | 53,8 ms | **93,9 ms** | 172,0 ms | 0% |
| Sesudah (`SaveGPSLogBatch`) | 400 | 23,9 ms | **38,7 ms** | 69,5 ms | 0% |
| Sesudah, beban dinaikkan | 1.000 | 24,4 ms | **86,8 ms** | 272,3 ms | 0% |

Perbaikan pada beban identik: **p95 2,43x lebih cepat**, p99 2,48x, avg 2,37x.

Sumber daya pada 1.000 titik/detik: Postgres **123%** (rata-rata 39%),
order-service **24%** (13%), gateway **61%** (28%), pgbouncer 9%, Redis 3%,
koneksi DB 32, lock waiter 0.

Dua kesimpulan yang sekarang bersandar pada angka sah:

1. **Rewrite `order-service` ke Rust tidak menghemat apa pun yang berarti.**
   Service ini memakai 0,24 core pada 1.000 titik/detik. Seluruh penghematan
   maksimumnya seperempat core.
2. **Gateway adalah biaya CPU terbesar kedua dan 2,5x lebih mahal daripada
   order-service** (0,61 vs 0,24 core) tanpa memuat logika bisnis. Itu bukti
   kuantitatif untuk D5, bukan lagi dugaan.

Yang **belum** diukur: titik saturasi baru. 1.000 titik/detik masih 0% gagal,
jadi ambangnya belum ditemukan. Untuk menemukannya, naikkan `PERF_RPS` bertahap
sampai `http_req_failed` mulai bergerak, dan catat resource saat itu.
- `make check-line-budget` gagal pada `internal/handler/parcel_handler.go` (654)
  dan `internal/service/ride_dispatch_service_test.go` (652). Keduanya **sudah
  gagal sebelum perubahan ini** dan tidak disentuh; berkas yang diubah di sini
  berada di bawah batas (548 / 496 / 292).

### Langkah berikutnya yang membuka D5

1. Jalankan `k6 run scripts/load/perf-2026-001.k6.js` pada stack lokal/staging
   dengan batch ingest aktif. Prosedur lengkap termasuk dua jebakan operasional
   (secret container vs `.env`, dan rate limit gateway 100/menit) ada di
   `docs/runbooks/load-test-perf-2026-001.md`. Smoke test sudah terbukti jalan:
   247 request, 0 gagal, p95 34,4 ms pada 5 ping/s; ini membuktikan jalur dan
   auth, **bukan** kapasitas.
2. Catat, untuk `order-service` dan `api-gateway`: rps, CPU (vCPU), RSS, dan
   p95 ingest.
3. Isi `averageValue` di `deploy/k8s/hpa-rps-signals.yaml` dari angka itu.
4. Baru setelah itu ADR lanjutan untuk gateway Rust dapat ditulis dengan angka,
   bukan perkiraan.

## Tambahan 2026-12-13: titik saturasi dan akibatnya pada keputusan bahasa

Rangkaian run pada jalur `sync`, 500 kurir, 0 pelanggaran antifraud:

| Target titik/detik | Dicapai | p95 | Gagal | Postgres | order-service | gateway |
|---:|---:|---:|---:|---:|---:|---:|
| 400 | 400 | 38,7 ms | 0% | — | — | — |
| 1.000 | 1.000 | 86,8 ms | 0% | 123% | 24% | 61% |
| 2.000 | 1.303 | 7,57 s | 9,47% | 115% | 33% | 74% |
| 2.000 (bulkhead 500) | 1.295 | 10,8 s | 0% | **183%** | **37%** | 75% |

### Kegagalan di 2.000 titik/detik adalah bulkhead, bukan kapasitas

`backend/api-gateway/src/resilience/bulkhead.ts` membatasi 100 request
bersamaan per upstream. 861 respons `503 ERR_BULKHEAD_FULL` berasal dari situ.
Pool DB dinaikkan ke 60+60 hanya menaikkan throughput 15%, jadi pool bukan
pengikatnya.

Knob itu sebelumnya **tidak dideklarasikan di compose**, sehingga operator tidak
dapat menaikkannya tanpa mengedit sumber. Sekarang `UPSTREAM_BULKHEAD_LIMIT` dan
`<SERVICE>_BULKHEAD_LIMIT` ada di kedua compose file dengan default 100.

### Pengikat di atas 1.000 titik/detik adalah Postgres

Dengan bulkhead dinaikkan, kegagalan hilang tetapi p95 menjadi 10,8 detik dan
Postgres menyentuh 183%. order-service tetap di **37%**.

**Ini menutup pertanyaan D5 untuk `order-service`.** Tidak ada beban uji di mana
service Go itu mendekati saturasi sementara database sudah di 183%. Rewrite ke
Rust akan memindahkan sebagian dari 0,37 core, bukan dindingnya.

Gateway pada 75% berada di urutan kedua dan tetap kandidat D5, tetapi ia **belum
pernah menjadi pengikat** pada rangkaian ini.

### D3 sekarang punya angka, dan tetap belum dikerjakan

Subquery `(SELECT id FROM order_legs WHERE order_id = $n ... LIMIT 1)` per baris
memakan **33%** waktu batch insert (39,8 ms vs 26,7 ms untuk 20 baris).

Belum dikerjakan karena tidak ada constraint yang menjamin satu leg aktif per
order — hanya unique `(order_id, leg_number)`, dan kondisi saat ini (0 order
dengan dua leg aktif) adalah data, bukan jaminan. Menghapus subquery berarti
memilih leg secara berbeda dari `LIMIT 1` yang sekarang pun tidak deterministik.
Itu keputusan pemilik data, bukan keputusan performa.

### Batas keabsahan

Mesin uji: Docker Desktop di Windows, 16 vCPU. Perbandingan sebelum/sesudah sah
(disk sama), tetapi angka kapasitas absolutnya tidak mewakili produksi. Disk
sudah diperiksa bukan penyebabnya: `dd` 200 MB = 313 MB/s, INSERT baris tunggal
0,56 ms setelah warmup.

## Tindak lanjut 2026-12-13: D3 dikerjakan

D3 tidak lagi menunggu keputusan. Prasyaratnya ternyata sudah ada dan bisa
dibuktikan: `order_legs` bersifat single-leg **karena constraint**, bukan karena
konvensi.

```sql
CHECK (leg_number = 1)                        -- 20261211000002_order_legs_single_leg.sql
UNIQUE (order_id, leg_number)                 -- order_legs_order_id_leg_number_key
```

Kombinasi keduanya menjamin paling banyak satu leg per order, sehingga tidak ada
semantik `LIMIT 1` yang perlu dipertahankan. Verifikasi pada DB hidup: constraint
ada, 0 baris melanggar.

Perubahan: `resolveOrderLegIDs` me-resolve leg sekali per batch dengan satu query
`DISTINCT ON (order_id)`, dan template INSERT tidak lagi memuat subquery
berkorelasi.

| Bukti | Sebelum | Sesudah |
|---|---:|---:|
| `INSERT INTO courier_gps_logs` (batch 20) | 31,11 ms | **2,74 ms** |
| 2.000 titik/detik: tercapai | 1.295 | **1.844** |
| 2.000 titik/detik: p95 | 10,8 s | **3,34 s** |

Pada beban 400 titik/detik p95 tidak berubah (38,7 -> 42,1 ms, noise). Itu
konsisten: D3 tidak memperbaiki latency di bawah saturasi, ia **menaikkan titik
saturasi**.

### Temuan yang lebih penting dari D3 sendiri

Daftar status leg aktif pada penulis GPS tidak cocok dengan kosakata status leg
yang sebenarnya:

| | Status |
|---|---|
| Dipakai penulis GPS | `pending, assigned, accepted, picked_up, in_progress, in_transit` |
| Kosakata nyata (`leg_reconciliation.go`) | `assigned, picked_up, in_transit, delivering, handed_over` |

Akibatnya fix GPS pada pengiriman berjalan (`delivering`, 93 leg saat diukur)
tersimpan dengan `order_leg_id` NULL. Untuk vertikal yang menjual bukti
chain-of-custody, itu kehilangan tautan tepat pada fase yang paling diaudit.

Ini **perubahan perilaku**, bukan perbaikan performa, jadi tidak dikerjakan di
bawah D3. Menambah `delivering` dan `handed_over` hanya bisa **menambah** tautan
leg (tidak pernah memindahkan tautan yang sudah ada, karena constraint single-leg
membuatnya mustahil), jadi risikonya rendah — tetapi tetap keputusan pemilik data.

## D5 ditutup dengan pengukuran, bukan dengan asumsi

Daftar kebocoran CPU gateway yang semula disusun ("cacat" yang dianggap pasti)
ternyata **tidak terbukti** saat diukur. Ini dicatat supaya tidak ada yang
mengerjakannya lagi.

Harness: `scripts/load/gateway-cpu-ab.sh`, beban 400 titik/detik
(`PERF_RPS=20` × `PERF_BATCH=20`), 60 detik, 0% gagal, p95 31,7 ms.

| Kandidat | Hasil |
|---|---|
| Redis `EVAL` per request | 14,83% → 14,05% CPU gateway saat store diganti MemoryStore. Selisih ~5%, di dalam noise. **Bukan kebocoran berarti.** |
| OTel auto-instrumentation | `OTEL_ENABLED` default produksi `false`; SDK hanya dibangun di dalam `if (isTracingEnabled())`. **Tidak berbiaya pada konfigurasi default.** |
| Node single-thread vs `limits.cpu` | `cpus: "1.50"` ada di bawah `limits`, **bukan** `reservations`. Tidak ada CPU yang dipesan, jadi tidak ada yang terbuang. |

### Keputusan: tidak ada clustering di dalam container

Best practice untuk gateway Node di Kubernetes adalah **satu proses per pod**,
lalu menambah replika. `node:cluster` di dalam container ditolak karena:

- readiness/liveness menjadi ambigu — satu worker mati berarti container setengah hidup;
- graceful shutdown dan `terminationGracePeriodSeconds: 45` jadi jauh lebih rumit;
- metrik dan log per worker memecah sinyal yang seharusnya per-pod;
- penskalaan horizontal sudah ditangani HPA 3→20 replika.

Yang tetap: store Redis **dipertahankan**. Ia wajib begitu ada lebih dari satu
replika (bucket bersama), dan biayanya hanya ~5%.

### Temuan yang sebenarnya: `maxReplicas` tidak pernah diturunkan dari apa pun

`scripts/ops/gateway-capacity-model.py` menyambungkan tiga angka yang sudah ada
di repo (target puncak ADR, biaya per request terukur, resource HPA) dan mencetak
konsekuensinya. Hasil pada konfigurasi sekarang:

```
target puncak (ADR 0004)         10.000 req/s
biaya terukur per request         7,4 mcore   (rentang ukur 7,4-8,6)
requests.cpu / limits.cpu         300m / 2000m per pod
HPA menskala pada                 180m (60% dari requests)
HPA replika                       3..20

throughput per pod @ threshold    24,3 req/s
throughput per pod @ limit       270,3 req/s
plafon klaster @ maxReplicas 20   486 req/s  (berbasis threshold)
                                  5.405 req/s (berbasis limit penuh)

replika dibutuhkan utk 10.000 req/s
  dengan target util              411 pod
  dengan limit penuh               37 pod
```

Bahkan dengan pembacaan paling murah hati (limit dipakai penuh), `maxReplicas: 20`
masih **1,9x di bawah** target 10.000 req/s. Pada titik HPA benar-benar mulai
menskala, kesenjangannya **20x**.

Angka 7,4 mcore/request diukur di Docker Desktop/WSL2, **bukan** perangkat
produksi, jadi replika di atas adalah aritmetika yang benar atas input yang masih
indikatif. Karena itu model ini berjalan di CI sebagai **laporan, bukan gerbang**:
gerbang keras akan mengubah angka indikatif menjadi kebijakan. `--mcore-per-request`
menerima hasil pengukuran produksi, dan saat itu tabel yang sama menjadi keputusan.

Follow-up rilis, bukan perubahan yang dikerjakan sekarang: ukur biaya per request
di perangkat staging yang representatif, lalu tetapkan `requests.cpu`,
`averageUtilization`, dan `maxReplicas` dari hasil itu. Menaikkan `maxReplicas`
tidak melanggar D1 (kapasitas puncak tidak diturunkan); menurunkannya yang dilarang.
