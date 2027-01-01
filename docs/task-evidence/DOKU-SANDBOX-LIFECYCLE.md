---
task_id: DOKU-SANDBOX-LIFECYCLE
status: PARTIAL

reality_2026_003: PARTIAL
reality_2026_011: PASS

implementation_ref: "staging DOKU hardening (payment-service provider/doku.go status signing and refund capability, provider/doku_webhook.go, provider/registry_env.go, service/wallet_topup_webhook.go, repository/postgres_wallet_webhook_events.go, database/migrations/20270101000001_wallet_webhook_events.sql, api-gateway paymentWebhookGuard.ts, scripts/config_doctor.py, cmd/api/main.go); prior DOKU commits 0569439 f797d4e c8cbdfa 03f66c3 fea34f5 df10f2f 29195a7 2be2053 253cdfe; 2027-01-02 live sandbox probe fix; verifier PASS in docs/agent/verification/DOKU-SANDBOX-LIFECYCLE.md; test hardening commits 56d68ccb and 1b722006"

tests: PASS
integration: PASS
e2e: NOT_RUN
migration: PASS
observability: PARTIAL
security_privacy: PASS
rollback_recovery: PASS

task_scope_external_proof_required: true
external_runtime_validation: NOT_RUN
release_readiness: NOT_RUN
release_followups: "Live DOKU sandbox SUCCESS notification end-to-end, QRIS production activation/test, production key separation check, and production refund-service contract/execution remain owner-only checks; DOKU Refund capability is disabled in the adapter until a beneficiary/destination contract exists."

unproven_requirements: "live DOKU-delivered SUCCESS/FAILED/EXPIRED notification end-to-end NOT_RUN; QRIS sandbox NOT_RUN because DOKU does not support QRIS in Sandbox; production QRIS, production credentials/key separation, and production refund execution NOT_RUN (owner-only); DOKU MCP Server endpoint unavailable for agent tooling probe on 2027-01-02. Independent verifier PASS for local code is recorded in docs/agent/verification/DOKU-SANDBOX-LIFECYCLE.md."
known_blockers: "Owner-only DOKU live sandbox SUCCESS notification and production credentials; owner production/live checks; DOKU MCP Server unavailable for agent tooling (sandbox /mcp returns 500, production mcp.doku.com/mcp returns 503 on 2027-01-02) but not required for REST integration"
locally_actionable_remaining: "NONE in builder scope after independent VERIFIER PASS (docs/agent/verification/DOKU-SANDBOX-LIFECYCLE.md) and test hardening commit 56d68ccb closing findings F1/F2; remaining items need owner live/production checks, refund-contract decision, and review-queue clearance."
blocker_resolution_attempts: "Fixed DOKU-scoped CI failures on ee6295e6; LEAD then resolved shared workflow REDIS_PASSWORD, make test-scenarios, and npm advisories in commit 16037a29 (handoff 20270101T1214Z: all workflows success on that SHA). On 2027-01-02 live DOKU sandbox probe: CreateInvoice succeeded, payment-service Lookup returned 400 when bodyless GET included empty-body Digest; fixed signature component to omit Digest when digest is empty and verified sandbox Lookup returns PENDING. Confirmed official docs do not document POST /orders/v1/refunds; documented Refund Service needs beneficiary/destination fields absent from RefundRequest, so adapter refund is disabled and returns ErrCapabilityUnsupported."
unblock_condition: "Owner executes production QRIS/live SUCCESS notification checks, decides the production refund-service contract, and clears review queue entries."
owner_action_required: true
owner_action_summary: "Owner must clear review queue entries 2027-01-01-doku-*.md and the 2027-01-02 status-signing/refund-capability entry before production, execute the numbered production/live checks below, and decide whether to model DOKU Refund Service beneficiary/destination fields; QRIS sandbox is unsupported by DOKU."
verification_after_unblock: "Rerun payment-service, api-gateway, integration-gateway and config doctor tests; run TestWalletTopUp scenarios twice on real Postgres; run migration Up/Down; execute live DOKU sandbox SUCCESS callback when an eligible transaction exists; verify live sandbox Lookup status transition after payment simulator."
dependency_chain_blocked: false
next_eligible_task: NONE

party_matrix: PASS
claims_table: PRESENT

updated_at: 2027-01-02
---

# Evidence - DOKU-SANDBOX-LIFECYCLE

Scope: DOKU Checkout integration across `integration-gateway`, `payment-service`, `api-gateway`, config doctor, and wallet top-up flow. Label legend: VERIFIED (observed in this run with source), INFERRED, ASSUMED, UNKNOWN.

## Scope Implemented

