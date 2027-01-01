---
task_id: PAYMENT-INTENT-EXPIRY-WORKER
status: PARTIAL

reality_2026_003: PARTIAL
reality_2026_011: PASS

implementation_ref: "commit 7af076e287cf96efb517f91123002421fe2c9dab (payment intent expiry worker, TTL config, due-expiry index); base 44f32a6b1eab83b561058ed8803a6112534cb835"

tests: PASS
integration: PASS
e2e: N/A
e2e_na_reason: "No UI or browser flow changed. The worker and handler run on real PostgreSQL through repository, service, and handler tests; public payment intent API shape is unchanged."
migration: PASS
migration_na_reason: ""
observability: PARTIAL
security_privacy: PASS
rollback_recovery: PASS

task_scope_external_proof_required: false
external_runtime_validation: NOT_RUN
release_readiness: NOT_RUN
release_followups: "Expiry sweep count metric and alerting, plus independent VERIFIER sign-off and owner review-queue clearance before production."

unproven_requirements: "Independent VERIFIER signature in docs/agent/verification/PAYMENT-INTENT-EXPIRY-WORKER.md is not present; expiry-count metric/alerting not added; LEAD acknowledgement for shared-table migration pending per section 14.9."
known_blockers: "NONE for local scope; independent verification, LEAD migration ack, and owner production review clearance pending."
locally_actionable_remaining: "NONE in builder scope for this item; implementation, tests, evidence, review-queue entry, and handoff are complete. Remaining steps belong to VERIFIER, LEAD, and OWNER."
blocker_resolution_attempts: NONE
unblock_condition: "LEAD acknowledges shared-table migration via docs/agent/handoff/20270101T1455Z-opencode-to-lead.md; VERIFIER writes PASS in docs/agent/verification/PAYMENT-INTENT-EXPIRY-WORKER.md; owner reviews docs/agent/review-queue/2027-01-01-payment-intent-expiry-worker.md before production."
owner_action_required: true
owner_action_summary: "Owner must clear the [REVIEW:money] [REVIEW:migration] review-queue entry before production after independent VERIFIER sign-off; expiry count alerting remains release follow-up."
verification_after_unblock: "Re-run payment-service full suite and expiry repository/integration tests on real PostgreSQL, goose up/down/up on a fresh database, go vet, line budget, and config_doctor tests; verify review-queue diff."
dependency_chain_blocked: false
next_eligible_task: "Other local payment gateway gaps remain (CreateTopUp orphan invoice ordering, wallet PENDING expiry, legacy callback event-id idempotency, payment intent provider assignment); PAYPLAT-2026-008 settlement reconciliation still needs vendor access."

party_matrix: PASS
claims_table: PRESENT

skills_used: "Repo project profile and global contract; ponytail full for minimal diff; antislop not applicable (no UI)."
standards_applied: "OWASP ASVS style input validation and fail-closed error handling; server-authoritative payment state and idempotency invariants from AGENTS.md and repo contracts; no external standard version fetched online this run."
standards_unverified: "No regulatory or external standard version was verified online in this run; 1800 second TTL fallback is marked UNVERIFIED business policy, not a regulatory value."
domain_assumptions: "PAYMENT_INTENT_TTL_SECONDS fallback 1800 seconds (30 minutes) is UNVERIFIED product policy; 86400 second upper bound is structural safety cap, not business policy; worker defaults 60 seconds and batch 100 are ILLUSTRATIVE operational settings exposed via env."

updated_at: 2027-01-01
---

# Evidence - PAYMENT-INTENT-EXPIRY-WORKER

Label legend: VERIFIED (observed in this run with source), INFERRED, ASSUMED, UNKNOWN.

## Scope Implemented

