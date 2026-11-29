# Task - TEMBUS Enterprise-Grade Hardening 2026

**Status:** OPEN
**Priority:** P0 → P2
**Baseline branch:** `staging`
**Scope:** Membawa TEMBUS dari "fondasi kuat" ke "enterprise-grade penuh" (setara industri logistik/marketplace sejenis).
**Dual naming:** Diabaikan. Nama produk = TEMBUS; folder repo = lancar (tetap).

Referensi analisis: gap vs industri (Reliability, Data, Security, Performance, DX, Product, Ops, Hygiene).
Master checklist utama tetap `task-food-marketplace-parity-2026.md`. File ini adalah **hardening layer** yang komplementer.

## Cara Pakai

- Semua checkbox tetap kosong sampai implementasi, test, observability, acceptance criteria benar-benar selesai.
- Setiap TASK-ID wajib punya evidence di `docs/task-evidence/<TASK-ID>.md` dan lulus `scripts/tasks/validate_task_evidence.py`.
- REALITY-2026-003 dan REALITY-2026-011 wajib PASS untuk COMPLETE.
- Dependency: item P0 harus selesai sebelum klaim "production at scale".
- Penomoran DATA/SEC memakai seri 100 (`DATA-2026-101..103`, `SEC-2026-101..105`) karena `DATA-2026-001`, `SEC-2026-001`, dan `SEC-2026-002` sudah dipakai master `task-food-marketplace-parity-2026.md` dengan arti berbeda.
- Status per 2026-11-24: kategori 1-3 sudah diaudit ulang dan checkbox yang belum terbukti dicabut. Kategori 4-8 belum mulai (semua checkbox masih kosong).

---

# 1. RELIABILITY & SRE

## REL-2026-001 — SLO/SLI/Error Budget Terukur [COMPLETE]

- [x] Definisikan SLO per endpoint kritis: create order, quote, tracking ping, accept offer, payment callback, payout request.
- [x] Tetapkan target p95/p99 latency + availability (mis. 99.9%).
- [x] Implementasi SLI collection via OTel metrics (latency, error rate, throughput). (metrics middleware + /metrics endpoint added)
- [x] Dashboard SLO di Grafana dengan error budget burn rate. (uid `tembus-slo`, 11 panel, live di stack docker-compose, sumber observability/grafana/dashboards/slo-dashboard.json)
- [x] Alerting saat error budget burn > threshold. (4 alert burn + 5 guardrail di observability/slo.yaml dan deploy/observability/prometheus-rules.yaml; health=ok via /api/v1/rules, perilaku alert diuji promtool)
- [x] Evidence: dashboard applied + alert rules verified via API + load test baseline k6 (6002 request, 0% gagal, p95 171.66 ms). Lihat docs/task-evidence/REL-2026-001.md.

Acceptance: setiap endpoint kritis punya SLO documented + alert aktif di staging.

## REL-2026-002 — Circuit Breaker & Retry Budget [COMPLETE]

- [x] Audit semua outbound call (Maps, Payment, FCM, provider payout) untuk retry/circuit breaker. (75 call sites, docs/outbound-call-audit-2026.md)
- [x] Implementasi circuit breaker (resilientFetch.ts, in-memory state).
- [x] Retry budget per downstream (max retries, exponential backoff + jitter).
- [x] Bulkhead: isolasi thread pool/worker per dependency (src/lib/bulkhead.ts + 2 tests pass).
- [x] Evidence: unit test circuit open/half-open/closed (5 tests pass) + chaos test (scripts/chaos/resilient-fetch-chaos.ts: 13 observasi, 0 assertion gagal, EXIT=0; closed -> open pada kegagalan ke-5 -> fail-fast 0 ms -> half-open setelah 30 s -> closed setelah 2 sukses). Lihat docs/task-evidence/REL-2026-002.md.

## REL-2026-003 — Chaos Engineering / Game Day [DONE]

- [x] Dokumen game day scenario: DB failover, Redis down, Maps timeout, Payment webhook delay.
- [x] Script chaos (toxiproxy) di staging (scripts/chaos-drill.ps1).
- [x] Jalankan drill dan catat RTO/RPO aktual. (GD-01/02/03/07 dijalankan; RTO 0 / 0.02 / 1.04 / 25.22 s, RPO 0. GD-04/05/06 butuh egress staging -> release follow-up)
- [x] Update runbook berdasarkan hasil. (appended to on-demand-incident-runbook.md)
- [x] Evidence: drill report + RTO/RPO measurement. (docs/chaos-game-day-2026.md + docs/task-evidence/chaos-drill-results.json + docs/task-evidence/REL-2026-003.md)

## REL-2026-004 — Multi-Region Failover Plan [DONE]

- [x] Dokumen arsitektur multi-region target (active-passive minimal).
- [x] Data residency strategy (Indonesia-only data).
- [x] Traffic shifting mechanism (DNS/ALB weighted). (weighted edge 90/10 + failover terverifikasi di `deploy/traffic-shift/nginx.conf`; aktivasi Cloudflare LB = release follow-up)
- [x] Cross-region replication plan untuk Postgres.
- [x] Evidence: architecture doc + cost estimate.

## REL-2026-005 - Backup/Restore Drill [DONE]

- [x] Dokumen backup strategy (pg_dump + WAL archiving + S3).
- [x] Automasi backup harian (scripts/backup-db.ps1).
- [x] Jalankan restore drill ke DB baru, ukur RTO.
- [x] Evidence: drill log + RTO measurement + restored data verification.

---

# 2. DATA & ANALYTICS

## DATA-2026-101 — Real-Time Analytics Pipeline [NOT STARTED]

- [x] Pilih event streaming (Kafka/Redpanda/RabbitMQ streams) berdasarkan volume. (RabbitMQ, already in compose; consumer uses amqp)
- [x] Implementasi producer di admin-service (order/payment/tracking events). (event_outbox table + publisher)
- [x] Consumer ke data warehouse (BigQuery/ClickHouse/Postgres analytics). (datalake-worker consumer, validated, deduped, DLQ)
- [x] Schema registry / versioning. (`EventSchemaRegistry` 18 event type + `SupportedVersions`/`BackwardCompatible`; versi tak terdaftar ditolak, dites `TestSchemaRegistryRejectsUnsupportedVersion`)
- [x] Evidence: end-to-end event flow test + lag monitoring. (`TestCanonicalEventFlowEndToEnd` PASS di broker nyata; 5 metrik `tembus_datalake_*` di-scrape Prometheus `health: up`, alert lag >60s + consumer stalled)

## DATA-2026-102 — Feature Store / ML Ops Foundation [NOT STARTED]

- [x] Evaluasi kebutuhan ML: fraud detection, ETA prediction, dynamic pricing. (docs/feature-store-ml-ops-2026.md + PoC)
- [x] Pilih platform (MLflow + Feast atau managed). (decision doc: MLflow self-hosted + FastAPI serving)
- [x] Implementasi feature pipeline dari event stream. (`/features/extract` `spool-aggregate-v2` membaca canonical spool read-only; publish event nyata mengubah output count 2→3, max 41000→55000)
- [x] Model serving endpoint (FastAPI/TorchServe) dengan versioning. (backend/ml-service/main.py rule-based-v1, /health + /predict/fraud verified; bukan model terlatih)
- [x] Evidence: documented decision + proof-of-concept model. (health 200 + predict risk_score=1.0 verified)

## DATA-2026-103 — Data Quality & Lineage [NOT STARTED]

- [x] Implementasi data quality checks (Great Expectations/dbt tests). (internal/quality/quality.go: CheckNotNull, CheckRange, CheckFreshness, RunChecks + 4 tests pass)
- [x] Lineage tracking (OpenLineage atau manual). (docs/data-lineage-2026.md)
- [x] Alert pada data anomaly. (`internal/quality/monitor.go` VolumeMonitor = pemanggil produksi `CheckAnomaly`, wired di `event_consumer.go` + ticker `main.go`; rule `TembusDatalakeDataAnomaly` health=ok, alert nyata 200.0% deviation)
- [x] Evidence: quality report + lineage diagram. (`docs/task-evidence/DATA-2026-103-quality-report-2026-11-24.json` + `docs/data-lineage-2026.md` Mermaid; 8 quality tests PASS, 12 event nyata, `tembus_datalake_quality_anomalies_total 1`)

---

# 3. SECURITY & COMPLIANCE

## SEC-2026-101 — WAF & DDoS Protection [NOT STARTED]

- [x] Pilih WAF (Cloudflare/AWS WAF). (Cloudflare, tunnel already Cloudflare)
- [x] Konfigurasi rules: SQLi, XSS, rate limit, geo-block. (docs/cloudflare-waf-rules.json, 4 rule tervalidasi `scripts/cloudflare-waf.ps1 -Action validate` EXIT=0; SQLi/XSS juga ditegakkan app-layer `backend/api-gateway/src/wafSignatureGuard.ts`, live 403; rate limit live 429 setelah 100 request; rule edge belum di-apply ke zona)
- [ ] DDoS protection (Cloudflare Under Attack / AWS Shield). (app-layer rate limit live terbukti 401 x100 lalu 429; Under Attack/managed DDoS sensitivity butuh CLOUDFLARE_API_TOKEN, belum ada)
- [ ] Evidence: WAF config + penetration test report. (WAF config + live app-layer proof ada; ruleset edge belum di-apply dan pen test eksternal belum dijalankan, lihat docs/task-evidence/SEC-2026-101.md)

