---
task_id: PAYMENT-CALLBACK-EXCEPTIONS
status: PARTIAL

reality_2026_003: PARTIAL
reality_2026_011: PASS

implementation_ref: "commit a510cdee78c37aa153f525a3003c4174173d7600 (payment-service callback exception hardening); base 46667e6ff7969f3a7a20065cf5c366566b6229b7"

tests: PASS
integration: PASS
e2e: N/A
e2e_na_reason: "No browser or mobile client UI change. The callback flow is exercised end-to-end through signed HTTP requests against the webhook handler on real PostgreSQL; public gateway routes are unchanged and were proven in DOKU-SANDBOX-LIFECYCLE."
migration: N/A
migration_na_reason: "No schema change. Uses existing payment_reconciliation_exceptions table from database/migrations/20260912000007_payment_orchestration.sql line 139; intent_id is nullable and all persisted columns already exist."
observability: PARTIAL
security_privacy: PASS
rollback_recovery: PASS

task_scope_external_proof_required: false
external_runtime_validation: NOT_RUN
release_readiness: NOT_RUN
release_followups: "Callback exception count metric and alerting remain release follow-up; independent VERIFIER sign-off required before production."

unproven_requirements: "Independent VERIFIER signature in docs/agent/verification/PAYMENT-CALLBACK-EXCEPTIONS.md is not present; exception-count metric/alerting not added."
known_blockers: "NONE for local scope; independent verification and owner production review clearance pending."
locally_actionable_remaining: "NONE in builder scope for this item; implementation, tests, evidence, and review-queue entry are complete. Remaining step is independent VERIFIER sign-off and owner review clearance."
blocker_resolution_attempts: NONE
unblock_condition: "VERIFIER writes PASS in docs/agent/verification/PAYMENT-CALLBACK-EXCEPTIONS.md; owner reviews docs/agent/review-queue/2027-01-01-payment-callback-exceptions.md before production."
owner_action_required: true
owner_action_summary: "Owner must clear the [REVIEW:money] review-queue entry before production; independent VERIFIER must sign first."
verification_after_unblock: "Re-run payment-service full suite and wallet scenario twice on real PostgreSQL, re-run the repository exception integration tests, and re-check the review-queue diff."
dependency_chain_blocked: false
next_eligible_task: "Other local payment gateway readiness gaps remain (CreateTopUp orphan invoice ordering, expiry worker for payment intents/wallet PENDING, legacy callback event-id idempotency); PAYPLAT-2026-008 settlement reconciliation still needs vendor access."

party_matrix: PASS
claims_table: PRESENT

skills_used: "Repo project profile and global contract; ponytail full for minimal diff; antislop not applicable (no UI)."
standards_applied: "OWASP ASVS style input validation and fail-closed error handling; server-authoritative money state and idempotency invariants from AGENTS.md and repo contracts; no external standard version fetched online this run."
standards_unverified: "No regulatory or external standard version was verified online in this run; no new regulated rule introduced."
domain_assumptions: "Exception classification and dedupe key (intent, provider, reference, exception_type) are internal operational policy marked ILLUSTRATIVE; reconciliation decisions stay with the existing admin exception queue."

updated_at: 2027-01-01
---

# Evidence - PAYMENT-CALLBACK-EXCEPTIONS

Label legend: VERIFIED (observed in this run with source), INFERRED, ASSUMED, UNKNOWN.

## Scope Implemented