- Payment intents whose `expires_at` passed and are still in `CREATED`, `REQUIRES_ACTION`, `PROCESSING`, or `UNKNOWN` now move to `EXPIRED` through `PostgresPaymentIntentRepository.ExpireDue` in one SQL statement: CTE selects due rows ordered by `expires_at` with `LIMIT` and `FOR UPDATE SKIP LOCKED`, updates state plus `version = version + 1` and `updated_at`, and inserts a `payment_intent_events` row with `event_id = 'system-expiry'`, `source = 'reconciliation'`, raw and normalized status `EXPIRED` in the same statement. Terminal and `AUTHORIZED` states are excluded because `canTransitionPaymentIntent` does not allow `AUTHORIZED -> EXPIRED`.
- Provider raw status on the intent row is preserved (`provider_raw_status` is not touched by expiry), and state plus event commit or roll back atomically.
- Late provider callbacks after expiry take the existing `ApplyEvent` terminal path and record a deduped `LATE_TERMINAL_CALLBACK` exception without reviving or crediting the intent.
- Background worker `PaymentIntentExpiryWorker` runs one sweep at start and then on a ticker. Failed sweeps log `payment_intent_expiry_sweep_failed` and the next tick continues. Interval and batch are configured by `PAYMENT_INTENT_EXPIRY_INTERVAL_SECONDS` (default 60, max 3600) and `PAYMENT_INTENT_EXPIRY_BATCH` (default 100, max 1000); invalid values fall back to defaults. The worker is started in `backend/payment-service/cmd/api/main.go:187` after provider registry validation.
- Payment intent creation TTL now reads `PAYMENT_INTENT_TTL_SECONDS` through `handler.paymentIntentTTL()` with fallback 1800 seconds and accepted range 1..86400; invalid values fall back. `Create` uses `now.Add(paymentIntentTTL())`.
- Migration `database/migrations/20270101144930_payment_intent_expiry_index.sql` adds partial index `idx_payment_intents_due_expiry ON payment_intents(expires_at) WHERE state IN ('CREATED','REQUIRES_ACTION','PROCESSING','UNKNOWN')` and drops it on Down.
- Environment pass-through and documentation added: `.env.example`, `.env.production.example`, `docker-compose.yml`, `docker-compose.prod.yml`, `scripts/config_doctor.py` (3 optional `payment_live` rules with ranges), `scripts/test_config_doctor.py`, `docs/CONFIG-VARIABLES.md`.

## Files Changed

- Repository: `backend/payment-service/internal/repository/postgres_payment_intent_expiry.go` (52 lines).
- Service: `backend/payment-service/internal/service/payment_intent_expiry.go` (100 lines).
- Handler: `backend/payment-service/internal/handler/payment_intent_ttl.go` (29 lines), `payment_intent_handler.go` (uses TTL, 149 lines).
- Wiring: `backend/payment-service/cmd/api/main.go` (imports `context`, starts worker, 284 lines).
- Tests: `backend/payment-service/internal/repository/payment_intent_expiry_integration_test.go` (248 lines), `internal/service/payment_intent_expiry_test.go` (89 lines), `internal/handler/payment_intent_ttl_test.go` (57 lines).
- Migration: `database/migrations/20270101144930_payment_intent_expiry_index.sql` (9 lines).
- Config/docs: `.env.example`, `.env.production.example`, `docker-compose.yml`, `docker-compose.prod.yml`, `scripts/config_doctor.py` (215 lines), `scripts/test_config_doctor.py` (264 lines), `docs/CONFIG-VARIABLES.md`.
- Process: `docs/agent/claims/PAYMENT-INTENT-EXPIRY-WORKER.md`, `docs/agent/review-queue/2027-01-01-payment-intent-expiry-worker.md`, `docs/agent/handoff/20270101T1455Z-opencode-to-lead.md`, `docs/agent/handoff/20270101T1455Z-opencode-to-verifier.md`, `docs/agent/REVIEW-DIGEST.md`.

## Cross-Layer Impact Map

