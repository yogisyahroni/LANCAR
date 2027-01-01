---
task_id: PAYMENT-DISBURSEMENT-CALLBACK-SAFETY
status: PARTIAL

reality_2026_003: PARTIAL
reality_2026_011: PASS

implementation_ref: "commit aad691b9d0b024c3888084b4c33233271c381045 (payment-service disbursement callback gate, refund journal, exceptions, scenario tests); base 65108ab6c751ac94cf6ce5559844b8be4332f365"

tests: PASS
integration: PASS
e2e: N/A
e2e_na_reason: "No UI or browser flow changed. Provider callbacks are exercised through the real HTTP webhook handler on disposable PostgreSQL scenarios; the full Withdraw goroutine with a stub provider gateway was not run end to end (see Unproven / Remaining)."
migration: N/A
migration_na_reason: "No schema change. The item reuses existing wallet_webhook_events and payment_reconciliation_exceptions tables from earlier migrations."
observability: PARTIAL
security_privacy: PASS
rollback_recovery: PASS

task_scope_external_proof_required: false
external_runtime_validation: NOT_RUN
release_readiness: NOT_RUN
release_followups: "Live Xendit sandbox callback verification, disbursement conflict/refund metrics and alerting, independent VERIFIER sign-off, and owner clearance of the review-queue entry before production."

unproven_requirements: "Independent VERIFIER signature in docs/agent/verification/PAYMENT-DISBURSEMENT-CALLBACK-SAFETY.md is not present; the full Withdraw auto-disbursement goroutine with an httptest provider gateway was not run end to end (unit test calls finalizeDisbursement directly with provider internal and wallet_withdraw.go wiring is verified by code inspection only); live Xendit sandbox callback is NOT_RUN; disbursement conflict/refund metrics and alerting are not added."
known_blockers: "NONE for local builder scope; independent verification and owner production review clearance are pending per team protocol."
locally_actionable_remaining: "NONE in builder scope for this item; implementation, unit tests, real-PostgreSQL scenarios, evidence, claim, review-queue entry, and verification digest are complete. Remaining actions belong to VERIFIER, LEAD, and OWNER."
blocker_resolution_attempts: NONE
unblock_condition: "VERIFIER writes PASS in docs/agent/verification/PAYMENT-DISBURSEMENT-CALLBACK-SAFETY.md after re-running the commands and mutating at least one money-path test; owner clears docs/agent/review-queue/2027-01-01-payment-disbursement-callback-safety.md before production; LEAD closes the round."
owner_action_required: true
owner_action_summary: "Owner must clear the [REVIEW:money] review-queue entry before production after independent VERIFIER sign-off; live Xendit sandbox callback and conflict alerting remain release follow-up."
verification_after_unblock: "Re-run payment-service full suite on real PostgreSQL, TestWalletDisbursement twice, disbursement unit and handler tests, go vet, errcheck ratchet, line budget, evidence validator, and review digest check; confirm review-queue rendering."
dependency_chain_blocked: false
next_eligible_task: "PAYMENT-CALLBACK-EXCEPTIONS and PAYMENT-INTENT-EXPIRY-WORKER await VERIFIER sign-off; PAYPLAT-2026-008 remains blocked on vendor settlement/report/bank-account access; PAYPLAT-2026-010 remains PARTIAL on staging capacity; other local payment gaps include CreateTopUp invoice-before-transaction orphan risk, wallet PENDING expiry, and provider assignment on payment intent creation."

party_matrix: PASS
claims_table: PRESENT

skills_used: "Repo project profile and global contract; ponytail full for minimal diff; antislop not applicable (no UI)."
standards_applied: "OWASP ASVS style input validation and fail-closed error handling; server-authoritative payment state, idempotency, and balanced ledger invariants from AGENTS.md and repo contracts; no external standard version fetched online this run."
standards_unverified: "No regulatory or external standard version was verified online in this run; no business rate or threshold was added in this item."
domain_assumptions: "Xendit terminal disbursement callback statuses are COMPLETED and FAILED (observed handler contract); disbursement event identity is scoped per provider, reference, and raw status; refund fee is reversed to platform_fee_revenue as modeled by the existing withdrawal journal."

updated_at: 2027-01-01
---

# Evidence - PAYMENT-DISBURSEMENT-CALLBACK-SAFETY