- Wallet top-up callbacks that are authentic but can never succeed on retry now persist a durable row in `payment_reconciliation_exceptions` and are acknowledged 200 only after the write succeeds. Covered rejection types: `WALLET_TOPUP_MISSING_AMOUNT`, `WALLET_TOPUP_MISSING_CURRENCY`, `WALLET_TOPUP_CURRENCY_MISMATCH`, `WALLET_TOPUP_AMOUNT_MISMATCH`, `WALLET_TOPUP_REFERENCE_NOT_FOUND`, `WALLET_TOPUP_AMBIGUOUS_REFERENCE`, `WALLET_TOPUP_NOT_DEPOSIT`, `WALLET_TOPUP_LATE_SUCCESS`, `WALLET_TOPUP_STATUS_CONFLICT`.
- Rejected callbacks never transition the wallet transaction, credit balance, write a ledger journal, or record a webhook event row. Write failure of the exception row returns an error, so the handler responds 500 and the provider retries instead of losing the anomaly.
- Late/conflicting terminal callbacks inside `WithTx` record a deduped exception in the same transaction as the webhook event; if exception storage fails, the webhook event row rolls back and the handler returns 500.
- Payment intent `ApplyEvent` now commits the event row plus a deduped `INVALID_TRANSITION_CALLBACK` exception when the intent transition is rejected, then returns `ErrInvalidPaymentTransition` so the handler acknowledges 200 `IGNORED` with durable evidence. If exception storage fails, event and exception roll back and the handler returns 500. `LATE_TERMINAL_CALLBACK` now uses the same dedupe writer instead of `ON CONFLICT DO NOTHING` against a table without a unique constraint.
- Dedupe: `recordReconciliationException` takes `pg_advisory_xact_lock(hashtext(key))` on `(intent, provider, reference, exception_type)`, updates `last_seen_at` and `metadata` when a matching open exception exists, otherwise inserts one row. Wallet anomalies have `intent_id NULL`.
- Logs added or extended contain provider, reference id, event id, exception type, and status only; no signature, secret, raw payload, email, or phone.

## Files Changed

- Domain: `backend/payment-service/internal/domain/wallet.go` (`WalletReconciliationException`, `RecordWalletReconciliationException`).
- Repository: `backend/payment-service/internal/repository/payment_reconciliation_exception_writer.go`, `postgres_wallet_reconciliation_exceptions.go`, `postgres_payment_intent_repository.go`.
- Service: `backend/payment-service/internal/service/wallet_webhook.go`, `wallet_topup_webhook.go`, `wallet_webhook_rejection.go`.
- Tests: `backend/payment-service/internal/repository/payment_intent_exception_integration_test.go`, `internal/service/wallet_topup_exception_scenario_test.go`, `wallet_topup_rejection_test.go`, updated `wallet_topup_scenario_test.go`, `wallet_topup_webhook_test.go`.
- Docs: `docs/task-evidence/DOKU-SANDBOX-LIFECYCLE.md` (party matrix row corrected to point at superseding behavior), `docs/agent/claims/PAYMENT-CALLBACK-EXCEPTIONS.md`, `docs/agent/review-queue/2027-01-01-payment-callback-exceptions.md`.
- New code files line counts: `payment_reconciliation_exception_writer.go` 98, `postgres_wallet_reconciliation_exceptions.go` 48, `wallet_webhook_rejection.go` 127, `payment_intent_exception_integration_test.go` 254, `wallet_topup_exception_scenario_test.go` 108, `wallet_topup_rejection_test.go` 26; modified files stay below 300 (`wallet.go` 248, `postgres_payment_intent_repository.go` 176, `wallet_topup_webhook.go` 177, `wallet_webhook.go` 206, `wallet_topup_scenario_test.go` 296, `wallet_topup_webhook_test.go` 287).

## Cross-Layer Impact Map

