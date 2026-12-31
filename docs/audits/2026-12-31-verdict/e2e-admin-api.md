# LANCAR Admin/API public-tunnel E2E audit — 2026-12-31 verdict

## Scope and method

Scope: admin web and API gateway through `admin.bawain.my.id` / `api.bawain.my.id`, plus safe unauthenticated contract probes. The delegated admin/API auditor terminated with quota exhaustion and left no artifact; this replacement report is deliberately conservative. No credentials were guessed, no OTP/payment/provider call was completed, and no irreversible mutation was made.

Direct probes in this round:

- `GET https://admin.bawain.my.id/` → 200 HTML (1,502 bytes).
- `GET https://api.bawain.my.id/health` → 200 JSON (`{"status":"ok"}`-style body, 15 bytes).
- `GET https://api.bawain.my.id/api/v1/does-not-exist` without authentication → 401 (gateway auth-first behavior).

The repository's dated E2E matrix records Admin Chromium 490/490 and App Experience journeys as historical local proof (`docs/testing/e2e-coverage-matrix.md:61-73`), but this round did not rerun authenticated browser tests against the public tunnel. The local stack audit independently found `tembus-admin` health 503, so shell 200 must not be interpreted as service health.

## Journey/endpoint matrix

| Surface | Case | Result | Evidence |
|---|---|---|---|
| Admin web | HTML shell reachable | PASS | public GET 200 |
| Admin web | authenticated login/2FA | NOT_RUN | no UAT credential/session supplied |
| Admin web | dashboard/users/courier review/orders/finance | NOT_RUN | no authenticated browser session |
| Admin web | experience/flags/release/audit routes | NOT_RUN current tunnel | historical local suite only |
| API | `/health` | PASS | public GET 200 JSON |
| API | unknown unauthenticated route | 401 | safe negative probe |
| API | authenticated 401/403/404/405 matrix | NOT_RUN | no actor tokens |
| API | customer→courier→merchant multi-party order | NOT_RUN | requires controlled synthetic actors and mutation |
| API | wallet/top-up/refund/provider callbacks | NOT_RUN | provider/money mutation deliberately not executed |

## Findings

### API-1 — Admin/API functional closure is NOT proven by public shell reachability (HIGH)
The admin HTML and API health endpoint are reachable, but the required feature-level E2E matrix (login, role boundaries, courier review, orders, finance, experience, audit, wallet and provider callbacks) was not executed on this commit/tunnel. Existing historical local E2E evidence cannot be promoted to current tunnel proof.

### API-2 — Admin service is unhealthy underneath the reachable shell (HIGH)
The infra audit verified `tembus-admin` `/health` returns 503 because storage probe writes under `/app/public/uploads/.health` fail with EACCES. Therefore admin web 200 is only a frontend shell result; backend readiness and upload-dependent functions remain FAIL/PARTIAL until volume ownership is fixed and `/health` returns 200.

### API-3 — Unauthenticated unknown routes are auth-first (MEDIUM)
The unknown API path returns 401 before route resolution. This may be an intentional security policy, but authenticated unknown-route 404 and method 405 behavior remain unverified. Do not call it a routing correctness PASS from this probe.

### API-4 — Multi-party and money-path proof remains open (CRITICAL release evidence gap)
No current three-party scenario was executed. The project contract requires wrong-actor/wrong-state/validation cases, cancellation and race behavior, provider webhook ordering/replay, notification/audit/ledger assertions. These remain NOT_RUN for this audit.

## Verdict

- **Admin web: PARTIAL/NOT READY.** Shell 200 and historical local Admin suite are positive controls; current authenticated tunnel journey and unhealthy admin backend prevent PASS.
- **API/multi-service: FAIL for release evidence.** Health endpoint is reachable, but feature/authz/money/multi-party E2E is NOT_RUN and current infra has an unhealthy admin service, absent Alertmanager and red HEAD CI.

## NOT_RUN / limitations

- Authenticated admin session, TOTP/2FA, role matrix: NOT_RUN; no credential guessed.
- Customer/courier/merchant synthetic multi-party API scenario: NOT_RUN.
- Provider OTP/payment/webhook delivery and refund settlement: NOT_RUN.
- k6/API regression and current Playwright run: NOT_RUN; the delegated auditor failed on quota before writing evidence.
- Production runtime/deployment: NOT_RUN; public tunnel maps local Docker stack.

## Claims table

| Claim | Label | Source |
|---|---|---|
| Admin public shell returns 200 | VERIFIED | `Invoke-WebRequest https://admin.bawain.my.id/` in this run |
| API `/health` returns 200 JSON | VERIFIED | `Invoke-WebRequest https://api.bawain.my.id/health` in this run |
| Unknown unauthenticated API path returns 401 | VERIFIED | safe public GET probe in this run |
| Historical Admin Chromium suite was 490 passed | VERIFIED (dated) | `docs/testing/e2e-coverage-matrix.md:61-73` |
| Current authenticated admin/API feature set passes via tunnel | NOT_RUN | no session; no current browser/API journey execution |
| Admin backend is healthy | FALSE | infra audit: `tembus-admin /health` 503 storage EACCES |
| Full multi-party money flow is proven | NOT_RUN | no current scenario execution |

**party_matrix:** NOT_RUN — no multi-party transition executed in this replacement audit.

**Overall Admin/API verdict: FAIL/PARTIAL, not release-ready.**

*Audit-only: no product code changed.*

## Failure handling

The delegated Admin/API auditor terminated with quota exhaustion and left no artifact. This report replaces it using direct public probes, existing dated E2E evidence and the independently verified live infra report; all missing authenticated behavior is explicitly NOT_RUN.

## Remediation priority

1. Restore admin storage ownership and verify `/health` 200 through the tunnel.
2. Provision approved UAT credentials and execute the admin role/2FA and API authz matrix.
3. Run synthetic three-party lifecycle scenarios with ledger, audit, notification and idempotency assertions.
4. Execute current Playwright/API regression and require CI green before changing readiness verdict.

**End.**
