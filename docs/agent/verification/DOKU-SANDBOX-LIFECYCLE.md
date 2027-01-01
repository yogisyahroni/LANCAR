# VERIFY DOKU-SANDBOX-LIFECYCLE: DOKU Checkout webhook, wallet top-up lifecycle, status signing, refund capability

- Verification date: 2027-01-02
- Verifier: independent VERIFIER subagent (read-only apart from transient mutations that were reverted)
- Branch: `staging`
- Verified HEAD: `ad602e54b8945f1081ce66f1d87e73db92bb3c7b`
- Scope commits: `0569439`, `f797d4e`, `c8cbdfa`, `03f66c3`, `fea34f5`, `df10f2f`, `29195a7`, `2be2053`, `253cdfe`, `5cb083e6`, `ee6295e6`, `5c08db99`
- Handoffs: `docs/agent/handoff/20270101T1049Z-opencode-to-verifier.md`, `docs/agent/handoff/20270101T1714Z-opencode-to-verifier.md`
- Evidence: `docs/task-evidence/DOKU-SANDBOX-LIFECYCLE.md`
- Review queue entries: `docs/agent/review-queue/2027-01-01-doku-*.md` (10 entries) and `docs/agent/review-queue/2027-01-02-doku-status-signing-refund-capability.md`
- Local code verdict: **PASS** (with two non-blocking test-hardening findings recorded below)
- Task status after verification: **PARTIAL** (not COMPLETE)

## Verdict

**PASS for local code verification.** All required tests and checks executed and passed. Core security and money enforcers fail tests when bypassed: HMAC signature check, replay window, transition guard, unique event id conflict handling, refund capability guard, config doctor key separation, runtime key separation, and gateway method guard.

The task stays **PARTIAL**, not COMPLETE, because these remain outside local verifier proof:

1. Live DOKU-delivered SUCCESS/FAILED/EXPIRED notification end-to-end is NOT_RUN. Verifier did not call DOKU live APIs.
2. Production QRIS activation/test, production key separation on real deployment config, and production refund-service contract/execution are owner-only and NOT_RUN. DOKU refund capability is disabled (`CapabilityRefund=false`).
3. DOKU MCP Server endpoint was unavailable during builder probe on 2027-01-02 (builder-reported; verifier did not retry). Not required for REST integration.
4. Owner review-queue clearance is pending. Verifier did not clear or modify any review queue entry.
5. Status-signing helper test gap and gateway body-limit constant test gap (see Findings). Production behavior is currently correct, but these two mutations are not caught by tests.

## Commands and Actual Results

The payment-service DSN was loaded in-process from repo `.env` `DATABASE_URL` into `TEMBUS_PAYMENT_SERVICE_TEST_DATABASE_URL`; the value was never printed.