| Surface | Decision | State | Evidence / Reason |
|---|---|---|---|
| Database | MUST_CHANGE | VERIFIED | Migration `20270101144930_payment_intent_expiry_index.sql` adds a partial index only; goose up/down/up on a fresh temporary database exited 0, index present after up, absent after down, present again after second up; temp database dropped. No columns, constraints, or data changed. |
| Backend / API (payment-service) | MUST_CHANGE | VERIFIED | `ExpireDue` repository, worker in `main.go:187`, TTL in `payment_intent_handler.go:91`; full payment-service suite pass=322 skip=2 fail=0. |
| Admin service read API | NO_IMPACT | VERIFIED | `backend/admin-service/src/controllers/platformOperations.controller.ts:64-84` `listPaymentIntents` only filters `pi.state = $1` without a state whitelist, so `EXPIRED` rows are returned like any other state. |
| Admin dashboard | NO_IMPACT | VERIFIED | `admin-dashboard/src/pages/PlatformOperations.tsx:59-60` renders `item.state` and `event.normalized_state` verbatim; no enum or status map to update. |
| Customer web / merchant web / landing page | NO_IMPACT | VERIFIED | Search over `frontend`, `merchant-web`, and `landing-page` for `payment-intents` and `payment intent` returned no payment intent state consumer. |
| Android / iOS | NO_IMPACT | VERIFIED | No iOS target directory exists. Android search only matched `RoadsidePaymentIntent` in `android-app-customer`, a roadside aftercare model not backed by payment-service `payment_intents`. |
| Notifications | NO_IMPACT | VERIFIED | Search in `backend/notification-service` for `payment_intent` returned no matches; no notification trigger added. |
| Config / flags / env | MUST_CHANGE | VERIFIED | Three env vars added to `.env.example`, `.env.production.example`, both compose files (verified present via YAML parse), `config_doctor.py` rules, and `docs/CONFIG-VARIABLES.md`; `docker compose config --quiet` dev exit 0, prod with dummy required vars exit 0; `python scripts/test_config_doctor.py` passed. |
| Observability | FOLLOW_UP | - | Worker logs `payment_intent_expiry_sweep_failed` and `payment_intent_expiry_swept`; sweep count metric and alert recorded as release follow-up. |
| Security / privacy | MUST_CHANGE | VERIFIED | Expiry query is parameterized, bounded by validated batch limit and UTC time; env parsing rejects non-positive/out-of-range values; no PII or secrets in logs; migration is additive and reversible. |
| Docs / contracts | NO_IMPACT | VERIFIED | `docs/api/payment-service.openapi.json` and `docs/api/admin-service.openapi.json` do not define a payment intent state enum (checked around line 8865 for admin list response); column list in `docs/CONFIG-VARIABLES.md` updated. |
| Tests | MUST_CHANGE | VERIFIED | Targeted repository/service/handler tests pass; full payment-service suite pass=322 skip=2 fail=0; skips are pre-existing env-gated staging tests. |

change_type: BEHAVIORAL

backward_compatibility: "No wire contract or table column change. Overdue intents that previously stayed non-terminal now become `EXPIRED`, which clients reading payment intent state will observe; no consumer in this repository has a closed state whitelist or enum that rejects unknown states. Migration is additive (index only) and reversible. Late provider callbacks after expiry return the existing terminal handling path with durable exception recording, already proven in PAYMENT-CALLBACK-EXCEPTIONS."

rollout_order: "Apply migration `20270101144930_payment_intent_expiry_index.sql`, then deploy payment-service with worker enabled; no other service needs a coordinated release. Review-queue clearance and VERIFIER sign-off required before production."

sibling_tasks: "PAYPLAT-2026-008 remains blocked on provider settlement access; PAYMENT-CALLBACK-EXCEPTIONS remains PARTIAL awaiting independent VERIFIER; other local payment gateway gaps tracked separately."

follow_ups_for_owner: "Clear review-queue entry 2027-01-01-payment-intent-expiry-worker.md before production after VERIFIER sign-off; acknowledge shared-table migration handoff; schedule expiry-count alerting; confirm 1800 second TTL as product policy."

## Party Matrix

| Scenario | Actors | Assertions | Result | Command |
|---|---|---|---|---|
| Due non-terminal intents expire and late success is retained | Expiry worker, provider callback, admin exception queue | Sweep expires `CREATED`, `REQUIRES_ACTION`, `PROCESSING`, `UNKNOWN` due rows with version 2 and one `system-expiry` reconciliation event each; future and `PAID` rows untouched; original `provider_raw_status` preserved; late `PAID` callback leaves state `EXPIRED` and records one `LATE_TERMINAL_CALLBACK` exception; replay adds no row | PASS | `go test ./internal/repository -run TestExpireDuePaymentIntentsTransitionsOnlyDueNonTerminalIntents -v -count=1` |
| Batch limit | Expiry worker, database | With 3 due rows and limit 2, only 2 expire; remaining row stays non-terminal with 0 events | PASS | `go test ./internal/repository -run TestExpireDuePaymentIntentsRespectsBatchLimit -v -count=1` |
| Concurrent row lock | Expiry worker, concurrent database transaction | Row locked by another transaction is skipped by `SKIP LOCKED`; after lock release the next sweep expires it with one event | PASS | `go test ./internal/repository -run TestExpireDuePaymentIntentsSkipsRowsLockedByAnotherTransaction -v -count=1` |
| Event write failure | Expiry worker, database constraint | When event insert fails, state update rolls back: intent stays `CREATED`, version 1, 0 events | PASS | `go test ./internal/repository -run TestExpireDuePaymentIntentsRollsBackWhenEventWriteFails -v -count=1` |
| Worker loop resilience | Background worker, database failure | First sweep error is logged and the next tick still sweeps; context cancel stops the loop; missing repository returns error | PASS | `go test ./internal/service -run TestPaymentIntentExpiry -v -count=1` |
| Worker env bounds | Configuration | Unset, valid, zero, negative, non-numeric, and above-max values resolve to documented defaults or configured values | PASS | `go test ./internal/service -run TestPaymentIntentExpiry -v -count=1` |
| Configured TTL on create | Customer create payment intent API, config | Unset and invalid `PAYMENT_INTENT_TTL_SECONDS` fall back to 1800 seconds; configured 120 seconds produces `expires_at` 120 seconds after creation | PASS | `go test ./internal/handler -run 'TestPaymentIntentTTL|TestCreatePaymentIntentUsesConfiguredExpiryWindow' -v -count=1` |