- Review queue entries added for the nine DOKU commits (`0569439`, `f797d4e`, `c8cbdfa`, `03f66c3`, `fea34f5`, `df10f2f`, `29195a7`, `2be2053`, `253cdfe`) and one hardening entry, each naming enforcers and tests: `docs/agent/review-queue/2027-01-01-doku-*.md`.
- DOKU webhook verification uses the official multi-line component (`Client-Id`, `Request-Id`, `Request-Timestamp`, `Request-Target`, `Digest`) with HMAC-SHA256 base64 and `HMACSHA256=` prefix. Missing/wrong `Client-Id`, missing/wrong `Request-Target`, malformed/missing/stale/future timestamp outside replay window, digest mismatch, tampered/forged/legacy raw-body signature, empty body, and unconfigured target are rejected. Signature verification runs in the handler before parsing or applying anything.
- Replay window is configurable via `DOKU_WEBHOOK_REPLAY_WINDOW_SECONDS` (default 300, marked internal policy UNVERIFIED/ILLUSTRATIVE); `DOKU_REQUEST_TARGET` defaults to path of `DOKU_NOTIFICATION_URL`.
- Event idempotency: migration `20270101000001_wallet_webhook_events.sql` creates `wallet_webhook_events` with `UNIQUE (provider, event_id)` (`uq_wallet_webhook_events_provider_event`) and index `(provider, reference_id)`. `HandleTopUpWebhook` records the event, applies a conditional `PENDING -> target` transition, credits the wallet, and writes the ledger journal inside one `WithTx`. Duplicate event id is a logged no-op. A second distinct SUCCESS event id for an already-completed transaction is acknowledged but never credits again. Concurrent callbacks credit once.
- Provider data is authoritative for amount, currency, and status; DOKU webhook requires positive amount and non-empty currency; currency must be IDR; amount must equal `tx.Amount + tx.Fee`. Unsupported statuses are rejected. FAILED and EXPIRED move status only without credit. Late SUCCESS after terminal FAILED/EXPIRED is acknowledged (200) without resurrecting or crediting.
- Ledger: on COMPLETED transition, `wallet_topup` journal `LEDGER-DEP-<reference>` debits `cash_main` by `tx.Amount + tx.Fee`, credits `customer_wallet_liability` by `tx.Amount`, and credits `platform_fee_revenue` by `tx.Fee` when fee > 0. Debits equal credits; one top-up produces one journal and one credit.
- Public route `/api/v1/payments/doku`: `paymentWebhookGuard` accepts POST only (405 with `Allow: POST` otherwise), enforces raw body limit 1 MiB (413 on overflow), converts to raw `Buffer` forwarded untouched by `prepareProxyRequest`, and sits behind existing `providerWebhookLimiter`. `routeAuthMatrix` payment webhook public rule matches POST only; other methods fall through to `payment-api` JWT auth.
- Key separation and config: DOKU sandbox and production credentials are separated and rejected when reused. `DOKU_ENV` inferred from `DOKU_BASE_URL` host containing `sandbox`; mismatch fails closed; production requires https URL without `sandbox`, strong secret, https notification URL; config doctor enforces `ACTIVE_PAYMENT_PROVIDER` allowlist and DOKU production rules without printing values; `integration-gateway` `configured()` rejects wrong env/base URL/key reuse; `cmd/api` `validateProductionDoku()` fails production startup when DOKU credentials/config violate separation.
- Logging: signature rejection logs only correlation id/provider; duplicate/late wallet webhook logs contain provider, reference id, event id, status/amount and never signature, secret, payload, email, or phone. Handler log test proves no `doku-secret`, `HMACSHA256`, signature, email, or phone appears.
- Live sandbox fix (2027-01-02): bodyless DOKU status GET now omits `Digest` from the signature component (`dokuSignatureComponent` includes Digest only when non-empty); `Lookup` succeeds with live sandbox `PENDING`. DOKU refund capability is disabled (`CapabilityRefund=false`, `Refund` returns `ErrCapabilityUnsupported`) because `POST /orders/v1/refunds` is undocumented and the documented Refund Service needs beneficiary/destination fields not modeled by `RefundRequest`.
- Multi-party scenario tests on real PostgreSQL (disposable schema per test, dropped on cleanup) cover customer, wallet, DOKU webhook, and admin reconciliation.

## Files Changed

- Provider/security: `backend/payment-service/internal/provider/{doku.go,doku_webhook.go,doku_adapter_test.go,provider.go,midtrans.go,xendit.go,resilient_adapter.go,resilient_adapter_test.go,adapters_test.go,notification.go,registry_env.go,registry_env_test.go}`
- Handler: `backend/payment-service/internal/handler/{webhook_handler.go,webhook_handler_test.go,webhook_doku_wallet_test.go}`
- Domain/service/repository: `backend/payment-service/internal/domain/wallet.go`, `backend/payment-service/internal/service/{wallet_topup_webhook.go,wallet_topup_webhook_test.go,wallet_topup_scenario_test.go,wallet_topup_create_scenario_test.go,provider_router_test.go}`, `backend/payment-service/internal/repository/{postgres_repository.go,postgres_wallet_webhook_events.go}`
- Migration: `database/migrations/20270101000001_wallet_webhook_events.sql`
- Production config guard: `backend/payment-service/cmd/api/main.go`
- Integration gateway: `backend/integration-gateway/internal/provider/{doku.go,doku_provider_test.go}`
- API gateway: `backend/api-gateway/src/routes/paymentWebhookGuard.ts`, `backend/api-gateway/src/routes/payments.ts`, `backend/api-gateway/src/proxyPipeline.ts`, `backend/api-gateway/src/routeAuthMatrix.ts`, `backend/api-gateway/scripts/{paymentWebhookGuard.test.js,edgeSecurityContract.test.js,routeAuthMatrix.test.js}`, `backend/api-gateway/package.json`
- Config/docs/frontend: `.env.example`, `.env.production.example`, `docker-compose.yml`, `docker-compose.prod.yml`, `docs/CONFIG-VARIABLES.md`, `scripts/config_doctor.py`, `scripts/config_doctor_checks.py`, `scripts/test_config_doctor.py`, `frontend/src/components/WalletWidget.tsx`
- Process docs: `docs/agent/claims/DOKU-SANDBOX-LIFECYCLE.md`, `docs/agent/handoff/20270101T1049Z-opencode-to-lead.md`, `docs/agent/handoff/20270101T1049Z-opencode-to-verifier.md`, `docs/agent/handoff/20270101T1106Z-opencode-to-lead-staging-ci.md`, `docs/agent/review-queue/2027-01-01-doku-*.md`, `docs/agent/review-queue/2027-01-02-doku-status-signing-refund-capability.md`, `docs/agent/REVIEW-DIGEST.md`, `docs/agent/verification/DOKU-SANDBOX-LIFECYCLE.md`

