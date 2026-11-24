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
- [ ] Schema registry / versioning. (baru konstanta CanonicalEventSchemaVersion; tidak ada EventSchemaRegistry)
- [ ] Evidence: end-to-end event flow test + lag monitoring. (lag hanya dihitung lalu di-log; tidak ada endpoint/metric, tidak ada E2E)

## DATA-2026-102 — Feature Store / ML Ops Foundation [NOT STARTED]

- [x] Evaluasi kebutuhan ML: fraud detection, ETA prediction, dynamic pricing. (docs/feature-store-ml-ops-2026.md + PoC)
- [x] Pilih platform (MLflow + Feast atau managed). (decision doc: MLflow self-hosted + FastAPI serving)
- [ ] Implementasi feature pipeline dari event stream. (ml-service /features/extract masih stub-v1, bukan dari event stream)
- [x] Model serving endpoint (FastAPI/TorchServe) dengan versioning. (backend/ml-service/main.py rule-based-v1, /health + /predict/fraud verified; bukan model terlatih)
- [x] Evidence: documented decision + proof-of-concept model. (health 200 + predict risk_score=1.0 verified)

## DATA-2026-103 — Data Quality & Lineage [NOT STARTED]

- [x] Implementasi data quality checks (Great Expectations/dbt tests). (internal/quality/quality.go: CheckNotNull, CheckRange, CheckFreshness, RunChecks + 4 tests pass)
- [x] Lineage tracking (OpenLineage atau manual). (docs/data-lineage-2026.md)
- [ ] Alert pada data anomaly. (CheckAnomaly ada + dites, tapi tidak pernah dipanggil dari kode produksi)
- [ ] Evidence: quality report + lineage diagram. (4 tests pass + lineage doc; tidak ada quality report terjadwal)

---

# 3. SECURITY & COMPLIANCE

## SEC-2026-101 — WAF & DDoS Protection [NOT STARTED]

- [x] Pilih WAF (Cloudflare/AWS WAF). (Cloudflare, tunnel already Cloudflare)
- [x] Konfigurasi rules: SQLi, XSS, rate limit, geo-block. (docs/cloudflare-waf-rules.json)
- [ ] DDoS protection (Cloudflare Under Attack / AWS Shield).
- [ ] Evidence: WAF config + penetration test report. (docs/cloudflare-waf-rules.json ada; pen test eksternal belum dijalankan)

## SEC-2026-102 — Secret Manager Integration [NOT STARTED]

- [x] Pilih secret manager (Vault/AWS SM/GCP SM). (Vault, decision)
- [ ] Migrasi secret dari `.env` compose ke secret manager. (script ada; belum pernah dijalankan, tidak ada Vault service)
- [ ] Inject secret via env di runtime (Kubernetes secret / Docker secret). (src/vault.ts ada tapi initSecrets tidak dipanggil dari mana pun)
- [ ] Rotasi secret automation. (script ada; belum diuji terhadap Vault live)
- [ ] Evidence: secret manager config + rotation test. (vault.ts + rotate-secrets.ps1; Vault belum diprovision)

## SEC-2026-103 — mTLS Service-to-Service [NOT STARTED]

- [x] Generate internal CA + service certs. (scripts/gen-certs.ps1)
- [ ] Konfigurasi mTLS di admin-service <-> Go services. (server TLS auth-service ada; client cert di admin-service belum ada)
- [x] Cert rotation automation. (scripts/rotate-certs.ps1)
- [ ] Evidence: mTLS handshake test + cert expiry monitoring. (HTTPS health 200 dengan TLS server cert; mTLS dua arah belum diuji)

## SEC-2026-104 — Penetration Test Evidence [NOT STARTED]

- [ ] Jalankan external pen test (authorized) atau bug bounty.
- [x] Dokumen findings + remediation. (docs/security-scan-report-2026.md: govulncheck 0 after upgrade, gosec 30, npm audit 19)
- [x] Re-test setelah fix. (govulncheck 0 vuln with Go 1.26.11; gosec 30 documented; npm audit 19 documented)
- [ ] Evidence: pen test report + remediation proof. (baru security scan report: govulncheck 0, gosec 30, npm audit 19; pen test eksternal belum)

## SEC-2026-105 — Compliance (UU PDP / GDPR-ready) [NOT STARTED]