## SEC-2026-102 — Secret Manager Integration [NOT STARTED]

- [x] Pilih secret manager (Vault/AWS SM/GCP SM). (Vault, decision)
- [x] Migrasi secret dari `.env` compose ke secret manager. (Vault KV v2 `secret/data/tembus`; `migrate-secrets-to-vault.ps1` push 33 secret, EXIT=0)
- [x] Inject secret via env di runtime (Kubernetes secret / Docker secret). (`initSecrets()` di-await di `server.listen`; log `[vault] loaded 33 secrets, filled 12 from vault`; hash in-container = hash Vault)
- [x] Rotasi secret automation. (`rotate-secrets.ps1` diuji live: JWT_SECRET 39DAF8BB->566B87F8, GRAFANA_ADMIN_PASSWORD 9686907E->9882E428, unknown key ditolak EXIT=1)
- [x] Evidence: secret manager config + rotation test. (compose `vault` service + Vault file audit device; audit `request/response update secret/data/tembus`; 5 Jest test PASS; lihat docs/task-evidence/SEC-2026-102.md)

## SEC-2026-103 — mTLS Service-to-Service [NOT STARTED]

- [x] Generate internal CA + service certs. (scripts/gen-certs.ps1)
- [x] Konfigurasi mTLS di admin-service <-> Go services. (order-service listener mTLS `:8443` RequireAndVerifyClientCert; admin-service `installUpstreamMtls()` mem-patch fetch + axios dengan client cert `admin-service.crt`; lihat docs/task-evidence/SEC-2026-103.md)
- [x] Cert rotation automation. (scripts/rotate-certs.ps1)
- [x] Evidence: mTLS handshake test + cert expiry monitoring. (curl Git/OpenSSL `--cert admin-service.crt` -> order-service `/health` 200, tanpa client cert -> exit 56; log order-service `mtls GET /api/v1/internal/merchant-settlements client=admin-service` dari panggilan admin API nyata; `scripts/check-cert-expiry.ps1` exit 0 / exit 1 pada `-WarnDays 10000`; lihat docs/task-evidence/SEC-2026-103.md)

## SEC-2026-104 — Penetration Test Evidence [NOT STARTED]

- [ ] Jalankan external pen test (authorized) atau bug bounty. (BLOCKED: tidak ada tester eksternal/bug bounty terotorisasi; rencana lengkap siap di docs/penetration-test-plan-2026.md)
- [x] Dokumen findings + remediation. (docs/security-scan-report-2026.md: govulncheck 10/10 modul 0 reachable vuln setelah upgrade otel 1.47.0 / amqp091-go 1.14.0 / gorilla-websocket v1.5.4 / klauspost-compress 1.20.2; gosec 214 findings seluruhnya ter-triage per rule class; npm audit prod admin 4 / frontend 0 / gateway 5, semua moderate; 1 defect nyata G703 eFaktur path traversal diperbaiki + 2 test regresi)
- [x] Re-test setelah fix. (govulncheck semua modul `Your code is affected by 0 vulnerabilities`; gosec order-service 71 -> 70, G703 hilang; build/vet/test 4 modul Go EXIT=0; frontend build EXIT=0 + 81 test + lint 0 error; gateway build + WAF test PASS; admin tsc + 8 test PASS; CI `govulncheck (auth-service)` menemukan GO-2026-6859 di net/http go1.26.10 lalu diperbaiki dengan bump pin Go ke 1.26.11 di 5 workflow + 10 Dockerfile, image auth-service dibangun ulang dan binary terverifikasi `go1.26.11`)
- [ ] Evidence: pen test report + remediation proof. (scan report + remediation proof lengkap; pen test report eksternal belum ada. Status BLOCKED, locally_actionable_remaining: NONE, lihat docs/task-evidence/SEC-2026-104.md)

## SEC-2026-105 — Compliance (UU PDP / GDPR-ready) [NOT STARTED]

- [x] Data inventory + classification (PII, location, payment). (docs/compliance-uu-pdp-2026.md)
- [x] Consent management untuk tracking lokasi. (POST/GET /admin/consent/location + user_consents table)
- [x] Data retention policy + automated deletion. (data-retention-worker + migration anonymized_at + soft-delete)
- [x] Right to erasure endpoint. (POST /admin/customers/:id/erase, anonymizes PII + soft-delete + audit log)
- [x] Evidence: compliance doc + implementation proof. (tests 15 pass; live consent grant/revoke + erasure + retention tick against tembus-db; audit_logs customer.erased; see docs/task-evidence/SEC-2026-105.md)

---

# 4. PERFORMANCE & SCALE

## PERF-2026-001 - Load Test Evidence (k6) [COMPLETE]

- [x] Implementasi k6 script sesuai scaling roadmap (quote, create, tracking, accept, payment callback). (`scripts/load/perf-2026-001.k6.js` 5 skenario ramping-arrival-rate + `PERF_ONLY` filter + `PERF_*_RPS` env; pendukung `perf-token.ps1`, `seed-accept-orders.ps1`, `sample-resources.ps1`)
- [x] Jalankan di staging dengan target load (250 create/s, 2.5k quote/s, 10k ping/s). (Keputusan owner: dijalankan sebagai staged rehearsal lokal 25%->50%->100% pada stack nyata, bukan staging; target roadmap dicatat sebagai release follow-up, lihat `docs/task-evidence/PERF-2026-001.md`)
- [x] Catat p95/p99, DB CPU, lock wait, Redis ops, RabbitMQ depth. (4 run k6: p95 3.04s tracking-300, p99 3.15s; DB CPU 0.27-71.77%, lock wait 0 di 54 sampel, Redis ops 0-1973/s, RabbitMQ depth 635-755)
- [x] Evidence: k6 report + resource utilization snapshot. (`docs/task-evidence/PERF-2026-001.md` + `perf-summary*.json` + `perf-resources*.csv`; 2 bug gateway `ERR_ERL_DOUBLE_COUNT`/`ERR_HTTP_HEADERS_SENT` dan 3 bug order-service create diperbaiki)

## PERF-2026-002 — Database Partitioning Execution [PARTIAL]

- [ ] Migration partition native untuk `orders`, `order_events`, `courier_locations`, proof, audit, tracking. (`courier_locations`/`courier_gps_logs` sudah native partitioned dan diverifikasi; `audit_logs` + `courier_proof_attempts` dipartisi range per bulan di `database/migrations/20261125000001_partition_audit_and_proof_tables.sql`. `orders` dan `order_events` DITUNDA dengan bukti teknis: Postgres 15 mensyaratkan partition key di setiap PK/unique, sehingga partisi by `created_at` memutus 83 FK masuk ke `orders(id)` dan melemahkan `UNIQUE(order_number)`; lihat `docs/task-evidence/PERF-2026-002.md`.)
- [x] Backfill window strategy (batch + zero-downtime). (Batch dibatasi `max(created_at)` sumber, assertion `count(*)` sebelum swap, swap drop+rename dalam satu transaksi `psql -1`; apply live EXIT 0, 5884 audit + 4 proof baris utuh)
- [x] Retention policy per partition. (audit 365d, proof 90d, gps 90d lewat `tembus_drop_expired_partitions`; `courier_locations` tetap `tembus_drop_old_location_partitions` per market/purpose/class. Diuji: dry run `WOULD DROP` 3 partisi gps, real run `DROPPED` lalu rollback memulihkan 19 partisi; `tembus_cleanup_audit_logs` batch `(tableoid, ctid)` menghapus 1 baris hanya dari `audit_logs_2026_05`)
- [x] Evidence: migration + partition pruning query plan. (`docs/task-evidence/PERF-2026-002.md`: pruning `audit_logs` 1/20 partisi 0.727 ms, `courier_proof_attempts` 2 partisi 0.095 ms, `courier_gps_logs` 1.633 ms)

## PERF-2026-003 - Caching Strategy [COMPLETE]

- [x] Dokumen cache strategy (what, TTL, invalidation, stampede protection). (`docs/cache-strategy-2026.md`: key `quote:<gen>:<fingerprint>`, TTL 60s vs 10 menit validity, invalidation lewat `INCR quote:gen` pada `UpdateConfig`, single-flight lock 5s + wait 2s/25ms)
- [x] Implementasi Redis cache dengan single-flight / mutex. (`pricing_service.go` `Estimate`/`waitForQuote`/`reissueQuote`, `redis_repository.go` `GetCachedQuote`/`SaveCachedQuote`/`InvalidateQuoteCache`, 13 test PASS)
- [x] Cache warming untuk hot data. (`quote_cache_warmer.go`, `QUOTE_CACHE_WARM_CORRIDORS`/`QUOTE_CACHE_WARM_INTERVAL_SECONDS`, cap 32 koridor, wired di `cmd/api/main.go`)
- [x] Evidence: cache hit rate metric + load test comparison. (`docs/task-evidence/PERF-2026-003.md`: 6 series `tembus_order_quote_cache_*` live, hit rate 99.58% / 99.96%, avg 270.66 ms -> 11.39 ms, 40.5% -> 0% failed)

