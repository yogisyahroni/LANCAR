---
task_id: DOKU-PAYOUT
status: PARTIAL

reality_2026_003: PARTIAL
reality_2026_011: PASS

implementation_ref: "staging 2027-01-02 working tree: integration-gateway DOKU payout adapter (doku_bank.go, doku_payout.go, doku_payout_auth.go, doku_payout_query.go, test), provider domain query/status contract, payment-service DisbursementService status + provider doku env + wallet_withdraw pending guard, order-service settlement pending guard + extracted release journal helper, config docs/examples/doctor"

tests: PASS
integration: PARTIAL
e2e: NOT_RUN
migration: N/A
migration_na_reason: "No schema or stored data change; payout status pending is derived from gateway response and existing wallet/settlement statuses."
observability: PARTIAL
security_privacy: PASS
rollback_recovery: PARTIAL

task_scope_external_proof_required: true
external_runtime_validation: NOT_RUN
release_readiness: NOT_RUN
release_followups: "Live DOKU sandbox B2B token and Kirim payout require RSA private key and registered sender identity; pending payout reconciliation worker/callback and per-user beneficiary phone source remain open."

unproven_requirements: "Independent verifier signoff; live DOKU sandbox B2B token/account inquiry/transfer/check-status with real PIN/private key; pending payout reconciler; per-user beneficiary phone/customer number instead of platform env fallback; real merchant/courier end-to-end payout."

known_blockers: "DOKU_PRIVATE_KEY_PATH/DOKU_PRIVATE_KEY, DOKU_SENDER_* identity, and DOKU payout approval/credentials are owner-only resources; no live sandbox payout can be executed from repo."

locally_actionable_remaining: "None in this work package after local tests, config docs, evidence, review queue, and push; pending reconciler and per-user phone wiring require owner design decision for payout status ownership."

blocker_resolution_attempts: "Checked available DOKU docs in local doku-docs folder; no private key or sender identity exists in .env or repo; verified integration with HTTP stub and generated RSA fixture; did not fabricate live sandbox result."

unblock_condition: "Owner provides RSA private/public key pair registered in DOKU dashboard, sender identity/KTP config, and payout merchant approval; then live sandbox B2B/payout probe and independent verifier can run."

owner_action_required: true
owner_action_summary: "Generate/register DOKU RSA key pair, set DOKU_PRIVATE_KEY_PATH or DOKU_PRIVATE_KEY plus DOKU_SENDER_* and DOKU_PAYOUT_CUSTOMER_NUMBER in integration-gateway environment, and confirm payout status reconciliation policy."

verification_after_unblock: "Live sandbox B2B token, Account Inquiry 2004200, Transfer Bank 2004300/2024300 and Check Status against DOKU sandbox, then verifier reruns unit/consumer tests and signs docs/agent/verification/DOKU-PAYOUT.md."

dependency_chain_blocked: true
next_eligible_task: NONE
party_matrix: NOT_RUN
claims_table: PRESENT
updated_at: 2027-01-02
---

# Evidence - DOKU-PAYOUT

## Scope Implemented

- `integration-gateway` DOKU Kirim adapter:
  - B2B access token at `POST /authorization/v1/access-token/b2b` with RSA SHA256 signature over `clientID|X-TIMESTAMP`, body `{"grantType":"client_credentials"}`, cached until `expiresIn` minus margin.
  - SNAP request signing HMAC_SHA512 over `POST:path:accessToken:lower(hex(sha256(body))):timestamp`, headers `X-TIMESTAMP`, `X-PARTNER-ID`, `X-EXTERNAL-ID`, `CHANNEL-ID` (env `DOKU_PAYOUT_CHANNEL_ID`, default `H2H` UNVERIFIED), `Authorization: Bearer`.
  - `CreateDisbursement` runs Account Inquiry (`/snap/v1.1/emoney/bank-account-inquiry`, requires `responseCode 2004200` and `sessionId`) then Transfer Bank (`/snap/v1.1/emoney/transfer-bank`) with required sender/beneficiary fields and maxLength validation. Never transfers without a session.
  - Status mapping: `2004300` completed; `2024300`, `4094301`, `5044300`, HTTP 202/5xx, transport error after send, and any other 2xx without PAID become pending; 4xx/other rejection errors.
  - `QueryDisbursement` calls `/snap/v1.1/qr/qr-mpm-status` with `serviceCode 43` and beneficiary context; maps `00` completed, `03` pending, `04` refunded, `06` failed.
  - Bank mapping from DOKU Kirim supported bank table (names and numeric BI codes) and e-wallet list with channel `07`; unknown bank fails closed.
  - `PaymentProvider.QueryDisbursement` contract now takes `DisbursementQuery{ReferenceID, BeneficiaryAccount, BeneficiaryBank}`; handler reads optional query params.
