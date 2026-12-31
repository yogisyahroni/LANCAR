# LANCAR — Infra & Observability Audit (2026-12-31 Verdict)

**Auditor:** infra-observability-auditor (AUDIT ONLY)
**Workspace:** `E:\antigraviti google\SUDAH DEPLOY\LANCAR` · branch `staging` · HEAD `bb02cb95adad20a92fef2e71ecc3306522d4074a`
**Window:** 2026-12-31 22:59–23:52 +07 (15:59–16:52 UTC), local Docker dev stack + cloudflared tunnel
**Constraints:** no product code, commits, container restarts/stops, data deletion, or config/Grafana/Prometheus edits. Only this file was written. Secrets resolved in memory and never echoed.

## Verdict

**FAIL** (release-blocking infra/observability defects present)

Definition used:
- **PASS** — no release-blocking findings; runtime observability works end-to-end, including alert evaluation **and delivery**; no unexplained unhealthy core service; no auth-bypass exposure.
- **PARTIAL** — stack and core telemetry work, but material non-blocking gaps or unresolved unknowns remain.
- **FAIL** — one or more verified release-blocking defects: live critical alerts cannot be delivered, core service unhealthy, auth bypass/unsafe exposure, or observability claims cannot be trusted for release.

Reason for FAIL: Prometheus is firing critical alerts while Alertmanager is absent and unreachable; `tembus-admin` is unhealthy with a storage write failure; Grafana alert rules are permanently erroring; Redis is published on all interfaces without authentication; metric/tracing coverage leaves most backend services unobservable and critical-service SLO alerts unable to fire.

---

## 1. Method and commands (read-only)

- Docker: `docker ps -a`, `docker stats --no-stream`, `docker inspect` (state/health/restart/mounts/ports/env **keys**), `docker logs --since 3h`, `docker exec` (read-only probes: `id`, `ls -ln`, `stat`, `redis-cli`, `psql`, `rabbitmqctl list_users`, `promtool check config`), `docker cp`-free reads.
- Prometheus API (`127.0.0.1:9090`): `/api/v1/targets`, `/rules`, `/alerts`, `/query`, `/series`, `/label/.../values`, `/status/buildinfo`, `/alertmanagers`.
- Prometheus tooling: `promtool check config /etc/prometheus/prometheus.yml` inside `tembus-prometheus`; `promtool test rules observability/tests/*.yml` via an ephemeral `prom/prometheus:v3.5.0` container with a read-only repo mount.
- Alertmanager tooling: `amtool check-config` on the rendered template via an ephemeral `prom/alertmanager:v0.28.1` container with dummy non-production values (no port binding, no persistent state).
- Grafana API (`127.0.0.1:3005`): `/api/health`, `/api/datasources`, `/api/datasources/uid/tembus-prometheus/health`, `/api/search`, `/api/dashboards/uid/*`, `/api/prometheus/grafana/api/v1/rules`, `/api/v1/provisioning/alert-rules` — admin credential read from `.env` into memory, never printed.
- Jaeger API (`127.0.0.1:16686`): `/api/services`, `/api/traces?...`; OTel: `http://127.0.0.1:8889/metrics`, collector internal `8888/metrics` via an ephemeral container sharing the collector network namespace, `docker logs tembus-otel-collector`.
- Tunnel: cloudflared process inspection, `C:\Users\yogis\.cloudflared\config.yml` ingress (non-secret keys), cloudflared metrics `127.0.0.1:20241/metrics`, curl with `Host`/`Origin` headers against mapped local ports and public hostnames.
- Security/infra: published-port inspection, Docker socket/privileged/capability scan, secret-bearing env **key names** only, `git check-ignore -v .env`, `git ls-files`, compose files, `scripts/backup-db.ps1`, scheduled-task lookup, `Get-PSDrive`, `docker system df`.
- CI: `gh auth status`, `gh api .../actions/runs?head_sha=...`, `gh run view 52964767340 --json jobs`; workflow/file inspection.
- Docs: `docs/slo-sli-error-budget-2026.md`, `docs/sre/slo-catalog.md`, `docs/bug-sweep/OBSERVABILITY-READINESS.md`, `docs/bug-sweep/RELEASE-POLICY-READINESS.md`.

---

## 2. Findings (ranked by severity)