| Command | Actual result |
|---|---|
| `cd backend/payment-service`; `$dsn = ((Get-Content ..\..\.env \| Where-Object { $_ -match '^DATABASE_URL=' } \| Select-Object -First 1) -replace '^DATABASE_URL=','').Trim('"'); $env:TEMBUS_PAYMENT_SERVICE_TEST_DATABASE_URL=$dsn; go test ./... -count=1` | PASS exit 0. All packages `ok`: `cmd/api`, `internal/contract`, `internal/domain`, `internal/handler`, `internal/middleware`, `internal/provider`, `internal/provider/bnpl`, `internal/repository`, `internal/service`. Zero `FAIL` lines. `internal/service` 6.012s. |
| `cd backend/payment-service`; same env; `go test ./internal/service -run 'TestWalletTopUp' -count=1 -v` (run 1) | PASS exit 0: `PASS=7 SKIP=0 FAIL=0`. Executed: `TestWalletTopUpCustomerInvoiceThenDokuWebhookCreditsOnce`, `TestWalletTopUpAbnormalCallbacksRecordDurableExceptions`, `TestWalletTopUpLateConflictRollsBackWhenExceptionWriteFails`, `TestWalletTopUpSuccessCreditsOnceAndBalancesLedger`, `TestWalletTopUpFailedExpiredAndLateWebhookNeverCredit`, `TestWalletTopUpRejectsAttackersAndBadAmountsBeforeCredit`, `TestWalletTopUpConcurrentCallbacksCreditOnce`. |
| Same command (run 2, same database) | PASS exit 0: `PASS=7 SKIP=0 FAIL=0`, `ok tembus/payment-service/internal/service 4.042s`. |
| `cd backend/payment-service && go test ./internal/provider/... -count=1` | PASS exit 0: 27 passed in 2 packages. |
| `cd backend/payment-service && go vet ./internal/provider/...` | PASS exit 0, no output. |
| `cd backend/payment-service && go test ./internal/handler -run 'TestDokuWebhookVerificationBeforeProcessing\|TestWebhookLogsContainNoSecretsOrPii\|TestDokuWallet' -count=1 -v` | PASS exit 0: 4 tests PASS including `TestDokuWebhookVerificationBeforeProcessing` and `TestWebhookLogsContainNoSecretsOrPii`. |
| `cd backend/integration-gateway && go test ./internal/provider/... -count=1` | PASS exit 0: 72 passed in 1 package. |
| `cd backend/api-gateway && npm run test:payment-webhook` | PASS exit 0: `tsc` build then `payment webhook guard tests passed`. |
| `cd backend/api-gateway && npm test` | PASS exit 0: all 19 scripts passed (`routeAuthMatrix`, `edgeSecurityContract`, `paymentWebhookGuard`, `publicAbuseProtection`, `resilience`, etc.). |
| `python scripts/test_config_doctor.py` | PASS exit 0: `all config_doctor tests passed`. |
| `python scripts/tasks/validate_task_evidence.py` | PASS exit 0: `TASK EVIDENCE GATE PASSED`. Last lines include unrelated pre-existing warning for `docs/task-evidence/WP-60.md` invalid `party_matrix='NOT_RUN ... closure audit aggregates evidence; no multi-party runtime scenarios executed.'` (WP-60, not DOKU). |
| `python scripts/review_digest.py --check` | PASS exit 0: `docs\agent\REVIEW-DIGEST.md: tidak berubah`. |
| `bash scripts/check-line-budget.sh` | PASS exit 0: `OK: 3273 tracked code files within budget (515 baselined).` |
| `git diff --check` | PASS exit 0. |
| Independent migration Up/Down on disposable PostgreSQL database created from `.env` DSN (name never printed), using temp dir with only `database/migrations/20270101000001_wallet_webhook_events.sql`: `psql ... -c "CREATE DATABASE ..."`; `goose -dir $tmpDir postgres $targetDsn up`; constraint query; duplicate insert; `goose ... down`; table count; `DROP DATABASE` | PASS: `GOOSE_UP_EXIT=0`; `CONSTRAINT=uq_wallet_webhook_events_provider_event\|UNIQUE (provider, event_id)`; first insert exit 0; duplicate insert exit 1 with `DETAIL: Key (provider, event_id)=(doku, e1) already exists.`; `GOOSE_DOWN_EXIT=0`; `TABLE_COUNT_AFTER_DOWN=0`; `DROP_DATABASE_EXIT=0`. Temp dir removed. |
| Local DB inspection via `psql $dsn -tAc "SELECT table_name FROM information_schema.tables WHERE table_schema='public' AND table_name IN (...)"` | Observation: `goose_db_version` and `payment_intent_events` present; `wallet_webhook_events` absent in repo `.env` database. Migration was proven on disposable DB above; local dev DB has not applied this migration. Not a code defect; production migration step remains owner action. |

## Mutation Checks

Every mutation was applied temporarily, targeted test run, file reverted with `git checkout -- <path>`, and `git diff --name-only` confirmed empty before proceeding. No commit or push. Final `git status --porcelain` shows only pre-existing untracked `.agent-teams/` and `docs/audits/2026-12-31-verdict/shots/`.

