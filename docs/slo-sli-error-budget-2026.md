# SLO / SLI / Error Budget — TEMBUS (2026)

Dokumen ini mendefinisikan Service Level Objectives untuk endpoint kritis TEMBUS.
Referensi kapasitas: `docs/scaling-1m-orders-roadmap.md` (target 1M order/hari).

## 1. SLI Definition

SLI diukur dari OTel auto-instrumentation (`http.server.duration`, `http.server.request.count`) dan Redis realtime metrics (`metrics:on_demand_realtime:*`).

| SLI | Sumber | Agregasi |
|---|---|---|
| Latency p95/p99 | OTel `http.server.duration` | per endpoint, 5 menit |
| Availability | success (2xx/3xx) / total requests | per endpoint, 5 menit |
| Error rate | 5xx / total requests | per endpoint, 5 menit |
| Throughput | request count / detik | per endpoint, 1 menit |

## 2. SLO Table (per endpoint kritis)

| Endpoint | p95 target | p99 target | Availability | Throughput baseline |
|---|---|---|---|---|
| `POST /auth/web/orders` (create order) | < 500 ms | < 1000 ms | 99.9% | 250 req/s |
| `POST /auth/web/orders/:id/quote` (quote) | < 300 ms | < 600 ms | 99.9% | 2500 req/s |
| `POST /api/v1/tracking/sync` (tracking ping) | < 200 ms | < 400 ms | 99.9% | 10000 req/s |
| `POST /api/v1/courier/offers/:id/accept` (accept offer) | < 400 ms | < 800 ms | 99.9% | 100 req/s |
| `POST /api/v1/payments/callback` (payment callback) | < 500 ms | < 1000 ms | 99.95% | 50 req/s |
| `POST /api/v1/courier/payout/requests` (payout request) | < 800 ms | < 1500 ms | 99.9% | 10 req/s |
| `GET /api/v1/customer/orders/:id/tracking-detail` | < 300 ms | < 600 ms | 99.9% | 500 req/s |
| `GET /health` (all services) | < 100 ms | < 200 ms | 99.99% | n/a |

## 3. Error Budget

Error budget = (1 - availability target) * window.

| Availability target | Error budget (30 hari) |
|---|---|
| 99.9% | 43.2 menit downtime |
| 99.95% | 21.6 menit downtime |
| 99.99% | 4.32 menit downtime |

Policy: jika error budget burn > 50% dalam 7 hari, freeze release baru sampai stabil. Jika burn > 100%, incident review wajib.

## 4. Alert Rules (Grafana/Prometheus)

- `HighLatencyP95`: p95 > target * 1.5 selama 5 menit -> warning.
- `HighLatencyP99`: p99 > target * 2 selama 5 menit -> critical.
- `HighErrorRate`: error rate > 1% selama 5 menit -> warning; > 5% -> critical.
- `ErrorBudgetBurn`: burn rate > 2x selama 1 jam -> warning; > 10x selama 5 menit -> critical (page).
- `ThroughputDrop`: throughput < 50% baseline selama 5 menit -> warning.

## 5. SLI Collection Status

| SLI | Status | Keterangan |
|---|---|---|
| HTTP latency (traces) | ADA | OTel auto-instrumentation `http.server.duration` |
| HTTP request count | ADA | OTel `http.server.request.count` |
| Realtime delivery metric | ADA | Redis `metrics:on_demand_realtime:*` per menit |
| Prometheus histogram SLI | ADA | `tembus_http_server_request_duration_seconds_{bucket,count,sum}` dari OTel collector; recording rule di `observability/slo.yaml` |
| Error budget dashboard | ADA | Grafana uid `tembus-slo`, 11 panel termasuk burn rate; sumber `observability/grafana/dashboards/slo-dashboard.json` |
| Alert rule error budget | ADA | 4 alert di `observability/slo.yaml`, diuji `promtool test rules` (`observability/tests/slo-rules.test.yml`) |

### 5.1 Batasan pengukuran yang diketahui

- Metric OTel server tidak punya label route (`http_route`/`http_target`), hanya
  `service_name`, `http_request_method`, dan `http_response_status_code`.
  Karena itu tabel target per-endpoint di section 3 baru dapat diukur sebagai
  agregat **per service**, bukan per endpoint. Untuk mengukur per endpoint,
  instrumentasi perlu menambahkan label route bertingkat rendah (hindari label
  berisi ID).
- Hanya `admin-service` dan `api-gateway` yang mengirim metric server OTel. Service
  Go (`order-service`, `auth-service`, `payment-service`, `routing-service`,
  `integration-gateway`) belum, sehingga alert availability per service untuk
  mereka belum akan menyala sampai instrumentasi ditambahkan.

## 6. Action Items (REL-001)

- [x] Tambahkan OTel Metrics SDK / prom-client di admin-service untuk expose `/metrics` (Prometheus scrape).
- [x] Buat Grafana dashboard SLO (global + per service + burn rate).
- [x] Buat alert rule error budget, diuji dengan `promtool test rules`.
- [x] Dokumen ini jadi referensi untuk PERF-001 load test acceptance.
- [ ] Panel per endpoint: tertahan sampai label route tersedia di metric OTel.
- [ ] Instrumentasi metric server OTel untuk service Go.

## 7. Catatan

- Target kapasitas (250 create/s dll) adalah target design, belum terbukti. PERF-001 akan memvalidasi.
- Baseline terukur saat ini hanya untuk endpoint baca admin (`GET /api/v1/admin/broadcasts`
  dan `/targets/estimate`) di 50 iterasi/detik: p95 171 ms, 0% gagal, 6002 request.
  Lihat `docs/task-evidence/REL-2026-001.md`.
- SLO ini berlaku untuk staging dulu; produksi dapat lebih ketat setelah load test.