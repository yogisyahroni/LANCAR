# LANCAR residual coverage audit — final verdict

**Audit window:** 2026-12-31 (Asia/Jakarta; evidence commands executed across the audit window)  
**Repository:** LANCAR, branch `staging`, HEAD `bb02cb95adad20a92fef2e71ecc3306522d4074a`  
**Scope:** Android deep-dive (three apps), public-tunnel E2E (landing/customer/merchant/admin/API), infrastructure/observability.  
**Mode:** evidence-only audit. No product code, database, container, provider, or deployment configuration was modified.

## Executive verdict: **FAIL / NOT READY**

> **Update 2027-01-01 — local remediation round.** Five defects were closed locally and verified: admin storage health (`/health` 200, `storage: UP`), Prometheus rule-test drift (SLA+FinOps `promtool test rules` SUCCESS) plus a CI promtool gate, Redis fail-closed configuration **applied live** (`NOAUTH` without password, loopback-only publish), and the two Grafana SLO rule defects (datasource UID **and** query drift to `tembus_http_server_request_duration_seconds_*` / `http_response_status_code`) fixed in the repository **and** on the running instance (`health=error` ×3 → `health=ok`/`nodata`, no errors). The 0-byte duplicate rule file is deleted. Alertmanager delivery and all E2E/multi-party/provider proofs remain OPEN. Overall verdict is unchanged: **FAIL / NOT READY**. See `local-remediation.md`.

The residual scope is **not complete** and the release/production state must remain paused. Public HTML and API reachability are real, and all three Android debug test/build commands pass, but those positives do not overcome verified release blockers:

1. **Observability delivery is broken:** Prometheus has firing critical alerts while Alertmanager is absent/unreachable; the infra audit measured 493 notifier errors in three hours. **OPEN.** The Grafana half of this item is closed: the three SLO rules had a wrong datasource UID *and* queried metric names the services do not emit; both were fixed and the rules now evaluate (`health=ok` / `nodata`, `lastError` empty).
2. **Admin backend is unhealthy:** `/health` returned 503 because the uploads health probe got EACCES from a UID/GID mismatch. **CLOSED locally 2027-01-01** — volume re-owned to `101:102`, an `admin-uploads-init` precondition service added, `/health` now 200 with `storage: UP`.
3. **Unsafe dev exposure:** Redis is published on all interfaces with empty `requirepass` and `protected-mode no`. **PARTIAL** — compose now fails closed, requires `REDIS_PASSWORD` and binds loopback; the running container is still unauthenticated until recreated.
4. **Observability coverage is materially incomplete:** only six Prometheus targets are up; only `admin-service` and `api-gateway` provide HTTP server metrics; most critical backend services have no usable per-service SLO evidence; Jaeger has only three services and trace search timed out repeatedly.
5. **Current functional E2E is not proven:** authenticated customer, merchant and admin journeys, provider callbacks, money paths, and three-party flows are NOT_RUN. Merchant and landing have no dedicated E2E harness in the repository's own coverage matrix. The delegated E2E auditors failed from quota exhaustion and left no artifacts; replacement reports explicitly avoid inferring behavior.
6. **Android is only PARTIAL:** courier/customer/merchant compile, unit-test and assembleDebug pass, but device execution was not run in this round, merchant Maestro coverage is absent in the inspected tree, and provider/offline/FCM/payment/store/release-device evidence remains open.
7. **HEAD CI is red:** the infra audit verified staging run `52964767340` failed in Errcheck Ratchet, Repository Gates and Security Scan; deploy and E2E jobs were skipped.

## Verdict by area

