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