### F1 — CRITICAL — Alert delivery path is absent: live critical alerts reach nobody
**VERIFIED**
- Prometheus `/api/v1/alerts` at 16:05–16:30 UTC: **7 firing instances** — `TembusDatalakeConsumerStalled` (critical, since 15:19Z), `TembusFinOpsBudgetExceeded` (critical, since 03:14Z), `TembusFinOpsBudgetWarning`, `TembusFinOpsCostPerOrderBreach`, `TembusMlInferenceLatencyTargetMissed` ×3 (warning); plus pending `TembusHighServerLatency`, `TembusDbOperationLatencyHigh` ×2, `TembusCriticalServiceLatencyBudgetBurn`.
- Prometheus alerting target is `alertmanager:9093` (`observability/prometheus.yml:7-10`); `/api/v1/alertmanagers` reports that URL as active.
- `docker ps -a`: **no `tembus-alertmanager` container exists** (only an exited `tembus-alertmanager-routing-test` from 10 days ago). Dev compose defines Alertmanager under profile `observability` (`docker-compose.yml:247-277`) together with Prometheus/Grafana (`:218-245`, `:278-305`), yet only Prometheus and Grafana of that profile are running.
- From `tembus-prometheus`: `wget http://alertmanager:9093/-/ready` → `bad address 'alertmanager:9093'`.
- Prometheus logs (`--since 3h`): **493 error lines**, all `msg="Error sending alerts" ... Post "http://alertmanager:9093/api/v2/alerts"` (sample at 16:42–16:43Z).
- `.env` contains **none** of `PAGERDUTY_SERVICE_KEY`, `SLACK_WEBHOOK_URL`, `SLACK_CHANNEL_CRITICAL`, `ALERTMANAGER_EXTERNAL_URL`; the entrypoint hard-fails without the first two (`deploy/observability/alertmanager-entrypoint.sh:11-12`).
- Template/route tree is syntactically valid: `amtool check-config` on rendered template → `SUCCESS` (global config, route, 1 inhibit rule, 4 receivers). Routing behavior test `scripts/observability/check-alert-routing.mjs` was **NOT_RUN** (see §5).
- Impact: alert evaluation exists, notification path does not. This is a release blocker.

### F2 — HIGH — `tembus-admin` is unhealthy: `/health` returns 503 because uploads volume is owned by the wrong UID
**VERIFIED**
- Only unhealthy container among 30 running: `tembus-admin` (state `running`, health `unhealthy`, restart count 0, started 02:59Z). Every other container with a healthcheck reports `healthy`; `tembus-payment` has 5 healthcheck logs, all healthy.
- Compose healthcheck: `wget -qO- http://localhost:3000/health || exit 1` (`docker-compose.yml:679-680`; Dockerfile healthcheck `backend/admin-service/Dockerfile:59-60`).
- `curl http://127.0.0.1:3087/health` → **503**, body: `"storage":"DOWN"`, error `EACCES: permission denied, open '/app/public/uploads/.health/probe-...'`; api_gateway, database, redis, websocket are UP.
- Handler writes a probe file under `UPLOAD_DIR/.health` and returns 503 when any component is DOWN (`backend/admin-service/src/controllers/system.controller.ts:506-524`, `:570-578`).
- Root cause: container runs as `appuser` uid=101 gid=102 (`Dockerfile:34-35,54`; `id` output `uid=101(appuser) gid=102(appgroup)`), while the named volume `/app/public/uploads` and `.health` are owned by numeric **uid 100 gid 101, mode 755** (`stat` inside container). Because ownership is on the parent directory, the probe file cannot be created by uid 101.
- Service process itself is running and serving normal traffic in logs (no crash); this is a health/storage failure, not an application exit. Upload writes use the same mount and would fail with the same `EACCES` (**INFERRED** from identical path/uid).
- Impact: container reports unhealthy to orchestrator/health gates; user uploads likely broken until volume ownership is fixed (e.g. chown to appuser uid/gid).

### F3 — HIGH — Grafana unified alerting is permanently erroring (3 rules, datasource UID mismatch)
**VERIFIED**
- Grafana `/api/prometheus/grafana/api/v1/rules`: 3 rules — `Error Budget Burn Rate High`, `High Error Rate`, `High Latency p95` (groups `tembus-slo-error-budget`, `tembus-slo-error-rate`, `tembus-slo-latency`): `state=inactive`, `health=error`, `lastError=failed to build query 'A': data source not found`.
- `/api/v1/provisioning/alert-rules`: 3 rules, `provenance=api`, `datasourceUid=prometheus`; the sole provisioned Grafana datasource UID is `tembus-prometheus` (`observability/grafana/provisioning/datasources/prometheus.yml:3-7`). `docs/grafana/slo-alert-rules.yml:14,40` also references `datasourceUid: prometheus`.
- Grafana provisioning tree has only `dashboards` and `datasources` directories; the alert rules are **not provisioned from the repo** (API-created state in Grafana DB).
- Grafana logs (`--since 3h`): **3,096 error lines**, `ngalert.scheduler ... data source not found` (rules `tembus-error-budget-burn`, `tembus-high-latency-p95`, and the error-rate rule).
- Impact: duplicate SLO alerting in Grafana is dead; any expectation that Grafana alerts cover SLOs is false. Fix datasource UID (or remove duplicate/ provision from repo) and verify health.