- `payment-service`: `DisbursementService.CreatePayout` returns `(status, error)`, parses gateway JSON `status`, selects `doku` when `ACTIVE_PAYMENT_PROVIDER=doku` and Xendit flag is off (existing Xendit flag precedence kept), forwards optional DOKU fields from `bankDetails`; for provider `doku` only explicit `status=completed` counts as completed (pending, empty, malformed, or truncated 2xx body all return pending); non-DOKU providers keep legacy body as completed; `wallet_withdraw.go` routes the result through `resolvePayoutOutcome`: error reverses, pending leaves withdrawal PENDING, otherwise completes.
- `order-service`: `disburseToMerchant` leaves settlement PROCESSING and skips ledger/notification/requeue when gateway responds `{"status":"pending"}`; release journal moved to `merchant_settlement_disburse_payout.go` so the baselined file stays 369 lines.
- Config/docs: `DOKU_PRIVATE_KEY_PATH`, `DOKU_PRIVATE_KEY`, `DOKU_SENDER_FIRST_NAME`, `DOKU_SENDER_LAST_NAME`, `DOKU_SENDER_PERSONAL_ID`, `DOKU_SENDER_PERSONAL_ID_TYPE`, `DOKU_SENDER_COUNTRY_CODE`, `DOKU_PAYOUT_CUSTOMER_NUMBER`, `DOKU_PAYOUT_CHANNEL_CODE`, `DOKU_PAYOUT_CHANNEL_ID` added to `.env.example`, `.env.production.example`, dev `docker-compose.yml` integration-gateway env, `docs/CONFIG-VARIABLES.md`, optional checks in `scripts/config_doctor.py`.

## Files Changed

- `backend/integration-gateway/internal/domain/provider.go`: `DisbursementRequest` optional DOKU fields, `DisbursementQuery`, status constants.
- `backend/integration-gateway/internal/provider/doku.go`: SNAP state on `DokuProvider`, removed payout stubs.
- `backend/integration-gateway/internal/provider/doku_bank.go`: bank/e-wallet mapping.
- `backend/integration-gateway/internal/provider/doku_payout_auth.go`: private key load, B2B token cache, SNAP signing and HTTP.
- `backend/integration-gateway/internal/provider/doku_payout.go`: validation, inquiry, transfer.
- `backend/integration-gateway/internal/provider/doku_payout_query.go`: transfer status mapping and status query.
- `backend/integration-gateway/internal/provider/doku_payout_test.go`: RSA fixture HTTP stub tests.
- `backend/integration-gateway/internal/provider/xendit.go`, `midtrans.go`, `midtrans_disbursement_test.go`, `handler/payment_handler.go`: `DisbursementQuery` adaptation; `midtrans.go` keeps 2xx as `completed` because it has no status query/reconciler; test `TestMidtransDisbursementSuccessStaysCompleted` asserts that compatibility.
- `backend/payment-service/internal/service/disbursement_service.go`, `wallet_withdraw.go`: status return, provider selection, DOKU explicit-completed fail-safe, `resolvePayoutOutcome` decision helper.
- `backend/payment-service/internal/service/disbursement_service_test.go`, `gateway_breaker_test.go`: call site signature updates.
- `backend/payment-service/internal/service/disbursement_status_test.go`: pending/completed/provider/optional fields, DOKU ambiguous 2xx pending, truncated body pending, legacy non-DOKU completed, `TestResolvePayoutOutcome` tests.
- `backend/order-service/internal/service/merchant_settlement_disburse_service.go`, `merchant_settlement_disburse_payout.go`, `merchant_settlement_disburse_payout_test.go`: pending guard, read-error fail-safe, status parser cases (pending/uppercase/completed/legacy/empty/malformed/nil/read error), journal extraction.
- `scripts/config_doctor.py`, `scripts/test_config_doctor.py`: optional DOKU payout rules.
- `.env.example`, `.env.production.example`, `docker-compose.yml`, `docs/CONFIG-VARIABLES.md`: payout variables.

## Commands / Checks Run