| Surface | Decision | State | Evidence / Reason |
|---|---|---|---|
| Database | NO_IMPACT | VERIFIED | No schema change; existing `payment_reconciliation_exceptions` table at `database/migrations/20260912000007_payment_orchestration.sql:139` has nullable `intent_id`, metadata jsonb, state/amount/currency columns used. No new migration file. |
| Backend / API (payment-service) | MUST_CHANGE | VERIFIED | `HandleTopUpWebhook` and `ApplyEvent` changes; unit, scenario, and integration tests passed. |
| Admin service read API | NO_IMPACT | VERIFIED | `backend/admin-service/src/controllers/platformOperations.controller.ts:91` `listPaymentExceptions` selects all `payment_reconciliation_exceptions` rows with no type whitelist; new types appear unchanged. |
| Admin dashboard | NO_IMPACT | VERIFIED | `admin-dashboard/src/pages/PlatformOperations.tsx:61` renders `item.exception_type`, status, amounts, and metadata generically. |
| Customer web / merchant web | NO_IMPACT | - | Internal provider webhook behavior only; no public response contract or client model changed. |
| Android / iOS | NO_IMPACT | - | No mobile target consumes provider webhook payloads; no mobile code changed. |
| Notifications | NO_IMPACT | - | No notification trigger, template, or routing added. |
| Config / flags / env | NO_IMPACT | - | No new env var or flag; existing `payment_provider_<provider>` flag behavior unchanged. |
| Observability | FOLLOW_UP | - | Structured logs and durable exception rows exist; exception-count metric/alert not added, recorded as release follow-up. |
| Security / privacy | MUST_CHANGE | VERIFIED | Metadata and logs exclude raw payloads, signatures, secrets, and PII; existing tests and code inspection confirm. |
| Docs / contracts | NO_IMPACT | - | Internal webhook behavior only; no OpenAPI schema changed. Evidence and review queue updated. |
| Tests | MUST_CHANGE | VERIFIED | Full payment-service suite passed on real PostgreSQL; wallet scenarios passed twice; repository integration tests passed. |

change_type: BEHAVIORAL

backward_compatibility: "Authentic provider callbacks that previously returned 500 or silently rolled back now return 200 after the anomaly is made durable. Providers treat 200 as terminal, so persistent retries stop; operators see the anomaly in the existing admin exception queue. Failure to persist an exception still returns 500, preserving retry. No schema migration or client contract change."

rollout_order: "Deploy payment-service; existing migration table and admin queue are already present. No producer/consumer ordering constraint beyond payment-service."

sibling_tasks: "PAYPLAT-2026-008 remains blocked on provider settlement access; other local payment gateway gaps tracked separately (CreateTopUp orphan invoice, expiry worker, legacy callback idempotency)."

follow_ups_for_owner: "Clear review-queue entry 2027-01-01-payment-callback-exceptions.md before production after VERIFIER sign-off; schedule exception-count alerting."

## Party Matrix

| Scenario | Actors | Assertions | Result | Command |
|---|---|---|---|---|
| Wallet amount mismatch | DOKU signed webhook, wallet, admin | Two callbacks with different event ids return 200 `SUCCESS`; exactly one `WALLET_TOPUP_AMOUNT_MISMATCH` exception with expected 40_500 / actual 40_000, states PENDING / COMPLETED; transaction stays PENDING, balance 0, 0 journals, 0 events | PASS | `go test ./internal/service -run TestWalletTopUpAbnormalCallbacksRecordDurableExceptions -count=1` |
| Wallet unknown reference | DOKU signed webhook, admin | Two callbacks return 200; one deduped `WALLET_TOPUP_REFERENCE_NOT_FOUND` with `intent_id NULL`, provider doku, actual 10_000, actual state COMPLETED; no wallet or ledger row created | PASS | same scenario test |
| Wallet late success after FAILED | DOKU signed webhook, wallet, admin | FAILED then two SUCCESS callbacks return 200; one `WALLET_TOPUP_LATE_SUCCESS` with FAILED -> COMPLETED; transaction stays FAILED, balance 0, 0 journals | PASS | same scenario test |
| Wallet rejection write failure | DOKU signed webhook, wallet repo failure | Rejected callback returns error, status stays PENDING, 0 credits, 0 events, 0 journals | PASS | `go test ./internal/service -run TestTopUpWebhookRejectionIsRetryableWhenExceptionWriteFails -count=1` |
| Wallet late conflict write failure | DOKU signed webhook, wallet, admin | Exception table removed; late SUCCESS returns 500; event row rolled back to 1; status stays FAILED, balance 0, 0 journals | PASS | `go test ./internal/service -run TestWalletTopUpLateConflictRollsBackWhenExceptionWriteFails -count=1` |
| Forged signature and wrong amount | attacker, DOKU signed webhook, wallet, admin | Forged signature returns 401; authentic wrong amount returns 200 and leaves one OPEN `WALLET_TOPUP_AMOUNT_MISMATCH` with `intent_id NULL`; state untouched | PASS | `go test ./internal/service -run TestWalletTopUpRejectsAttackersAndBadAmountsBeforeCredit -count=1` |
| Intent invalid transition durable | Xendit webhook, payment intent repo, admin | First invalid `CREATED -> PAID` returns `ErrInvalidPaymentTransition`, intent stays CREATED version 1, exception records CREATED/PAID, expected 125000, currency IDR, raw status; second event updates same exception `last_seen_at`/metadata with 2 events and 1 exception; replay changes nothing | PASS | `go test ./internal/repository -run TestApplyEventInvalidTransitionRecordsDurableException -v -count=1` |
| Intent late terminal dedupe | payment intent repo, admin | EXPIRED then two late PAID events return `ErrPaymentIntentTerminal`; one `LATE_TERMINAL_CALLBACK`, 3 events, state stays EXPIRED | PASS | `go test ./internal/repository -run TestApplyEventLateTerminalCallbackDedupesException -v -count=1` |
| Handler ack only after durable exception | Xendit HTTP webhook, handler, admin | Invalid transition returns 200 `IGNORED` with 1 exception and 1 event; after dropping exception table, next invalid callback returns 500 and event count for that intent is 0 | PASS | `go test ./internal/repository -run TestWebhookHandlerAcknowledgesInvalidTransitionOnlyAfterDurableException -v -count=1` |

