# Coverage and CI gate integrity matrix (WP-31)

Audit date: 2026-12-30. Values below are copied from `ci/coverage-thresholds.json`; no floor or gate was changed.

## Configured floors

| Target | Metric | Baseline | Minimum | maxSkips | criticalFiles |
|---|---:|---:|---:|---:|---|
| backend/admin-service | lines | 47.2 | 46.9 | — | none |
| backend/ads-service | statement | 17.05 | 16.75 | 0 | none |
| backend/auth-service | statement | 22.86 | 22.56 | 0 | none |
| backend/datalake-worker | statement | 35.32 | 35.1 | 0 | none |
| backend/developer-platform-service | statement | 15.37 | 15.07 | 0 | none |
| backend/integration-gateway | statement | 29.08 | 28.78 | 1 | none |
| backend/merchant-service | statement | 20.84 | 20.54 | 0 | finance-report 36.84; ads-spend 35.38; enforcement 79.19 |
| backend/notification-service | statement | 53.78 | 53.48 | 0 | none |
| backend/order-service | statement | 38.77 | 38.47 | 8 | refund 48.63; settlement 45.68; wallet-ledger 58.5; payout-disbursement 36.24; dispatch 61.33; idempotency 83.2 |
| backend/payment-service | statement | 37.15 | 36.85 | 2 | wallet 25.43; ledger 94.14; disbursement 92.8; refund 64.19 |
| backend/pkg/logger | statement | 63.16 | 63.1 | 0 | none |
| backend/pkg/resilience | statement | 76.58 | 76.28 | 0 | none |
| backend/pkg/sentry | statement | 42.5 | 42.4 | 0 | none |
| backend/routing-service | statement | 31.25 | 30.95 | 0 | none |
| backend/search-service | statement | 18.83 | 18.53 | 5 | none |
| backend/support-ai-service | statement | 43.68 | 43.38 | 0 | none |
| frontend | lines | 13.2 | 12.9 | — | none |

Sources: `ci/coverage-thresholds.json:7-258`; ratchet and measurement metadata at `:2-6,267-285`.

## Excluded / non-instrumented targets

`admin-dashboard`, `merchant-web`, `landing-page`, `backend/api-gateway`, and `ml-service` are listed as excluded at `ci/coverage-thresholds.json:260-265`; the config gives reasons (E2E/contract/uninstrumented/python unittest).

## Gate implementation and canaries

- `scripts/ci/coverage-gate.mjs:152-178` counts skipped tests and enforces configured `maxSkips`; `:284-285` evaluates critical-file groups.
- `scripts/ci/coverage-gate.behavior.test.mjs:124-141` covers skips above/equal maxSkips and absence of canary input.
- `scripts/ci/critical-files.test.mjs` exercises missing patterns, low/high critical-file coverage.
- `scripts/ci/go-skip-count.test.mjs:2-6,81` tests skip counting used by the canary.
- These tests were not executed in this audit: canary behavior is **NOT_RUN**; CI workflow status is **NOT_RUN**.

## Ratchet integrity

`ci/coverage-thresholds.json:6` states floors may only move up; lowering requires evidence in `docs/task-evidence/DX-2026-003.md`. No ratchet file was edited by this task. The config records measured runs at `:267-285`, but those historical CI records were not independently re-fetched in this run.

## Claims table

| Claim | Label | Source |
|---|---|---|
| Current floors/maxSkips/criticalFiles | VERIFIED | `ci/coverage-thresholds.json` cited lines |
| Gate enforces maxSkips and criticalFiles | VERIFIED | `scripts/ci/coverage-gate.mjs:152-178,284-285` |
| Canary/mutation tests pass | NOT_RUN | no test execution in this audit |
| Current CI is green | NOT_RUN | no CI API/runtime query |

party_matrix: N/A — coverage gate inventory; no actor flow executed.
claims_table: PRESENT