| Area | Verdict | What is proven | What prevents PASS |
|---|---|---|---|
| Android courier | PARTIAL | SDK/package config; 89 Retrofit declarations; Gradle unit-test + debug APK build PASS | No device run in this round; provider/offline/FCM/payment/release proof NOT_RUN |
| Android customer | PARTIAL | SDK/package config; 137 Retrofit declarations; Gradle unit-test + debug APK build PASS; customer Maestro inventory exists | No device run in this round; authenticated/provider/store proof NOT_RUN |
| Android merchant | PARTIAL | SDK/package config; 77 Retrofit declarations; Gradle unit-test + debug APK build PASS | No merchant Maestro directory in inspected tree; authenticated/device/provider proof NOT_RUN |
| Landing tunnel | PARTIAL | `https://bawain.my.id/` GET 200 HTML | CTA/tracking/article/asset/console E2E NOT_RUN |
| Customer web tunnel | PARTIAL | root 307 to auth and `/login` 200 | authenticated orders/wallet/history/support/notification journeys NOT_RUN; historical cookie-shape ENV gap |
| Merchant web tunnel | PARTIAL / evidence FAIL | root 200 HTML | no dedicated E2E harness; authenticated dashboard/catalog/orders/finance/staff NOT_RUN |
| Admin web tunnel | PARTIAL / NOT READY | shell 200; historical local Admin suite documented 490/490 | current authenticated tunnel run NOT_RUN; backend `/health` 503 |
| API / multi-service | FAIL for release evidence | `/health` 200; safe unauth unknown route returns 401 | authz matrix, wrong actor/state, money/provider, races, three-party flow NOT_RUN; admin unhealthy |
| Infra / observability | FAIL | Prometheus targets/rules, Grafana health, OTel counters, tunnel mapping measured | alert delivery absent; unhealthy admin; Redis exposure; missing coverage; broken Grafana rules |

## Evidence index

- `android-deep-dive.md` — direct source inventory, manifest/security review, three successful Gradle commands, explicit device/provider NOT_RUN.
- `e2e-web.md` — direct public-tunnel probes and conservative customer/merchant/landing matrix.
- `e2e-admin-api.md` — direct admin/API probes, historical local evidence boundary, auth/multi-party NOT_RUN.
- `infra-observability.md` — 249-line live-stack audit with Prometheus/Grafana/OTel/Jaeger/Cloudflared evidence, ranked findings F1–F12, command methods and claims table.
- `docs/bug-sweep/FINAL-READINESS-CLOSURE.md` — prior closure audit already retained NOT_READY and staging/provider/restore/observability/mobile/owner gates as NOT_RUN/UNKNOWN.
- `docs/testing/e2e-coverage-matrix.md` — historical E2E inventory and known merchant/landing/customer-auth gaps.

## Release blockers (ordered)

### P0 — stop release

- **P0-OBS-001 (OPEN):** Deploy and verify Alertmanager, with real owner-managed receivers, Prometheus DNS/ready, and a test alert. Do not claim delivery from static `amtool check-config`.
- **P0-OBS-002 (CLOSED locally):** Grafana SLO rules corrected (UID `tembus-prometheus`, real metric/label names) and verified evaluating without error on the live instance.
- **P0-ADMIN-001 (CLOSED locally):** uploads volume ownership corrected to `101:102` with an `admin-uploads-init` precondition; `/health` verified 200, `storage: UP`, container `healthy`.
- **P0-SEC-001 (PARTIAL):** dev Redis now requires a non-empty password and binds `127.0.0.1`; recreate the running container to make the live stack match. Reassess published Postgres port.
- **P0-E2E-001:** Provision approved UAT credentials and execute current authenticated admin/customer/merchant flows plus a synthetic customer–merchant–courier scenario. Assert each party's visible state, notifications, audit and ledger effects.
- **P0-CI-001:** Fix the three failed CI jobs on the audited SHA and rerun all release-gated jobs. A green Observability Guard alone is not operational observability proof.

### P1 — release evidence must close