| # | Mutation | Targeted test | Observed result | Reverted |
|---|---|---|---|---|
| 1 | `backend/payment-service/internal/provider/doku_webhook.go`: `dokuSignatureComponent` always appends `Digest:` line even when `digestB64` is empty | `go test ./internal/provider -run TestDokuAdapterCreateLookupAndRefundUnsupported -count=1` | **SURVIVED: test PASS exit 0.** Test server computes expected signature with same helper, so both sides include empty `Digest:`. Finding F1 below. | Yes, diff empty |
| 2 | `backend/payment-service/internal/provider/doku.go`: `call` computes digest of empty body for bodyless GET (exact pre-fix regression) | same test | **FAIL exit 1:** `adapters_test.go:49: lookup signature = "HMACSHA256=bmRe..." want bodyless signature "HMACSHA256=EsPE..."` | Yes, diff empty |
| 3 | `backend/payment-service/internal/provider/doku.go`: `CapabilityRefund: true` | same test | **FAIL exit 1:** `adapters_test.go:80: doku refund capability must stay disabled until its contract is implemented` | Yes, diff empty |
| 4 | `backend/payment-service/internal/provider/doku_webhook.go`: HMAC comparison bypassed (`if false && subtle.ConstantTimeCompare...`) | `go test ./internal/provider -run TestDokuVerifyWebhookAcceptsOfficialComponentAndRejectsBadInputs -count=1` | **FAIL exit 1:** `doku_adapter_test.go:97: doku notification with forged signature accepted` | Yes, diff empty |
| 5 | `backend/payment-service/internal/provider/doku_webhook.go`: replay window check bypassed (`if false && (skew > ... || skew < ...)`) | same test | **FAIL exit 1:** `doku_adapter_test.go:126: stale doku notification timestamp accepted` | Yes, diff empty |
| 6 | `backend/payment-service/internal/repository/postgres_wallet_webhook_events.go`: transition guard `AND status = $3` weakened to `AND $3::text IS NOT NULL` in both UPDATEs | `go test ./internal/service -run TestWalletTopUpFailedExpiredAndLateWebhookNeverCredit -count=1` (with test DB env) | **FAIL exit 1:** `late SUCCESS mutated terminal state: {balance:25000 status:COMPLETED journals:1 events:2 debit:25000 credit:25000}` for FAILED and EXPIRED subtests | Yes, diff empty |
| 7 | Same repository file: removed `ON CONFLICT (provider, event_id) DO NOTHING` from event insert | `go test ./internal/service -run TestWalletTopUpSuccessCreditsOnceAndBalancesLedger -count=1` | **FAIL exit 1:** duplicate event id returned 500, error `duplicate key value violates unique constraint "wallet_webhook_events_provider_event_id_key"` | Yes, diff empty |
| 8 | `backend/api-gateway/src/routes/paymentWebhookGuard.ts`: method check bypassed (`if (false)`) | `cd backend/api-gateway && npm run test:payment-webhook` | **FAIL exit 1:** GET returned `404 !== 405` at `paymentWebhookGuard.test.js:19` | Yes, diff empty; clean rerun PASS exit 0 |
| 9 | Same file: `PAYMENT_WEBHOOK_BODY_LIMIT_BYTES = 2 * 1024 * 1024` (from 1 MiB) | same test | **SURVIVED: test PASS exit 0.** Test imports same constant and sends `constant + 1`. Finding F2 below. | Yes, diff empty; clean rerun PASS exit 0 |
| 10 | `scripts/config_doctor.py`: `_doku_key_differs` forced to return `True, "ok"` | `python scripts/test_config_doctor.py` | **FAIL exit 1:** `AssertionError` at `test_config_doctor.py:216` in `test_doku_sandbox_key_must_differ_from_production`, `assert code != 0` | Yes, diff empty |
| 11 | `backend/payment-service/internal/provider/registry_env.go`: production sandbox-secret reuse check bypassed (`false && sandboxSecret != "" && sandboxSecret == secret`) | `go test ./internal/provider -run TestDokuConfigFromEnvSeparatesSandboxAndProduction -count=1` | **FAIL exit 1:** `registry_env_test.go:80: production reusing sandbox secret must fail, got <nil>` | Yes, diff empty |

### Findings

- **F1 (test gap, non-blocking for current code):** `TestDokuAdapterCreateLookupAndRefundUnsupported` and `TestDokuOutboundRequestSigningUsesOfficialComponent` compute expected signatures by calling `dokuSignatureComponent` itself. A mutation inside that helper can stay self-consistent and pass. The actual production regression (sending a digest for bodyless GET, mutation 2) is caught by the test. Recommended follow-up: hardcode the expected 4-line bodyless component literal in the adapter test so removal of the `digestB64 != ""` guard fails the test.
- **F2 (test gap, non-blocking for current code):** `paymentWebhookGuard.test.js` imports `PAYMENT_WEBHOOK_BODY_LIMIT_BYTES` and allocates `constant + 1`, so changing the constant to 2 MiB still passes. The 1 MiB limit is currently correct in source and enforced. Recommended follow-up: assert `PAYMENT_WEBHOOK_BODY_LIMIT_BYTES === 1024 * 1024` or send a literal 1 MiB + 1 bytes body.
- **Observation O1:** Repo `.env` database lacks `wallet_webhook_events`, while `goose_db_version` and `payment_intent_events` exist. Migration Up/Down and constraint were independently proven on a disposable DB. Owner must ensure migration is applied before deploying payment-service code.