- `cd backend/integration-gateway && go test ./... -count=1`: PASS, all packages `ok` (`internal/provider 3.765s`), includes `TestDokuPayout*`, `TestDokuQueryDisbursementMapping`, and `TestMidtransDisbursementSuccessStaysCompleted`.
- `cd backend/payment-service && go test ./... -count=1`: PASS (`internal/service 1.230s`, all packages `ok`), includes `TestCreatePayoutReportsPendingStatus`, `TestCreatePayoutSelectsDokuAndRequiresExplicitCompleted`, `TestCreatePayoutDokuAmbiguousTwoHundredIsPending`, `TestCreatePayoutLegacyEmptyStatusStillCompletedForNonDoku`, `TestCreatePayoutTruncatedSuccessBodyIsPending`, `TestResolvePayoutOutcome`.
- `cd backend/order-service && go test ./... -count=1`: PASS (`internal/service 5.069s`, all packages `ok`), includes `TestDisburseToMerchantPendingDoesNotCompleteOrFail` and `TestSettlementPayoutPendingReadsStatus` (8 cases incl read error).
- `go vet ./...` in integration-gateway, payment-service, order-service: exit 0.
- `golangci-lint run --no-config --default=none -E errcheck` on integration-gateway `./internal/provider/... ./internal/handler/...`: `11 issues`, all pre-existing files (`tracking_webhook_handler.go`, `http_pos_adapter.go`, `logistics_test.go`, `midtrans.go:189`), none in new DOKU payout files; payment-service `./internal/service/...`: `0 issues`; order-service `./internal/service/...`: `5 issues`, all pre-existing files (including baselined `merchant_settlement_disburse_service.go:220`), none in new payout helper/test.
- `bash scripts/check-line-budget.sh`: `OK: 3263 tracked code files within budget (515 baselined).` New files <= 300 lines; baselined order-service file kept at 369 lines.
- `python scripts/test_config_doctor.py`: `all config_doctor tests passed` (exit 0), includes new payout optional field test.
- `gofmt -l` on all 19 changed/untracked Go files: empty (clean).
- `git diff --check`: only CRLF normalization warning for `.env.production.example`; no whitespace errors.
- `python scripts/tasks/validate_task_evidence.py`: `TASK EVIDENCE GATE PASSED` (exit 0; warnings for pre-existing WP-50/51/60).
- `python scripts/review_digest.py --check`: awalnya gagal karena entri `2027-01-02-doku-payout` belum masuk digest; regenerasi `python scripts/review_digest.py` lalu `--check` exit 0 (`tidak berubah`).
- Push `413939b74de33428eea14b6d2100a16f7e0f13a5` ke `origin/staging`; CI SHA tersebut: `CI/CD Staging` 53184906527 success, `Coverage Gate` 53184906503 success, `Task Evidence Gate` 53184906460 success, `Security Scan Pipeline` 53184906344 success.
- Live DOKU sandbox B2B token and payout: NOT_RUN (private key/sender identity absent).

## Cross-Layer Impact Map

| Surface | Decision | State | Evidence / Reason |
|---|---|---|---|
| Database | NO_IMPACT | - | No migration; pending state reuses existing wallet/settlement PROCESSING/PENDING statuses. |
| Backend / API (integration-gateway) | MUST_CHANGE | VERIFIED | DOKU adapter tests with generated RSA keypair and SNAP signature checks, `go test ./... -count=1` ok. |
| Backend / API (payment-service) | MUST_CHANGE | VERIFIED | `DisbursementService` status parse + provider env + wallet pending guard tests pass; live DOKU not run. |
| Backend / API (order-service) | MUST_CHANGE | VERIFIED | `TestDisburseToMerchantPendingDoesNotCompleteOrFail` and existing settlement tests pass; live DOKU not run. |
| Admin / back-office UI | NO_IMPACT | - | No admin endpoint/UI changed; pending settlements/withdrawals remain visible via existing status columns. |
| Customer web / merchant web | NO_IMPACT | - | No API response shape change for client; withdraw response still 202 pending. |
| Android / iOS | NO_IMPACT | - | No mobile client payout contract changed. |
| Notifications | MUST_CHANGE | VERIFIED | Pending payout no longer triggers merchant "funds arrived" notification in order-service; test asserts sent == 0. |
| Config / flags / env | MUST_CHANGE | VERIFIED | `.env.example`, `.env.production.example`, dev compose gateway env, `docs/CONFIG-VARIABLES.md`, config doctor optional checks + test; `docker-compose.prod.yml` has no `integration-gateway` service (`rg -n integration-gateway docker-compose.prod.yml` exit 1) so no prod compose gateway env exists to add. |
| Observability | MUST_CHANGE | PARTIAL | Structured warn/info logs added for pending payout and pending withdrawal; no dashboard/alert for stuck PROCESSING settlements yet (reconciliation follow-up). |
| Security / privacy | MUST_CHANGE | VERIFIED | Secret key loaded from env/path without logging; sender KTP/phone only from env/request; tests assert fail-closed and no secret printed; review queue `[REVIEW:pii]`. |
| Docs / contracts | MUST_CHANGE | VERIFIED | Claim, review queue, evidence, config docs updated. |
| Tests | MUST_CHANGE | VERIFIED | New unit tests for adapter, payment consumer, merchant consumer, config doctor run and pass. |
| CI / delivery | MUST_CHANGE | PARTIAL | Commit/push and CI read pending after write; recorded in round summary. |