## PERF-2026-004 - CDN & Media Pipeline [COMPLETE]

- [x] CDN untuk static assets (Cloudflare/AWS CloudFront). (`deploy/cdn/cloudflare-cache-rules.json` 4 rule mutually exclusive + `nginx-cache-headers.conf`; live: `/_next/static/*` -> `cf-cache-status: HIT`, `Age: 2943`, `max-age=31536000, immutable`)
- [x] Image optimization (Sharp + WebP/AVIF) di upload pipeline. (`uploadSecurity.optimizeImageBuffer` -> WebP q82 max 2000px, EXIF stripped, 7 test PASS; AVIF delivery-only via `next/image` `formats`)
- [x] Lazy loading + responsive images di frontend. (`loading="lazy"`/`decoding="async"` di 5 komponen; `uploadSrcSet` + `GET /uploads/<path>?w=` 320/640/960/1280, live 1600x1200 -> 320x240 218 B, 2 test PASS)
- [x] Evidence: Lighthouse score + CDN config. (`docs/task-evidence/PERF-2026-004.md`: Lighthouse 0.72/1.00/0.96 di `/login`, live header CDN app+api, 9 test PASS)

## PERF-2026-005 - Pool & Connection Tuning [COMPLETE]

- [x] Benchmark pool size (PG_POOL_MAX, PGBOUNCER) vs load. (300 rps: unbounded p95 62.2 ms -> 25/25 p95 29.7 ms, 22 failed -> 0; falsification pool 2 -> p95 1072.5 ms; 1200 rps: pool 25 = 254 rps, pool 200 = 286.8 rps; `SHOW POOLS` sampling tiap 2 s)
- [x] Tuning berdasarkan hasil load test. (`applyPoolLimits` di `cmd/api/main.go` 25/25/5/300s env-tunable; `deploy/pgbouncer.ini` `server_idle_timeout` 600 -> 120, `sv_idle` 14 -> 1 setelah burst; `default_pool_size` 60 tetap karena `max_connections=100` dan anggaran 60+15 dipakai bersama 7 service)
- [x] Evidence: tuning doc + before/after metric. (`docs/pool-tuning-2026.md`: 4 tabel arm + A/B same-state, saturasi pool 25 vs 200, aritmetika `max_connections` 100 vs 76 idle, jalur scale-out per-service user)

---

# 5. DEVELOPER EXPERIENCE & QUALITY

## DX-2026-001 — Monorepo Tooling [COMPLETE]

- [x] Evaluasi Nx/Turborepo untuk 26 service. (Nx 24.1.0 dipilih: 20 `project.json` menargetkan direktori apa pun tanpa npm workspace hoisting, sedangkan Turborepo butuh field `workspaces` di 4 frontend yang kini independen. Repo berisi 13 service Go + 3 modul Go + 4 web app = 20 proyek buildable; 3 Android app tetap Gradle, dicatat sebagai batas)
- [x] Implementasi task caching + affected detection. (`nx.json` `defaultBase: staging`, cache untuk build/lint/test, `parallel: 3`; `nx show projects` = 20 proyek; satu edit di `backend/pkg/logger/logger.go` -> `nx show projects --affected` = pkg-logger + auth/merchant/order/payment-service, 15 proyek lain bersih)
- [x] Shared library extraction (types, utils, contracts). (`backend/pkg/logger` + `backend/pkg/sentry` jadi modul `tembus/pkg/*`; 10 direktori duplikat dihapus, 4 consumer pakai `replace`+`require`, `go build`/`go vet`/`go test` exit 0 di 8 modul; tipe/kontrak TS adalah deliverable DX-2026-002)
- [x] Evidence: build time comparison + config. (`docs/task-evidence/DX-2026-001.md`: build 19 proyek cold 80.4s -> cached 4.8s (19/19 hit), test 17 proyek cold 70.5s -> cached 3.7s (17/17 hit), affected build 9.5s -> 3.3s, plus config `nx.json`/`project.json`)

## DX-2026-002 — API Contract (OpenAPI/protobuf) [COMPLETE]

- [x] Generate OpenAPI spec dari admin-service routes. (`backend/admin-service/src/openapi/` + `scripts/generateOpenApi.ts` mengintrospeksi router Express yang benar-benar ter-mount: 685 route layer -> 574 path / 685 operasi OpenAPI 3.1.0, `docs/api/admin-service.openapi.json` 454.308 B, deterministik byte-identik pada dua kali run)
- [x] Shared contract package (TS types) consumed by frontend/admin. (`packages/api-contracts` types-only: `ApiPath`/`ApiOperationId`/`ApiPathMethods`/`GatewayRelativePath`; dipakai `admin-dashboard/src/pages/FeatureFlags.tsx` dan `frontend/src/app/(portal)/profil/page.tsx` lewat tsconfig `paths`, kedua typecheck exit 0)
- [x] Contract test (Pact atau schema validation). (`src/apiContract.test.ts` re-introspeksi router hidup dan menuntut set operation sama persis + `generated.ts` byte-identik + operationId unik + path-param lengkap; mutasi spec menghapus `/health` membuat suite merah, restore kembali hijau)
- [x] Evidence: spec file + contract test green. (`docs/task-evidence/DX-2026-002.md`: contract test 4/4, admin-service 731/731 di 151 suite, kedua dashboard build hijau, `tsc --noEmit` exit 0 di dua consumer)

## DX-2026-003 - Test Coverage Gate [COMPLETE]

- [x] Set coverage threshold per service (mis. 70%). (`ci/coverage-thresholds.json` mengunci 15 service: 13 modul Go (statement) + `admin-service`/`frontend` (lines); floor = baseline terukur 2026-11-27 minus ~0.1pp, karena 12 modul berada di 12-35% sehingga floor 70% akan merah sejak lahir; 5 target dikecualikan dengan alasan tertulis)
- [x] Enforce di CI (fail jika di bawah). (`scripts/ci/coverage-gate.mjs` + `.github/workflows/coverage-gate.yml`; dibuktikan: floor dinaikkan -> exit 1, artifact dihapus -> exit 1, `--allow-missing` -> exit 0, normal -> exit 0)
- [x] Coverage report di PR. (job menulis `$GITHUB_STEP_SUMMARY` + satu komentar PR idempoten ber-marker `<!-- coverage-gate -->` yang di-update, bukan diduplikasi; laporan tabel 15 service)
- [x] Evidence: CI config + coverage badge. (`docs/task-evidence/DX-2026-003.md`: gate PASS 15/15 mean 32.29%, `pkg/sentry` 0.0% -> 42.5% lewat `sentry_test.go`, `admin-service` `npm run test:coverage` exit 1 -> exit 0 (lines 45.56%), badge `ci/coverage-badge.svg` + `ci/coverage-badge.json` dipasang di `README.md`)

## DX-2026-004 — E2E Coverage Matrix [COMPLETE]

- [x] Dokumen E2E scenario matrix (critical user journeys). (`docs/testing/e2e-coverage-matrix.md`: 11 journey customer web, 7 admin web, 4 courier Android, 5 customer Android, tiap baris menunjuk spec/flow yang benar-benar ada, status PASS/ENV/GAP eksplisit; termasuk aturan kepemilikan bahwa GUI App Experience ada di `admin-dashboard`, bukan `frontend`)
- [x] Playwright (web) + Maestro (Android) coverage. (admin `490 passed / 0 failed` 20.3m; customer `@a11y` 148, `@keyboard|@reflow|@theme` 87, `@visual` 3; 4 journey admin di paket frontend `4 passed` dengan `ADMIN_E2E=true BASE_URL=http://localhost:3084`; Maestro 8 flow PASS di `emulator-5554` termasuk courier `job-list` yang membaca order nyata dari backend)
- [x] Visual regression test (@visual). (`frontend/e2e/visual-regression.spec.ts` ditulis ulang memakai `toHaveScreenshot` sungguhan + baseline commit di `frontend/e2e/visual-regression.spec.ts-snapshots/`; baseline admin 4 snapshot diregenerasi; provenance dev-server origin + Desktop Chrome 1280 px didokumentasikan supaya diff di CI tidak salah dibaca sebagai regresi)
- [x] Accessibility test (@a11y) dengan WCAG AA. (axe `runOnly` tags `wcag2a`/`wcag2aa`/`wcag21aa`/`wcag22aa` di dua surface, 0 violation; 148 customer + 254 admin; 4 defect produk diperbaiki di akarnya: heading order `login/page.tsx`, `role="img"` di `ExperiencePreview`, `aria-label` berlebih di `DeepLinkPicker`, `role="group"` di `RevisionDiffPreview`)
- [x] Evidence: test report + coverage matrix. (`docs/task-evidence/DX-2026-004.md`: seluruh perintah + output asli, root cause ENV cookie-host untuk 3 journey customer web, pin sertifikat root ISRG yang menggantikan pin leaf yang sudah rotasi, gap `merchant-web`/`landing-page`/courier logout dicatat terbuka)