## Commands / Checks Run

- `cd backend/payment-service && go test ./... -count=1` with `TEMBUS_PAYMENT_SERVICE_TEST_DATABASE_URL` from local `.env` (not printed): exit 0, all packages `ok`.
- `go test ./internal/service -run 'TestWalletTopUp' -count=1 -v` run 1: `PASS` for all 5 scenario tests (`ok ... 2.628s`); run 2: `ok ... 3.100s`. Both consecutive runs passed on the same database.
- `go test ./internal/provider/... ./cmd/api -count=1`: `ok .../internal/provider 0.926s`, `ok .../internal/provider/bnpl 0.314s`, `ok .../cmd/api 0.230s`.
- `cd backend/integration-gateway && go test ./internal/provider/... -count=1`: `ok tembus/integration-gateway/internal/provider 2.792s`.
- `cd backend/api-gateway && npm test`: exit 0, includes `Route auth matrix tests passed`, `edge security contract tests passed`, `payment webhook guard tests passed`, and `tsc` build.
- `python scripts/test_config_doctor.py`: `all config_doctor tests passed` (exit 0).
- Migration check on disposable PostgreSQL database `tembus_doku_mig_check` using native `psql` + `goose -dir <temp> postgres <tmpDsn> up`: exit 0, table created; duplicate insert `(doku, e1)` rejected with `uq_wallet_webhook_events_provider_event`; `goose ... down`: exit 0, table dropped (count 0); database dropped afterward.
- `python scripts/line_budget.py` after staging new files: `OK: 3246 tracked code files within budget (515 baselined).` (`adapters_test.go` kept at 406; `WalletWidget.tsx` reduced to 523 by formatting-only condensation; all new source files <= 286 lines).
- `git diff --check`: exit 0.
- `python scripts/tasks/validate_task_evidence.py`: exit 0, `TASK EVIDENCE GATE PASSED` with warning `evidence file does not match a TASK-ID heading in the master task` (expected for slug `DOKU-SANDBOX-LIFECYCLE`; freshness fields present and parsed with no errors).
- `python scripts/review_digest.py` -> wrote `docs/agent/REVIEW-DIGEST.md` (40 entries, 10 DOKU entries); `python scripts/review_digest.py --check` -> exit 0 (`tidak berubah`).
- Final targeted rerun after ledger fee adjustment: `go test ./internal/provider/... ./internal/handler/... ./internal/service/... ./cmd/api -count=1` -> exit 0; `cd backend/integration-gateway && go test ./internal/provider/... -count=1` -> ok; `cd backend/api-gateway && npm run test:payment-webhook` -> `payment webhook guard tests passed`; `python scripts/test_config_doctor.py` -> `all config_doctor tests passed`.
- Independent VERIFIER (2027-01-02, `docs/agent/verification/DOKU-SANDBOX-LIFECYCLE.md`): PASS for local code verification. Reran payment-service `go test ./... -count=1` with local test DB env (DSN not printed), `TestWalletTopUp` scenario subset twice (`PASS=7 SKIP=0 FAIL=0` each), provider tests and vet, integration-gateway provider tests, api-gateway `npm run test:payment-webhook` and `npm test`, config doctor, evidence validator, review digest, line budget, `git diff --check`, and independent migration Up/Down on disposable Postgres. Verifier mutations caught: bodyless GET empty-body digest at call site, refund capability true, HMAC bypass, replay-window bypass, transition guard weakened, `ON CONFLICT` removal, gateway method guard bypass, config doctor key-diff bypass, runtime sandbox-secret reuse bypass. Surviving findings F1/F2 were fixed test-only in `56d68ccb` and `1b722006`; verifier addendum confirms both mutations now fail the tests and reruns pass (provider 27 tests, api-gateway 19 scripts).
- CI on pushed SHA `5cb083e662d9da54afc3da0195491e776b42f135` (GitHub Actions read 2027-01-01):
  - `Task Evidence Gate` run 53128270962: success.
  - `CI/CD Staging` run 53128271130: success for Repository Gates, Payment Service Test (race), Migration Test, Frontend Build, Admin Dashboard Accessibility, Admin Service Test, Auth Service Test, Merchant Service Test (race), Order Service Test (race), Routing Service Test, Datalake Worker Test, Developer Platform Service Test, Merchant Web Unit Test; failure for Errcheck Ratchet (Linux) and Observability Guard.
  - `Coverage Gate` run 53128271044: failure, `backend/payment-service | statement | 44.91% | 36.9% | +8.06 | 8/2 | SKIP-FAIL` (only service below floor or missing artifact).
  - `Security Scan Pipeline` run 53128271006: SAST and Secret Detection success; SCA Scan failure (`High/critical npm audit finding in ./frontend`, `./backend/admin-service`, `./admin-dashboard`, `./merchant-web`); Security Gate failure; IaC/SBOM skipped.