## Money Invariant Checks

- Rejected wallet callbacks: zero balance change, zero ledger journals, zero wallet webhook events, transaction remains PENDING, asserted in scenario and unit tests.
- Credited top-up path unchanged: only `PENDING -> COMPLETED` credits, one journal `LEDGER-DEP-<ref>`, debit `cash_main` equals credit wallet liability plus fee revenue; existing scenario assertions still pass.
- Late/conflicting terminal callbacks never resurrect or credit; dedupe leaves one exception row with refreshed `last_seen_at`.
- Payment intent invalid transition leaves intent state and version unchanged; event evidence and exception commit atomically.

## Commands / Checks Run

```text
cd backend/payment-service
go test ./... -count=1 (TEMBUS_TEST_DATABASE_URL=<local PostgreSQL>)
-> ok for all packages: cmd/api, internal/contract, internal/domain, internal/handler,
   internal/middleware, internal/provider, internal/provider/bnpl, internal/repository,
   internal/service; no test files for featureflags, handler/docs, pkg/alerting, pkg/xendit

go test ./... -count=1 -json (same env)
-> tests pass=305 skip=2 fail=0; skips are TestCompensationGuardAgainstStagingPostgres and
   TestPaymentIntentAndRefundIdempotencyAgainstStagingSchema (require separate staging env var)

go test ./internal/repository -run 'TestApplyEventInvalidTransitionRecordsDurableException|TestApplyEventLateTerminalCallbackDedupesException|TestWebhookHandlerAcknowledgesInvalidTransitionOnlyAfterDurableException' -v -count=1
-> 3 PASS, ok tembus/payment-service/internal/repository 1.835s

go test ./internal/service -run 'TestWalletTopUp' -count=1 (run 1)
-> ok tembus/payment-service/internal/service 3.069s
go test ./internal/service -run 'TestWalletTopUp' -count=1 (run 2)
-> ok tembus/payment-service/internal/service 3.120s

go vet ./...
-> exit 0

cd repo root
bash scripts/check-line-budget.sh
-> exit 0: OK: 3246 tracked code files within budget (515 baselined).
python scripts/tasks/validate_task_evidence.py
-> exit 0: TASK EVIDENCE GATE PASSED (warnings only for non-master evidence IDs)
python scripts/review_digest.py --check
-> exit 0
```

## Claims Table