Change type: BEHAVIORAL (payout status contract adds pending; consumers no longer treat all 2xx as completed). Backward compatibility: new `DisbursementRequest` fields optional; providers other than DOKU ignore them; `QueryDisbursement` signature changed across internal providers and handler only; gateway still returns `status` plus existing `reference_id`; legacy responses without status remain treated as completed by payment-service and order-service pending helper returns false. Rollout order: deploy integration-gateway first, then payment-service and order-service; configure DOKU payout env before enabling DOKU provider for payouts.

## Party Matrix

| Scenario | Actors | Assertions | Result | Command |
|---|---|---|---|---|
| DOKU payout adapter with HTTP stub | integration-gateway, DOKU stub (single-party component) | B2B token signature verified with generated RSA key; SNAP HMAC verified; inquiry session used in transfer; completed/pending/error mapping; e-wallet channel 07; fail-closed unknown bank/missing key/sender | PASS (component only; not multi-actor live) | `cd backend/integration-gateway && go test ./internal/provider/ -run 'TestDoku' -count=1` |
| Merchant settlement pending response | order-service, gateway stub (single-party component) | 2xx pending does not call UpdateCompleted, UpdateFailed, RequeueForRetry, or notification | PASS (component only) | `cd backend/order-service && go test ./internal/service/ -run TestDisburseToMerchantPending -count=1` |
| Customer/courier withdrawal pending response | payment-service, gateway stub (component) | CreatePayout returns pending for DOKU pending/ambiguous 2xx/truncated body and completed only for explicit completed; `resolvePayoutOutcome` maps pending to no-op, error to reversal, completed/legacy to completed; full Withdraw goroutine against DB not executed | PARTIAL | `cd backend/payment-service && go test ./internal/service/ -run 'TestCreatePayout|TestResolvePayout' -count=1` |
| Live courier withdrawal and merchant settlement across payment-service/order-service/integration-gateway/DOKU sandbox | courier, merchant, payment-service, order-service, gateway, DOKU | real B2B token, inquiry, transfer, status and reconciliation | NOT_RUN | blocked on owner RSA key/sender identity/payout approval |

## Money Invariant Checks

- Pending is neither success nor failure: order-service does not post SETTLEMENT journal and does not notify merchant; payment-service does not finalize COMPLETED or reverse balance for pending.
- No duplicate transfer on ambiguity: transport failure after send, `4094301`, `5044300`, HTTP 5xx become pending; order-service does not requeue pending; stable `SETTLE-<id>` reference is kept.
- Transaction identity: DOKU `partnerReferenceNo` is the caller reference (stable per withdrawal/settlement); transfer requires inquiry session from same account amount.
- Server-authoritative ledger unchanged: only completed path posts existing journal entries.

## Claims Table