- CI follow-up fixes in builder scope (commit `ee6295e6c182bfa143c52ab0a08cb471486aa51f`):
  - `cd backend/payment-service && TEMBUS_TEST_DATABASE_URL=<local env>` with `TEMBUS_PAYMENT_SERVICE_TEST_DATABASE_URL` unset: `go test ./... -count=1 -json` exit 0, `skips=2` (only pre-existing repository tests `TestCompensationGuardAgainstStagingPostgres` and `TestPaymentIntentAndRefundIdempotencyAgainstStagingSchema`; all 6 scenario test events executed). Scenario fallback also passed twice consecutively with `-run 'TestWalletTopUp' -count=1`.
  - `cd backend/integration-gateway && golangci-lint run --default=none --enable=errcheck --max-same-issues=0 --max-issues-per-linter=0 ./...`: 37 findings = baseline `scripts/errcheck-baseline.json` 37 (previously 38 due to `internal/provider/doku.go` unchecked `resp.Body.Close`). `go test ./internal/provider/... -count=1`: `ok tembus/integration-gateway/internal/provider 3.127s`.
  - `docker compose config --quiet` with CI env plus `REDIS_PASSWORD=ci-only-redis-password`: exit 0. Workflow files remain unchanged (LEAD-only per AGENTS.md 14.7); handoff `docs/agent/handoff/20270101T1106Z-opencode-to-lead-staging-ci.md`.
  - Local `npm audit --omit=dev --audit-level=high --json` in `frontend`, `backend/admin-service`, `admin-dashboard`, `merchant-web`: high `ws` (and `engine.io-client`/`socket.io-adapter`) advisories; `git diff bb02cb95..HEAD --name-only` shows no package-lock/runtime dependency change from this task.
- CI on follow-up SHA `ee6295e6c182bfa143c52ab0a08cb471486aa51f` (GitHub Actions read 2027-01-01):
  - `Task Evidence Gate` run 53129838164: success.
  - `Coverage Gate` run 53129838171: success (`Per-service coverage gate` success); DOKU-scoped skip-budget failure resolved.
  - `Security Scan Pipeline` run 53129838174: success; SCA skipped by changed-path filter (no npm manifest changed), Secret Detection/SAST/Security Gate success.
  - `CI/CD Staging` run 53129838200: 21 success, 8 skipped, 1 failure. Errcheck Ratchet (Linux) success, Payment Service Test (race) success, Migration Test success, Repository Gates success, Admin Dashboard Accessibility success; only `Observability Guard` failure. Failed job log (`gh run view 53129838200 --log-failed`): `error while interpolating services.redis.command: required variable REDIS_PASSWORD is missing a value: REDIS_PASSWORD is required`. Workflow file fix is LEAD-only (handoff above); builder did not edit workflow files.
- 2027-01-02 builder verification after live-probe fix:
  - `cd backend/payment-service && go test ./internal/provider/... -count=1`: `ok tembus/payment-service/internal/provider 1.442s`, `ok tembus/payment-service/internal/provider/bnpl 0.576s`.
  - `cd backend/payment-service && go test ./... -count=1 -json` with local test DB env: `go_test_exit=0 pass=346 fail=0 skip=0 pkg_fail=0`.
  - `cd backend/payment-service && go vet ./internal/provider/...`: exit 0.
  - `cd backend/payment-service && golangci-lint run --default=none --enable=errcheck --max-same-issues=0 --max-issues-per-linter=0 ./...`: `0 issues.`
  - `bash scripts/check-line-budget.sh`: `OK: 3263 tracked code files within budget (515 baselined).`
  - `git diff --check`: exit 0.
  - Live DOKU sandbox probe (env loaded from local `.env`, values never printed): `integration-gateway` `CreateInvoice` returned `create_ok ref=PROBE-... host=staging.doku.com has_path_or_token=true`; `payment-service` `DokuAdapter.Create` returned `create_ok ref=PROBE2-... requires_action=true action_host=staging.doku.com raw_len=453`. Before signature fix `Lookup` returned `lookup_error=provider responded Bad Request`; after fix `Lookup` returned `lookup_ok raw_status=PENDING raw_len=226` and raw sandbox status response showed `"status":"PENDING"`. Temporary probe programs were removed after recording results.

## Cross-Layer Impact Map