## Spot-Check Review Queue Items

All 10 `2027-01-01-doku-*.md` entries and `2027-01-02-doku-status-signing-refund-capability.md` exist, contain task/reason/tests/evidence fields, and were not modified or cleared by verifier.

| Item | Spot-check result |
|---|---|
| Webhook multi-line signature and replay window | `provider/doku_webhook.go:16-96`: `Client-Id`, `Request-Id`, `Request-Timestamp`, `Request-Target`, `Digest`; HMAC-SHA256 base64 with `HMACSHA256=` prefix; rejects empty body, missing headers, wrong client, wrong target, malformed/stale/future timestamp, mismatched digest header, bad signature. Replay default 300s (`DOKU_WEBHOOK_REPLAY_WINDOW_SECONDS`); tests pass; mutations 4 and 5 fail tests. VERIFIED. |
| Signature before parse/apply | `handler/webhook_handler.go:61-82`: body read, `VerifyWebhook` called at line 72, `ParseNotification` at line 78, intent lookup/apply only after. `TestDokuWebhookVerificationBeforeProcessing` passes and asserts tampered webhook gets 401 and does not reach apply. VERIFIED. |
| Event idempotency unique constraint, migration | Migration defines `CONSTRAINT uq_wallet_webhook_events_provider_event UNIQUE (provider, event_id)` and index `(provider, reference_id)`; repository uses `ON CONFLICT (provider, event_id) DO NOTHING`; duplicate event is no-op; mutation 7 fails test; independent goose Up/Down/duplicate insert PASS. VERIFIED. |
| Ledger balance and credit once | `service/wallet_topup_webhook.go:98-129`: cash_main debit `tx.Amount + tx.Fee`; customer_wallet_liability credit `tx.Amount`; platform_fee_revenue credit `tx.Fee` when fee > 0; single `WithTx` with event insert, status transition, balance update, journal. Scenario `TestWalletTopUpSuccessCreditsOnceAndBalancesLedger` passes twice; admin reconciliation asserts debit=credit=51_000. VERIFIED. |
| FAILED/EXPIRED no credit; late SUCCESS no resurrection | `wallet_topup_webhook.go:77-95,140-155`: only `PENDING` to target transition credits; non-completed terminal moves status only; late SUCCESS after terminal logs and returns 200 without credit. `TestWalletTopUpFailedExpiredAndLateWebhookNeverCredit` passes twice; mutation 6 fails test. VERIFIED. |
| API gateway POST-only, 1 MiB, raw Buffer, rate limiter | `routes/paymentWebhookGuard.ts` rejects non-POST 405 with `Allow: POST`, `express.raw` limit 1 MiB returns 413; `routes/payments.ts:53-69` mounts `providerWebhookLimiter` then guard then proxy to `/webhooks/doku`; `proxyPipeline.ts:38-56` keeps Buffer and writes exact bytes with content-length; `routeAuthMatrix.ts:204-211` public rule POST only for payments path. Tests pass; mutation 8 fails. 1 MiB constant value not pinned by test (F2). VERIFIED behavior, test gap F2. |
| Sandbox vs production key separation fail-closed | `scripts/config_doctor.py:44-68,90-99`: DOKU production rules (`DOKU_ENV=production`, production URL rejecting sandbox, client id/secret differ from sandbox vars, notification https). `provider/registry_env.go:66-136`: DOKU_ENV must agree with base URL host, production rejects sandbox URL and sandbox client/secret reuse, request target required starting `/`. `integration-gateway/internal/provider/doku.go` and test pass; `cmd/api/main.go:112-134` calls `validateProductionDoku()`. Mutations 10 and 11 fail tests. Tests assert secret values not printed. VERIFIED. |
| No secret or PII in logs | `TestWebhookLogsContainNoSecretsOrPii` passes, asserting absence of `doku-secret`, signature, fixture email, fixture phone, `HMACSHA256`. Handler rejection log only correlation id/provider; wallet logs only provider/reference/event id/status/amount/wallet id. Diff scan of DOKU commits found only placeholder env values, synthetic test fixtures (`doku-secret`, `scenario-doku-secret`, `TOPSECRET_DOKU_*` test constants, fixture email/phone), and variable names; no real credential, DSN, or live PII. `.env.example` and `.env.production.example` DOKU secrets are empty; compose uses `${VAR:-}` substitution. VERIFIED. |
| Invoice fields, gateway provider, topup redirect/idempotency, active provider, internal auth, checkout signing, webhook event source, public allowlist | Review queue reasons align with code and test names cited; `integration-gateway` provider tests, `payment-service` scenario tests, api-gateway auth matrix/edge tests pass. `X-Internal-Api-Key` uses env fallback without logging; `routeAuthMatrix` public DOKU rule POST only. Spot-checked by file reads and full test runs; no contrary evidence found. VERIFIED at spot-check depth. |

