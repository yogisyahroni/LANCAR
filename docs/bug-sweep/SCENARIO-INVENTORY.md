# Multi-party scenario inventory (WP-30)

Audit date: 2026-12-30. Static inventory only; no scenario suite, mutation, race, webhook, or ledger run was executed.

## Infrastructure inventory

| Item | Evidence | Status |
|---|---|---|
| `make test-scenarios` target | `Makefile` search found no matching target | UNKNOWN/NOT_RUN — absence needs a positive-control-independent build/CI inventory before claiming missing |
| Actors helper | `backend/**/*scenario*` path inventory found no matching files | UNKNOWN/NOT_RUN — no actor helper was identified; search is not proof of non-existence |
| Scenario test files | `backend/**/*scenario*test.go` found no files | UNKNOWN/NOT_RUN |
| CI scenario job | No CI scenario job was inspected/executed in this audit | NOT_RUN |

## P0 flow coverage (AGENTS §15)

| Flow | Level 1 wrong actor/state/validation | Level 2 two-party state/races/cancellation | Level 3 three-party provider/admin/failure recovery | Mutation/ledger evidence |
|---|---|---|---|---|
| Ride (customer-courier-admin/payment webhook) | NOT_RUN | NOT_RUN | NOT_RUN | NOT_RUN |
| P2P/package (sender-courier-recipient-admin) | NOT_RUN | NOT_RUN | NOT_RUN | NOT_RUN |
| Food (customer-merchant-courier-admin) | NOT_RUN | NOT_RUN | NOT_RUN | NOT_RUN |
| Tire repair/towing (customer-provider/admin) | NOT_RUN | NOT_RUN | NOT_RUN | NOT_RUN |
| 3PL aggregator (customer/Tembus/3PL webhook/admin) | NOT_RUN | NOT_RUN | NOT_RUN | NOT_RUN |

No passing scenario claim is made. Static existence of ordinary unit/integration tests elsewhere does not prove the three-level multi-party requirements in AGENTS §15.

## Required follow-up gates

1. Identify or add a real actors helper that provisions multiple synthetic actors in a task-local Postgres DB.
2. Add/locate `make test-scenarios` and CI wiring; execute it and capture package results.
3. For each P0 flow, execute level 1/2/3 scenarios, including wrong actor/state, cancellation matrix, simultaneous accept/cancel races, duplicate/out-of-order webhooks, timeout/admin intervention, notification failure recovery, and ledger invariants.
4. Run at least one mutation per scenario to prove the test fails when a handler is broken.

## Claims table

| Claim | Label | Source |
|---|---|---|
| No scenario-named Go files were returned by the path inventory | VERIFIED | `glob backend/**/*scenario*test.go` and `glob backend/**/*scenario*` outputs |
| Makefile scenario target was not found by search | VERIFIED as search result; UNKNOWN as repository absence | `grep Makefile` output; positive-control/AST inventory not run |
| P0 flows pass level 1/2/3 | NOT_RUN | no scenarios executed |
| Mutation/race/webhook/ledger checks pass | NOT_RUN | no checks executed |

party_matrix: NOT_RUN — no multi-party scenarios executed; matrix above records all P0 flows as NOT_RUN.
claims_table: PRESENT