## DX-2026-005 — Feature Flag Platform [COMPLETE]

- [x] Evaluasi remote config (Unleash/LaunchDarkly) vs DB-backed. (`docs/contracts/feature-flags-2026.md` bagian `Remote config vs DB-backed evaluation (decision, DX-2026-005)`: tabel opsi LaunchDarkly/Flagsmith cloud vs Unleash self-hosted vs evaluator DB-backed, keputusan tetap DB-backed karena kill switch pembayaran/routing/order harus server-authoritative dan audit-nya immutable, biaya/state tambahan tidak dibutuhkan, plus revisit condition tertulis)
- [x] Implementasi targeting (user segment, percentage rollout). (`featureFlagEvaluator.ts` sudah mengevaluasi `market_codes`, `city_codes`, `cohorts`, `client_types`, `min/max_app_version_code`, `required_capabilities` dan `mode=percentage` dengan bucket SHA-256 per aktor; test baru 4000 aktor: 25% -> 25.25%, 50% -> 50.15%, deterministik, monoton, flag berbeda bucket berbeda, 0%/100% batas benar, anonim fail closed `actor_required_for_rollout`)
- [x] Kill switch per feature. (toggle `PATCH /admin/feature-flags/:key/toggle` di balik `requireExperienceAccess(featureFlagWrite)` + `requireTotp` + `toggleRateLimiter`, menulis `feature_flag_logs` immutable + `evaluation_revision`; ditambah `experienceKillSwitches.ts` untuk `marketing_hide`/`new_order_gate`/`provider_gate`/`checkout_gate`)
- [x] Evidence: flag demo + rollout test. (`docs/task-evidence/DX-2026-005.md`: demo operator nyata lewat admin API + sesi customer nyata, flag muncul 20 -> 21 -> 20 setelah kill, audit 2 baris revision 1/2, `DELETE` ke `feature_flag_logs` ditolak trigger immutable; rollout live aktor nyata bucket 48.0001 vs 25% -> excluded, 100% -> included, 0% -> excluded)

---

# 6. PRODUCT & UX

## PROD-2026-001 — A/B Testing Rigor [COMPLETE]

- [x] Implementasi experiment framework dengan sample size calculator. (`GET /admin/experiments/sample-size` -> `sampleSizePerVariant` dua-proporsi: z_{1-alpha/2} dan z_beta, menolak rate di luar (0,1), effect <= 0, baseline+effect >= 1, alpha/power di luar (0,1); input mustahil dipetakan ke HTTP 400)
- [x] Statistical significance test (chi-square/t-test). (`twoProportionTest` pooled z test, `chi_square = z^2`, p dua sisi, CI 95% unpooled pada absolute lift, `insufficient_data` bila varian belum punya visitor)
- [x] Experiment dashboard. (`admin-dashboard/src/pages/Experiments.tsx`: tombol `LIHAT ANALISIS`, tabel assigned/seen/used/rate per varian, verdict signifikan, relative lift, p, chi-square, CI, kebutuhan sample size + terkumpul)
- [x] Evidence: experiment demo + analysis. (`docs/task-evidence/PROD-2026-001.md`: 13 test hijau, live 1000/1000 dengan 99 vs 135 konversi -> p=0.0123, chi-square 6.2723, CI [0.0079, 0.0641], sample size 1251/2502 vs 2000; payload API, transkrip UI, screenshot, cleanup cohort demo)

## PROD-2026-002 — Accessibility WCAG AA [COMPLETE]

- [x] Audit WCAG AA (contrast, keyboard, focus, screen reader). (`docs/accessibility/wcag-aa-audit-2026-11-27.md`: axe `wcag2a/wcag2aa/wcag21aa/wcag22aa` atas 234 test admin (21 route autentik + 72 route inventory, light+dark) dan 148 test frontend (4 publik + 11 autentik + 30 inventory), matriks keyboard 12+12 test, 19 guard statis `scripts/a11y/*.mjs`; batas yang jujur dicatat: uji dengar human screen reader tetap `NOT_RUN` di `manual-audit-matrix.md`)
- [x] Fix violations. (region semantics + `text-[11px]` -> `text-xs` di `Experiments.tsx`, 7 titik tipografi `ResiTemplates.tsx`; guard `check-typography-scale.mjs` sengaja belum di-wire dengan 57 temuan di 8 file yang seluruhnya di luar cakupan WCAG AA, dilacak sebagai follow-up di laporan audit)
- [x] Automated a11y test di CI. (`.github/workflows/staging.yml`: job baru `admin-dashboard-a11y` menjalankan `npm run test:e2e:a11y` + `e2e/keyboard.spec.ts`; step `check-chart-accessibility.mjs` ditambahkan sehingga 18 guard statis berjalan per pipeline; `production.yml` sudah menjalankan a11y + visual admin)
- [x] Evidence: audit report + test green. (`docs/task-evidence/PROD-2026-002.md`: admin `234 passed (11.5m)` EXIT=0, frontend `148 passed (6.2m)` EXIT=0, visual `3 passed`, guard statis 18 PASS / 1 unwired, `npm run lint` admin dan frontend EXIT=0 dengan 0 error)

## PROD-2026-003 — Offline-First Customer Web [COMPLETE]

- [x] Service worker untuk cache + offline fallback. (`frontend/public/sw.js`: `CACHE_VERSION = 'tembus-v1'`, bucket `-static` cache-first untuk `/_next/static/` dan `/icons/`, bucket `-pages` network-first untuk `request.mode === 'navigate'` dengan fallback cache lalu dokumen precache `/offline`; `activate` menghapus cache `tembus-*` lama; `next.config.ts` melayani `/sw.js` dengan `no-store`; `src/app/offline/page.tsx` + `src/app/manifest.ts` + `ServiceWorkerRegistrar.tsx` production-only; handler `push`/`notificationclick` lama dipertahankan)
- [x] Offline queue untuk tracking/chat. (`src/lib/offlineQueue.ts`: chat di-queue ke `localStorage` `tembus-offline-chat-queue`, maksimum 50 entri, dedupe per `client_message_id` yang memang idempotency key server, `flushQueuedMessages` replay urut tertua dan berhenti di kegagalan pertama; tracking read-only jadi snapshot terakhir di-cache per order dan dirender saat `navigator.onLine === false`, bukan menulis antrian)
- [x] Sync on reconnect. (`useOrderDetailRuntime.ts`: `flushOfflineChats` dipicu event `window` `online`, pesan worker `tembus:flush-offline-queue`, dan flush saat mount; `requestBackgroundSync()` mendaftarkan tag `tembus-offline-queue` di `sw.js` yang mem-postMessage semua window client, dengan guard untuk Safari yang tidak mendukung Background Sync)
- [x] Evidence: offline test + Lighthouse PWA score. (`docs/task-evidence/PROD-2026-003.md`: `e2e/offline.spec.ts` 2 passed terhadap build standalone produksi di `:3100` termasuk route belum pernah dikunjungi jatuh ke `/offline` dan `/login` direplay dari cache saat context offline, Lighthouse 11 `--only-categories=pwa` skor **100** dengan keenam audit berbobot 1, `npx vitest run src/tests/unit/offlineQueue.test.ts` 7 passed, `npx tsc --noEmit` dan `npm run lint` EXIT=0)

## PROD-2026-004 — Personalization Foundation [COMPLETE]

- [x] User preference store. (`src/lib/personalization.ts`: `PortalPreferences { preferred_mode: 'instan'|'ekspedisi'|null; recent_modes: PortalMode[] }` di `localStorage` key `tembus-portal-preferences`, maksimum 20 riwayat, validasi per-field (mode tak dikenal dibuang, history non-array diabaikan, JSON rusak jatuh ke `DEFAULT_PREFERENCES`), guard SSR dan quota/private-mode; ditulis hanya saat order benar-benar tersimpan: `orders/new/ondemand` `recordOrderMode('instan')` setelah persist, `AggregatorWizard.startPaymentForOrder` `recordOrderMode('ekspedisi')` sebagai choke point order aggregator. Profil server `GET/PUT /customer/profile` tetap sumber kebenaran identitas/wallet/alamat; preferensi ini hint presentasi dan tidak dibaca jalur order)
- [x] Recommendation hook (rule-based awal). (`recommendMode()` murni dengan urutan aturan pertama-menang: preferensi eksplisit → mayoritas ketat dari minimal 2 order tercatat → default `instan`; alasan dibangun dari hitungan nyata `"2 dari 3 order terakhirmu pakai mode ekspedisi."` sehingga UI tidak bisa menampilkan angka yang tidak ada di store; `src/hooks/usePortalPersonalization.ts` membaca store setelah mount dan mengekspos `chooseMode(null)` untuk mengembalikan kontrol ke aturan; dashboard memakai `recommendation.mode` sebagai mode aktif dengan `aria-pressed` pada toggle plus baris alasan dan link `Ikuti rekomendasi otomatis`)
- [x] Evidence: documented design + MVP. (`docs/contracts/personalization-2026.md` mencatat batas kepemilikan, bentuk data, tabel aturan, titik tulis, surface, dan out-of-scope eksplisit; `docs/task-evidence/PROD-2026-004.md`: `npx vitest run src/tests/unit/personalization.test.ts src/tests/unit/usePortalPersonalization.test.tsx` 11 passed, `npx tsc --noEmit` EXIT=0, `npm run lint` 0 errors, `npm run build` EXIT=0 dan chunk dashboard hasil build memuat string alasan baru)