### F4 — HIGH — Metric coverage is far below the documented SLO/alert scope; critical-service SLO alerts cannot fire
**VERIFIED**
- `observability/prometheus.yml:16-67` defines **6 scrape jobs**: `otel-collector`, `auth-service`, `datalake-worker`, `order-service`, `ml-service`, `admin-service`. Actual `/api/v1/targets`: 6 active, 6 up, 0 dropped.
- `docker compose config --services` lists 26 default services; the running stack has 30 containers. Backend/data services in compose: 14 core plus profile services. **No scrape target and no collector HTTP metrics** for: `payment-service`, `merchant-service`, `routing-service`, `search-service`, `ads-service`, `support-ai-service`, `developer-platform-service`, `integration-gateway` (two replicas), `notification-service`; `api-gateway` only via OTel.
- Only two services emit HTTP server metrics. `tembus_http_server_request_duration_seconds_count` comes exclusively from job `otel-collector` (50 series) and `service_name` label values are exactly **`admin-service`, `api-gateway`**. Scrape sample counts: order 25, datalake 7, admin 9 post-relabel (150 before), ml 9, auth 48, otel-collector 1,424.
- SLO recording rules (`observability/slo.yaml:10-39`) return data globally and **only** for `api-gateway` and `admin-service` (`tembus:sli:http_request_success_ratio_by_service:5m`, `..._latency_p95_by_service:5m`). Global values: success ratio 1, p95 0.0425 s. Directly queried critical-service selector (`service_name=~"api-gateway|auth-service|order-service|payment-service|routing-service|integration-gateway"`) matched only `api-gateway` and returned `NaN` at query time.
- Therefore `TembusCriticalServiceAvailabilityBudgetBurn` / `TembusCriticalServiceLatencyBudgetBurn` (`observability/slo.yaml:69-88`) have no series for auth/order/payment/routing/integration-gateway and cannot fire for them.
- `docs/slo-sli-error-budget-2026.md:69-72` itself states only `admin-service` and `api-gateway` send OTel server metrics and Go services do not; **live state matches that limitation**, but `docs/sre/slo-catalog.md:10-18` still promises SLOs for Order write, Payment callback, Provider request, Queue delivery and WebSocket state sync with **no corresponding recording/alert rules** in either rule file (all 43 loaded rules inventoried; no such names/expressions).
- Impact: large parts of the system are unobservable; SLO/error-budget enforcement is not real for most critical services.

### F5 — MEDIUM/HIGH — Tracing covers only 2 services; Jaeger trace search API times out
**VERIFIED**
- Jaeger `/api/services`: `{"data":["jaeger-all-in-one","admin-service","api-gateway"],"total":3}` (repeatably fast; UI HTTP 200 in ~6 ms).
- Containers with `OTEL_ENABLED=true`: `tembus-gateway` (`api-gateway`), `tembus-admin` (`admin-service`), `tembus-auth` (`auth-service`), `tembus-routing` (`routing-service`). `auth-service` and `routing-service` are **absent from Jaeger services** despite enabled tracing env.
- 12 app containers have no `OTEL_*` env at all: payment, integration-gateway-1/2, developer-platform, order, ml-service, merchant, search, ads, support-ai, notification-service, datalake-worker.
- OTel collector internal counters (via ephemeral shared-netns query of `127.0.0.1:8888/metrics`): accepted spans 406,928; sent spans 406,928; send-failed spans 0; refused spans 0; exporter queue 0/1000; accepted metric points 135,712; accepted log records 2,199. Collector → Jaeger trace export is currently succeeding.
- Jaeger `/api/traces?service=admin-service&limit=1&lookback=5m` (and equivalent calls) timed out after 15–30 s on **4 attempts**; exact recent trace count could not be measured (**NOT_RUN**). `/api/services` works, so trace search/queries are degraded while the service endpoint responds.
- Trace/log pipeline: traces → Jaeger, metrics → Prometheus exporter `:8889`, logs → `debug/logs` only (`observability/otel-collector-config.yml:44-77`) — no durable log store.
- Impact: trace-based debugging is unavailable for most services and trace retrieval via API is currently unreliable.