| Claim | Label | Source |
|---|---|---|
| Wallet abnormal authentic callbacks record durable exception and are acked 200 only after write succeeds; write failure returns error | VERIFIED | `backend/payment-service/internal/service/wallet_webhook_rejection.go:39`, `wallet_topup_webhook.go:48-58`; `go test ./internal/service -run TestWalletTopUpAbnormalCallbacksRecordDurableExceptions -count=1` PASS |
| Rejected wallet callbacks never mutate transaction, balance, ledger, or webhook events | VERIFIED | Scenario assertions in `wallet_topup_exception_scenario_test.go`, unit assertions in `wallet_topup_scenario_test.go`, full suite PASS |
| Late success after FAILED records exception and does not resurrect or credit | VERIFIED | `wallet_topup_webhook.go:80-90`; `TestWalletTopUpAbnormalCallbacksRecordDurableExceptions` PASS |
| Exception dedupe uses advisory xact lock plus select/update or insert on intent, provider, reference, exception type | VERIFIED | `internal/repository/payment_reconciliation_exception_writer.go:32-97`; dedupe scenario asserts 2 callbacks -> 1 exception, 2 events -> 1 exception, replay unchanged |
| Payment intent invalid transition commits event plus exception, rolls back on exception write failure, handler returns 200 IGNORED or 500 accordingly | VERIFIED | `internal/repository/postgres_payment_intent_repository.go:131-159`; `TestApplyEventInvalidTransitionRecordsDurableException`, `TestWebhookHandlerAcknowledgesInvalidTransitionOnlyAfterDurableException` PASS |
| Late terminal payment callback reuses dedupe writer and keeps one exception row | VERIFIED | `postgres_payment_intent_repository.go:108-130`; `TestApplyEventLateTerminalCallbackDedupesException` PASS |
| No schema change; existing exception table supports nullable intent and all fields | VERIFIED | `database/migrations/20260912000007_payment_orchestration.sql:139`; no new migration in diff |
| Admin exception read path and dashboard render generic exception types without whitelist | VERIFIED | `backend/admin-service/src/controllers/platformOperations.controller.ts:91-99`; `admin-dashboard/src/pages/PlatformOperations.tsx:61` |
| Logs and exception metadata contain no secret, signature, raw payload, email, or phone | VERIFIED | Code inspection `wallet_webhook_rejection.go:53-77`, `wallet_topup_webhook.go:139-145`; existing DOKU log capture test passes in full suite |
| Full payment-service suite passes on real PostgreSQL with 2 pre-existing env-gated skips | VERIFIED | `go test ./... -count=1 -json` output: pass=305 skip=2 fail=0 |
| Line budget gate passes with all new files at or below 300 lines | VERIFIED | `bash scripts/check-line-budget.sh` exit 0; file counts in Files Changed |
| Independent verification signature and production review clearance | NOT_RUN | No `docs/agent/verification/PAYMENT-CALLBACK-EXCEPTIONS.md`; review queue entry waits for VERIFIER/owner |

## Reality Gate Evaluation

- REALITY-2026-003 (evidence-based DoD): PARTIAL. Local implementation, unit/scenario/integration tests, schema compatibility, and cross-layer read-path inspection are complete; independent VERIFIER signature is still pending per team protocol.
- REALITY-2026-011 (no fake completeness): PASS. Status remains PARTIAL; live provider delivery and independent verification are not claimed.

## Unproven / Remaining

- Independent VERIFIER sign-off in `docs/agent/verification/PAYMENT-CALLBACK-EXCEPTIONS.md` (team protocol 14.11 and 17.4).
- Exception-count metric and alerting remain release follow-up.
- Owner must clear `docs/agent/review-queue/2027-01-01-payment-callback-exceptions.md` before production.
- Out of scope for this item and still open for later payment gateway readiness work: `CreateTopUp` creates the gateway invoice before `CreateTransaction` so a DB failure can orphan an invoice; no expiry worker for `payment_intents.expires_at` or wallet PENDING transactions; legacy `HandleTopUpCallback`/`HandleDisbursementCallback` are not event-id idempotent; payment intent creation still assigns provider `unassigned`.