| Surface | Decision | State | Evidence / Reason |
|---|---|---|---|
| Database | MUST_CHANGE | VERIFIED | migration `20270101000001_wallet_webhook_events.sql` Up/Down + unique constraint tested on disposable Postgres |
| Backend / API (payment-service) | MUST_CHANGE | VERIFIED | provider/handler/service/repository tests and real-Postgres scenarios pass; live sandbox create plus Lookup PENDING verified 2027-01-02 |
| Backend / API (integration-gateway) | MUST_CHANGE | VERIFIED | provider tests pass including DOKU env/base URL/key separation |
| Backend / API (api-gateway) | MUST_CHANGE | VERIFIED | `npm test` exit 0 incl. payment webhook guard/method/size/rate limit contract |
| Admin / back-office UI | NO_IMPACT | - | No admin UI change required for DOKU integration; admin reconciliation is verified via SQL assertions in scenarios |
| Customer web | MUST_CHANGE | VERIFIED | `WalletWidget.tsx` redirect path retained (formatting-only trim); `useWalletStore.ts` type already in prior commit; no new frontend behavior added in this round |
| Android / iOS | NO_IMPACT | - | No Android/iOS source change touched by this task; no DOKU mobile client exists in repo |
| Notifications | NO_IMPACT | - | No notification template/trigger changed; webhook responses only |
| Config / flags / env | MUST_CHANGE | VERIFIED | `.env.example`, `.env.production.example`, compose files, `docs/CONFIG-VARIABLES.md`, config doctor tests, runtime guards |
| Observability | MUST_CHANGE | PARTIAL | Structured logs for duplicate/late/completed/rejected added and checked for secret/PII absence; dashboards/alerts not part of this task and remain release follow-up |
| Security / privacy | MUST_CHANGE | VERIFIED | signature-before-processing, replay window, method/body guard, key separation, no secret/PII in logs |
| Docs / contracts | MUST_CHANGE | VERIFIED | evidence, review queue entries, claim, handoffs, config variables doc updated |
| Tests | MUST_CHANGE | VERIFIED | unit, handler, gateway, config doctor, real-Postgres multi-party scenarios |
| CI / delivery (staging) | SHOULD_CHANGE | VERIFIED | DOKU-scoped CI failures resolved on ee6295e6; LEAD resolved shared workflow `REDIS_PASSWORD`, `make test-scenarios`, and npm advisories in commit 16037a29 with all workflows success; 2027-01-02 builder commit `5c08db995d2a1035d6dbd1782434271722571d2c` all workflows success (CI/CD Staging 53171691641, Coverage Gate 53171691737, Task Evidence Gate 53171691767, Security Scan Pipeline 53171691841) |

Change type: BEHAVIORAL (webhook verification contract and wallet webhook state machine/migration). Backward compatibility: legacy `HandleTopUpCallback` kept unchanged for existing tests; Xendit PAID routes through `HandleTopUpWebhook`; Midtrans/Xendit `VerifyWebhook` updated to request struct. Rollout order: apply migration first, deploy payment-service, then integration-gateway/api-gateway, then run production config doctor before enabling DOKU in production.

## Party Matrix

| Scenario | Actors | Assertions | Result | Command |
|---|---|---|---|---|
| Customer top-up, DOKU SUCCESS, admin reconciliation | customer, wallet, DOKU webhook, admin | `CreateTopUp` returns `TOPUP-key-1` total 51_000 fee 1_000 and sends `X-Payment-Provider: doku`; idempotent replay does not call gateway again; signed SUCCESS credits 50_000; duplicate callback adds no event/credit; admin sees balance 50_000, status COMPLETED, 1 journal, 1 event, debit=credit=51_000; customer `GetBalance` shows 50_000 | PASS | `cd backend/payment-service && go test ./internal/service -run TestWalletTopUpCustomerInvoiceThenDokuWebhookCreditsOnce -count=1` |
| Success credit once and balanced ledger | DOKU webhook, wallet, admin | SUCCESS callback credits 50_000 once; journal `LEDGER-DEP-<ref>` balanced at 51_000 (cash_main debit 51_000, liability credit 50_000, fee revenue credit 1_000); same event id replay leaves 1 event; second event id recorded but no extra credit or journal | PASS | `go test ./internal/service -run TestWalletTopUpSuccessCreditsOnceAndBalancesLedger -count=1` |
| FAILED and EXPIRED never credit; late SUCCESS ignored | DOKU webhook, wallet, admin | FAILED/EXPIRED sets terminal status, balance 0, 0 journals; late SUCCESS returns 200 but status stays FAILED/EXPIRED, balance 0, 0 journals | PASS | `go test ./internal/service -run TestWalletTopUpFailedExpiredAndLateWebhookNeverCredit -count=1` |
| Forged signature and wrong amount rejected | attacker, DOKU webhook, wallet, admin | forged signature returns 401; authentic but wrong amount is acknowledged 200 after one durable `WALLET_TOPUP_AMOUNT_MISMATCH` exception (superseded behavior: see `PAYMENT-CALLBACK-EXCEPTIONS.md`); transaction stays PENDING, balance 0, 0 journals, 0 events | PASS | `go test ./internal/service -run TestWalletTopUpRejectsAttackersAndBadAmountsBeforeCredit -count=1` |
| Concurrent duplicate callbacks | DOKU (two deliveries), wallet, admin | two concurrent signed SUCCESS callbacks with different event ids both return 200; balance 30_000, COMPLETED, 1 journal, debit=credit=30_000 | PASS | `go test ./internal/service -run TestWalletTopUpConcurrentCallbacksCreditOnce -count=1` |
| Gateway public route guard | attacker/client, api-gateway | GET returns 405 with `Allow: POST`; small POST body reaches proxy as raw Buffer; body > 1 MiB returns 413; `providerWebhookLimiter` mounted before proxy; route matrix public rule POST only | PASS | `cd backend/api-gateway && npm test` |
| Live DOKU sandbox invoice create and status lookup | integration-gateway, payment-service, DOKU sandbox | signed CreateInvoice returns `staging.doku.com` checkout URL; bodyless status GET succeeds with `PENDING`; no secret printed | PASS | local sandbox probe 2027-01-02, temporary cmd removed after run |
| Live DOKU sandbox SUCCESS notification, QRIS production, refund | customer, DOKU, payment-service, owner | real DOKU-delivered payment callback credits wallet, production QRIS works, refund contract confirmed | NOT_RUN | owner-only steps below; DOKU Refund capability disabled |

## Money Invariant Checks