## Money Invariant Checks

- Expiry never credits, refunds, or changes any balance or ledger entry; it only moves non-terminal intent state to `EXPIRED` and writes one reconciliation event atomically.
- State update and event insert are one SQL statement, so an event failure rolls back the state change (asserted in rollback test).
- `version` increments once per expiry; replay or repeated sweep finds no due non-terminal row and changes nothing.
- `AUTHORIZED` intents are not expired because the state machine does not allow `AUTHORIZED -> EXPIRED`; terminal intents are excluded by the query whitelist.
- Late provider success after expiry cannot revive or credit the intent; it is recorded as `LATE_TERMINAL_CALLBACK` through the existing durable exception path.

## Commands / Checks Run

```text
cd backend/payment-service
go test ./... -count=1 -json (TEMBUS_TEST_DATABASE_URL=<local PostgreSQL>)
-> go_test_exit=0
-> tests pass=322 fail=0 skip=2
-> failed_tests=[]; failed_packages=[]
-> skips are pre-existing env-gated TestCompensationGuardAgainstStagingPostgres and
   TestPaymentIntentAndRefundIdempotencyAgainstStagingSchema

go test ./internal/repository -run TestExpireDuePaymentIntents -count=1 -v
-> 4 PASS: transitions only due non-terminal intents (including late callback),
   batch limit, skips locked rows, rolls back when event write fails
-> ok tembus/payment-service/internal/repository 1.636s

go test ./internal/service -run TestPaymentIntentExpiry -count=1 -v
-> PASS TestPaymentIntentExpiryWorkerSweepsContinuesAfterErrorAndStops,
   PASS TestPaymentIntentExpiryWorkerRejectsMissingRepository
-> ok tembus/payment-service/internal/service 1.340s

go test ./internal/handler -run 'TestPaymentIntentTTL|TestCreatePaymentIntentUsesConfiguredExpiryWindow' -count=1 -v
-> PASS TestPaymentIntentTTLReadsConfiguredSecondsAndFallsBack (8 subtests),
   PASS TestCreatePaymentIntentUsesConfiguredExpiryWindow
-> ok tembus/payment-service/internal/handler 1.404s

go vet ./...
-> exit 0

golangci-lint run --default=none --enable=errcheck --max-same-issues=0 --max-issues-per-linter=0 ./...
-> 0 issues (CI first reported unchecked locker.Close at payment_intent_expiry_integration_test.go:180;
   fixed to defer func() { _ = locker.Close() }() and targeted repository test re-run 4 PASS)

migration check on fresh temporary PostgreSQL database (local):
goose -dir database/migrations postgres <temp-db-url> up
-> exit 0; idx_payment_intents_due_expiry present with predicate on the four states
goose -dir database/migrations postgres <temp-db-url> down
-> exit 0; index count 0
goose -dir database/migrations postgres <temp-db-url> up
-> exit 0; temp database dropped afterwards

cd repo root
bash scripts/check-line-budget.sh
-> exit 0: OK: 3252 tracked code files within budget (515 baselined).
python scripts/test_config_doctor.py
-> all config_doctor tests passed
python scripts/review_digest.py
-> rewritten; python scripts/review_digest.py --check -> exit 0
docker compose config --quiet
-> dev exit 0; prod with 38 dummy required vars exit 0
git diff --check
-> exit 0
```

## Claims Table