Label legend: VERIFIED (observed in this run with source), INFERRED, ASSUMED, UNKNOWN.

## Scope Implemented

- `HandleDisbursementCallback` now accepts only `COMPLETED` and `FAILED`, requires a reference ID, honors the existing `payment_provider_xendit` feature flag, and resolves exactly one withdrawal transaction (`wallet_disbursement_webhook.go:17-52`).
- Every callback uses a provider event identity `xendit:<reference>:<rawStatus>` (provider `xendit`, currency `IDR`) and enters `finalizeDisbursement`, which performs all work in one `WithTx` (`wallet_disbursement_webhook.go:34-40`, `125-210`).
- Inside that transaction `RecordWebhookEvent` inserts into `wallet_webhook_events` with unique `(provider, event_id)`; a duplicate delivery returns a sentinel that is acknowledged as a no-op (`wallet_disbursement_webhook.go:133-139`, `212-215`; `postgres_wallet_webhook_events.go:13-37`).
- Status moves only through `TransitionTransactionStatus(ctx, reference, PENDING, target)`. A losing transition never updates status or moves money; it loads the current status and either returns silently when already at the same target or records a durable conflict exception (`wallet_disbursement_webhook.go:141-167`).
- Terminal conflicts are classified as `WALLET_DISBURSEMENT_LATE_SUCCESS` (target COMPLETED but row already FAILED) or `WALLET_DISBURSEMENT_LATE_FAILURE` (target FAILED but row already COMPLETED). The exception stores the current state as `expected_state`, target as `actual_state`, and the withdrawal total as expected amount (`wallet_disbursement_webhook.go:158-166`, `92-120`).
- Only the callback that wins `PENDING -> FAILED` refunds: it credits `tx.Amount + tx.Fee` back to the wallet and writes one `wallet_withdrawal_failed` journal with idempotency key `LEDGER-WD-FAIL-<ref>` in the same transaction. Entries debit `cash_main` for `tx.Amount`, debit `platform_fee_revenue` for `tx.Fee` when nonzero, and credit the liability account for the total. Courier withdrawals (`metadata.user_role == "courier"`) credit `courier_payable`; other withdrawals credit `customer_wallet_liability` (`wallet_disbursement_webhook.go:169-208`).
- Permanent authentic callback rejections are acknowledged with 200 only after a durable exception is stored: `WALLET_DISBURSEMENT_REFERENCE_NOT_FOUND`, `WALLET_DISBURSEMENT_AMBIGUOUS_REFERENCE`, and `WALLET_DISBURSEMENT_NOT_WITHDRAWAL` (`wallet_disbursement_webhook.go:41-51`, `66-90`). An exception write failure returns an error, so the event row and status transition roll back and the handler returns 500 for provider retry.
- Xendit handler routing dispatches only `COMPLETED` and `FAILED` to `HandleDisbursementCallback`, acknowledges 200 `SUCCESS` on handled success, and returns 500 when the service errors (`webhook_handler.go:145-177`).
- The auto-disbursement goroutine in `Withdraw` now calls the same `finalizeDisbursement` with provider `internal`, event `internal:<ref>:COMPLETED` or `internal:<ref>:FAILED`, and origin `auto_disbursement` (`wallet_withdraw.go:202-244`). It no longer calls a separate `markTransactionFailedWithLog` path; the old legacy helper was deleted from `wallet_service.go` and `wallet_webhook.go`.
- If reversal itself fails, the goroutine logs a CRITICAL manual-intervention message and returns without marking FAILED, so the transaction stays PENDING and the balance is not left refunded without status movement (`wallet_withdraw.go:222-227`).

## Files Changed