| Claim | Label | Source |
|---|---|---|
| DOKU SNAP token uses RSA SHA256 signature over `clientID|timestamp` and body `grantType=client_credentials` | VERIFIED | `backend/integration-gateway/internal/provider/doku_payout_auth.go`; `TestDokuPayoutInquiryAndTransferCompleted` passes |
| SNAP request signature uses HMAC_SHA512 over `POST:path:token:lower(hex(sha256(body))):timestamp` and required headers | VERIFIED | `doku_payout_auth.go`; stub verifies signature and headers in test |
| Account Inquiry runs before Transfer Bank and its `sessionId` is required | VERIFIED | `doku_payout.go`; stub test asserts `sessionId: sess-1` in transfer payload |
| DOKU status mapping `2004300` completed, `2024300` pending, rejection error | VERIFIED | `doku_payout.go`, `doku_payout_query.go`; `TestDokuPayoutPendingAndFailureMapping` |
| E-wallet bank mapping uses channel `07`; unknown bank fails closed | VERIFIED | `doku_bank.go`; `TestDokuPayoutEWalletUsesChannel07`, `TestDokuPayoutFailsClosedWithoutPrivateKeyOrSender` |
| Missing private key or sender identity fails before token/transfer request | VERIFIED | `doku_payout_auth.go`, `doku_payout.go`; fail-closed test passes, tokenCalls == 0 |
| Query status maps `00/03/04/06` and requires beneficiary context | VERIFIED | `doku_payout_query.go`; `TestDokuQueryDisbursementMapping` |
| payment-service returns pending/completed, selects doku from env when Xendit flag is off, and requires explicit completed for doku 2xx (ambiguous/truncated/empty -> pending) | VERIFIED | `backend/payment-service/internal/service/disbursement_service.go`; `disbursement_status_test.go` tests pass |
| `resolvePayoutOutcome` maps gateway error to reversal, pending to pending, completed or legacy empty status to completed | VERIFIED | `backend/payment-service/internal/service/wallet_withdraw.go`; `TestResolvePayoutOutcome` passes |
| `wallet_withdraw` goroutine uses `switch resolvePayoutOutcome` so pending leaves withdrawal PENDING without finalize call | INFERRED | source read `wallet_withdraw.go` lines 206-248; full `Withdraw` goroutine with pending gateway response not executed against DB (party matrix NOT_RUN) |
| order-service pending response leaves settlement untouched; read error treated as pending; nil/empty/malformed/legacy return not pending | VERIFIED | `merchant_settlement_disburse_service.go`, `merchant_settlement_disburse_payout.go`; `TestDisburseToMerchantPendingDoesNotCompleteOrFail` and `TestSettlementPayoutPendingReadsStatus` pass |
| Midtrans 2xx remains completed so existing consumers are not stuck without a reconciler | VERIFIED | `backend/integration-gateway/internal/provider/midtrans.go`; `TestMidtransDisbursementSuccessStaysCompleted` passes |
| Config doctor validates optional DOKU payout fields | VERIFIED | `scripts/config_doctor.py`, `scripts/test_config_doctor.py`; `all config_doctor tests passed` |
| Line budget remains within baseline without editing baseline | VERIFIED | `bash scripts/check-line-budget.sh` -> `OK: 3263 tracked code files within budget (515 baselined).` |
| Live DOKU B2B/payout sandbox works | NOT_RUN | No RSA private key/sender identity available in workspace; not executed |
| Pending payout reconciliation worker/callback exists | UNKNOWN | Not implemented in this work package; recorded as release follow-up |
| CI for pushed SHA `413939b74de33428eea14b6d2100a16f7e0f13a5` | VERIFIED | All 4 workflows completed success on 2027-01-02: CI/CD Staging 53184906527, Coverage Gate 53184906503, Task Evidence Gate 53184906460, Security Scan Pipeline 53184906344 |

## Reality Gate Evaluation

- REALITY-2026-003 (evidence-based DoD): PARTIAL. Local adapter/consumer tests and config checks pass; live sandbox, reconciliation path, and independent verifier remain open.
- REALITY-2026-011 (no fake completeness): PASS. Status is PARTIAL; live sandbox/CI/tests not run are labelled NOT_RUN or PARTIAL, no fabricated results.

## Unproven / Remaining

- Live DOKU sandbox B2B token, Account Inquiry, Transfer Bank, Check Status not run; needs owner RSA key pair and sender identity config (PII/KTP) in DOKU dashboard.
- Pending payouts remain PROCESSING/PENDING with no reconciler worker or DOKU callback handler; manual reconciliation required. Needs owner/design decision on status ownership and automatic querying.
- Beneficiary phone/customer number for bank transfer currently comes from request or platform env fallback (`DOKU_PAYOUT_CUSTOMER_NUMBER`); per-user `users.phone_number` wiring was not added.
- Order-service/payment-service live end-to-end payout with real gateway and DOKU not run.
- Independent VERIFIER signoff and owner clearance of review queue entries (`[REVIEW:money] [REVIEW:pii]`) pending.
- Check-status request field set follows docs prose including beneficiary fields; docs schema lists only `originalPartnerReferenceNo`, `originalReferenceNo`, `originalExternalId`, `serviceCode` (inconsistency recorded, live sandbox validation needed).
- `X-CHANNEL-ID` default `H2H` is the only published example (for VA) and is UNVERIFIED for Kirim DOKU; make configurable via `DOKU_PAYOUT_CHANNEL_ID` (already env-driven).