## Evidence, Party Matrix, Claims Table Check

- `docs/task-evidence/DOKU-SANDBOX-LIFECYCLE.md` frontmatter: `status: PARTIAL`, `party_matrix: PASS`, `claims_table: PRESENT`, `owner_action_required: true`, `locally_actionable_remaining` records only verifier and owner items. No COMPLETE claim. Validator exit 0.
- Evidence file has Cross-Layer Impact Map with concrete reasons, Party Matrix table with 7 local PASS rows and 1 owner-only NOT_RUN live row, Money Invariant Checks, and Claims Table. `party_matrix: PASS` is consistent for the local multi-party scenarios; live DOKU row is explicitly NOT_RUN and listed in `unproven_requirements`.
- Sampled claims rerun: payment-service full suite, scenario tests twice, provider tests, integration-gateway provider tests, api-gateway payment-webhook and full npm test, config doctor, validator, review digest check, line budget, git diff check, migration Up/Down and duplicate constraint. All matched evidence claims.
- Claims not rerun by verifier: live DOKU sandbox probe transcripts, DOKU MCP endpoint unavailability, CI workflow runs, golangci-lint/errcheck counts, Docker builds. These remain builder-reported or out of required scope; verifier did not access DOKU live APIs or secrets.

## Claims Table (Verifier)

| Claim | Label | Source |
|---|---|---|
| Payment-service full suite passes on real local test DB with scenarios executing | VERIFIED | Command run 2027-01-02, exit 0; `TestWalletTopUp` run twice PASS=7 SKIP=0 FAIL=0 |
| Provider, integration-gateway, api-gateway, config doctor, validator, digest, line budget, diff check pass | VERIFIED | Commands table above, all exit 0 |
| Migration creates unique `(provider, event_id)` and Up/Down works on disposable Postgres | VERIFIED | Independent goose/psql run 2027-01-02, logs in Commands table |
| HMAC signature check, replay window, transition guard, event conflict, refund capability, key separation, gateway method guard fail tests when bypassed | VERIFIED | Mutation rows 2,3,4,5,6,7,8,10,11 all FAIL exit 1 |
| Digest-line helper mutation and gateway 1 MiB constant mutation are caught by tests | NOT TRUE / FAIL | Mutation rows 1 and 9 survived; findings F1 and F2 |
| No real secret or live PII in DOKU diff/config | VERIFIED | Diff scan, placeholder env files, log capture test PASS |
| Local `.env` DB has `wallet_webhook_events` migrated | NOT TRUE | `psql` query found `goose_db_version` and `payment_intent_events`, not `wallet_webhook_events` |
| Task COMPLETE | FALSE | Evidence `status: PARTIAL`; live owner checks NOT_RUN; review queue clearance pending |
| Live DOKU sandbox SUCCESS notification, production QRIS, production refund execution | NOT_RUN / ASSUMED builder-reported | Evidence Unproven/Remaining; verifier did not call DOKU live API |
| CI runs on builder commits green | ASSUMED builder-reported | Evidence Claims Table; verifier did not query GitHub Actions |

## Limitations

- Verifier did not call DOKU live API, did not use real DOKU credentials, and never printed DSN or secrets.
- Live multi-party end-to-end with DOKU-delivered SUCCESS/FAILED/EXPIRED callback remains NOT_RUN and owner-only.
- Production QRIS, production key separation, production refund execution, and merchant beneficiary/destination refund contract remain owner decisions/checks.
- DOKU MCP endpoint availability was not re-probed; treated as builder-reported blocker for tooling only.
- Tests use synthetic fixture secrets/PII (`pii@example.test`, fixture phone, test client/secret strings), not real customer data.
- Two mutation survivors (F1, F2) are recorded as test-hardening follow-ups; they do not alter current production behavior verified by source and other tests.
- Review queue entries remain uncleared and evidence remains PARTIAL. Verifier did not modify evidence, review queue, or any file other than this report.

## Addendum 2027-01-02: test hardening F1/F2

Follow-up delta re-verified on 2027-01-02. Verdict unchanged: **PASS for local code verification**; task remains **PARTIAL** because live DOKU-delivered SUCCESS notification, production QRIS/key separation/refund execution are owner-only, and review-queue clearance is pending.