- `backend/payment-service/internal/service/wallet_disbursement_webhook.go` (233 lines): callback validation, rejection exceptions, shared `finalizeDisbursement` transaction, refund journal.
- `backend/payment-service/internal/service/wallet_withdraw.go` (249 lines): auto-disbursement goroutine uses `finalizeDisbursement` with provider `internal`.
- `backend/payment-service/internal/service/wallet_service.go` (71 lines) and `wallet_webhook.go` (125 lines): removed legacy `markTransactionFailedWithLog` and legacy `UpdateTransactionStatus` disbursement path.
- `backend/payment-service/internal/service/wallet_disbursement_webhook_test.go` (251 lines): unit tests for guarded callbacks, late conflicts, refund journal, courier payable account, rejections, false exception write, status lookup failure, and internal auto-disbursement gate.
- `backend/payment-service/internal/service/wallet_disbursement_scenario_test.go` (258 lines): real-PostgreSQL handler scenarios for FAILED refund, duplicate/late conflict, concurrent COMPLETED/FAILED race, exception write rollback, unknown reference, wrong transaction type, and courier refund.
- `backend/payment-service/internal/service/wallet_disbursement_rejection_scenario_test.go` (57 lines): real-PostgreSQL ambiguous reference scenario with two withdrawals sharing one reference.
- `backend/payment-service/internal/service/wallet_disbursement_error_path_test.go` (95 lines): four unit tests for empty reference rejection, lookup failure rollback, same-target different-event no-op, and late-conflict provider amount capture.
- `backend/payment-service/internal/service/webhook_callback_ambiguity_test.go` (189 lines): updated disbursement ambiguity unit test to assert durable exception acknowledgement.
- `backend/payment-service/internal/handler/webhook_doku_wallet_test.go` (151 lines): recording wallet service dispatch test for Xendit COMPLETED/FAILED and 500 propagation.
- Process: `docs/agent/claims/PAYMENT-DISBURSEMENT-CALLBACK-SAFETY.md`, `docs/agent/review-queue/2027-01-01-payment-disbursement-callback-safety.md`, `docs/agent/REVIEW-DIGEST.md`.

## Cross-Layer Impact Map

| Surface | Decision | State | Evidence / Reason |
|---|---|---|---|
| Database | NO_IMPACT | VERIFIED | No migration added. Existing `wallet_webhook_events` migration `20270101000001_wallet_webhook_events.sql:6-19` already provides unique `(provider, event_id)`, and `payment_reconciliation_exceptions` migration `20260912000007_payment_orchestration.sql:139-159` already accepts nullable `intent_id` and generic provider/exception fields. Real-PostgreSQL tests ran on the existing schema. |
| Backend / API (payment-service) | MUST_CHANGE | VERIFIED | `wallet_disbursement_webhook.go`, `wallet_withdraw.go`, `wallet_service.go`, `wallet_webhook.go`, `webhook_handler.go:145-177`; full payment-service suite pass=346 fail=0 test skip=0; 12 targeted unit tests and 5 PostgreSQL scenarios pass. |
| Admin service read API | NO_IMPACT | VERIFIED | `backend/admin-service/src/controllers/platformOperations.controller.ts:91-109` lists `payment_reconciliation_exceptions` generically with no exception-type whitelist. New disbursement exception types are returned without code change. |
| Admin dashboard | NO_IMPACT | VERIFIED | `admin-dashboard/src/pages/PlatformOperations.tsx:61` renders exception fields, type, and state verbatim; no disbursement exception enum or label map exists to update. |
| Customer web / merchant web / landing page | NO_IMPACT | VERIFIED | Search over `frontend`, `merchant-web`, and `landing-page` for `WALLET_DISBURSEMENT`, `wallet_webhook_events`, and `payment_reconciliation_exceptions` returned no consumer references. No response shape changed for these clients. |
| Android / iOS | NO_IMPACT | VERIFIED | Search over `android-app`, `android-app-customer`, and `android-app-merchant` for the same symbols returned no references; no iOS target exists in the repository. |
| Notifications | NO_IMPACT | VERIFIED | Search in `backend/notification-service` for `disbursement` and `withdraw` returned no matches; no notification trigger or payload was added. |
| Config / flags / env | NO_IMPACT | VERIFIED | No new environment variable or flag key. Callback path reuses existing `payment_provider_xendit` feature flag read; event IDs use existing currency `IDR` and provider constants. |
| Observability | PARTIAL | - | Structured logs added for duplicate, refunded, completed, late conflict, and rejection exception events with IDs only and no raw payload, secret, or PII (`wallet_disbursement_webhook.go:86-88`, `212-231`). Metrics and alerting for late conflicts and refund failures remain release follow-up. |
| Security / privacy | MUST_CHANGE | VERIFIED | Webhook signature verification remains in the existing provider adapter and handler path; callback statuses are whitelisted; feature flag disables processing; reference ambiguity fails closed; logs include only provider/reference/event/status identifiers and no bank details or PII; transaction and ledger writes are parameterized and atomic. |
| Docs / contracts | NO_IMPACT | VERIFIED | `docs/api/payment-service.openapi.json:925-954` documents `/webhooks/{provider}` with generic request/response schemas intentionally until a handler-level contract exists; no documented schema changed. |
| Tests | MUST_CHANGE | VERIFIED | 12 disbursement/internal unit tests PASS, 5 PostgreSQL scenarios PASS twice, handler dispatch tests PASS, full payment-service suite pass=346 fail=0 test skip=0, disbursement critical coverage group 142/150 statements (94.67%) above floor 92.8%, go vet and errcheck clean. |

