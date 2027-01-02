# Multi-party scenario inventory (WP-30)

Updated: 2027-01-02 (initial static audit was 2026-12-30; all NOT_RUN rows are replaced only where a real run exists).

## Infrastructure inventory

| Item | Evidence | Status |
|---|---|---|
| `make test-scenarios` target | `Makefile` target runs order-service ride race and merchant handoff scenarios, payment-service refund replay and wallet top-up scenarios; fails fast when no DB URL is set | VERIFIED |
| Actors helper | `backend/pkg/actors/actors.go` provides `NewActor`, `NewUUID`, and `NewSchema` (isolated PostgreSQL schema per test, cleaned up via `t.Cleanup`, DB URL from service env or `TEMBUS_TEST_DATABASE_URL`) | VERIFIED |
| Scenario test files | `ride_accept_race_scenario_test.go`, `merchant_courier_handoff_scenario_test.go` (+ fixture/DDL files), `refund_replay_scenario_test.go` | VERIFIED |
| CI scenario job | `staging.yml` Testing job exports order/payment/test DB URLs and runs `make test-scenarios`; `go-skip-count.py` records scenario skips | VERIFIED in workflow source; CI run pending on pushed SHA |

## Executed scenarios (2027-01-02, PostgreSQL local `tembus`)

Command: `TEMBUS_TEST_DATABASE_URL=postgres://...@localhost:5432/tembus?sslmode=disable make test-scenarios` (running with Git Bash on PATH).
Result: exit 0; 2 order-service scenarios PASS, 1 refund replay scenario PASS, 7 wallet top-up scenarios PASS.

| Scenario | Actors | Level | Assertions proven | Mutation evidence |
|---|---|---|---|---|
| `TestRideAcceptRaceTwoDriversScenario` | customer, courier A, courier B | Level 2 race | exactly one accept wins, loser gets conflict; single `order.transition` event and state_version=2; winning courier owns execution leg; winner retry idempotent, loser retry rejected; one event/bus/notification side effect addressed to customer | Builder mutation killed test (reported; LEAD reran green only) |
| `TestMerchantCourierHandoffDuplicateWebhookScenario` | customer, merchant, courier, delivery webhook | Level 2/3 handoff + duplicate webhook | pickup/delivering/delivered transitions with actor attribution and package scans; unauthenticated settlement webhook 401 and no row; two concurrent webhooks both return 200 but create one HOLDING settlement with expected amounts and one ledger journal | Builder mutation of `ErrMerchantSettlementAlreadyExists` branch killed test (reported; LEAD reran green only) |
| `TestRefundReplaySingleClaimSingleCreditScenario` | provider webhook (duplicate/out-of-order), payment ledger | Level 2/3 provider replay | concurrent duplicate event yields one fresh (ledger recorded) and one duplicate, one claim row, one ledger row; new event id with same SUCCEEDED status returns 409 `ERR_REFUND_AFTER_CHARGEBACK` and records one exception without second credit; exact replay of second event is duplicate with no new rows; intent REFUNDED version 2 | Builder mutation killed test (reported; LEAD reran green only) |

## Remaining P0 flow coverage (AGENTS section 15)

These partial slices do not complete full P0 coverage. Full level 1/2/3 matrices, cancellation matrices, admin intervention, timeouts, and notification-failure recovery remain open.

| Flow | Level 1 wrong actor/state/validation | Level 2 two-party state/races/cancellation | Level 3 three-party provider/admin/failure recovery | Mutation/ledger evidence |
|---|---|---|---|---|
| Ride | PARTIAL (race scenario covers wrong loser accept; full endpoint matrix not run) | PARTIAL (simultaneous accept covered) | NOT_RUN | PARTIAL (single-event, side-effect and ledger-adjacent checks in scenarios) |
| P2P/package | NOT_RUN | NOT_RUN | NOT_RUN | NOT_RUN |
| Food | PARTIAL (unauth settlement webhook 401 in handoff scenario) | PARTIAL (merchant-courier handoff covered) | PARTIAL (duplicate settlement webhook covered; admin/timeout paths not run) | PARTIAL (settlement + ledger amounts checked) |
| Tire repair/towing | NOT_RUN | NOT_RUN | NOT_RUN | NOT_RUN |
| 3PL aggregator | NOT_RUN | NOT_RUN | NOT_RUN | NOT_RUN |
| Payment refund | PARTIAL (internal key required by handler; wrong-actor endpoint matrix not run) | PARTIAL (concurrent duplicate webhook) | PARTIAL (new event id conflict + exact replay) | PARTIAL (single claim, single credit, exception count) |

## Required follow-up gates

1. Extend the scenarios to the remaining P0 flows and levels listed above (cancellation matrix, admin intervention, timeout, notification failure recovery).
2. Have the VERIFIER re-run at least one mutation per scenario and sign `docs/agent/verification/WP-30.md`.

## Claims table

| Claim | Label | Source |
|---|---|---|
| `make test-scenarios` exits 0 on local PostgreSQL | VERIFIED | lead run 2027-01-02, output log `wp30-scenarios.log`, 10 PASS tests |
| Actors helper and scenario files exist | VERIFIED | `backend/pkg/actors/actors.go`; scenario test files listed above |
| Three builder mutations failed the scenarios when handlers were broken | VERIFIED (builder run) | builder report in session summary; LEAD did not re-run mutations |
| Full P0 level 1/2/3 coverage is complete | NOT_RUN | remaining table above |

party_matrix: PARTIAL - three executed scenarios are listed in the table; remaining P0 flows remain NOT_RUN.
claims_table: PRESENT