- [x] Data inventory + classification (PII, location, payment). (docs/compliance-uu-pdp-2026.md)
- [x] Consent management untuk tracking lokasi. (POST/GET /admin/consent/location + user_consents table)
- [x] Data retention policy + automated deletion. (data-retention-worker + migration anonymized_at + soft-delete)
- [x] Right to erasure endpoint. (POST /admin/customers/:id/erase, anonymizes PII + soft-delete + audit log)
- [ ] Evidence: compliance doc + implementation proof. (compliance doc + route/worker/migration ada; test consent/erase belum ada)

---

# 4. PERFORMANCE & SCALE

## PERF-2026-001 — Load Test Evidence (k6) [NOT STARTED]

- [ ] Implementasi k6 script sesuai scaling roadmap (quote, create, tracking, accept, payment callback).
- [ ] Jalankan di staging dengan target load (250 create/s, 2.5k quote/s, 10k ping/s).
- [ ] Catat p95/p99, DB CPU, lock wait, Redis ops, RabbitMQ depth.
- [ ] Evidence: k6 report + resource utilization snapshot.

## PERF-2026-002 — Database Partitioning Execution [NOT STARTED]

- [ ] Migration partition native untuk `orders`, `order_events`, `courier_locations`, proof, audit, tracking.
- [ ] Backfill window strategy (batch + zero-downtime).
- [ ] Retention policy per partition.
- [ ] Evidence: migration + partition pruning query plan.

## PERF-2026-003 — Caching Strategy [NOT STARTED]

- [ ] Dokumen cache strategy (what, TTL, invalidation, stampede protection).
- [ ] Implementasi Redis cache dengan single-flight / mutex.
- [ ] Cache warming untuk hot data.
- [ ] Evidence: cache hit rate metric + load test comparison.

## PERF-2026-004 — CDN & Media Pipeline [NOT STARTED]

- [ ] CDN untuk static assets (Cloudflare/AWS CloudFront).
- [ ] Image optimization (Sharp + WebP/AVIF) di upload pipeline.
- [ ] Lazy loading + responsive images di frontend.
- [ ] Evidence: Lighthouse score + CDN config.

## PERF-2026-005 — Pool & Connection Tuning [NOT STARTED]

- [ ] Benchmark pool size (PG_POOL_MAX, PGBOUNCER) vs load.
- [ ] Tuning berdasarkan hasil load test.
- [ ] Evidence: tuning doc + before/after metric.

---

# 5. DEVELOPER EXPERIENCE & QUALITY

## DX-2026-001 — Monorepo Tooling [NOT STARTED]

- [ ] Evaluasi Nx/Turborepo untuk 26 service.
- [ ] Implementasi task caching + affected detection.
- [ ] Shared library extraction (types, utils, contracts).
- [ ] Evidence: build time comparison + config.

## DX-2026-002 — API Contract (OpenAPI/protobuf) [NOT STARTED]

- [ ] Generate OpenAPI spec dari admin-service routes.
- [ ] Shared contract package (TS types) consumed by frontend/admin.
- [ ] Contract test (Pact atau schema validation).
- [ ] Evidence: spec file + contract test green.

## DX-2026-003 — Test Coverage Gate [NOT STARTED]

- [ ] Set coverage threshold per service (mis. 70%).
- [ ] Enforce di CI (fail jika di bawah).
- [ ] Coverage report di PR.
- [ ] Evidence: CI config + coverage badge.

## DX-2026-004 — E2E Coverage Matrix [NOT STARTED]

- [ ] Dokumen E2E scenario matrix (critical user journeys).
- [ ] Playwright (web) + Maestro (Android) coverage.
- [ ] Visual regression test (@visual).
- [ ] Accessibility test (@a11y) dengan WCAG AA.
- [ ] Evidence: test report + coverage matrix.

## DX-2026-005 — Feature Flag Platform [NOT STARTED]

- [ ] Evaluasi remote config (Unleash/LaunchDarkly) vs DB-backed.
- [ ] Implementasi targeting (user segment, percentage rollout).
- [ ] Kill switch per feature.
- [ ] Evidence: flag demo + rollout test.

---

# 6. PRODUCT & UX

## PROD-2026-001 — A/B Testing Rigor [NOT STARTED]

- [ ] Implementasi experiment framework dengan sample size calculator.
- [ ] Statistical significance test (chi-square/t-test).
- [ ] Experiment dashboard.
- [ ] Evidence: experiment demo + analysis.

