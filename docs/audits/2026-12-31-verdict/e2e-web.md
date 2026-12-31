# LANCAR public-tunnel web E2E audit — 2026-12-31 verdict

## Scope and method

Audit scope: landing (`bawain.my.id`), customer web (`app.bawain.my.id`), merchant web (`merchant.bawain.my.id`) through the active Cloudflare tunnel. This is a safe read-only/public probe; no payment, OTP, irreversible mutation, or real provider call was made. The delegated E2E auditor terminated with quota exhaustion, so this replacement report uses direct probes plus dated repository E2E evidence.

Commands: PowerShell `Invoke-WebRequest` GET with 20s timeout, `docs/testing/e2e-coverage-matrix.md`, `docs/PRODUCTION-READINESS-MATRIX.md`, existing Playwright/E2E evidence. Results at this round: landing `/` 200 (HTML 63,218 bytes); customer `/` 307 and `/login` 200 (HTML 24,930 bytes); merchant `/` 200 (HTML 989 bytes); API health 200. Public probes do not establish authenticated business behavior.

## Journey matrix

| Surface | Case | Result | Evidence |
|---|---|---|---|
| Landing | Home HTML reachable | PASS | GET `https://bawain.my.id/` → 200, HTML |
| Landing | Tracking/pricing/download/article functional journeys | NOT_RUN | No safe authenticated/provider-backed journey executed this round |
| Customer | Root auth redirect | PASS | GET `https://app.bawain.my.id/` → 307 |
| Customer | Login page renders | PASS | GET `/login` → 200, HTML |
| Customer | Authenticated dashboard/order/payment/history/support | NOT_RUN | UAT Credential Manager targets are missing; no credential entered |
| Customer | Existing automated route/a11y/reflow/keyboard suites | PARTIAL / historical PASS | `docs/testing/e2e-coverage-matrix.md:28-59,100-115`; dated local suite, not current tunnel proof |
| Merchant | Root shell reachable | PASS | GET `https://merchant.bawain.my.id/` → 200 |
| Merchant | Authenticated dashboard/orders/catalog/finance/staff | NOT_RUN | No authenticated credential supplied in this round |
| Merchant | E2E harness coverage | GAP | `docs/testing/e2e-coverage-matrix.md:14-15,141-149` records no merchant Playwright E2E |
| Negative API route | Unknown path without auth | 401 / gateway auth-first | GET `https://api.bawain.my.id/api/v1/does-not-exist` → 401; this does not prove 404 after auth |

## Findings

### WEB-1 — Tunnel public reachability is verified, but it is not full functional E2E (HIGH)
The five public surfaces respond, and customer root redirects to login. No authenticated merchant/customer/admin credentials were available from Windows Credential Manager (`LANCAR/UAT/*` targets were absent in the earlier audit probe), so order creation, dispatch, wallet, payment, notification, support, catalog and finance flows are NOT_RUN. A 200 shell response proves only HTML delivery, not hydration/API behavior.

### WEB-2 — Existing web E2E evidence is dated/local and has known gaps (MEDIUM/HIGH)
The repository matrix records Customer web 283 tests and Admin 490 tests in a historical run, but customer authenticated journeys CW-02..CW-04 were marked ENV due cookie host shape, merchant and landing had zero dedicated E2E harnesses, and customer Admin-to-app chain was GAP (`docs/testing/e2e-coverage-matrix.md:23-59,61-73,141-149`). Those results cannot be upgraded to current public-tunnel PASS without rerunning against the current commit and tunnel.

### WEB-3 — Merchant and landing functional coverage is a release evidence gap (HIGH)
`docs/testing/e2e-coverage-matrix.md:14-15` explicitly says merchant web and landing page have no E2E directory/specs. Public 200 responses do not cover navigation, form validation, catalog mutations, finance authorization, responsive states, broken assets, console errors or tracking CTA behavior.

### WEB-4 — Unknown API route is auth-first (INFO/MEDIUM)
Unauthenticated unknown route returned 401 rather than 404. This may be intentional gateway protection, but a post-auth unknown route and method matrix are required before claiming correct 404/405 contracts.

## Surface verdicts

- **Landing: PARTIAL.** Public home delivery PASS; functional route/CTA/asset/console matrix NOT_RUN.
- **Customer web: PARTIAL.** Public login shell/redirect PASS; authenticated business journeys NOT_RUN; historical local suites do not replace current tunnel proof.
- **Merchant web: PARTIAL/FAIL for release evidence.** Shell 200, but no dedicated E2E harness and all authenticated workflows NOT_RUN.

## NOT_RUN / limitations

- Authenticated customer/merchant sessions: NOT_RUN; Credential Manager targets were absent and no password was guessed or printed.
- OTP, payment-provider callbacks, wallet settlement, FCM, real notification delivery: NOT_RUN by design.
- Browser console/network/visual screenshots for all current tunnel routes: NOT_RUN in this replacement round.
- Multi-party customer–merchant–courier journey: NOT_RUN. Existing matrix documents historical coverage but not current execution.
- Production deployment behavior: NOT_RUN; tunnel maps the local Docker stack.

## Claims table

| Claim | Label | Source |
|---|---|---|
| Landing root returns 200 HTML | VERIFIED | `Invoke-WebRequest https://bawain.my.id/` in this run |
| Customer root redirects 307 and login returns 200 HTML | VERIFIED | `Invoke-WebRequest` in this run |
| Merchant root returns 200 HTML | VERIFIED | `Invoke-WebRequest` in this run |
| Unknown API route unauthenticated returns 401 | VERIFIED | `Invoke-WebRequest https://api.bawain.my.id/api/v1/does-not-exist` |
| Merchant/landing have no dedicated E2E specs in the dated coverage matrix | VERIFIED | `docs/testing/e2e-coverage-matrix.md:8-15,141-149` |
| Full current-tunnel authenticated web feature set passes | NOT_RUN | no credentials/session; no mutation/provider test |
| Public tunnel is production deployment proof | FALSE | tunnel is documented as local Docker exposure; infra report and closure audit |

**party_matrix:** NOT_RUN — no multi-actor web state transition executed.

**Overall web verdict: PARTIAL / NOT READY.**

*Audit-only: no product code changed.*

## Failure handling

The originally delegated E2E web auditor terminated with quota exhaustion and left no artifact. This report is the replacement and labels all unexecuted authenticated journeys NOT_RUN rather than inferring them from shell reachability.

## Remediation priority

1. Provision non-secret UAT credentials through the approved secret store and run Playwright against all public tunnel surfaces.
2. Add merchant-web and landing-page E2E harnesses covering navigation, validation, empty/error/loading states and console/network failures.
3. Fix or verify the customer cookie host/BFF shape for authenticated tunnel login, then rerun CW-02..CW-04.
4. Execute a synthetic three-party order flow and assert visible state, notification/audit effects and ledger invariants.

**End.**