| Claim | Label | Source |
|---|---|---|
| Expiry updates only due non-terminal states and inserts the `system-expiry` reconciliation event in one statement | VERIFIED | `backend/payment-service/internal/repository/postgres_payment_intent_expiry.go:10-34`; `TestExpireDuePaymentIntentsTransitionsOnlyDueNonTerminalIntents` PASS |
| Expiry preserves `provider_raw_status` and bumps version exactly once | VERIFIED | `postgres_payment_intent_expiry.go:22-27`; assertions in `payment_intent_expiry_integration_test.go:60-84` PASS |
| Concurrent row lock is skipped via `FOR UPDATE SKIP LOCKED` and the skipped row expires on the next sweep | VERIFIED | `postgres_payment_intent_expiry.go:19`; `TestExpireDuePaymentIntentsSkipsRowsLockedByAnotherTransaction` PASS |
| Event insert failure rolls back the state change | VERIFIED | `payment_intent_expiry_integration_test.go:228` PASS |
| Late provider success after expiry stays `EXPIRED` and records one `LATE_TERMINAL_CALLBACK` exception | VERIFIED | `payment_intent_expiry_integration_test.go:96-135`; `postgres_payment_intent_repository.go:108-130` PASS |
| Worker sweeps at start, continues after sweep error, stops on context cancel, and bounds env config | VERIFIED | `backend/payment-service/internal/service/payment_intent_expiry.go:31-100`; `TestPaymentIntentExpiryWorkerSweepsContinuesAfterErrorAndStops` PASS |
| Worker is started in payment-service main after provider registry setup | VERIFIED | `backend/payment-service/cmd/api/main.go:187` |
| Create payment intent TTL reads `PAYMENT_INTENT_TTL_SECONDS`, validates 1..86400, falls back to 1800 seconds | VERIFIED | `backend/payment-service/internal/handler/payment_intent_ttl.go:8-29`, `payment_intent_handler.go:91`; handler tests PASS |
| Migration adds only the partial index and is reversible | VERIFIED | `database/migrations/20270101144930_payment_intent_expiry_index.sql:1-9`; goose up/down/up exit 0 on fresh temp database |
| Env vars are present in examples, composes, config doctor, and config docs; config doctor tests pass | VERIFIED | `.env.example:169-174`, `.env.production.example:110-115`, `docker-compose.yml`, `docker-compose.prod.yml`, `scripts/config_doctor.py:100-102`, `scripts/test_config_doctor.py`; `python scripts/test_config_doctor.py` pass; YAML parse True True |
| Admin read API and dashboard handle `EXPIRED` without changes; no other consumer requires update | VERIFIED | `backend/admin-service/src/controllers/platformOperations.controller.ts:64-84`; `admin-dashboard/src/pages/PlatformOperations.tsx:59-60`; searches over frontend/merchant-web/landing-page/notification-service and Android models |
| Full payment-service suite passes on real PostgreSQL with 2 pre-existing env-gated skips | VERIFIED | `go test ./... -count=1 -json` output pass=322 fail=0 skip=2 |
| Line budget, config doctor tests, and payment-service errcheck ratchet pass | VERIFIED | `bash scripts/check-line-budget.sh` exit 0; `python scripts/test_config_doctor.py` pass; `golangci-lint run --default=none --enable=errcheck --max-same-issues=0 --max-issues-per-linter=0 ./...` exit 0 (0 issues) |
| Independent verification, LEAD shared-table migration acknowledgement, and review-queue clearance | NOT_RUN | No `docs/agent/verification/PAYMENT-INTENT-EXPIRY-WORKER.md`; pending handoffs `20270101T1455Z-opencode-to-lead.md` and `20270101T1455Z-opencode-to-verifier.md` |

## Reality Gate Evaluation

- REALITY-2026-003 (evidence-based DoD): PARTIAL. Local implementation, unit/service/integration tests on real PostgreSQL, migration up/down/up, config plumbing, cross-layer inspection, and review-queue filing are complete; independent VERIFIER signature and LEAD migration acknowledgement are still pending per team protocol.
- REALITY-2026-011 (no fake completeness): PASS. Status remains PARTIAL; staging CI, production behavior, and provider sandbox outcomes are not claimed.

## Unproven / Remaining

- Independent VERIFIER sign-off in `docs/agent/verification/PAYMENT-INTENT-EXPIRY-WORKER.md` (team protocol 14.11 and 17.4).
- LEAD acknowledgement of shared-table migration `20270101144930_payment_intent_expiry_index.sql` per section 14.9.
- Owner clearance of `docs/agent/review-queue/2027-01-01-payment-intent-expiry-worker.md` (`[REVIEW:money] [REVIEW:migration]`) before production.
- Expiry count metric and alerting remain release follow-up.
- Out of scope for this item and still open for later payment gateway readiness work: `CreateTopUp` creates the gateway invoice before `CreateTransaction` so a DB failure can orphan an invoice; wallet `PENDING` transactions have no expiry sweep; legacy `HandleTopUpCallback`/`HandleDisbursementCallback` are not event-id idempotent; payment intent creation still assigns provider `unassigned`.