## PROD-2026-002 — Accessibility WCAG AA [NOT STARTED]

- [ ] Audit WCAG AA (contrast, keyboard, focus, screen reader).
- [ ] Fix violations.
- [ ] Automated a11y test di CI.
- [ ] Evidence: audit report + test green.

## PROD-2026-003 — Offline-First Customer Web [NOT STARTED]

- [ ] Service worker untuk cache + offline fallback.
- [ ] Offline queue untuk tracking/chat.
- [ ] Sync on reconnect.
- [ ] Evidence: offline test + Lighthouse PWA score.

## PROD-2026-004 — Personalization Foundation [NOT STARTED]

- [ ] User preference store.
- [ ] Recommendation hook (rule-based awal).
- [ ] Evidence: documented design + MVP.

---

# 7. OPERATIONAL & COMPLIANCE

## OPS-2026-001 — On-Call & Incident Management [NOT STARTED]

- [ ] Integrasi PagerDuty/Opsgenie.
- [ ] On-call rotation schedule.
- [ ] Alert routing (severity-based).
- [ ] Evidence: integration test + runbook update.

## OPS-2026-002 — Cost Management / FinOps [NOT STARTED]

- [ ] Cost tagging per service/environment.
- [ ] Budget alert (cloud spend).
- [ ] Cost per order metric.
- [ ] Evidence: dashboard + alert.

## OPS-2026-003 — Fraud Detection Foundation [NOT STARTED]

- [ ] Fake GPS detection enhancement (device integrity, sensor fusion).
- [ ] Anomaly detection (velocity, location jump).
- [ ] Fraud review queue di admin.
- [ ] Evidence: detection rule + test case.

## OPS-2026-004 — KYC / Identity Verification [NOT STARTED]

- [ ] Evaluasi KYC provider (Verihub/Privy/Didit).
- [ ] Face verification flow untuk courier onboarding.
- [ ] Document verification (KTP).
- [ ] Evidence: integration proof + compliance doc.

## OPS-2026-005 — SLA Tracking Dashboard [NOT STARTED]

- [ ] Courier on-time delivery metric.
- [ ] SLA breach alert.
- [ ] Dashboard per zone/courier.
- [ ] Evidence: dashboard + alert rule.

---

# 8. REPO HYGIENE

## HYGIENE-2026-001 — Remove Committed Binaries [NOT STARTED]

- [ ] Hapus `goose_bin_tmp.exe`, `api.exe`, `main.exe`, `*.exe` dari git.
- [ ] Update `.gitignore` untuk binary.
- [ ] Git filter (git-filter-repo) untuk hapus dari history (opsional, koordinasi).
- [ ] Evidence: git log check + size reduction.

## HYGIENE-2026-002 — Remove Scratch/Temp Files [NOT STARTED]

- [ ] Hapus `scratch.py`, `extract.py`, `split_*.py`, `gen_*.py`, `*.log`, `filter_matches.txt`, `NUL`.
- [ ] Pindahkan useful script ke `scripts/`.
- [ ] Evidence: git status clean.

## HYGIENE-2026-003 — Clean .hermes-tmp Folders [NOT STARTED]

- [ ] Hapus semua `.hermes-tmp.*` di root dan backend.
- [ ] Evidence: find result empty.

## HYGIENE-2026-004 — Branch Cleanup [NOT STARTED]

- [ ] Audit branch merged (feat/*, agent/*).
- [ ] Hapus branch yang sudah merged ke staging.
- [ ] Dokumen branch strategy.
- [ ] Evidence: branch list before/after.

## HYGIENE-2026-005 — Standardize Naming (folder only) [NOT STARTED]

- [ ] Dokumen bahwa folder repo = `lancar`, nama produk = TEMBUS (no action, just document).
- [ ] Evidence: README note.

---

# Dependency & Sequencing

P0 (wajib sebelum production at scale): REL-001, REL-002, REL-005, SEC-101, SEC-102, PERF-001, PERF-002, HYGIENE-001.
P1: REL-003, REL-004, DATA-101, SEC-103, SEC-104, SEC-105, PERF-003, PERF-004, PERF-005, DX-001..005.
P2: DATA-102, DATA-103, PROD-*, OPS-*, HYGIENE-002..005.

# Tracking

Update `TASKS.md` dengan referensi file ini. Setiap TASK-ID yang selesai → evidence di `docs/task-evidence/<TASK-ID>.md` + validator PASS.