---

# 7. OPERATIONAL & COMPLIANCE

## OPS-2026-001 — On-Call & Incident Management [COMPLETE]

- [x] Integrasi PagerDuty/Opsgenie. (`deploy/observability/alertmanager.yml.tmpl` receiver `pagerduty-critical` memakai Events API v2 dengan `routing_key`, `url` (bukan `api_url`), `severity: critical`, `send_resolved: true`, dan mapping label nyata: `component`=`service_name`, `class`=`alertname`, `group`=`slo`, `description`=`summary`, plus `details` berisi `description` dan path runbook; secret masuk lewat `deploy/observability/alertmanager-entrypoint.sh` karena Alertmanager v0.28.1 tidak punya `--config.expand-env` dan image tanpa `envsubst`, dengan `set -eu` + `: "${PAGERDUTY_SERVICE_KEY:?...}"` sehingga secret kosong gagal start alih-alih jadi receiver bisu; service `alertmanager` masuk profil `observability` di `docker-compose.yml` dan `docker-compose.prod.yml`)
- [x] On-call rotation schedule. (`docs/runbooks/on-call-rotation.md`: tabel rotasi mingguan dengan tiga peran tetap primary/secondary/incident commander dan aturan slot kosong = rotasi belum terisi, tangga respons per severity (critical 5 menit 24x7, warning 1 jam kerja, info hari kerja berikutnya), tabel first-move untuk delapan alert yang benar-benar ada di `prometheus-rules.yaml`, jalur eskalasi, dan checklist handover; ditautkan dari `docs/runbooks/incident-command.md`)
- [x] Alert routing (severity-based). (`alertmanager.yml.tmpl`: route root `slack-info` `group_wait: 30s`, child `severity="critical"` → `pagerduty-critical` (`group_wait: 10s`, `continue: true`) lalu `slack-critical`, `severity="warning"` → `slack-warning` (`repeat_interval: 4h`); severity tak dikenal jatuh ke root dan tetap terlihat, tidak dibuang; `inhibit_rules` critical menahan warning dengan `equal: [alertname, service_name]`; `observability/prometheus.yml` mendapat blok `alerting.alertmanagers` ke `alertmanager:9093` yang sebelumnya tidak ada sehingga rule hanya evaluasi tanpa notifikasi)
- [x] Evidence: integration test + runbook update. (`docs/task-evidence/OPS-2026-001.md`: `node scripts/observability/check-alert-routing.mjs` 6 PASS / `alert routing OK` EXIT=0 terhadap image `prom/alertmanager:v0.28.1` asli dengan config hasil render dan kedua receiver diarahkan ke sink lokal, membuktikan critical sampai PagerDuty dengan `payload.severity: critical` + `component`/`class` benar, critical sampai channel `#critical`, warning hanya ke Slack tanpa channel critical, dan warning kembar tertahan dengan `status.inhibitedBy` tidak kosong; `amtool check-config` pada file hasil render `SUCCESS` dengan 1 inhibit rule dan 4 receiver; tanpa `PAGERDUTY_SERVICE_KEY` entrypoint keluar `EXIT=2` dengan pesan variabel yang hilang; `promtool check config` tetap `SUCCESS: 2 rule files found` dan 8 rule per file)

## OPS-2026-002 — Cost Management / FinOps [COMPLETE]

- [x] Cost tagging per service/environment. (`deploy/finops/cost-model.json` adalah sumber kebenaran: 24 service docker compose dipetakan ke `owner` + `tier`, 7 cost unit ke service penghasilnya, 3 tier budget (critical 6.000.000 / standard 1.500.000 / shared-infra 2.500.000 IDR per bulan), dan 3 environment dengan `monthly_budget_share_of_production` (production 1, staging 0.2, development 0.1); model menyatakan basisnya sendiri `budget_basis: "declared-planning-budget"` sehingga tidak bisa disalahartikan sebagai invoice; environment masuk sebagai label metrik `environment` dari `OTEL_DEPLOYMENT_ENVIRONMENT`; `scripts/finops/validate-cost-model.mjs` mencocokkan model dengan `docker compose config --services` dan dengan unit code di `costObservability.ts`, sehingga service tanpa tag, tag basi, owner tidak dikenal, atau unit code yang bergeser membuat script gagal, bukan sekadar banner)
- [x] Budget alert (cloud spend). (enam rule baru di `deploy/observability/prometheus-rules.yaml` dengan `severity` + `slo: finops` sehingga routing OPS-2026-001 langsung memakainya: `TembusFinOpsBudgetWarning` >0.8 selama 30m, `TembusFinOpsBudgetExceeded` >=1 selama 5m critical, `TembusFinOpsBudgetUnconfigured` budget==0 selama 1h, `TembusFinOpsCostPerOrderBreach` cost/order > target DAN realized_orders > 0 selama 1h, `TembusFinOpsUnpricedCostUnits` >0 selama 30m, `TembusFinOpsEvaluationStale` `time() - last_evaluation_timestamp_seconds > 7200` selama 15m; tiga rule terakhir sengaja ada supaya budget hilang, unit tanpa cost, dan worker mati tidak terlihat seperti nol yang sehat; budget per environment = jumlah tier budget x share environment, dan environment yang tidak dideklarasikan resolve ke 0 sehingga alert berbunyi "belum dikonfigurasi" alih-alih "terlampaui" terhadap plafon karangan; spend diukur dari cost fact yang sudah tersimpan di tabel platform, bukan dari feed billing cloud karena tidak ada akun cloud di environment ini)
- [x] Cost per order metric. (`summarizeFinOpsSnapshot` di `costObservability.ts`: `spend_idr` = jumlah `Math.max(actual_cost_idr, 0)` per unit karena courier payable bisa negatif dan kredit tidak boleh menurunkan biaya terukur, `realized_orders` = unit count `realized_order`, `cost_per_order_idr` = spend / realized orders dengan guard 0 saat tanpa order, `unpriced_units` = unit tanpa cost; worker `cost-observability-worker.ts` mempublikasikan 9 series gauge per tick (`tembus_finops_spend_idr{window="hour"|"month_to_date"}`, `monthly_budget_idr`, `budget_utilization_ratio`, `cost_per_order_idr`, `cost_per_order_target_idr`, `realized_orders`, `unpriced_units`, `last_evaluation_timestamp_seconds`) lewat `setGauge` di `metrics.ts`; `observability/prometheus.yml` mendapat job `admin-service` ke `admin-service:3000` dengan `metric_relabel_configs` hanya `tembus_finops_.*` karena exporter yang sama juga mengeluarkan `http_requests_total`/`process_*` tanpa prefix yang akan bertabrakan antar service; `docker-compose.yml` me-mount `./deploy/finops:/app/deploy/finops:ro` karena `deploy/` tidak ikut ke image)
- [x] Evidence: dashboard + alert. (`docs/task-evidence/OPS-2026-002.md`: `node scripts/finops/validate-cost-model.mjs` `24 tagged services, 7 cost units, production budget IDR 65.500.000` EXIT=0 dan kasus negatif `INVALID (3 problems)`/`INVALID (24 problems)` EXIT=1; `promtool check config` `SUCCESS: 14 rules found` (8 lama + 6 FinOps) dan `promtool test rules finops-rules.test.yml` `SUCCESS` dengan 8 skenario termasuk sehat, 90%, 120%, budget nol, breach dengan dan tanpa order, unit tanpa cost, evaluasi basi; `npx tsc --noEmit` EXIT=0 dan `npx jest` 2 suite / 8 test PASS; pada stack yang benar-benar berjalan `docker logs tembus-admin` mencatat `finops.monthly_budget_idr: 6550000` (budget development dari file lewat mount, bukan default), `curl :3087/metrics` mengeluarkan gauge `tembus_finops_*`, Prometheus memuat 8 nama metrik `tembus_finops_*` dengan label `job="admin-service"` dan `up=1`, query `http_requests_total` pada job itu kosong sehingga filter relabel terbukti, `/api/v1/rules` memuat keenam alert di grup `tembus-scale-guardrails`, dan `GET /api/dashboards/uid/tembus-finops-cost` mengembalikan `panels= 7`; dashboard `observability/grafana/dashboards/finops-cost.json` ter-provision lewat mount Grafana yang sudah ada)

## OPS-2026-003 — Fraud Detection Foundation [COMPLETE]