change_type: BEHAVIORAL

backward_compatibility: "The provider webhook endpoint shape and 200 acknowledgement contract are unchanged. Behavioral changes: terminal disbursement callbacks now require event-id idempotency and guarded PENDING -> COMPLETED/FAILED transitions; a losing terminal callback records a durable exception and is acknowledged 200 without changing status or money; unsupported status values from the service still return an error and wrapper handler ignores non-terminal statuses; permanent authentic rejections are acknowledged 200 after durable exception storage. Existing PENDING withdrawals and already-terminal rows remain readable without migration."

rollout_order: "Deploy payment-service only; no migration or other service deployment required. Review-queue clearance and VERIFIER sign-off are required before production."

sibling_tasks: "PAYMENT-CALLBACK-EXCEPTIONS and PAYMENT-INTENT-EXPIRY-WORKER remain PARTIAL awaiting independent VERIFIER; PAYPLAT-2026-008 blocked on vendor access; PAYPLAT-2026-010 partial on staging capacity."

follow_ups_for_owner: "Clear review-queue entry 2027-01-01-payment-disbursement-callback-safety.md before production after VERIFIER sign-off; run live Xendit sandbox callback; add conflict and refund metrics/alerting; confirm EVENT identity convention and courier payable refund account mapping with finance/product if needed."

## Party Matrix

| Scenario | Actors | Assertions | Result | Command |
|---|---|---|---|---|
| FAILED callback refunds once, duplicate is no-op, late COMPLETED conflicts | Xendit webhook, customer wallet, ledger, admin exception queue | 200 SUCCESS on FAILED; status FAILED; balance restored amount+fee; one balanced journal with liability 42,500, cash 40,000, platform fee 2,500; duplicate FAILED changes nothing; two late COMPLETED deliveries leave FAILED, same balance, one journal, two event rows, one `WALLET_DISBURSEMENT_LATE_SUCCESS` exception with expected FAILED, actual COMPLETED, expected amount 42,500, null intent | PASS | `go test ./internal/service -run TestWalletDisbursementFailedRefundAndLateConflictOnPostgres -count=1` (part of scenario batch, twice) |
| Concurrent COMPLETED and FAILED callbacks move money once | Two Xendit callbacks via two handler instances, customer wallet, ledger, exception queue | Both return 200; final status is exactly one terminal winner; if COMPLETED wins balance stays 0, zero journals, two event rows, one `LATE_FAILURE`; if FAILED wins balance is refunded once, one journal, two event rows, one `LATE_SUCCESS` | PASS | `go test ./internal/service -run TestWalletDisbursementConcurrentCompleteAndFailMoveMoneyOnce -count=1` (part of scenario batch, twice) |
| Exception storage unavailable rolls back event and returns 500 | Xendit webhook, PostgreSQL failure | Initial COMPLETED succeeds; after `payment_reconciliation_exceptions` table is dropped, late FAILED returns 500; status remains COMPLETED, balance 0, zero journals, only the first event row remains | PASS | `go test ./internal/service -run TestWalletDisbursementExceptionWriteFailureRollsBackEvent -count=1` (part of scenario batch, twice) |
| Unknown reference and wrong transaction type reject permanently without mutation | Xendit webhook, deposit row, admin exception queue | Two unknown-reference FAILED callbacks return 200 SUCCESS and leave one deduped `WALLET_DISBURSEMENT_REFERENCE_NOT_FOUND` with zero event rows; deposit reference returns 200 SUCCESS and one `WALLET_DISBURSEMENT_NOT_WITHDRAWAL`, deposit stays PENDING with zero balance/journal/event | PASS | `go test ./internal/service -run TestWalletDisbursementRejectionsAndCourierRefund -count=1` (part of scenario batch, twice) |
| Courier withdrawal refund credits courier payable | Xendit webhook, courier wallet, ledger | FAILED callback restores courier balance to amount+fee, status FAILED, ledger credits `courier_payable` 25,500, zero customer liability, cash debit 25,000, platform fee debit 500 | PASS | `go test ./internal/service -run TestWalletDisbursementRejectionsAndCourierRefund -count=1` (part of scenario batch, twice) |
| Ambiguous reference shared by customer and courier withdrawals | Xendit webhook, two wallet owners, admin exception queue | Two callbacks return 200 SUCCESS; both transactions stay PENDING; both balances unchanged; zero event rows and zero journals; one deduped `WALLET_DISBURSEMENT_AMBIGUOUS_REFERENCE` with empty expected state because no transaction was selected | PASS | `go test ./internal/service -run TestWalletDisbursementAmbiguousReferenceOnPostgres -count=1` (part of scenario batch, twice) |
| Internal auto-disbursement shares callback status gate | Auto-disbursement worker (`internal` provider), customer wallet, later Xendit callback | Internal FAILED refunds once and writes one journal/event; duplicate internal event changes nothing; late provider COMPLETED records `WALLET_DISBURSEMENT_LATE_SUCCESS` without reviving or refunding again | PASS | `go test ./internal/service -run TestInternalAutoDisbursementSharesCallbackGate -count=1 -v` |
| Handler dispatches terminal Xendit statuses and propagates failure | Xendit HTTP webhook handler, wallet service | COMPLETED and FAILED each return 200 SUCCESS and call `HandleDisbursementCallback` with external ID and status; service error returns 500 | PASS | `go test ./internal/handler -run TestXenditDisbursementCallbackDispatchesAndPropagatesFailure -count=1 -v` |