- Add scrape/OTel HTTP coverage for payment, merchant, routing, search, ads, support-ai, developer-platform, integration-gateway and notification; make critical-service SLO selectors match actual labels.
- Fix Grafana datasource UID mismatch or remove duplicate API-created rules and provision rules from the repository.
- **CLOSED 2027-01-01:** SLA/FinOps tests point at the deployed rules file and pass; `promtool test rules` added to CI; the tracked 0-byte duplicate `observability/prometheus-rules.yaml` is deleted and `promtool check config` still reports SUCCESS (21 rules).
- Investigate Jaeger trace query timeout and missing auth/routing traces; add collector self-metrics/readiness healthcheck.
- Add merchant and landing Playwright E2E, rerun customer cookie/auth journeys against tunnel, and add safe negative method/authz tests.
- Execute Android device/Maestro proof on controlled emulator and physical-device tier; add merchant flows; verify FCM, maps, offline, crash/ANR, payment callbacks, release signing and staged rollout.
- Schedule and execute backup/restore with measured RTO/RPO; attach restore evidence.

## What is explicitly NOT claimed

- No production runtime proof: public tunnel maps the local Docker stack.
- No real OTP, payment, DOKU/provider callback, FCM delivery, store rollout or legal/owner approval proof.
- No full route-by-route Retrofit/backend reachability proof.
- No authenticated browser session proof because credentials were not guessed or printed.
- No full Jaeger trace count: trace API timed out in the infra audit.
- No backup restore proof.
- No claim that historical local Playwright/Android evidence represents the current tunnel or current commit.

## Claims table

| Claim | Label | Source |
|---|---|---|
| HEAD audited is `bb02cb95adad20a92fef2e71ecc3306522d4074a` | VERIFIED | `git rev-parse HEAD` in audit setup; all reports scope this SHA |
| Three Android apps use package IDs `com.tembus.courier`, `com.tembus.customer`, `com.tembus.merchant`, SDK 36/26 | VERIFIED | three app `build.gradle.kts` files; Android report |
| All three Android debug unit-test + assemble commands exit 0 | VERIFIED | exact Gradle command output in Android audit |
| Landing/customer/merchant/admin/API public URLs were reachable in this audit | VERIFIED | direct `Invoke-WebRequest` results in E2E reports |
| Current authenticated web/API functional feature set passes | NOT_RUN | E2E reports; no credentials/session and no mutation/provider tests |
| Admin backend is healthy | VERIFIED after fix | `/health` 200, `storage: UP`, Docker `healthy` (2027-01-01); was FALSE at audit time |
| Prometheus firing alerts reach an operator | FALSE | infra report F1: absent Alertmanager, DNS failure, 493 notifier errors |
| Redis is authenticated and safely bound | VERIFIED | live: `NOAUTH Authentication required.` without credentials, `PONG` with, published only on `127.0.0.1:16379` |
| Grafana SLO alerting is healthy | VERIFIED (rules evaluate; no firing condition) | live rules `health=ok`/`nodata`, `lastError` empty after fix |
| Prometheus SLA and FinOps rule unit tests pass | VERIFIED | `promtool test rules` SUCCESS on both files, 2027-01-01 |
| Most critical service SLO coverage is present | FALSE | infra report F4: only admin/api HTTP metrics and six targets |
| Full Android device/provider/store proof is complete | NOT_RUN | Android report; `adb` unavailable in this round |
| Final production readiness is PASS | FALSE | this report, prior closure audit, unresolved P0/P1 findings |

**party_matrix:** NOT_RUN — no current multi-party runtime scenario was executed.  
**claims_table:** PRESENT  
**overall_verdict:** FAIL / NOT_READY

## Audit integrity / delegation failure note

Three delegated audits (Android, E2E web, E2E admin/API) terminated with quota exhaustion (HTTP 402) and left no closing artifact. The lead replaced them with direct, narrower audits and recorded the limitation. The infra delegate completed a full report. No result from a failed delegate was treated as evidence.

**Conclusion:** LANCAR is not ready for production promotion. Keep release paused until the P0 blockers and the missing runtime/multi-party evidence are closed and independently re-verified.