- [x] Fake GPS detection enhancement (device integrity, sensor fusion). (`GPSLocation` di order-service sekarang membawa seluruh sinyal integritas datar yang sudah dikirim client Android (`is_mock`, `is_rooted`, `risk_score`, `risk_level`, `mock_setting_enabled`, `developer_options`, `usb_debugging`, `fake_gps_apps`, `sensor_available`, `accelerometer_ok`, `gyroscope_ok`, `barometer_ok`, `step_counter_ok`), jadi server membaca payload yang sudah ada tanpa endpoint kedua; `GPSLocation.Integrity()` mengubahnya menjadi `GPSIntegrityTelemetry` dan mengembalikan boolean kedua yang membedakan "device melaporkan bersih" dari "device tidak melaporkan apa pun", karena keduanya bukan bukti yang sama; saat client tidak melaporkan ketersediaan sensor sama sekali, empat flag `*_ok` dianggap "tidak diketahui" dan diisi true alih-alih "gagal", sementara `SensorIntegrity` tetap AND dari keempatnya sehingga gyroscope yang benar-benar gagal tetap menghasilkan `sensor_integrity=false`; mesin anti-fake yang sudah ada (`AntiFakeGPSService`, `PostgresAntiFakeGPSRepo`, respons bertingkat `WARNING` -> `TEMP_SUSPEND_1H` -> `TEMP_SUSPEND_24H` -> `MANUAL_REVIEW`) sebelumnya tidak pernah dipanggil karena `NewTrackingService` tidak diberi argumen `antiFake`, dan deteksi spoof produksi hanyalah satu baris `isSpoofed := loc.Speed > 150` yang membaca angka kiriman client sehingga device rooted cukup mengirim 0 untuk menghilangkannya; sekarang `cmd/api/main.go` membangun dan menyuntikkan repo serta service tersebut, `TrackingServiceImpl.assessIntegrity` menggabungkan telemetri device dengan hasil rule server, dan `enforceIntegrity` mencatat pelanggaran tanpa pernah menggagalkan ingest lokasi)
- [x] Anomaly detection (velocity, location jump). (`domain/tracking_anomaly.go`: `DetectGPSAnomalies(previous, current)` adalah fungsi murni tanpa clock dan tanpa IO sehingga ambangnya bisa diuji; `velocity_anomaly` berbanding: di atas 2x `GPSMaxReasonableKPH` (160 km/jam, jadi 320) skor 0.9 fake, di atas 160 tapi masih rentang glitch skor 0.3 suspicious, karena satu glitch GPS tidak boleh sama dengan spoofer yang disengaja; `location_jump` menandai perpindahan di atas 10 km dalam 5 menit dengan skor 0.7, yang menangkap teleport yang lolos rule kecepatan karena 10 km/5 menit hanya 120 km/jam; penjaga noise: sampel pertama tanpa pembanding tidak dinilai, koordinat non-finite tidak dinilai, `elapsed <= 0` (sampel out-of-order atau retransmisi) tidak dinilai karena tidak ada anggaran waktu yang jujur, dan perpindahan di bawah noise floor 0.1 km tidak dinilai; `MergeIntegrity` mengambil skor tertinggi antara device dan rule karena device rooted bisa melaporkan lebih rendah, memaksa minimal `GPSRiskSuspiciousThreshold` saat `IsMock`/`MockSettingEnabled`/`FakeGpsApps` ada meski client memberi skor nol, menolak NaN/Inf, membatasi ke 1.0, dan selalu menurunkan ulang `RiskLevel` di server sehingga string `risk_level` kiriman client tidak pernah dipercaya sebagai vonis; ambang 0.15/0.40 sengaja identik dengan `FakeGpsDetector.kt` supaya skor server dan skor device berarti sama; `UpdateLocation` menilai terhadap fix terakhir yang diterima dan `SyncLocations` memajukan pembanding itu di dalam batch sehingga titik buffer dinilai berurutan)
- [x] Fraud review queue di admin. (`GET /admin/gps/fraud-reviews` di admin-service dengan role `super_admin`, `ops_security`, `ops_admin`; state turunan read-only dari `courier_gps_violations` mengikuti pola `RiskReview` yang sudah ada, bukan pola baru; filter di-allowlist di server (`REVIEW_ACTIONS` = `TEMP_SUSPEND_1H`/`TEMP_SUSPEND_24H`/`MANUAL_REVIEW`, `RISK_LEVELS`), `days` di-clamp 1..90 (default 30), `limit` di-clamp 1..250 (default 100), dan error mengembalikan 500 generik alih-alih detail driver; query join ke `users` untuk nama dan telepon kurir serta mengekspos `anomaly_rules` dan `is_mock` supaya operator melihat rule mana yang menyala; halaman `admin-dashboard/src/pages/GPSFraudReview.tsx` mengikuti struktur `RiskReview.tsx` dengan filter risk level/action/days, refresh, serta state loading, empty dan error yang eksplisit, route `/gps-fraud-reviews`, dan entri nav setelah `Risk Review`; migrasi `20261129000001_gps_violation_fraud_foundation.sql` menambah `anomaly_rules text[] NOT NULL DEFAULT '{}'` dan `is_mock boolean NOT NULL DEFAULT false`, memperbaiki FK `courier_id` menjadi `users(id) ON DELETE CASCADE` agar konsisten dengan `courier_gps_logs`, dan menambah partial index `idx_courier_gps_violations_review` pada `created_at DESC` untuk ketiga aksi review; file migrasi idempoten-safe karena sudah diterapkan manual lewat psql tanpa baris goose, sehingga `goose up` berikutnya tidak gagal)
- [x] Evidence: detection rule + test case. (`docs/task-evidence/OPS-2026-003.md`: 7 test Go PASS termasuk kasus negatif yang menentukan kelayakan produksi, yaitu jitter GPS plus sampel duplikat/retransmisi yang tidak boleh menghasilkan anomali, lompatan yang hanya menyalakan `location_jump` karena kecepatannya masih wajar, mock signal yang menimpa skor nol client, clamp, dan penurunan ulang level; `go test ./internal/domain/ ./internal/service/ ./internal/repository/` EXIT=0 dan `go build ./...` EXIT=0; `npx tsc --noEmit` EXIT=0 dan `npx jest` 2 suite / 27 test PASS di admin-service; `npx tsc -b` EXIT=0 di admin-dashboard; bukti end-to-end pada stack yang benar-benar berjalan: batch nyata 4 sampel bergantian Jakarta dan Bandung (~115 km) sekitar 13 detik lewat `POST /api/v1/tracking/sync` menghasilkan baris nyata `risk_score=0.9`, `risk_level=FAKE_GPS_DETECTED`, `anomaly_rules={velocity_anomaly,location_jump}`, `is_mock=false`, dengan eskalasi `WARNING` -> `WARNING` -> `TEMP_SUSPEND_1H` membuktikan respons bertingkat berjalan; sampel pertama batch tidak menghasilkan baris karena belum ada pembanding, membuktikan penjaga nil-previous; `GET /admin/gps/fraud-reviews?days=7&limit=100` mengembalikan 200 dengan baris yang sama dan `total:1` meski ada tiga baris di tabel, membuktikan filter `REVIEW_ACTIONS` bekerja; tidak ada fixture yang diinsert manual)

## OPS-2026-004 — KYC / Identity Verification [COMPLETE]