### F6 — HIGH — Redis is published on all interfaces with no authentication
**VERIFIED**
- `docker ps`: `tembus-redis 0.0.0.0:6379->6379/tcp, [::]:6379->6379/tcp`.
- Probes inside container without credentials: `redis-cli ping` → `PONG`; `CONFIG GET requirepass` → empty (length 0, value not printed); `CONFIG GET protected-mode` → `no`; `CONFIG GET bind` → `* -::*`.
- Compose: `redis-server --appendonly yes --requirepass "${REDIS_PASSWORD:-}"`, port `${REDIS_PORT:-6379}:6379` (`docker-compose.yml:128-130`) — empty default password if `REDIS_PASSWORD` is unset, and no loopback bind.
- Postgres (`tembus-db`) is likewise published on `0.0.0.0:5432` (`docker-compose.yml:35-36`); its `pg_hba.conf` requires `scram-sha-256` for non-loopback hosts (remote password required), with `trust` for local/127.0.0.1 inside the container; compose carries a fallback DB password if env is unset (`docker-compose.yml:33`, value not printed). Could not test external password auth from the host without supplying credentials, so password strength is **UNKNOWN**.
- RabbitMQ is loopback-only (`127.0.0.1:5672`, `127.0.0.1:15672`; `docker-compose.yml:1242-1243`); only user is `tembus_mq` (administrator), no `guest` user; default fallback password is present in compose (values not printed).
- Grafana (`127.0.0.1:3005`), Prometheus (`127.0.0.1:9090`), Alertmanager (`127.0.0.1:9093`), Jaeger (`127.0.0.1:16686`), OTel (`127.0.0.1:4317/4318/8889`) and Vault (`127.0.0.1:8200`) are loopback-bound.
- Cloudflared ingress only maps web/API hostnames to ports 3083/3084/3085/3086/18080 (`C:\Users\yogis\.cloudflared\config.yml:14-23`); Redis/Postgres are not proxied by the tunnel, but the host/LAN binding remains an exposure.
- Impact: any local-network client can read/write Redis (sessions, caches, socket state); fix auth + bind loopback for dev.

### F7 — MEDIUM — Grafana "Tembus SLA Compliance" dashboard is mostly empty (7 of 8 queries have no data)
**VERIFIED**
- Grafana health OK (12.1.1); datasource `tembus-prometheus` health `OK`; 5/5 dashboards load, matching the 5 files in `observability/grafana/dashboards` (35 panels, 38 query targets).
- Instant-query probe of every panel target: FinOps 8/8 data, Operations Overview 3/3, Ride Shadow 8/8, SLO & Reliability 11/11, **SLA Compliance 1/8 data (7 empty/error)**.
- Empty panels query `tembus_sla_on_time_legs`, `tembus_sla_completed_legs`, `tembus_sla_breaches_total`, `tembus_sla_compliance_ratio` (`observability/grafana/dashboards/sla-compliance.json:14,24,35,45,57,68-69`); Prometheus has **zero series** for those families. Only `tembus_sla_last_refresh_timestamp_seconds` exists (from order-service scrape), so only the "Snapshot age" panel has data (`:79`). `order-service` exposes that timestamp but no other SLA counters.
- Impact: dashboard looks provisioned but reports no SLA data; SLO/SLA reporting cannot be trusted.

### F8 — MEDIUM — Prometheus rule unit tests fail for deployed alert rules; empty tracked rule file; CI never runs `promtool test rules`
**VERIFIED**
- Tracked `observability/prometheus-rules.yaml` is **0 bytes**; the real rules are `deploy/observability/prometheus-rules.yaml` (**14,382 bytes**) and are what compose mounts into `/etc/prometheus/rules/prometheus-rules.yaml` (`docker-compose.yml:231`).
- `promtool check config` inside running Prometheus: valid; **22 rules** in prometheus-rules + **21 rules** in slo.yaml; 9 rule groups loaded.
- `promtool test rules` from repo:
  - `slo-rules.test.yml` → **PASS**; `ride-rules.test.yml` → **PASS**.
  - `sla-rules.test.yml` → **FAIL** (`TembusSLABreachDetected`, `TembusSLAComplianceLow`, `TembusSLAOnTimeMetricsStale` expected alerts, got none).
  - `finops-rules.test.yml` → **FAIL** (6 expected FinOps alerts, got none).
  - Cause: both failing tests declare `rule_files: ../prometheus-rules.yaml` (`observability/tests/sla-rules.test.yml:10-11`, `finops-rules.test.yml:10-11`), which resolves to the empty `observability/prometheus-rules.yaml`; the real rules are in `deploy/observability/`.
- Tests are not runnable inside the running dev Prometheus either: dev compose mounts only `prometheus.yml`, `slo.yaml`, and the deploy rules file, not `observability/tests` (`docker-compose.yml:228-232`).
- CI: no workflow references `promtool test rules`; `pr-quality.yml:217-241` validates syntax only (`promtool check config` / `check rules` on copied rules), and `staging.yml:792-816` "Observability Guard" runs `observability-guard.mjs`, OTel `validate`, and `docker compose config --quiet` only. `scripts/ci/observability-guard.mjs` is a static PII/trace-artifact guard (`:66,103,130-131`), not a monitoring-health gate.
- Impact: rule tests are effectively red for 9 deployed alerts; the empty duplicate file is a trap; regressions are not gated in CI.

