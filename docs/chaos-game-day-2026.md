# Chaos Engineering / Game Day — TEMBUS (REL-2026-003)

## Tujuan
Memvalidasi resilience TEMBUS terhadap failure downstream (DB, Redis, Maps, Payment, FCM) sebelum production at scale.

## Tooling
- Toxiproxy (https://github.com/Shopify/toxiproxy) untuk inject latency/timeout/error ke koneksi.
- k6 untuk load selama chaos.
- Jaeger/Prometheus untuk observasi.

## Skenario Game Day

| ID | Skenario | Injeksi | Durasi | Ekspektasi |
|---|---|---|---|---|
| GD-01 | DB writer latency 200ms | toxiproxy latency 200ms ke postgres | 10 min | p95 create order < 1.5s, no 5xx spike |
| GD-02 | DB writer down 30s | toxiproxy timeout | 5 min | circuit breaker open, graceful error, recovery auto |
| GD-03 | Redis down | stop redis container | 5 min | realtime degrade, tracking tetap via REST, no crash |
| GD-04 | Maps timeout | toxiproxy timeout ke TomTom | 10 min | quote fallback / cached, no hang |
| GD-05 | Payment webhook delay 60s | delay callback | 10 min | idempotency mencegah double, status tetap pending lalu update |
| GD-06 | FCM down | block FCM endpoint | 10 min | push retry + polling fallback, no data loss |
| GD-07 | Full region restart | restart all containers | 5 min | RTO < 3 min, data intact |

## Prosedur

1. Baseline: jalankan k6 load test (PERF-001) 5 menit, catat p95/p99/error rate.
2. Inject chaos per skenario, jalankan k6 paralel.
3. Catat metrik: latency, error rate, queue depth, circuit breaker state.
4. Stop injeksi, tunggu recovery, catat RTO.
5. Review: apakah SLO terlanggar? Apakah data konsisten? Apakah alert firing?

## Checklist Sebelum Game Day

- [ ] Toxiproxy terpasang di staging (docker-compose profile atau sidecar).
- [ ] k6 script ready (docs/k6/).
- [ ] Dashboard Grafana SLO terbuka.
- [ ] Runbook incident siap (`docs/on-demand-incident-runbook.md`).
- [ ] Tim on-call tersedia.

## Output yang Diharapkan

- Report per skenario: metrik before/during/after, RTO, SLO violation (ya/tidak), action item.
- Update runbook berdasarkan temuan.
- Update task evidence REL-2026-003.

## Toxiproxy Quick Start (staging)

```bash
# Jalankan toxiproxy
docker run -d --name toxiproxy -p 8474:8474 -p 15432:15432 shopify/toxiproxy

# Buat proxy ke postgres
curl -X POST http://localhost:8474/proxies -d '{"name":"postgres","listen":"0.0.0.0:15432","upstream":"tembus-db:5432"}'

# Inject latency 200ms
curl -X POST http://localhost:8474/proxies/postgres/toxics -d '{"type":"latency","attributes":{"latency":200}}'

# Hapus toxic
curl -X DELETE http://localhost:8474/proxies/postgres/toxics/latency_downstream
```

## Catatan
- Game day hanya di staging, jangan di production.
- Backup DB sebelum drill (REL-005).
## Drill Result (2026-11-23, contained)

Drill dilakukan terhadap admin-service health endpoint via toxiproxy (proxy :18097 -> :3087), injeksi latency 200ms downstream.

- Baseline (direct to :3087): 16.8 ms avg.
- Proxy (no toxic): 9 ms avg.
- Chaos (200ms latency injected): 227 ms avg (samples: 217, 232, 263, 218, 205).
- Recovery (toxic removed): 8.3 ms avg.

Kesimpulan: injeksi latency terbukti menambah ~200ms; recovery instan (<10ms) setelah toxic dihapus. Tooling (toxiproxy) siap untuk drill penuh terhadap DB/Redis/Maps/Payment di staging. Drill penuh terhadap DB (GD-01/GD-02) belum dijalankan untuk menghindari disruptsi environment aktif.

## Drill Result (2026-11-24, executed)

Environment: local docker-compose stack (`deployment_environment=development`, bukan staging/production), toxiproxy 2.9.0 join network `tembus-net`. Runner: `scripts/chaos/game-day-drill.ps1` (GD-01/02/03/07), hasil mentah di `docs/task-evidence/chaos-drill-results.json`.

Catatan penting: `tembus-admin` memakai `DATABASE_URL=...@pgbouncer:6432/tembus`, jadi fault DB diinjeksi di depan pgbouncer, bukan langsung ke postgres. Karena container yang berjalan tidak bisa di-repoint tanpa restart, GD-01/GD-02 memakai container sekali-pakai `tembus-admin-chaos` dari image yang sama dengan DSN diarahkan ke proxy toxiproxy.

| ID | Injeksi | Baseline | Saat injeksi | Recovery | RTO | RPO |
|---|---|---|---|---|---|---|
| GD-01 | latency 200ms di depan pgbouncer | 13 ms avg, DB `UP` | 225 ms avg, DB `DEGRADED`, HTTP 200 | 8 ms avg | 0 s (degradasi, tanpa restart) | 0 (tidak ada kegagalan tulis) |
| GD-02 | timeout (blackhole) di depan pgbouncer | HTTP 200, DB `UP` | 5/5 probe DB `DOWN`, HTTP 503/503/503/503/503 | proses yang sama pulih sendiri | 0.02 s | 0 (tidak ada restart/reconnect loss) |
| GD-03 | `docker stop tembus-redis` | redis `UP` 3 ms | 5/5 probe redis `DOWN`, HTTP 503/503/503/503/503, 3.0 s per probe | `docker start` -> redis `UP` | 1.04 s | 0 (Redis hanya cache + socket adapter; state otoritatif di Postgres) |
| GD-07 | restart 13 container aplikasi | orders/payments 247/223 | semua container restart | semua healthy | 25.22 s | 0 (row count 247/223 identik sebelum dan sesudah) |

Target GD-07 di dokumen ini adalah RTO < 3 menit; hasil terukur 25.22 s.

### Temuan produk (bukan bug drill)

Kedua temuan ini nyata, ditemukan karena drill gagal, dan sudah diperbaiki beserta regression test:

1. **Body 503 `/health` disanitasi menjadi envelope generik.** `sanitizeErrorResponses` membungkus semua response 5xx yang bukan safe envelope, sehingga payload status per-komponen (yang justru dibutuhkan runbook untuk tahu dependensi mana yang mati) diganti `ERR_INTERNAL_SERVER`. Perbaikan: `res.send` memakai aturan `shouldSanitizeResponse` yang sama dengan `res.json`, jadi payload status terstruktur lolos sementara body string/`{error}`/`{message}` tetap disanitasi. Test: `backend/admin-service/src/middleware/errorMapper.test.ts`.
2. **Probe redis menggantung tanpa batas waktu.** `redis.ping()` pada ioredis mengantre command selama reconnect dan tidak pernah settle, jadi `/health` tidak pernah menjawab (terukur > 20 s, probe klien timeout). Akibatnya health check platform akan membunuh pod yang sebenarnya sehat. Perbaikan: setiap probe di `/health` dibatasi `HEALTH_PROBE_TIMEOUT_MS` (default 3000 ms) lewat `src/lib/probeWithTimeout.ts`; komponen yang timeout dilaporkan `DOWN` dengan alasan `probe timed out after 3000ms`. Test: `src/lib/probeWithTimeout.test.ts`.

### Skenario yang belum dijalankan

| ID | Alasan |
|---|---|
| GD-04 | Butuh outbound internet ke `api.tomtom.com:443` dan jalur proxy ke host itu; environment drill ini tidak punya egress ke provider eksternal. |
| GD-05 | Butuh callback webhook payment asli dari provider; tidak ada simulator callback di environment ini. |
| GD-06 | Butuh outbound internet ke `fcm.googleapis.com:443`. |

GD-04/05/06 wajib dijalankan di staging yang punya egress sebelum production at scale.

### SLO violation

Tidak diukur di drill ini: `/health` dan `/metrics` dikecualikan dari OTel (`tracing.ts`), jadi probe kesehatan tidak menghasilkan series SLO, dan tidak ada load k6 paralel selama injeksi. Yang terukur adalah availability probe readiness: 0% (5/5 HTTP 503) selama window injeksi GD-02 dan GD-03, sesuai desain (dependensi mati -> readiness turun). Pengukuran "SLO pelanggan dilanggar atau tidak" harus dilakukan di staging dengan k6 berjalan paralel terhadap endpoint bisnis; dicatat sebagai action item, bukan diklaim PASS.

### Checklist sebelum game day

- [x] Toxiproxy terpasang (container `tembus-toxiproxy`, network `tembus-net`).
- [x] k6 script ready (`scripts/load/slo-baseline.k6.js`, `scripts/load/*.k6.js`).
- [x] Dashboard Grafana SLO terbuka (uid `tembus-slo`).
- [x] Runbook incident siap (`docs/on-demand-incident-runbook.md`).
- [ ] Tim on-call tersedia (tidak relevan untuk drill lokal satu operator).