## Money Invariant Checks

- Every disbursement terminal state change and every refund/ledger write occur in one `WithTx`; a failure in event insert, status transition, balance update, ledger insert, or exception insert rolls back all of them (`wallet_disbursement_webhook.go:132-210`; real-PostgreSQL rollback scenario required 500 and left event count at 1).
- `wallet_webhook_events` unique constraint plus `RecordWebhookEvent` `ON CONFLICT DO NOTHING` makes duplicate event ID a no-op (`postgres_wallet_webhook_events.go:18-36`; duplicate tests left one event row and one refund).
- `TransitionTransactionStatus(ctx, reference, PENDING, target)` is the single winner gate. A losing callback never enters the refund block (`wallet_disbursement_webhook.go:141-171`).
- Concurrent COMPLETED vs FAILED callbacks on real PostgreSQL produced exactly one terminal winner, at most one journal, and at most one refund; the loser recorded exactly one conflict exception (`TestWalletDisbursementConcurrentCompleteAndFailMoveMoneyOnce`).
- Refund journal balances: total debit equals total credit equals `tx.Amount + tx.Fee`; customer case credited `customer_wallet_liability` 42,500 with cash debit 40,000 and platform fee debit 2,500; courier case credited `courier_payable` 25,500 with cash 25,000 and fee 500.
- Unknown, ambiguous, and non-withdrawal callbacks never write event rows, journals, or balance changes; they only write one deduped exception per provider reference and return 200 after durable storage.
- Reversal failure in the auto-disbursement goroutine leaves the transaction PENDING and logs CRITICAL for manual intervention instead of marking FAILED without restoring balance (`wallet_withdraw.go:222-227`).
- The row remains `PENDING` on any rollback, so the provider retry can process the event again after the dependency recovers.

## Commands / Checks Run