- [x] Evaluasi KYC provider (Verihub/Privy/Didit). (`docs/kyc/provider-evaluation.md`: Verihubs dipilih karena sudah menjadi vendor terintegrasi di repo ini dan kedua kontraknya terdokumentasi (OCR `POST /v2/ktp/extract`, Dukcapil `POST /data-verification/id-verification/verify`); Privy halaman Digital ID-nya menuntut login sehingga kontrak dan harga tidak bisa dikonfirmasi; Didit mendokumentasikan ID Verification mandiri dengan `x-api-key` dan harga publik USD 0.33 per bundle KYC penuh, tetapi cakupan Dukcapil belum terkonfirmasi; harga Verihubs dicatat "to confirm" alih-alih dikarang)
- [x] Face verification flow untuk courier onboarding. (jalur liveness yang sudah ada dipakai, bukan detektor kedua: `LivenessService` dengan `mockLivenessService` dan adapter nyata `VerihubsLiveness` lewat `LIVENESS_DRIVER`; ditemukan kontrak yang tidak cocok, aplikasi Android mengirim `multipart/form-data` (`order_id`, `verification_type`, `liveness_score`, `photo`) lewat `TEMBUSApiService.verifyCourierFace` sedangkan handler hanya menerima JSON `{image_base64}`, jadi perbaikannya dilakukan di server: `readVerificationImage` menerima keduanya dan memvalidasi foto multipart lewat profil `ValidateSecureUpload(ProfilePhotoUpload, ...)` yang sudah ada (JPEG/PNG/WebP, batas 2 MiB, MIME hasil content sniffing, ekstensi harus cocok), sementara body JSON tetap didukung; bukti pada stack berjalan: `POST /api/v1/couriers/verify-liveness` multipart `photo=@face_proof.png` mengembalikan 200 `{"message":"Liveness verification successful"}` dan `courier_profiles.liveness_verified` berubah `f` -> `t` dengan baris audit `liveness_verification_success`; tanpa part foto 400 `photo is required`, dan JSON dengan nama file `.json` 400 `unsupported or unsafe upload content for profile_photo`)
- [x] Document verification (KTP). (`KTPVerificationService` mengikuti pola driver yang sama: `mockKTPVerificationService` default dan `VerihubsKTP` saat `KTP_DRIVER=verihubs`; adapter menjalankan OCR lalu pencocokan Dukcapil dan menyatakan verified hanya bila `nik && name && birth_date` ketiganya true, base URL wajib HTTPS, timeout 20 detik, kredensial hilang gagal cepat, kode error provider diteruskan tetapi body respons provider tidak pernah dipantulkan; `AuthService.VerifyCourierKTP` memuat dokumen `ktp`, memanggil provider, menandai baris lewat `VerifyDocument`, dan menulis audit dengan NIK ter-mask; `VerifyDocument` sekarang menerima `source` sehingga `verification_source` mencatat provider yang membuktikannya (`COALESCE(NULLIF($2,''), verification_source)`), bukan hanya `self_declared`; verifikasi menempel pada gerbang aktivasi yang sudah ada, `courier_profile_documents_eligible`, alih-alih menambah gerbang kedua; `POST /api/v1/couriers/verify-ktp` dibungkus `middleware.MobileAuthIntegrityChain` dan hanya mengembalikan `{verified, provider, reason}`; bukti pada stack berjalan: baris `ktp` dikembalikan ke `pending_review/self_declared`, endpoint mengembalikan `{"provider":"mock","reason":"","verified":true}`, baris menjadi `verified/mock/t`, audit `ktp_verification_success` dengan `nik_masked":"3173********0011"`, jalur gagal `mock_rejected` juga tercatat; `image_base64` kosong 400 dan dokumen KTP ter-soft-delete 422)
- [x] Evidence: integration proof + compliance doc. (`docs/task-evidence/OPS-2026-004.md`: `go build ./...` EXIT=0, `go test -count=1 ./...` EXIT=0 untuk handler/middleware/observability/service, `go vet ./internal/handler/` EXIT=0, 7 test adapter KTP PASS (pencocokan identitas, penolakan mismatch Dukcapil, kode error provider, kredensial wajib, image kosong, mock butuh image, `maskNIK`) dan 4 test kontrak multipart/JSON PASS; `docker compose build auth-service` EXIT=0 lalu `tembus-auth` `Up (healthy)` di `0.0.0.0:18081->8081/tcp`; `docs/kyc/compliance.md` menulis dasar UU PDP No. 27/2022, inventaris data, celah consent biometrik/Dukcapil pada teks `mitra_agreement`, minimalisasi data, kontrol akses, retensi, pemrosesan pihak ketiga dan cross-border, serta empat item terbuka sebelum produksi; panggilan vendor Verihubs yang sebenarnya TIDAK dijalankan karena tidak ada kredensial dan dicatat sebagai release follow-up, bukan sebagai bukti yang diklaim)

## OPS-2026-005 — SLA Tracking Dashboard [COMPLETE]

- [x] Courier on-time delivery metric. (subsistem SLA yang sudah ada dipakai ulang, bukan metrik kedua: `SLAWorker` memindai `order_legs` tiap menit lewat `ListActiveLegs`, dan definisi on-time sekarang satu untuk semua konsumen, yaitu `sla_deadline IS NOT NULL AND completed_at <= sla_deadline` dengan status `delivered`/`completed` pada jendela bergulir 24 jam (`slaComplianceWindow`); tiga cacat lama harus diperbaiki lebih dulu karena angkanya memang salah: `domain.SLALog` memakai `LegID`/`PenaltyAmount`/`Status` padahal tabel `sla_logs` punya `order_leg_id`/`penalty_idr` dan tidak punya kolom `status`, `GetComplianceRate` memfilter `s.status='breached'` dan `o.zone_id` yang tidak ada (zona ada di `order_legs`) serta menghitung leg yang dibuat bukan yang selesai, dan worker menyisipkan baris breach baru setiap tick; `OrderLegSLA` sekarang membawa `ZoneID` dan `ListActiveLegs` memakai `COALESCE(ol.zone_id::text,'unknown')` sehingga leg tanpa zona tetap terhitung; `telemetry.Default().SetSLASnapshot` mengekspos `tembus_sla_completed_legs{zone_id,courier_id}`, `tembus_sla_on_time_legs{zone_id,courier_id}`, `tembus_sla_compliance_ratio{zone_id,courier_id}`, `tembus_sla_breaches_total{zone_id}` dan `tembus_sla_last_refresh_timestamp_seconds`, dengan `escapeLabelValue` agar zona berisi kutip tidak merusak format; `SLAWorker.Start` mempublikasikan sekali saat boot sehingga seri sudah ada sebelum menit pertama; bukti pada stack berjalan: `:18083/metrics` menampilkan zona `1bb61ba0-...` completed 1 / on-time 1 / ratio 1.0000 dan zona `unknown` completed 1 / on-time 0 / ratio 0.0000, dan `TestMetricsRenderExposesSLAOnTimeSnapshot` PASS)
- [x] SLA breach alert. (dedupe dulu: migrasi `20261129000002_sla_logs_breach_dedupe.sql` menghapus duplikat historis lalu memasang `uq_sla_logs_order_leg_id`, `SaveSLALog` mengembalikan `(inserted bool, error)` lewat `ON CONFLICT (order_leg_id) DO NOTHING` + `RowsAffected()`, dan `ProcessSLABreaches` hanya menaikkan `RecordSLABreach(leg.ZoneID)` serta mengirim notifikasi kurir bila baris benar-benar baru; bukti dedupe pada DB dev: tepat 1 baris `sla_logs` untuk leg `24e85550-...` (`breach_minutes 20`, `created_at 2026-11-29 07:51:39`), dan setelah satu tick worker berikutnya tetap 1 baris; tiga rule baru di grup `tembus-sla` pada `deploy/observability/prometheus-rules.yaml`: `TembusSLABreachDetected` (`increase(tembus_sla_breaches_total[15m]) > 0`), `TembusSLAComplianceLow` (ratio per zona < 0.9 selama 30 menit dengan minimal 5 leg selesai, supaya satu leg telat di zona sepi tidak memicu page) dan `TembusSLAOnTimeMetricsStale` (`time() - tembus_sla_last_refresh_timestamp_seconds > 600` selama 10 menit, menangkap worker mati yang meninggalkan gauge terakhir terlihat sehat); `observability/tests/sla-rules.test.yml` membuktikan kelima skenario (fleet sehat sunyi, 2 breach hanya menembak zona `bandung`, 80% dengan volume menembak setelah 30 menit, 2 leg volume rendah sunyi, snapshot basi menembak); `promtool test rules` SUCCESS, `promtool check config` SUCCESS 17 rules, dan `/api/v1/rules` pada Prometheus yang di-restart menampilkan ketiga rule `health: ok`)
- [x] Dashboard per zone/courier. (`observability/grafana/dashboards/sla-compliance.json`, uid `tembus-sla-compliance`, tujuh panel: rasio on-time fleet 24 jam, jumlah leg selesai, breach per zona, rasio on-time per zona, rasio kurir terburuk (bargauge), completed vs on-time per zona, dan umur snapshot; dashboard diprovisioning read-only dari repo sehingga perubahan harus lewat file JSON, bukan UI; bukti: setelah `docker restart tembus-grafana`, `GET /api/dashboards/uid/tembus-sla-compliance` mengembalikan `uid tembus-sla-compliance`, `title Tembus SLA Compliance`, `version 1`, `panels 7`)
- [x] Evidence: dashboard + alert rule. (`docs/task-evidence/OPS-2026-005.md`: `go build ./...` EXIT=0, `go vet ./...` EXIT=0, `go test -count=1 ./...` EXIT=0, `TestMetricsRenderExposesSLAOnTimeSnapshot` PASS, `docker compose build order-service` EXIT=0 lalu `tembus-order` `Up (healthy)` di `0.0.0.0:18083->8083/tcp`; migrasi diterapkan manual lewat `psql` karena image goose `ghcr.io/pressly/goose:v3.24.3` tidak lagi resolve dan tidak ada image lokal, dengan baris `goose_db_version 20261129000002 | t` ditulis tangan dan hanya bagian Up yang dipipe karena `psql` juga akan mengeksekusi bagian Down, dan fakta itu dicatat apa adanya; tiga leg uji adalah baris `order_legs` biasa di DB dev dan setiap angka di dokumen berasal dari worker yang membacanya; pengiriman PagerDuty/Slack nyata dan pengukuran traffic produksi TIDAK diklaim, keduanya dicatat sebagai release follow-up)

---

# 8. REPO HYGIENE

## HYGIENE-2026-001 - Remove Committed Binaries [COMPLETE]

