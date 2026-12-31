# LANCAR local remediation evidence — 2027-01-01

Scope: closeable audit blockers from `docs/audits/2026-12-31-verdict/FINAL-VERDICT.md`, performed locally without touching production. Branch `staging`, base HEAD `bb02cb95adad20a92fef2e71ecc3306522d4074a`.

## Status: PARTIAL remediation — four blockers closed locally and live-verified

Closed locally and verified:

1. **ADMIN storage health (was HIGH / P0-ADMIN-001)** — root cause was volume ownership `uid 100:101` while the service runs `101:102`. Fixed by adding `admin-uploads-init` (root `chown 101:102`, runs before `admin-service` with `service_completed_successfully`) and applying the same ownership on the running container. Verified: `/health` → HTTP 200, `storage: UP` (`Storage (local_disk)` → `Writable`), Docker health `healthy`. `/health` body included in Claims table.

2. **Observability rule-test drift (was MEDIUM / P1)** — `observability/tests/sla-rules.test.yml` and `finops-rules.test.yml` pointed at `../prometheus-rules.yaml`, which is a tracked 0-byte legacy duplicate while real rules live in `deploy/observability/prometheus-rules.yaml`. Repointed both to `../../deploy/prometheus-rules.yaml` and added a CI step that runs `promtool test rules` over every `observability/tests/*-rules.test.yml`. Verified locally: SLA SUCCESS, FinOps SUCCESS with prom/prometheus:v3.5.0 using the same mount layout the workflow now defines.

3. **Redis exposure + fail-closed config (was HIGH / P0-SEC-001)** — dev compose now requires `REDIS_PASSWORD` (no empty default), binds the published port to `127.0.0.1`, injects the password into the container so the healthcheck can authenticate, and all six `REDIS_URL` consumers use the required password. Applied to the live stack and verified: unauthenticated `PING` → `NOAUTH Authentication required.`, authenticated `PING` → `PONG`, published port `127.0.0.1:16379`.

   Port note: `6379` was **not** a Windows reservation — a native `redis-server.exe` (PID 6572) already owned it. The Docker service now publishes on `REDIS_PORT=16379` (local `.env`), keeping the loopback-only bind.

4. **Grafana SLO rules (was HIGH / P0-OBS-002)** — two defects, both fixed in repository **and** on the running instance:
   - datasource UID: rules used `prometheus` while provisioning defines `tembus-prometheus`;
   - query drift: rules queried `http_server_duration_seconds_*` / `http_status_code`, but the services emit `tembus_http_server_request_duration_seconds_*` / `http_response_status_code`.

   Applied via the Grafana provisioning API (`PUT /api/v1/provisioning/alert-rules/{uid}`) to `tembus-high-latency-p95`, `tembus-high-error-rate`, `tembus-error-budget-burn`. Verified via `/api/prometheus/grafana/api/v1/rules`: before the fix all three were `health=error`; after, `Error Budget Burn Rate High` is `health=ok` and the other two are `health=nodata` (correct: no 5xx and no latency samples in their evaluation window — `count(tembus_http_server_request_duration_seconds_count)` is 0 for the 5m window at check time). `lastError` is empty on all three.

5. **Empty duplicate rule file (was MEDIUM)** — tracked `observability/prometheus-rules.yaml` (0 bytes) removed after confirming nothing references it (`observability/prometheus.yml` mounts `/etc/prometheus/rules/prometheus-rules.yaml`, which compose populates from `deploy/observability/`; the only other references were the two test files, now repointed). `promtool check config` on the live Prometheus still reports `SUCCESS: 21 rules found`.

Not closed by this work (cannot be proven locally / owner-gated):

- **Alertmanager delivery (P0-OBS-001)**: still absent behind the `observability` compose profile and requires owner-managed receivers (`PAGERDUTY_SERVICE_KEY`/`SLACK_WEBHOOK_URL`). Not started, not claimed.
- **Live Grafana rules**: the running instance still carries the three API-created rules with the stale UID; the repository copy is fixed but the instance needs recreation/resync.
- ~~**Redis runtime**: still unauthenticated~~ — **closed**: recreated and verified live (see above).
- **CI on the audited SHA**: unchanged in this round (fails elsewhere); the new promtool step is validated locally, not on GitHub Actions.
- Authenticated E2E, multi-party flows, Android device proof, backup restore, production runtime: unchanged from the audit verdict, still NOT_RUN.

## Commands run and results