```text
cd backend/payment-service
go test ./... -count=1 -json (TEMBUS_TEST_DATABASE_URL=<local PostgreSQL>, TEMBUS_PAYMENT_SERVICE_TEST_DATABASE_URL=<same>)
-> go_test_exit=0
-> tests pass=346 fail=0 test_skips=0 (4 packages without test files)
-> failed_tests=[]; failed_packages=[]

go test ./internal/service -run "TestDisbursementRejectsEmptyReference|TestDisbursementLookupFailureReturnsErrorWithoutException|TestDisbursementSameTargetDifferentEventIsNoop|TestDisbursementLateConflictCapturesProviderAmount" -count=1 -v
-> 4 PASS, ok tembus/payment-service/internal/service 1.325s, exit=0

go test ./... -count=1 -coverprofile=paycov.out -covermode=set (coverage-profile calculation for critical group internal/.*disburs)
-> disbursement_service.go covered=36 total=38; wallet_disbursement_webhook.go covered=106 total=112
-> group covered=142 total=150 statements = 94.67% (floor 92.8%)
-> note: CI Coverage Gate on SHA 38e56a3f measured 89.33% before these four tests were added

go test ./internal/service -run "TestWalletDisbursement" -count=1 -v (run twice)
-> run 1: 5 PASS, ok tembus/payment-service/internal/service 2.998s, exit=0
-> run 2: 5 PASS, ok tembus/payment-service/internal/service 2.636s, exit=0
-> tests: AmbiguousReferenceOnPostgres, FailedRefundAndLateConflictOnPostgres,
   ConcurrentCompleteAndFailMoveMoneyOnce, ExceptionWriteFailureRollsBackEvent,
   RejectionsAndCourierRefund

go test ./internal/service -run "TestDisbursement|TestInternalAutoDisbursement" -count=1 -v
-> 8 PASS, ok tembus/payment-service/internal/service 1.644s, unit_exit=0

go test ./internal/handler -run "TestXenditDisbursementCallbackDispatchesAndPropagatesFailure|TestXenditCallback" -count=1 -v
-> PASS TestXenditDisbursementCallbackDispatchesAndPropagatesFailure,
   PASS TestXenditCallbackVerificationFailsClosed
-> ok tembus/payment-service/internal/handler 1.386s, handler_exit=0

go vet ./...
-> vet_exit=0

golangci-lint run --default=none --enable=errcheck --max-same-issues=0 --max-issues-per-linter=0 ./...
-> 0 issues; errcheck_exit=0

cd repo root
bash scripts/check-line-budget.sh
-> exit 0: OK: 3262 tracked code files within budget (515 baselined).
python scripts/review_digest.py --check
-> docs\agent\REVIEW-DIGEST.md: tidak berubah; exit 0
git diff --check
-> exit 0
```

## Claims Table