- Ledger balanced: asserted in unit test (`CreateJournalWithEntries` returns `ErrLedgerUnbalanced` when debit != credit) and in every scenario reconciliation (`SUM(debit_idr) == SUM(credit_idr)`).
- Charge equals parts: webhook amount must equal `tx.Amount + tx.Fee`; journal debits cash_main by total paid, credits wallet liability by top-up amount and platform fee revenue by fee.
- Refund reverses once: DOKU adapter advertises `CapabilityRefund=false` and returns `ErrCapabilityUnsupported`; no DOKU refund path exists until the documented Refund Service beneficiary/destination contract is modeled.
- No negative balance: wallet credit only via positive provider amount; no debit in top-up webhook; lock/version check in `UpdateBalance`.
- Idempotent replay changes nothing: duplicate event id and duplicate terminal/late callbacks re-read state and credit nothing; scenario asserts balance/journals/events unchanged.

## Claims Table

| Claim | Label | Source |
|---|---|---|
| DOKU webhook signature uses multi-line component and HMAC-SHA256 base64 `HMACSHA256=`; malformed, wrong client, wrong target, stale/future, tampered, forged, legacy raw-body, empty body, unconfigured target are rejected | VERIFIED | `backend/payment-service/internal/provider/doku_webhook.go`, `doku_adapter_test.go`, `go test ./internal/provider/... -count=1` exit 0 |
| Signature verification runs before parse/apply; forged request returns 401 without dispatch | VERIFIED | `backend/payment-service/internal/handler/webhook_handler.go`, `webhook_handler_test.go`, `go test ./internal/handler/... -count=1` exit 0 |
| Event id idempotency uses `UNIQUE(provider,event_id)` in `wallet_webhook_events`; duplicate event id is no-op, second success event id does not double credit, concurrent callbacks credit once | VERIFIED | `database/migrations/20270101000001_wallet_webhook_events.sql`, `service/wallet_topup_webhook.go`, `service/wallet_topup_scenario_test.go`, scenario tests run twice |
| Amount, currency, and status come from provider notification or DB transaction, not client; DOKU requires positive amount and IDR; amount equals `tx.Amount + tx.Fee`; unknown status rejected | VERIFIED | `provider/notification.go`, `service/wallet_topup_webhook.go`, `service/wallet_topup_webhook_test.go`, `handler/webhook_doku_wallet_test.go` |
| FAILED/EXPIRED move status only; late SUCCESS after terminal state returns 200 without credit or resurrection | VERIFIED | `service/wallet_topup_webhook.go`, `service/wallet_topup_scenario_test.go` |
| Wallet credit is one per top-up via conditional PENDING transition and one ledger journal `LEDGER-DEP-<ref>`; debit cash_main total paid = credit liability amount + credit platform_fee_revenue fee | VERIFIED | `service/wallet_topup_webhook.go:96-115`, `wallet_topup_webhook_test.go`, `wallet_topup_create_scenario_test.go` |
| Customer `CreateTopUp` replay is idempotent and does not call gateway twice; scenario sends `X-Payment-Provider: doku` and reconciles admin SQL | VERIFIED | `service/wallet_topup_create_scenario_test.go`, scenario test passed twice |
| Gateway public route is POST only (405 otherwise), enforces 1 MiB raw body (413), forwards raw Buffer, sits behind `providerWebhookLimiter`; route matrix public rule POST only | VERIFIED | `backend/api-gateway/src/routes/paymentWebhookGuard.ts`, `payments.ts`, `proxyPipeline.ts`, `routeAuthMatrix.ts`, `scripts/paymentWebhookGuard.test.js`, `npm test` exit 0 |
| Sandbox and production DOKU credentials separated and rejected on reuse in config doctor, integration-gateway, and payment-service production startup | VERIFIED | `scripts/config_doctor.py`, `scripts/test_config_doctor.py` (`all config_doctor tests passed`), `provider/registry_env.go`, `provider/registry_env_test.go`, `integration-gateway/internal/provider/doku_provider_test.go`, `cmd/api/main.go`, `go test ./cmd/api` ok |
| No secret, signature, or PII in logs; late/duplicate wallet webhook logs omit payload and PII | VERIFIED | `handler/webhook_doku_wallet_test.go` log capture, `service/wallet_topup_webhook.go:117-139` |
| Migration creates `wallet_webhook_events` with unique constraint and index; Up and Down succeed on disposable PostgreSQL database | VERIFIED | `psql` + `goose up` exit 0, duplicate `(doku,e1)` rejected with `uq_wallet_webhook_events_provider_event`, `goose down` exit 0, DB dropped |
| QRIS sandbox returns `400 {"message":["PAYMENT CHANNEL IS INACTIVE"]}`; official DOKU docs state QRIS is not supported in Sandbox | VERIFIED | prior sandbox run recorded in this evidence file (2026-12-31); https://docs.doku.com/get-started/manage-business/manage-payment-methods/qris.md read 2026-12-31 |
| DOKU status Lookup signs bodyless GET without `Digest`; live sandbox Lookup returns 200 `PENDING` after fix (before fix 400) | VERIFIED | `backend/payment-service/internal/provider/doku.go`, `doku_webhook.go`, `adapters_test.go`; live sandbox probe transcript in Commands / Checks Run 2027-01-02; `go test ./internal/provider/... -count=1` exit 0 |
| DOKU refund capability disabled; `POST /orders/v1/refunds` is not documented and Refund Service needs beneficiary/destination fields absent from `RefundRequest` | VERIFIED | `backend/payment-service/internal/provider/doku.go:82-90,182-186`, `adapters_test.go` test `TestDokuAdapterCreateLookupAndRefundUnsupported`; https://docs.doku.com/developers/payout/refund-service/initiate-refund.md read 2027-01-02 |
| Live DOKU-delivered SUCCESS notification, QRIS production, production refund execution | UNKNOWN / NOT_RUN | No live eligible payment completed in this round; production QRIS and refund-service contract remain owner-only |
| Signed EXPIRED callback against local handler persisted `VA-TEST-20261230175924` as EXPIRED and replay left one event row (prior manual sandbox check) | VERIFIED (prior round observation, not rerun live this round) | Old evidence section 3 dated 2026-12-31; current round deterministically proves EXPIRED/idempotency behavior on real Postgres via tests |
| Raw integration-gateway invoice creation has no dedupe by `reference_id` (two checkout URLs observed); wallet top-up dedupe is enforced by `idx_customer_wallet_topup_reference_unique` | VERIFIED | prior duplicate-invoice observation recorded 2026-12-31; index in `database/migrations/20260921000001_wallet_topup_idempotency.sql`; scenario replay test |
| Payment-service scenario tests run when only shared `TEMBUS_TEST_DATABASE_URL` is set (Coverage Gate harness); skip count is 2, within `maxSkips` 2 | VERIFIED | `TEMBUS_TEST_DATABASE_URL=<local> go test ./... -count=1 -json` with payment env unset: exit 0, skips=2 (two pre-existing repository tests only) |
| Integration-gateway errcheck count is 37, equal to baseline 37 after checking `resp.Body.Close` | VERIFIED | `golangci-lint run --default=none --enable=errcheck ... ./...` in `backend/integration-gateway`: 37 findings; `scripts/errcheck-baseline.json` integration-gateway 37 |
| CI on SHA 5cb083e6: Task Evidence Gate success; Payment Service Test (race), Migration Test, Frontend Build, Repository Gates success; Errcheck Ratchet, Observability Guard, Coverage Gate, SCA fail | VERIFIED | GitHub Actions runs 53128270962, 53128271130, 53128271044, 53128271006 read 2027-01-01; failure logs quoted under Commands / Checks Run |
| CI on SHA ee6295e6: Task Evidence Gate success; Coverage Gate success; Security Scan success (SCA skipped); CI/CD Staging 21 success, 8 skipped, only Observability Guard fails on missing REDIS_PASSWORD env in workflow compose step | VERIFIED | GitHub Actions runs 53129838164, 53129838171, 53129838174, 53129838200 read 2027-01-01; failed job log quoted under Commands / Checks Run |
| SCA high advisories are pre-existing in four npm apps and not introduced by the DOKU diff | VERIFIED | `git diff bb02cb95..HEAD --name-only` has no package-lock/runtime dependency change; local npm audit reports ws/engine.io-client/socket.io-adapter high; prior run 52964767297 skipped SCA; ee6295e6 SCA skipped by changed-path filter |
| Shared CI blockers resolved by LEAD commit 16037a29: workflow `REDIS_PASSWORD`, `make test-scenarios`, npm advisories; all workflows success on that SHA | VERIFIED | `docs/agent/handoff/20270101T1214Z-lead-to-opencode.md` read 2027-01-02; SHA `16037a290857eac53c099e9d90ae5d3b03fbcd2c`; runs 53134378487, 53134378745, 53134378517, 53134378542 |
| DOKU MCP Server endpoints unavailable during probe (`api-sandbox.doku.com/doku-mcp-server/mcp` 500, `mcp.doku.com/mcp` 503) | VERIFIED | shell probe 2027-01-02; not required for REST integration, no OpenCode MCP config changed |
| Independent VERIFIER PASS for local code verification; all required tests/checks rerun, 9 mutation groups caught; task remains PARTIAL pending owner live checks and review-queue clearance | VERIFIED | `docs/agent/verification/DOKU-SANDBOX-LIFECYCLE.md` (2027-01-02), verifier report includes migration Up/Down on disposable Postgres, scenario tests twice, gateway tests, and claims sampling |
| Verifier findings F1/F2 hardened and mutation-confirmed caught: explicit bodyless GET signature assertion and exact 1 MiB body-limit assertion | VERIFIED | Commits `56d68ccb` and `1b722006` (test-only); verifier addendum 2027-01-02: F1 always-Digest mutation fails `TestDokuAdapterCreateLookupAndRefundUnsupported`, F2 2 MiB mutation fails `paymentWebhookGuard.test.js:29`; provider 27 tests and api-gateway all 19 scripts pass |

