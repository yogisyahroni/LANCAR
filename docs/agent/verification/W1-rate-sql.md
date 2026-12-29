# VERIFY W1 rate-limit / SQL artifacts — WP-14 / WP-15

- Date: 2026-12-30
- Result: **PASS for artifact quality and local gates; runtime/database coverage remains explicitly NOT_RUN.**

## Commands rerun

| Command | Result |
|---|---|
| `python scripts/tasks/validate_task_evidence.py` | PASS, exit 0 (`TASK EVIDENCE GATE PASSED`; pre-existing warnings only) |
| `git diff --check` | PASS, exit 0 |

## Claims spot-check

### WP-14

`docs/bug-sweep/RATE-LIMIT-MATRIX.md` contains an endpoint inventory with exact file/line sources for OTP, login/registration, general API, tracking, public endpoints, order creation, uploads, payment webhooks, and waitlist (lines 5-18). Claims table (lines 32-40) correctly labels source-backed controls VERIFIED, admin edit surface UNKNOWN, and no invented limits. It explicitly records Retry-After/metrics gaps and runtime NOT_RUN (lines 20-30, 42-48).

`docs/task-evidence/WP-14.md` confirms acceptance criteria and preserves runtime/provider checks as NOT_RUN (lines 11-18, 48-62).

### WP-15

`docs/bug-sweep/REPO-SMOKE-ALL.md` correctly records backend-root `go test ./...` as no-package failure, classifies all per-module smoke/database/provider checks NOT_RUN, and cites exact SQL/PREPARE/index locations (`google_auth_repository.go:308-312`, merchant document files `:27-31` / `postgres_merchant_repository.go:523-527`, developer store `:486`). Claims table lines 43-51 avoids any green/zero-failure claim.

`docs/task-evidence/WP-15.md` independently preserves PARTIAL status and exact command outcomes (lines 49-65), with claims table lines 67-74 marking smoke suites and DB/provider behavior UNKNOWN/NOT_RUN.

## Remaining UNKNOWN / NOT_RUN

- WP-14: effective deployed limits, gateway Retry-After runtime behavior, complete payment handler attachment, metrics for non-public limiters, and operator/admin edit API/UI remain unproven.
- WP-14: Redis outage behavior and runtime 429 checks are not executed here.
- WP-15: per-module repository smoke suites were not successfully executed; real PostgreSQL PREPARE, migrations, index catalog inspection, and provider checks remain NOT_RUN.
- No assertion of zero rate-limit or SQL failures is made.

## Claims table

| Claim | Label | Source |
|---|---|---|
| Required evidence validator passes | VERIFIED | command rerun above, exit 0 |
| Whitespace gate passes | VERIFIED | `git diff --check`, exit 0 |
| WP-14 endpoint inventory and source citations are present | VERIFIED | `RATE-LIMIT-MATRIX.md:5-18` |
| WP-14 limits are source values, not invented thresholds | VERIFIED | `RATE-LIMIT-MATRIX.md:1-3,32-40` |
| WP-15 SQL findings cite exact file/line sources | VERIFIED | `REPO-SMOKE-ALL.md:32-37,43-51` |
| WP-15 repository tests are green | UNKNOWN / NOT_RUN | `REPO-SMOKE-ALL.md:39-41,50-51` |
| Runtime rate-limit/Retry-After behavior is proven | NOT_RUN | `RATE-LIMIT-MATRIX.md:42-48,62-68` |

## Party matrix

`N/A — source/documentation audits; no multi-actor state transition or money-flow scenario executed.`

No implementation files were changed; only this verification report was written.