| Claim | Label | Source |
|---|---|---|
| Disbursement callbacks accept only COMPLETED and FAILED, derive `xendit:<ref>:<status>` event ID, and resolve exactly one withdrawal | VERIFIED | `wallet_disbursement_webhook.go:17-52`; `TestDisbursementWebhookRejectionsAndUnsupportedStatus` PASS |
| Provider event id is inserted once per provider and duplicate delivery is a no-op ack | VERIFIED | `wallet_disbursement_webhook.go:133-139`, `212-215`; `postgres_wallet_webhook_events.go:13-37`; duplicate scenario assertions PASS |
| Status transition is guarded PENDING -> target and losing callbacks never refund | VERIFIED | `wallet_disbursement_webhook.go:141-171`; `TestWalletDisbursementConcurrentCompleteAndFailMoveMoneyOnce` PASS twice |
| FAILED winner refunds `tx.Amount + tx.Fee` once and writes balanced `LEDGER-WD-FAIL-<ref>` journal in the same transaction | VERIFIED | `wallet_disbursement_webhook.go:173-208`; unit ledger balance assertions and `TestWalletDisbursementFailedRefundAndLateConflictOnPostgres` PASS |
| Courier withdrawal refund credits `courier_payable`; customer refund credits `customer_wallet_liability` | VERIFIED | `wallet_disbursement_webhook.go:191-204`; unit test `TestDisbursementFailedRefundCreditsCourierPayableForCourierWithdrawal` and courier scenario PASS |
| Late terminal callbacks record `LATE_SUCCESS`/`LATE_FAILURE` exceptions with state fields and never mutate status, balance, or journals | VERIFIED | `wallet_disbursement_webhook.go:145-167`; unit `TestDisbursementWebhookCompletedThenLateFailureIsException`, `TestDisbursementWebhookFailedRefundsAndJournalsExactlyOnce`; scenario PASS |
| Exception storage failure rolls back event row and status and returns 500 to provider | VERIFIED | `wallet_disbursement_webhook.go:163-165`, `216-217`; `TestDisbursementLateConflictRollsBackWhenExceptionWriteFails`; real-PostgreSQL `TestWalletDisbursementExceptionWriteFailureRollsBackEvent` returning 500 with event count 1 PASS |
| Status lookup failure during a no-transition path rolls back and returns error | VERIFIED | `wallet_disbursement_webhook.go:147-153`; `TestDisbursementStatusLookupFailureRollsBack` PASS |
| Permanent rejections (not found, ambiguous, non-withdrawal) write durable exceptions before 200 ack | VERIFIED | `wallet_disbursement_webhook.go:41-51`, `66-90`; real-PostgreSQL rejection and ambiguity scenarios PASS twice |
| Xendit webhook handler routes COMPLETED/FAILED to disbursement callback and returns 500 on service error | VERIFIED | `webhook_handler.go:145-177`; `TestXenditDisbursementCallbackDispatchesAndPropagatesFailure` PASS |
| Auto-disbursement goroutine uses shared `finalizeDisbursement` with provider `internal`; reversal failure leaves PENDING and logs CRITICAL | VERIFIED (unit path and code inspection) | `wallet_withdraw.go:202-244`; `TestInternalAutoDisbursementSharesCallbackGate` PASS; full `Withdraw` goroutine with httptest gateway NOT_RUN |
| Admin service and dashboard need no update for new exception types | VERIFIED | `platformOperations.controller.ts:91-109` generic exception listing; `PlatformOperations.tsx:61` generic row rendering; repository searches across web, Android, notification-service returned no consumers |
| Full payment-service suite passes on real PostgreSQL with no test skips | VERIFIED | `go test ./... -count=1 -json` output 346 test passes, 0 test failures, 0 test skips (4 no-test packages) |
| Disbursement critical coverage group stays above the 92.8% floor | VERIFIED | `go test ./... -count=1 -coverprofile=paycov.out -covermode=set` parsed for `internal/.*disburs`: 142/150 statements = 94.67%; CI failure on 38e56a3f measured 89.33% before the four error-path tests |
| Line budget, vet, errcheck, review digest, and diff check pass | VERIFIED | `bash scripts/check-line-budget.sh` exit 0; `go vet` exit 0; errcheck 0 issues; `python scripts/review_digest.py --check` exit 0; `git diff --check` exit 0 |
| Independent verification, owner review clearance, live Xendit sandbox, and conflict metrics | NOT_RUN | No `docs/agent/verification/PAYMENT-DISBURSEMENT-CALLBACK-SAFETY.md` yet; review queue entry pending owner; live provider access is owner-only; no metric code added |

## Reality Gate Evaluation

- REALITY-2026-003 (evidence-based DoD): PARTIAL. Implementation, unit tests, real-PostgreSQL callback scenarios, race and rollback scenarios, handler dispatch, static checks, and review-queue filing are complete; independent VERIFIER sign-off, live sandbox callback, conflict metrics, and owner production clearance remain.
- REALITY-2026-011 (no fake completeness): PASS. Status remains PARTIAL; the full Withdraw goroutine E2E path and live provider behavior are explicitly marked NOT_RUN and not claimed as verified.

## Unproven / Remaining

- Independent VERIFIER sign-off in `docs/agent/verification/PAYMENT-DISBURSEMENT-CALLBACK-SAFETY.md` (team protocol 14.11 and 17.4).
- Full `Withdraw` auto-disbursement goroutine with an httptest provider gateway was not run end to end because the disposable scenario schema does not include `system_configs`, `users`, `courier_profiles`, or `uat_test_accounts`; `TestInternalAutoDisbursementSharesCallbackGate` covers the shared finalization gate and `wallet_withdraw.go` wiring is verified by inspection.
- Live Xendit sandbox callback verification remains NOT_RUN (owner-only provider access).
- Disbursement late conflict and refund failure metrics/alerting remain release follow-up.
- Owner clearance of `docs/agent/review-queue/2027-01-01-payment-disbursement-callback-safety.md` (`[REVIEW:money]`) before production.
- Out of scope and still open for later payment gateway readiness: `CreateTopUp` creates the gateway invoice before `CreateTransaction` so a DB failure can orphan an invoice; wallet `PENDING` transactions have no expiry sweep; legacy top-up/Xendit event-id idempotency remains separate from this disbursement path; payment intent creation still assigns provider `unassigned`.