## Reality Gate Evaluation

- REALITY-2026-003 (evidence-based DoD): PARTIAL. Local implementation, tests, scenarios, migration proofs, and independent VERIFIER PASS are present; live sandbox/production proof and owner clearance are not yet complete.
- REALITY-2026-011 (no fake completeness): PASS. Status is PARTIAL, not COMPLETE; all NOT_RUN and UNKNOWN items are listed explicitly and no fabricated live results are claimed.

## Unproven / Remaining

### Sandbox limits and contradiction reconciliation

- QRIS: sandbox channel activation fails with `400 {"message":["PAYMENT CHANNEL IS INACTIVE"]}`; DOKU documentation states QRIS is not supported in Sandbox. Production QRIS activation and test are owner-only.
- Old evidence conflict: the previous file listed `EXPIRED transition` under "Not run" while also recording a signed EXPIRED callback that returned `SUCCESS` and persisted `VA-TEST-20261230175924 | EXPIRED | EXPIRED`. Reconciliation: that manual signed callback against the local handler was observed in the prior round (2026-12-31) and is kept as a prior-round observation; a DOKU-delivered EXPIRED notification and a real DOKU-delivered SUCCESS payment notification were not run live. This round proves the EXPIRED transition, replay idempotency, and late webhook handling deterministically with signed HTTP requests against the handler on real Postgres.
- Duplicate invoice reference: raw `POST /api/internal/payment/invoice` still returns two checkout URLs for the same reference (no application dedupe at integration-gateway). Wallet top-up is protected by the `TOPUP-%` unique index and idempotent replay, but gateway-level invoice dedupe remains an open follow-up for owner.
- Status/refund: 2027-01-02 live sandbox probe verified `GET /orders/v1/status/{invoice_number}` succeeds when bodyless GET signature omits `Digest`; adapter fixed and Lookup returned `PENDING`. `POST /orders/v1/refunds` is not a documented DOKU endpoint; documented Refund Service (`POST /refund-service/merchant/api/refund`) requires beneficiary/destination fields not modeled, so DOKU refund capability is disabled and returns `ErrCapabilityUnsupported`.
- Observability: structured logs exist and were checked for secret/PII leakage; metrics and alerts for webhook failures/duplicates remain release follow-up.
- Top-up fee revenue is now booked in the new `HandleTopUpWebhook` journal; legacy `HandleTopUpCallback` keeps its historical two-entry journal for existing tests.