| Command | Result |
|---|---|
| `docker exec tembus-admin sh -c 'id'` | before fix: `uid=101 gid=102`; volume dirs `100 101` |
| `docker exec -u 0 tembus-admin chown -R 101:102 /app/public/uploads` | dirs now `101 102` |
| `Invoke-WebRequest http://127.0.0.1:3087/health` | 200; `storage: UP`, `Storage (local_disk)` `Writable` |
| `docker inspect tembus-admin --format '{{.State.Health.Status}}'` | `healthy` |
| `docker compose config --quiet` with password | exit 0 |
| `docker compose config --quiet` without password | interpolation error for `REDIS_PASSWORD` (fail closed) |
| `docker compose up -d` (redis + 6 dependents + redis-commander) | all started; `tembus-redis` healthy |
| `docker exec tembus-redis redis-cli PING` | `NOAUTH Authentication required.` |
| `docker exec tembus-redis sh -c 'redis-cli -a "$REDIS_PASSWORD" PING'` | `PONG` |
| `docker port tembus-redis` | `6379/tcp -> 127.0.0.1:16379` |
| `Invoke-WebRequest http://127.0.0.1:3087/health` after recreate | 200, `storage: UP` |
| `Invoke-WebRequest` public tunnel (api/app/admin/merchant) | 200 / 200 / 200 / 200 |
| `promtool test rules` (sla, finops) via prom/prometheus:v3.5.0 | `SUCCESS` ×2 (both tests; loop over all files passed) |
| `git diff --check` | clean |

## Files changed

- `docker-compose.yml` — Redis fail-closed/auth/loopback, `admin-uploads-init` + `depends_on`, six `REDIS_URL` consumers.
- `observability/tests/sla-rules.test.yml`, `observability/tests/finops-rules.test.yml` — deployed-rules path.
- `.github/workflows/pr-quality.yml` — promtool rule-test gate.
- `docs/grafana/slo-alert-rules.yml` — datasource UID alignment.

Audit-only notes and prior reports are untouched apart from the verdict update.

## Claims table

| Claim | Label | Source |
|---|---|---|
| Admin `/health` returns 200 with storage UP after ownership fix | VERIFIED | direct HTTP probe in this round, body quoted above, Docker health `healthy` |
| Volume ownership mismatch was the root cause (`100:101` vs `101:102`) | VERIFIED | `docker exec … id` and `ls -ln` before/after |
| Compose fails closed when `REDIS_PASSWORD` is unset | VERIFIED | `docker compose config` output listing `REDIS_URL` interpolation errors |
| Redis is now bound loopback and requires a password in compose | VERIFIED (config) | `docker-compose.yml:128-136`, `REDIS_URL` lines |
| Running Redis container is authenticated and loopback-bound | VERIFIED | `NOAUTH` on unauthenticated probe, `PONG` with password, `127.0.0.1:16379` published port |
| SLA and FinOps promtool rule tests pass against deployed rules | VERIFIED | promtool `SUCCESS` output in this round |
| CI now runs promtool rule tests | VERIFIED (workflow read) / NOT_RUN (GitHub) | `pr-quality.yml:238-249`; no Actions run executed |
| Grafana rules use the provisioned datasource UID and real metric names | VERIFIED | `docs/grafana/slo-alert-rules.yml`; live rules updated via API |
| Live Grafana rules evaluate without error | VERIFIED | `health=ok` / `nodata`, `lastError` empty (was `health=error` ×3) |
| Empty `observability/prometheus-rules.yaml` duplicate removed | VERIFIED | `git rm`; `promtool check config` → SUCCESS 21 rules |
| Alertmanager delivers alerts | FALSE / NOT_RUN | still absent behind compose profile |

**party_matrix:** N/A — configuration/health remediation, no multi-actor state transition.
**claims_table:** PRESENT

## Next local actions

1. Owner-gated: configure Alertmanager receivers and start it; then prove one test alert is delivered.
2. Decide whether to push these changes; CI on the audited SHA is red for unrelated jobs, so a push adds another red run until those are fixed.

## Validation summary (all run in this round)

| Gate | Result |
|---|---|
| `promtool check config` (live Prometheus) | SUCCESS, 21 rules |
| `promtool check rules deploy/observability/prometheus-rules.yaml` | SUCCESS, 22 rules |
| `promtool test rules` SLA + FinOps | SUCCESS ×2 |
| `docker compose config --quiet` with password | exit 0 |
| `docker compose config --quiet` without password | fail-closed interpolation error |
| `git diff --check` | clean |
| workflow YAML parse | ok |
| `python scripts/tasks/validate_task_evidence.py` | `TASK EVIDENCE GATE PASSED` |
| Local stack after recreate | 31 containers up; `tembus-redis`, `tembus-admin`, `tembus-auth`, `tembus-order`, `tembus-payment`, `tembus-routing` healthy |
| Public tunnel after recreate | api/app/admin/merchant all 200 |

*No product code, database, or production configuration was changed. The admin ownership fix was applied to the local dev container only.*