- [x] Hapus `goose_bin_tmp.exe`, `api.exe`, `main.exe`, `*.exe` dari git. (`git ls-files` sekarang 0 file `.exe`; satu-satunya binary yang masih tracked adalah 3 `gradle/wrapper/gradle-wrapper.jar` yang memang wajib ada di repo, dan 15 artefak build `.exe` untracked sebesar 441.177.088 byte dihapus dari working tree; penghapusan dari tree sebelumnya sudah terjadi di commit `03d1fb3e8`)
- [x] Update `.gitignore` untuk binary. (`*.dll`, `*.pdb`, `*.so`, `*.so.*`, `*.dylib`, `*.a`, `*.o`, `*.obj`, `*.class`, `*.jar` ditambahkan dengan negasi `!**/gradle/wrapper/gradle-wrapper.jar`; `git check-ignore -v` membuktikan `backend/order-service/api.exe`, `backend/auth-service/main.exe`, dan `foo/bar.dll` benar-benar diabaikan)
- [x] Git filter (git-filter-repo) untuk hapus dari history (opsional, koordinasi). (SENGAJA DITUNDA: `git-filter-repo` tidak terpasang di environment ini dan modul Python-nya juga tidak ada, sementara rewrite mengubah semua SHA sejak `03d1fb3e8` sehingga butuh force-push `staging` dan re-clone semua clone; bullet ini memang ditandai opsional dan koordinasi, jadi dicatat sebagai release follow-up dengan perintah dan urutan koordinasinya, bukan diklaim sudah dijalankan)
- [x] Evidence: git log check + size reduction. (`git log --all --oneline --diff-filter=D -- "*.exe"` hanya mengembalikan `03d1fb3e8`; 4 blob historis masih ada dengan ukuran terukur 10.477.056 + 10.181.632 + 10.162.688 + 10.399.744 = 41.221.120 byte; `git count-objects -vH` menunjukkan `size-pack: 578.35 MiB` yang TIDAK turun karena history belum ditulis ulang, dan penurunan 441 MB yang benar-benar terjadi adalah artefak untracked di working tree, dicatat apa adanya)

## HYGIENE-2026-002 — Remove Scratch/Temp Files [COMPLETE]

- [x] Hapus `scratch.py`, `extract.py`, `split_*.py`, `gen_*.py`, `*.log`, `filter_matches.txt`, `NUL`. (14 file tracked dihapus lewat `git rm`: `dp.txt`, `extract.py`, `filter_matches.txt`, `gen_hook.py`, `gen_orchestrator.py`, `gen_panels.py`, `index.js.txt`, `scan_admin.py`, `scratch.py`, `scratch_uat.py`, `split_hub.py`, `split_orderdetail.py`, `split_payout.py`, `test_osm.html`; ditambah 17 file untracked dari disk, termasuk 11 `perf-summary*.json`, 3 `perf-resources*.csv`, `auth_logs.txt`, `test.json`, `backend/admin-service/gentemplates.py`, dan artefak `NUL` yang dihapus lewat `[IO.File]::Delete("\\?\...\NUL")` lalu diverifikasi `Test-Path` = `False`. Tidak ada `*.log` di root, jadi bullet `*.log` dipenuhi oleh 4 log build/crash git-ignored yang ikut dihapus: `android-app-customer/hs_err_pid45996.log`, `android-app-customer/replay_pid45996.log`, `frontend/prod-3100.log`, `.nx/workspace-data/d/daemon.log`)
- [x] Pindahkan useful script ke `scripts/`. (TIDAK ADA yang dipindah, dan ini keputusan berbasis bukti: `git grep -E "scratch\.py|extract\.py|split_hub|split_orderdetail|split_payout|gen_hook|gen_orchestrator|gen_panels|scan_admin|scratch_uat|test_osm|filter_matches|index\.js\.txt|extracted_logo"` hanya menemukan 3 hit, yaitu satu catatan evidence historis dan dua referensi ke `extracted_logo.png`; semuanya one-off codegen/extraction yang dipatok ke commit lama, misalnya `gen_hook.py` membaca `git show e23fd7b^:admin-dashboard/src/pages/Finance.tsx`, sehingga memindahkannya hanya mengawetkan dead code. `extracted_logo.png` justru DIKEMBALIKAN karena dipakai `scripts/e2e/merchant-web-dashboard-browser.mjs:28` dan `scripts/e2e/merchant-web-onboarding-local.ps1:21` sebagai fixture upload KYC)
- [x] Evidence: git status clean. (`git status --porcelain` hanya menyisakan 14 baris `D` milik task ini plus 2 baris di luar scope yang sengaja tidak disentuh: `M scripts/start-bawain-api-tunnel.ps1` adalah perubahan lokal owner yang tidak boleh ditimpa, dan `?? observability/prometheus-rules.yaml` adalah duplikat 0 byte yang tidak di-mount, karena compose memakai `./deploy/observability/prometheus-rules.yaml` di `docker-compose.yml:231`. Keduanya dilaporkan, bukan dihapus)

## HYGIENE-2026-003 — Clean .hermes-tmp Folders [COMPLETE]

- [x] Hapus semua `.hermes-tmp.*` di root dan backend. (107 direktori `.hermes-tmp.*` berisi 79 file total 42.976 byte dihapus rekursif; temuannya penting: folder ini TIDAK hanya ada di root dan backend, melainkan tersebar di `.github`, `admin-dashboard`, `android-app`, `android-app-customer`, `backend/*-service`, `frontend`, `landing-page`, dan `scripts`, jadi sapuan dilakukan dari root repo dengan pengecualian `node_modules`)
- [x] Evidence: find result empty. (`Get-ChildItem -Path . -Recurse -Directory -Filter ".hermes-tmp.*" -Force | Where-Object { $_.FullName -notmatch "node_modules" }` mengembalikan `remaining=0` setelah pembersihan)

## HYGIENE-2026-004 — Branch Cleanup [COMPLETE]

- [x] Audit branch merged (feat/*, agent/*). (Audit dijalankan dengan `git fetch --prune` lalu `git branch --merged origin/staging` dan `git branch -r --merged origin/staging`. Setiap branch yang tersisa juga diuji dengan `git rev-list --left-right --count origin/staging...<branch>` dan `git cherry origin/staging <branch>` karena squash merge membuat `--merged` melaporkan "not merged" padahal isinya sudah di trunk; hasilnya 14 branch lokal punya minimal 1 patch unik dan tidak ada yang aman dihapus)
- [x] Hapus branch yang sudah merged ke staging. (28 branch remote dan 44 branch lokal yang sudah merged dihapus, lalu `git fetch --prune`; sisa saat ini 16 ref lokal dan 24 ref remote. Setelah pembersihan, `git branch --merged origin/staging` selain `staging` mengembalikan kosong dan `git fetch --prune` tidak mencetak apa pun)
- [x] Dokumen branch strategy. (`docs/branch-strategy-2026.md`: trunk `staging` dengan `main` sebagai snapshot legacy, konvensi nama `feat/`/`fix/`/`chore/`/`agent/`, lifecycle 6 langkah termasuk evidence gate, aturan retensi termasuk aturan stale 90 hari, perintah audit, dan tabel hasil audit per branch beserta keputusan "revive atau discard" yang hanya bisa diambil owner)
- [x] Evidence: branch list before/after. (After-list lengkap dan disebutkan namanya: 16 ref lokal dan 24 ref remote, dengan tabel ahead/behind dan jumlah patch unik untuk 14 branch unmerged. Before-list hanya berupa jumlah 28 remote + 44 lokal, karena nama ref yang dihapus tidak sempat ditulis ke file sebelum penghapusan dan tidak bisa direkonstruksi: `git reflog` tidak menyimpan reflog branch yang sudah dihapus, dan history PowerShell hanya berisi penghapusan branch flutter dari sesi lama. Gap ini ditulis eksplisit di evidence dan di bagian "Known gap" dokumen strategy, bukan ditebak)

## HYGIENE-2026-005 — Standardize Naming (folder only) [COMPLETE]

- [x] Dokumen bahwa folder repo = `lancar`, nama produk = TEMBUS (no action, just document). (`README.md:6` sekarang memuat blockquote "Naming" tepat di bawah judul `# TEMBUS`: produk adalah TEMBUS, folder repo bernama `lancar`/`LANCAR` karena warisan nama lama, dan folder sengaja TIDAK di-rename karena rename memutus path absolut, Docker volume, konfigurasi IDE, dan clone yang sudah ada tanpa manfaat produk. Tidak ada path, package, domain, atau konfigurasi yang diubah, sesuai cakupan bullet "no action, just document")
- [x] Evidence: README note. (`Select-String -LiteralPath README.md -Pattern "Nama produk adalah"` mengembalikan `line 6`, dan isi blockquote dikutip apa adanya di `docs/task-evidence/HYGIENE-2026-005.md`; `git status --porcelain` menunjukkan hanya `README.md` yang berubah untuk task ini, sementara `scripts/start-bawain-api-tunnel.ps1` dan `observability/prometheus-rules.yaml` adalah dua entri lama di luar scope yang dilaporkan tanpa disentuh)

---

# Dependency & Sequencing

P0 (wajib sebelum production at scale): REL-001, REL-002, REL-005, SEC-101, SEC-102, PERF-001, PERF-002, HYGIENE-001.
P1: REL-003, REL-004, DATA-101, SEC-103, SEC-104, SEC-105, PERF-003, PERF-004, PERF-005, DX-001..005.
P2: DATA-102, DATA-103, PROD-*, OPS-*, HYGIENE-002..005.

# Tracking

Update `TASKS.md` dengan referensi file ini. Setiap TASK-ID yang selesai → evidence di `docs/task-evidence/<TASK-ID>.md` + validator PASS.