### Staging CI follow-up (resolved by LEAD)

- DOKU-scoped failures on 5cb083e6 were fixed in builder commit `ee6295e6` and confirmed on that SHA: Coverage Gate success, Errcheck Ratchet success, Task Evidence Gate success.
- Shared blockers were resolved by LEAD in commit `16037a290857eac53c099e9d90ae5d3b03fbcd2c` (`docs/agent/handoff/20270101T1214Z-lead-to-opencode.md`, read 2027-01-02): workflow compose `REDIS_PASSWORD`, `make test-scenarios`, and npm high advisories. CI/CD Staging run 53134378487, Task Evidence Gate run 53134378745, Coverage Gate run 53134378517, Security Scan Pipeline run 53134378542 all success on that SHA.
- 2027-01-02 builder commit `5c08db995d2a1035d6dbd1782434271722571d2c` (DOKU status signing and refund capability): all workflows success (`CI/CD Staging` run 53171691641, `Coverage Gate` run 53171691737, `Task Evidence Gate` run 53171691767, `Security Scan Pipeline` run 53171691841; read from GitHub Actions 2027-01-02).

### DOKU MCP Server tooling probe (2027-01-02)

- `POST/GET/OPTIONS https://api-sandbox.doku.com/doku-mcp-server/mcp` returned HTTP 500 `{"error":{"message":"Internal DOKU Server error, please contact our team","type":"api_error"}}`.
- `https://mcp.doku.com/mcp` returned HTTP 503 `Service Temporarily Unavailable`; `https://api.doku.com/doku-mcp-server/mcp` returned 404; `https://api-sandbox.doku.com/` returned 200.
- No OpenCode MCP config was changed. DOKU MCP is agent tooling, not required for the backend REST integration; retry when DOKU restores the endpoint.

### Production / live items NOT_RUN (owner action required)

Owner action steps:

1. In DOKU production/mini-dashboard activate the desired payment channels including QRIS. Prepare production credentials `DOKU_CLIENT_ID` and `DOKU_SECRET_KEY` distinct from sandbox values, `DOKU_ENV=production`, `DOKU_BASE_URL=https://api.doku.com` (no `sandbox` substring), `DOKU_NOTIFICATION_URL` on an https production host, and `DOKU_REQUEST_TARGET` matching the public webhook path. Store them in the deployment secret manager or environment, never in git, docs, logs, or screenshots.
2. Run the production migration runner so `database/migrations/20270101000001_wallet_webhook_events.sql` is applied before deploying new payment-service code; confirm `wallet_webhook_events` and its unique constraint exist.
3. Run `python scripts/config_doctor.py` against the production environment file/mode and confirm DOKU checks pass without printing secret values; confirm `validateProductionDoku()` allows startup only when env, https URLs, strong key, and key separation are satisfied.
4. Create a small real top-up with QRIS and with VIRTUAL_ACCOUNT_BCA in production/live environment, pay it, confirm DOKU delivers a signed SUCCESS callback that returns `SUCCESS`, credits the wallet exactly once, and writes one balanced ledger journal. Replay the callback and confirm one event row and no second credit; send FAILED/EXPIRED or out-of-order status and confirm no credit or resurrection.
5. Confirm production status polling and decide the Refund Service beneficiary/destination contract (`POST /refund-service/merchant/api/refund`) before enabling DOKU refunds; record verified behavior without secrets or customer PII.
6. Owner reviews the DOKU review queue entries (`2027-01-01-doku-*.md` and `2027-01-02-doku-status-signing-refund-capability.md`), now that VERIFIER signed `docs/agent/verification/DOKU-SANDBOX-LIFECYCLE.md`, then clears them. Evidence must remain PARTIAL until the required live checks are complete.

All DOKU review-queue entries apply to production gating (`[REVIEW:money]`, `[REVIEW:authz]`, `[REVIEW:migration]`, `[REVIEW:pii]`); staging may carry them, production must wait for owner clearance.