### F9 — MEDIUM — CI on the audited HEAD is red; deploy is skipped
**VERIFIED**
- `gh` authenticated as `yogisyahroni`. For `head_sha=bb02cb95...`, run **52964767340** (`CI/CD Staging`, https://github.com/yogisyahroni/LANCAR/actions/runs/52964767340) is `completed / failure`.
- Failed jobs: `Errcheck Ratchet (Linux)`, `Repository Gates`, `Security Scan`. `Observability Guard` is `success`. `Build & Push Docker Images`, `Deploy to Staging`, `API Regression (k6)`, `E2E Browser Validation`, and release validation jobs are `skipped`.
- Workflows present: `staging.yml` (push staging/chore/feat/fix/hotfix/recovery/agent + dispatch), `production.yml` (push main + dispatch), `pr-quality.yml`, `coverage-gate.yml`, `security-scan.yml`, `testing-ops.yml` (weekly), `task-evidence-gate.yml`, `android-apps.yml`, `release-sbom.yml`, `development.yml`.
- Impact: HEAD is not deliverable; passing `Observability Guard` does not contradict the live observability failures above.

### F10 — MEDIUM — Backup job is not scheduled or evidenced
**VERIFIED**
- `scripts/backup-db.ps1` exists: `pg_dump -Fc -Z 9` (needs `POSTGRES_PASSWORD`), `openssl enc -aes-256-cbc` (needs `BACKUP_PASSPHRASE`), `aws s3 cp`, 3-day local retention (`scripts/backup-db.ps1:15-30`).
- No Windows scheduled task action references `backup-db`, `tembus`, or `lancar`; `E:\backups\tembus` does not exist (no local backup artifacts).
- Execution/restore was **NOT_RUN**; production backup state is **UNKNOWN**. Absence of a schedule is a risk (data-loss recovery unproven).

### F11 — LOW/MEDIUM — OTel collector self-observability and readiness are weak
**VERIFIED**
- Collector config has only `service.telemetry.logs` (no metrics section) (`observability/otel-collector-config.yml:75-77`); container publishes only 4317/4318/8889 (`docker-compose.yml:199-201`), not internal `8888`. The Prometheus job named `otel-collector` scrapes `otel-collector:8889`, which is the **application-metrics Prometheus exporter** (`:33-38`), not collector internals.
- Internal metrics were obtainable only via an ephemeral shared-netns query: accepted spans 406,928 / sent 406,928 / failed 0 / refused 0 / queue 0 of 1,000; metric points 135,712; log records 2,199. Pipeline is currently healthy, but there is no continuous self-monitoring.
- Collector healthcheck is `["CMD", "/otelcol-contrib", "--version"]` (`docker-compose.yml:202-207`), which does not test pipeline/readiness; container memory snapshot 246.8 MiB / 384 MiB (64%).
- Collector logs: 2,331 lines/3h, dominated by repeated `Instrument description conflict` exporter warnings; 1 `Exporting failed` line in 3h.

### F12 — LOW — Log/restart/hygiene observations
**VERIFIED**
- `docker stats --no-stream` (16:02 UTC): RabbitMQ CPU **76.94%** (status shows no alarms, 0.1707 GB used, 49,170 s uptime); OTel 64.27% mem; Jaeger 747.7 MiB (9.4%); all others ≤2.2% mem; no container near OOM except OTel approaching its 384 MiB limit.
- `docker inspect` restart counts: `tembus-notification-service` **8**, `tembus-datalake-worker` **8** (both currently running/healthy since 02:59Z; historical restarts persist), all others 0.
- Containers without healthchecks: `tembus-frontend`, `tembus-gateway`, `tembus-landing-page`, `tembus-admin-ui`, `tembus-datalake-worker`, `tembus-db-read`.
- `docker ps -a`: 30 running, 7 exited (old test/one-off containers: `tembus-alertmanager-routing-test`, `tembus-db-testproxy`, `leggate`, `tembus-toxiproxy`, 3 `tembus-brandstore-*`). Lead's "33 containers" does not match the measured 30 running + 7 exited.
- Error log counts last 3h: Prometheus 493 (all alert send failures, F1); Grafana 3,096 (all alert-rule datasource failures, F3); order 180 (repeating every minute: `Order monitor (cancel stuck dispatching) error: sql: Scan error on column index 17, name "distance_km": converting NULL to float64 is unsupported` — not infra but a recurring product error); DB 16 (`invalid input syntax for type uuid: ""`, `auth_trusted_devices_user_role_check` violation); auth 1; OTel 1; Jaeger 2 (broken pipe from our long trace queries).
- Disk: `C:` 142.8 GB free / ~930 GB; `docker system df`: images 11.63 GB, containers 505.7 MB, volumes 3.802 GB, build cache **27.09 GB** (21.47 GB reclaimable).
- Secret hygiene: `.env` is ignored (`.gitignore:29`) and unmodified/untracked; no Docker socket mounts and no privileged containers (0 of 30); Vault is dev-only with `CAP_IPC_LOCK` (compose `:147-165`). Secret-bearing env keys exist as expected (e.g. admin 11 keys incl. JWT/INTERNAL_API_KEY/TOMTOM/VAULT; gateway 4; db 1; rabbitmq 1; grafana 1) — names only, values never read into this report.
- Admin service env defaults and compose include development fallback credentials (`docker-compose.yml:33,128,622,1246`, values not printed); production compose requires secrets via `:?` and does not publish db/redis/rabbitmq ports (verified `docker-compose.prod.yml:35-93`).

---

## 3. Healthy/verified controls (counterweight, not a PASS)

| Control | Observation | Label/source |
|---|---|---|
| Docker stack | 30 running, 7 exited; only `tembus-admin` unhealthy; no restarting loops observed now | VERIFIED `docker ps -a`, `docker inspect` |
| Prometheus | v3.5.0; 6/6 active targets up, 0 dropped; 9 rule groups, 43 rules loaded; `promtool check config` SUCCESS | VERIFIED API, `promtool` |
| SLO recording rules | Global success ratio 1.0, p95 0.0425 s; per-service only api-gateway/admin-service (gap F4) | VERIFIED Prometheus query |
| Grafana | Health OK (12.1.1), datasource query health OK, 5/5 dashboards loaded = 5 files, 35 panels | VERIFIED Grafana API |
| OTel pipeline | Spans accepted=sent=406,928, failed=0, refused=0, queue 0/1000; metrics 135,712 points; logs 2,199 records | VERIFIED shared-netns `8888/metrics` |
| Cloudflared | 4 HA connections (`cgk01`, `sin15`, `sin11`, `cgk02`), 4,916 tunnel requests, 0 request errors; tunnel registered 02:59Z; one DNS refresh error at 10:39Z | VERIFIED process/config/metrics/log |
| Tunnel mapping | `bawain.my.id`→3085 (200), `app.bawain.my.id`→3083 (307), `admin.bawain.my.id`→3084 (200 nginx), `merchant.bawain.my.id`→3086 (200 nginx), `api.bawain.my.id`→18080 `/health` 200; public HTTPS URLs 200; allowed Origin gets `Access-Control-Allow-Origin`, `evil.example` gets 403 | VERIFIED config:14-23 + curl |
| Alertmanager static config | `amtool check-config` SUCCESS: route + inhibit + 4 receivers | VERIFIED ephemeral container |
| Exposure | Grafana/Prometheus/Jaeger/Alertmanager/OTel/Vault loopback; RabbitMQ loopback + custom admin user; no privileged/socket mounts; Prod compose observability services loopback + deploy limits | VERIFIED docker ps, inspect, compose files |

---

## 4. Prometheus / Grafana / Jaeger detail

**Targets (6/6 up):** `admin-service` (150 samples → 9 post-relabel), `auth-service` (48), `datalake-worker` (7), `ml-service` (9), `order-service` (25), `otel-collector` (1,424).
**Rule groups loaded (9):** `tembus-autoscaling-signals` 2, `tembus-ml-serving` 3, `tembus-scale-guardrails` 14, `tembus-sla` 3 (deploy rules file); `tembus-ride-appeal-queue` 3, `tembus-ride-operations` 7, `tembus-ride-shadow` 3, `tembus-slo-alerts` 4, `tembus-slo-recording` 4 (slo.yaml).
**Alerts:** firing 7 instances (5 alert names), pending 4 instances (see F1). No Alertmanager delivery.
**Grafana dashboards:** `tembus-finops-cost` (7 panels, 8/8 data), `tembus-operations-overview` (3, 3/3), `tembus-ride-shadow` (7, 8/8), `tembus-slo` (11, 11/11), `tembus-sla-compliance` (7, 1/8 — F7). All in folder `Tembus`; an extra empty `TEMBUS SLO` folder exists.
**Grafana alerting:** 3 rules, all `health=error` (F3). Not provisioned from repo.
**Jaeger:** services = `jaeger-all-in-one`, `admin-service`, `api-gateway`; `/api/traces` unresponsive (F5). UI 200.

---

## 5. Documentation drift (documented vs observed)

| Document claim | Observed live state | Drift / assessment |
|---|---|---|
| `docs/slo-sli-error-budget-2026.md:50-59` — SLI collection status "ADA" incl. HTTP latency/count, error-budget dashboard `tembus-slo` 11 panels, 4 alert rules tested | `tembus-slo` dashboard 11 panels/11 queries data; slo.yaml 4 alerts; `slo-rules.test.yml` PASS; but only 2 services emit OTel server metrics (acknowledged at `:69-72`) | Mostly accurate; global SLO is measurable, per-endpoint/per-service scope not. Register of limitation is honest; don't infer service-wide SLO coverage from it. |
| `docs/sre/slo-catalog.md:10-18` — SLOs for Critical HTTP, Order write, Payment callback, Provider request, Queue delivery, WebSocket state sync | Rule inventory (43 rules): 6 HTTP/SLO + ride/finops/datalake/ml; no order-write, payment-callback, provider, queue-delivery or WebSocket SLO recording/alert rules found | **Drift / overstatement**: documented SLO catalog exceeds implemented observability; only 2 services have HTTP SLIs. |
| `docs/bug-sweep/OBSERVABILITY-READINESS.md:3` — static audit 2026-12-30, no live monitoring/alert/metric check run; `:6-8` cites Grafana SLO rules and Alertmanager not started by default | Live audit 2026-12-31: Grafana rules exist but error on datasource UID; Alertmanager absent → critical alerts undelivered (493 errors/3h); SLA dashboard 7/8 no data; admin unhealthy | **Stale relative to live failures**: its NOT_RUN caveats are honest, but nothing in it identifies the actual live failures; release readiness cannot be inferred from it. Its cited `docs/grafana/slo-alert-rules.yml` file exists but is not provisioned and uses the wrong datasource UID. |
| `docs/bug-sweep/RELEASE-POLICY-READINESS.md:5-27` — runtime rollout/kill-switch/store publishing NOT_RUN | Not re-run here; HEAD CI red (F9) | **Consistent (not contradicted)**, but release readiness remains unsatisfied. |
| `docs/slo-sli-error-budget-2026.md:59` — error-budget alert rules tested by `promtool test rules` | `slo-rules.test.yml` PASS; `sla-rules.test.yml` and `finops-rules.test.yml` FAIL from repo due to empty `observability/prometheus-rules.yaml` | Claim holds only for slo.yaml tests; deploy rules tests broken; CI does not run any `promtool test rules`. |
| CI "Observability Guard" green (`staging.yml:792-816`) | Guard is static PII/trace artifact + OTel schema validate + compose config, not live monitoring; live alerting is broken | **No contradiction, but misleading gate name**: passing CI guard ≠ observability operational. |

---

## 6. NOT_RUN items (with reasons)

- **Production runtime** (prod compose services/alertmanager/resource limits live behavior): owner-controlled; `docker compose -f docker-compose.prod.yml config` fails locally because required production secrets/variables are absent; no prod stack observed. Static file inspection only.
- **`scripts/observability/check-alert-routing.mjs` execution**: script hard-codes `docker rm -f tembus-alertmanager-routing-test`, binds sink port 18080 (already published by `tembus-gateway`), and starts a container; audit rules forbid container stop/remove/create mutations. Static `amtool check-config` PASS recorded instead.
- **Live Alertmanager routing/delivery test**: Alertmanager not deployed; no PagerDuty/Slack receivers configured in `.env`.
- **Jaeger recent trace count**: `/api/traces` timed out (>25–30 s) on 4 attempts; only `/api/services` and collector counters available.
- **Backup execution and restore test**: no scheduled task, no backup directory/artifacts, no restore environment exercised.
- **Per-endpoint SLO evaluation**: OTel server metrics have no route/endpoint label (documented at `docs/slo-sli-error-budget-2026.md:63-68`); only per-service aggregates measurable.
- **Deployment / CI after this audit**: only the latest completed run for HEAD was inspected; no push/deploy attempted.
- **External attack surface / TLS certificate validation**: out of scope; only local Host/Origin and read-only public GET checks were done.

---

## 7. Prioritized remediation (for owner/lead)

1. Deploy Alertmanager with required PagerDuty/Slack secrets, verify DNS/ready from Prometheus, send a test alert; confirm 493 notifier errors stop (F1).
2. Fix admin uploads volume ownership to match container `appuser` (uid 101/gid 102) or add an init/permission step, verify `/health` 200 and upload write (F2).
3. Fix Grafana SLO alert rules datasource UID (`tembus-prometheus`) or delete duplicate API-created rules and provision from repo; confirm `health=ok` (F3).
4. Add scrape targets / OTel HTTP metrics for the 8 uncovered backend services; fix critical-service SLO alert selectors; expose/route SLO metrics (F4).
5. Extend tracing to remaining services; investigate why auth/routing emit no traces; investigate Jaeger `/api/traces` latency (F5).
6. Rotate/reset Redis with auth and bind loopback in dev; remove fallback secrets/defaults or force env; assess Postgres published port (F6).
7. Fix SLA metrics/worker or mark the SLA dashboard partial; remove empty `observability/prometheus-rules.yaml` and point tests at deploy rules; add `promtool test rules` to CI (F7/F8).
8. Triage red CI jobs on HEAD; schedule and test DB backups; expose collector self-metrics and real healthcheck (F9/F10/F11).

---

## 8. Claims table (auditable)

| Claim | Label | Source |
|---|---|---|
| 30 containers running, 7 exited, only `tembus-admin` unhealthy | VERIFIED | `docker ps -a`, `docker inspect` (2026-12-31 16:51 UTC) |
| HEAD staging CI run 52964767340 failed (Errcheck Ratchet, Repository Gates, Security Scan); Observability Guard passed; deploy skipped | VERIFIED | `gh api repos/yogisyahroni/LANCAR/actions/runs?head_sha=bb02cb95...`, `gh run view 52964767340 --json jobs` |
| Prometheus has 6/6 active targets up and 9 rule groups / 43 rules loaded | VERIFIED | `GET /api/v1/targets`, `GET /api/v1/rules`, `promtool check config` |
| Prometheus is firing 7 alert instances across 5 alert names incl. 2 critical; nobody notified | VERIFIED | `GET /api/v1/alerts`; no `tembus-alertmanager` in `docker ps -a`; 493 notifier error lines/3h; `wget alertmanager:9093` DNS failure |
| Alertmanager template renders and passes `amtool check-config` (4 receivers) | VERIFIED | ephemeral `prom/alertmanager:v0.28.1` run with dummy values |
| `tembus-admin` `/health` returns 503 with storage `EACCES` on `/app/public/uploads/.health/probe-*` | VERIFIED | `curl 127.0.0.1:3087/health`; body at 16:09Z |
| Uploads volume owned by uid 100:gid 101 vs container uid 101:gid 102; probe cannot write | VERIFIED | `docker exec tembus-admin stat/ls -ln`; `id`; `backend/admin-service/Dockerfile:34-35,54` |
| Grafana has 3 alert rules, all `health=error` (`data source not found`); datasource UID mismatch | VERIFIED | Grafana rules/ruler API; provisioning datasource file; Grafana logs 3,096 errors/3h |
| Only admin-service and api-gateway emit HTTP server metrics / per-service SLOs; 8+ backend services have no scrape target | VERIFIED | Prometheus label values/query + `observability/prometheus.yml:16-67` + `docker compose config --services` |
| 43 rule names contain no order-write/payment-callback/provider/queue/WebSocket SLO rules | VERIFIED | rule inventory via Prometheus API + `Select-String` over both rule files (positive control: known existing rules listed) |
| Redis accepts unauthenticated `PING`, `requirepass` empty, `protected-mode no`, published `0.0.0.0:6379` | VERIFIED | `docker ps`, `redis-cli` probes, `docker-compose.yml:128-130` |
| Postgres published `0.0.0.0:5432`; non-loopback host auth `scram-sha-256` | VERIFIED | `docker ps`, `docker exec tembus-db cat pg_hba.conf`; external password test NOT_RUN |
| RabbitMQ loopback-only with only `tembus_mq` admin user (no guest) | VERIFIED | `docker inspect` ports; `rabbitmqctl list_users` |
| No Docker socket mounts, no privileged containers; `.env` ignored by git | VERIFIED | Docker inspect loop; `git check-ignore -v .env` |
| Grafana 5/5 dashboards loaded; SLA dashboard 7/8 panel queries have no data | VERIFIED | Grafana search/dashboard API + Prometheus instant queries per panel |
| `tembus_sla_*` families absent except `tembus_sla_last_refresh_timestamp_seconds` | VERIFIED | Prometheus series query `{__name__=~"tembus_sla_.*"}` |
| `promtool test rules`: slo PASS, ride PASS, sla FAIL, finops FAIL due to empty `observability/prometheus-rules.yaml` | VERIFIED | ephemeral promtool run; `wc -c` 0 vs 14,382 bytes; test `rule_files` lines 10-11 |
| No CI workflow invokes `promtool test rules` | VERIFIED | workflow grep across `.github/workflows/*`; `pr-quality.yml:217-241` only check config/rules |
| Jaeger exposes 3 services; `/api/traces` times out 4 attempts (15–30 s) | VERIFIED | Jaeger API via PowerShell/curl, 16:03–16:25 UTC |
| OTel internal counters: spans 406,928 accepted/sent, 0 failed/refused, queue 0/1000; metric points 135,712; logs 2,199 | VERIFIED | ephemeral shared-netns `wget 127.0.0.1:8888/metrics` in `tembus-otel-collector` namespace |
| No `tembus-alertmanager` container; Alertmanager is profile `observability` in compose and requires PagerDuty/Slack env | VERIFIED | `docker ps -a`, `docker-compose.yml:247-277`, entrypoint `:11-12`, `.env` key check |
| Cloudflared has 4 HA connections, 4,916 requests, 0 request errors; ingress maps 5 hostnames to 5 local ports | VERIFIED | `cloudflared` metrics `:20241`, config `:14-23`, logs; curl Host/Origin tests |
| Backup script exists but no scheduled task references it and backup directory does not exist | VERIFIED | `scripts/backup-db.ps1:15-30`, `Get-ScheduledTask`, `Test-Path E:\backups\tembus` |
| Prod compose defines observability (prom/alertmanager/grafana/jaeger/otel) with loopback ports and resource limits; prod runtime not executed | VERIFIED static / NOT_RUN runtime | `docker-compose.prod.yml:115-273`; `compose config` failed for missing prod env vars |
| Live alert delivery, trace count, backup restore, prod runtime, alert-routing script were not executed | NOT_RUN | see §6 reasons |

---

*End of report. No product code, configuration, container, or data was modified during this audit; the only file written is this report.*