### Commit inspection

- Commit `56d68ccb674cc8ad4745af51c2ae0d27ca9677b0` (`test(doku): DOKU-SANDBOX-LIFECYCLE harden verifier findings F1 and F2`): 2 files changed, 6 insertions, 2 deletions. Production code unchanged; only test files changed:
  - `backend/payment-service/internal/provider/adapters_test.go`: expected bodyless GET signature component is now built from an explicit literal string (no `dokuSignatureComponent` helper reuse).
  - `backend/api-gateway/scripts/paymentWebhookGuard.test.js`: asserts `PAYMENT_WEBHOOK_BODY_LIMIT_BYTES === 1024 * 1024` and sends a literal `1024 * 1024 + 1` byte body.
- `git show --name-only 56d68ccb` lists only those two test files. No production source changed.
- Diff and commit message scan: 0 em dash characters; no secrets introduced (only header names and numeric limit literals).
- During verification HEAD advanced to `1b722006de031e8c4ac07d3c3ee68b3e14b2d755` (`fix(doku): DOKU-SANDBOX-LIFECYCLE keep adapters_test.go within line budget`), a formatting-only condensation of the same explicit component string in `adapters_test.go` (1 insertion, 4 deletions, no production code change, 0 em dash). Provider tests and vet were rerun on this HEAD and passed.

### Commands and actual results (delta)

| Command | Actual result |
|---|---|
| `git show --stat --oneline 56d68ccb` | PASS: 2 test files changed, 6 insertions, 2 deletions |
| `cd backend/payment-service && go test ./internal/provider/... -count=1` | PASS exit 0: 27 passed in 2 packages (also PASS exit 0 after HEAD moved to `1b722006`) |
| `cd backend/payment-service && go vet ./internal/provider/...` | PASS exit 0, no output (also PASS after `1b722006`) |
| `cd backend/api-gateway && npm run test:payment-webhook` | PASS exit 0: `tsc` build then `payment webhook guard tests passed` |
| `cd backend/api-gateway && npm test` | PASS exit 0 (all 19 scripts passed) |

### Mutations rechecked (F1 and F2 now caught)

| # | Mutation | Targeted test | Observed result | Reverted |
|---|---|---|---|---|
| F1 | `backend/payment-service/internal/provider/doku_webhook.go`: `dokuSignatureComponent` always appends `Digest:` line even when `digestB64` is empty | `go test ./internal/provider -run TestDokuAdapterCreateLookupAndRefundUnsupported -count=1` | **FAIL exit 1:** `adapters_test.go:49: lookup signature = "HMACSHA256=RYP2whvOO84wpNTds4qmprbg3JC8kX84TZtfF+vvHRU=", want bodyless signature "HMACSHA256=SzNfiFmQvCWANQoSnjiqNe5eAat4ZpjHeC2wcV+H6Ho="` | Yes; `git diff --name-only -- backend/payment-service/internal/provider/doku_webhook.go` empty |
| F2 | `backend/api-gateway/src/routes/paymentWebhookGuard.ts`: `PAYMENT_WEBHOOK_BODY_LIMIT_BYTES` changed from `1024 * 1024` to `2 * 1024 * 1024` | `npm run test:payment-webhook` | **FAIL exit 1:** `AssertionError` at `paymentWebhookGuard.test.js:29`, actual `2097152`, expected `1048576`, `strictEqual` | Yes; clean rerun PASS exit 0; `git diff --name-only -- backend/api-gateway/src/routes/paymentWebhookGuard.ts` empty |

### Findings closure

- **F1 (Digest helper mutation survivor): CLOSED.** Explicit bodyless component literal in `adapters_test.go` now catches forcing an empty `Digest:` line. Test also still catches the bodyless GET call-site regression.
- **F2 (gateway 1 MiB constant mutation survivor): CLOSED.** Test now pins `PAYMENT_WEBHOOK_BODY_LIMIT_BYTES` to `1024 * 1024` and sends a literal 1 MiB + 1 byte body; changing the constant to 2 MiB fails the test.
- Note: during the delta check, a concurrent builder working-tree edit to `docs/task-evidence/DOKU-SANDBOX-LIFECYCLE.md` was present and left untouched by verifier. Verifier wrote only this report addendum; no commit or push performed.
- Task remains PARTIAL. Owner-only live DOKU checks, production QRIS/key separation/refund execution, and review queue clearance remain open.
