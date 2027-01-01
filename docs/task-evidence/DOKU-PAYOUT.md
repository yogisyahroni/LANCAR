---
task_id: DOKU-PAYOUT
status: PARTIAL

reality_2026_003: PARTIAL
reality_2026_011: PASS

implementation_ref: "staging 2027-01-02: commit 413939b74de33428eea14b6d2100a16f7e0f13a5 (integration-gateway DOKU payout adapter, payment-service consumer, order-service settlement consumer), c8672e88 (runbook, live blocker evidence), a4eaacc7 (pending branch tests), verifier report docs/agent/verification/DOKU-PAYOUT.md PASS local; live sandbox B2B token OK, payout rejected due partner not registered"

tests: PASS
integration: PARTIAL
e2e: NOT_RUN
migration: N/A
migration_na_reason: "No schema or stored data change; payout pending is derived from gateway response and existing wallet/settlement statuses."
observability: PARTIAL
security_privacy: PASS
rollback_recovery: PARTIAL

task_scope_external_proof_required: true
external_runtime_validation: PARTIAL
release_readiness: NOT_RUN
release_followups: "Live Kirim DOKU sandbox payout after DOKU partner activation, production credentials/key separation/deposit/sender identity, pending payout reconciler/callback, per-user beneficiary phone wiring, and real merchant/courier end-to-end payout remain follow-ups."

unproven_requirements: "Live Account Inquiry 2004200, Transfer Bank 2004300/2024300, and Check Status success against DOKU sandbox after Kirim DOKU/KD SNAP partner registration; pending payout reconciler/callback; per-user beneficiary phone/customer number instead of platform env fallback; real merchant/courier end-to-end payout; owner clearance of review queue [REVIEW:money] [REVIEW:pii]. Independent verifier PASS for local code is recorded in docs/agent/verification/DOKU-PAYOUT.md."

known_blockers: "DOKU has not registered/activated this brand/partner for Kirim DOKU (KD SNAP) in sandbox: live B2B token HTTP 200 code 2007300 succeeds, but live Account Inquiry returns HTTP 403 code 4034215, Check Status returns HTTP 403 code 4035315 (Partner Id has not been registered), and dashboard Kirimdoku APIs return HTTP 400 BS02 (brand not registered). Settings -> Service -> Tambah Layanan has no Kirim DOKU/Transfer Service activation; Payout Reports shows deposit balance 0. Official Kirim DOKU docs require KD SNAP partner onboarding via DOKU Sales/Integration and ASPI approval."

locally_actionable_remaining: "NONE in builder scope after independent verifier PASS and pending-branch test coverage commit a4eaacc7; remaining items need DOKU Kirim DOKU activation, owner clearance of the review queue, or owner design decisions on pending reconciliation and per-user beneficiary phone."

blocker_resolution_attempts: "Generated a 2048-bit RSA sandbox key pair outside the repo (openssl pkey -check valid, derived public key matches, Windows ACL only current user), uploaded public key in dashboard (UI confirmed saved), and ran live probe on 2027-01-02: B2B token HTTP 200 responseCode 2007300 expiresIn 900; Account Inquiry and Check Status with dummy non-real data returned HTTP 403 4034215/4035315. Explored dashboard self-service Tambah Layanan (175 services, only Batch Payout under Payouts), Payout Reports (deposit 0), Settings/API Keys (Merchant Public Key saved; Token URL empty but token works), and Kirimdoku dashboard APIs (HTTP 400 BS02). Read official Kirim DOKU docs confirming KD SNAP onboarding requires ASPI approval and DOKU Sales/Integration coordination."

unblock_condition: "DOKU Sales/Integration registers/activates the brand/partner for Kirim DOKU/KD SNAP sandbox (and confirms deposit/top-up and approved CHANNEL-ID); owner sets sender/payout env; then live Account Inquiry 2004200 + sessionId, Transfer Bank, and Check Status can run and evidence can be updated; owner clears review queue after verifier signs."

owner_action_required: true
owner_action_summary: "Contact DOKU Sales/Integration for Kirim DOKU/KD SNAP sandbox activation (brand registration, ASPI/developer site onboarding, deposit/top-up if needed), ask for approved CHANNEL-ID and sender identity requirements; after activation set DOKU_PRIVATE_KEY_PATH and DOKU_SENDER_*/DOKU_PAYOUT_* in integration-gateway, run live payout probe, and give owner clearance for [REVIEW:money] [REVIEW:pii]."

verification_after_unblock: "Live sandbox B2B token, Account Inquiry 2004200 with sessionId, Transfer Bank 2004300/2024300 and Check Status against DOKU sandbox, then rerun integration-gateway/payment-service/order-service tests, config doctor, evidence validator, and verifier signoff."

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
- Config/docs: `DOKU_PRIVATE_KEY_PATH`, `DOKU_PRIVATE_KEY`, `DOKU_SENDER_FIRST_NAME`, `DOKU_SENDER_LAST_NAME`, `DOKU_SENDER_PERSONAL_ID`, `DOKU_SENDER_PERSONAL_ID_TYPE`, `DOKU_SENDER_COUNTRY_CODE`, `DOKU_PAYOUT_CUSTOMER_NUMBER`, `DOKU_PAYOUT_CHANNEL_CODE`, `DOKU_PAYOUT_CHANNEL_ID` added to `.env.example`, `.env.production.example`, dev `docker-compose.yml` integration-gateway env, `docs/CONFIG-VARIABLES.md`, optional checks in `scripts/config_doctor.py`. Operational runbook (`docs/runbooks/doku-kirim-payout.md`) maps dashboard fields vs env, key registration, codes, and the Kirim DOKU activation process.

## Files Changed

- `backend/integration-gateway/internal/domain/provider.go`: `DisbursementRequest` optional DOKU fields, `DisbursementQuery`, status constants.
- `backend/integration-gateway/internal/provider/doku.go`: SNAP state on `DokuProvider`, removed payout stubs.
- `backend/integration-gateway/internal/provider/doku_bank.go`: bank/e-wallet mapping.
- `backend/integration-gateway/internal/provider/doku_payout_auth.go`: private key load, B2B token cache, SNAP signing and HTTP.
- `backend/integration-gateway/internal/provider/doku_payout.go`: validation, inquiry, transfer.
- `backend/integration-gateway/internal/provider/doku_payout_query.go`: transfer status mapping and status query.
- `backend/integration-gateway/internal/provider/doku_payout_test.go`: RSA fixture HTTP stub tests.
- `backend/integration-gateway/internal/provider/doku_payout_pending_test.go`: pending status branches, inquiry fail-closed without transfer, transport error after send stays pending without retry (commit a4eaacc7).
- `backend/integration-gateway/internal/provider/xendit.go`, `midtrans.go`, `midtrans_disbursement_test.go`, `handler/payment_handler.go`: `DisbursementQuery` adaptation; `midtrans.go` keeps 2xx as `completed` because it has no status query/reconciler; test `TestMidtransDisbursementSuccessStaysCompleted` asserts that compatibility.
- `backend/payment-service/internal/service/disbursement_service.go`, `wallet_withdraw.go`: status return, provider selection, DOKU explicit-completed fail-safe, `resolvePayoutOutcome` decision helper.
- `backend/payment-service/internal/service/disbursement_service_test.go`, `gateway_breaker_test.go`: call site signature updates.
- `backend/payment-service/internal/service/disbursement_status_test.go`: pending/completed/provider/optional fields, DOKU ambiguous 2xx pending, truncated body pending, legacy non-DOKU completed, `TestResolvePayoutOutcome` tests.
- `backend/order-service/internal/service/merchant_settlement_disburse_service.go`, `merchant_settlement_disburse_payout.go`, `merchant_settlement_disburse_payout_test.go`: pending guard, read-error fail-safe, status parser cases (pending/uppercase/completed/legacy/empty/malformed/nil/read error), journal extraction.
- `scripts/config_doctor.py`, `scripts/test_config_doctor.py`: optional DOKU payout rules.
- `.env.example`, `.env.production.example`, `docker-compose.yml`, `docs/CONFIG-VARIABLES.md`: payout variables; CONFIG-VARIABLES links the runbook.
- `docs/runbooks/doku-kirim-payout.md`: DOKU dashboard vs env mapping, RSA key setup, sandbox/production env template, response codes, activation blocker, and security rules.
- `docs/agent/verification/DOKU-PAYOUT.md`: independent verifier report (PASS local code verification, 4 money-path mutations caught, addendum for pending-branch coverage; task remains PARTIAL).

## Commands / Checks Run

- `cd backend/integration-gateway && go test ./... -count=1`: PASS, all packages `ok` (`internal/provider 3.765s`), includes `TestDokuPayout*`, `TestDokuQueryDisbursementMapping`, and `TestMidtransDisbursementSuccessStaysCompleted`. Verifier rerun: first full run hit pre-existing flaky `TestTomTomBreakerOpensAndSkipsOutboundCalls`; targeted rerun and full rerun PASS; after a4eaacc7 full run PASS (`internal/provider 4.084s`). New tests: `TestDokuTransferStatusPendingBranches`, `TestDokuPayoutInquiryWithoutSessionNeverTransfers`, `TestDokuPayoutTransferTransportErrorAfterSendStaysPending` PASS.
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
- Live DOKU sandbox probe (2027-01-02, temporary scratch probe outside repo, no token/secret printed):
  - `go run . token`: `mode=token http=200 responseCode=2007300 expiresIn=900 tokenLen=454` (access token not printed).
  - `go run . inquiry` with dummy data (bank `014`, account `0987654321`, amount `10000.00`, non-real phone): `http=403`, body `{"responseCode":"4034215","responseMessage":"Transaction Not Permitted. [Partner Id has not been registered]"}`.
  - `go run . status` with dummy data: `http=403`, body `{"responseCode":"4035315","responseMessage":"Transaction Not Permitted. [Partner Id has not been registered]"}`.
  - Transfer Bank was not sent because Account Inquiry did not return HTTP 200 / `2004200` / `sessionId`; adapter fail-closed path requires session.
- Sandbox key and ACL check:
  - `openssl pkey -in <path> -noout -check` -> `Key is valid`; derived public key matches stored public key -> `MATCH`.
  - `icacls <private-key>` -> only current Windows user `(F)` after `/inheritance:r /grant:r`.
  - Private key is outside repo; no private key committed; `.env` remains gitignored.
- Dashboard exploration (2027-01-02, browser session, no credentials recorded):
  - `Edit Merchant Public Key` + `SAVE KEY` -> UI confirmed `Merchant Public Key has been saved`.
  - `Settings -> Service -> Tambah Layanan`: 175 services listed, `Batch Payout` under `Payouts` only; no Kirim DOKU / Transfer Service activation.
  - `https://sandbox.doku.com/bo/payout/reports`: `Batas Saldo 0`, `Saldo Deposit 0`.
  - `GET /kirimdoku/web/api/v3/one-dashboard/account-statement/list` and `/payout/list` returned HTTP 400 `BS02` (`Brand ID ... is not Registered in Kirimdoku` / `Merchant is not registered in KirimDoku`).
  - Dashboard sidebar/API Keys: Token URL empty; B2B token still succeeded live, so it is not a blocker for B2B token.
- Official docs check (read 2027-01-02): `https://developers.doku.com/payout/kirim-doku` states KD SNAP partner go-live requires ASPI approval, sandbox functional test, developer site test via ASPI portal, and coordination with DOKU Sales and Integration teams. `https://developers.doku.com/payout/kirim-doku/transfer-bank` documents channel codes `07` (Bank Deposit) and `11` (BI-FAST). `https://developers.doku.com/payout/kirim-doku/unpaid-notification` documents sandbox simulation notes (bank other than `002`, account containing `12345`, channel `07` or omitted), not yet verified on this account.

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
| Security / privacy | MUST_CHANGE | VERIFIED | Secret key loaded from env/path without logging; sender KTP/phone only from env/request; tests assert fail-closed validation and zero B2B token calls on invalid input; code inspection confirms no secret/PII logging in the payout adapter; review queue `[REVIEW:pii]`. |
| Docs / contracts | MUST_CHANGE | VERIFIED | Claim, review queue, evidence, config docs, and `docs/runbooks/doku-kirim-payout.md` updated; runbook linked from CONFIG-VARIABLES. |
| Tests | MUST_CHANGE | VERIFIED | New unit tests for adapter, payment consumer, merchant consumer, config doctor run and pass; verifier reran all three modules, applied 4 money-path mutations (all caught) and verified pending-branch tests in a4eaacc7 (`docs/agent/verification/DOKU-PAYOUT.md`). |
| CI / delivery | MUST_CHANGE | PARTIAL | Commit/push and CI read pending after write; recorded in round summary. |

Change type: BEHAVIORAL (payout status contract adds pending; consumers no longer treat all 2xx as completed). Backward compatibility: new `DisbursementRequest` fields optional; providers other than DOKU ignore them; `QueryDisbursement` signature changed across internal providers and handler only; gateway still returns `status` plus existing `reference_id`; legacy responses without status remain treated as completed by payment-service and order-service pending helper returns false. Rollout order: deploy integration-gateway first, then payment-service and order-service; configure DOKU payout env before enabling DOKU provider for payouts.

## Party Matrix

| Scenario | Actors | Assertions | Result | Command |
|---|---|---|---|---|
| DOKU payout adapter with HTTP stub | integration-gateway, DOKU stub (single-party component) | B2B token signature verified with generated RSA key; SNAP HMAC verified; inquiry session used in transfer; completed/pending/error mapping; e-wallet channel 07; fail-closed unknown bank/missing key/sender | PASS (component only; not multi-actor live) | `cd backend/integration-gateway && go test ./internal/provider/ -run 'TestDoku' -count=1` |
| Merchant settlement pending response | order-service, gateway stub (single-party component) | 2xx pending does not call UpdateCompleted, UpdateFailed, RequeueForRetry, or notification | PASS (component only) | `cd backend/order-service && go test ./internal/service/ -run TestDisburseToMerchantPending -count=1` |
| Customer/courier withdrawal pending response | payment-service, gateway stub (component) | CreatePayout returns pending for DOKU pending/ambiguous 2xx/truncated body and completed only for explicit completed; `resolvePayoutOutcome` maps pending to no-op, error to reversal, completed/legacy to completed; full Withdraw goroutine against DB not executed | PARTIAL | `cd backend/payment-service && go test ./internal/service/ -run 'TestCreatePayout|TestResolvePayout' -count=1` |
| Live integration-gateway adapter against DOKU sandbox | integration-gateway, DOKU sandbox (single-party adapter probe) | B2B token HTTP 200 `2007300`; Account Inquiry and Check Status rejected HTTP 403 `4034215`/`4035315` because partner not registered; transfer not sent without inquiry session | PARTIAL (token PASS; payout endpoints blocked by DOKU partner registration) | Scratch probe `go run . token`, `go run . inquiry`, `go run . status` (2027-01-02; outputs above) |
| Live courier withdrawal and merchant settlement across payment-service/order-service/integration-gateway/DOKU sandbox | courier, merchant, payment-service, order-service, gateway, DOKU | real B2B token, inquiry 2004200, transfer 2004300/2024300, status and reconciliation | NOT_RUN | blocked on DOKU Kirim DOKU/KD SNAP partner activation (`4034215`/`BS02`) |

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
| DOKU status mapping `2004300` completed; `2024300`, `4094301`, `5044300`, 5xx, 202/2xx without PAID pending; rejection error; transport error after send pending without retry | VERIFIED | `doku_payout.go`, `doku_payout_query.go`; `TestDokuPayoutPendingAndFailureMapping`, `TestDokuTransferStatusPendingBranches`, `TestDokuPayoutTransferTransportErrorAfterSendStaysPending` (a4eaacc7) |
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
| Sandbox RSA key pair valid, public key matches, private key ACL restricted to current user | VERIFIED | `openssl pkey -noout -check`, public key comparison `MATCH`, `icacls` output 2027-01-02 |
| DOKU dashboard saved merchant public key | VERIFIED | Browser UI confirmation `Merchant Public Key has been saved`, 2027-01-02 |
| Live DOKU sandbox B2B token works with generated key pair | VERIFIED | Scratch probe `go run . token`: HTTP 200 `responseCode=2007300`, `expiresIn=900`, token length 454 (not printed), 2027-01-02 |
| Live sandbox Account Inquiry and Check Status are rejected because partner is not registered | VERIFIED | Scratch probe `go run . inquiry` -> HTTP 403 `4034215`; `go run . status` -> HTTP 403 `4035315`; messages `Partner Id has not been registered`, 2027-01-02 |
| Dashboard Kirimdoku APIs report brand not registered in Kirimdoku | VERIFIED | Browser network responses `account-statement/list` and `payout/list` HTTP 400 `BS02` (`Merchant is not registered in KirimDoku`), 2027-01-02 |
| Dashboard self-service `Tambah Layanan` lacks Kirim DOKU/Transfer Service activation; sandbox deposit is 0 | VERIFIED | Browser UI exploration 2027-01-02 (175 services, Batch Payout only under Payouts; Payout Reports Batas Saldo 0, Saldo Deposit 0) |
| Official Kirim DOKU docs require KD SNAP partner onboarding via DOKU Sales/Integration and ASPI approval | VERIFIED | `https://developers.doku.com/payout/kirim-doku` read 2027-01-02 |
| Transfer Bank 2004300/2024300 and Check Status success live in sandbox | NOT_RUN | Blocked by partner not registered; transfer requires Account Inquiry session |
| DOKU Token URL dashboard field is not required for B2B token | VERIFIED | B2B token succeeded live with Token URL empty; whether other DOKU services require it is UNKNOWN |
| Pending payout reconciliation worker/callback exists | UNKNOWN | Not implemented in this work package; recorded as release follow-up |
| CI for pushed SHA `413939b74de33428eea14b6d2100a16f7e0f13a5` | VERIFIED | All 4 workflows completed success on 2027-01-02: CI/CD Staging 53184906527, Coverage Gate 53184906503, Task Evidence Gate 53184906460, Security Scan Pipeline 53184906344 |
| Independent verifier PASS for local code and caught 4 money-path mutations; task remains PARTIAL | VERIFIED | `docs/agent/verification/DOKU-PAYOUT.md` (2027-01-02), verifier reran tests/vet/evidence validator and reverted all mutations cleanly; addendum for a4eaacc7 also PASS |
| Pending-branch edge cases and inquiry fail-closed without transfer covered by tests | VERIFIED | `doku_payout_pending_test.go` (125 lines); targeted tests PASS; verifier mutation of 2xx-without-PAID failed `TestDokuTransferStatusPendingBranches/2xx_without_paid` as expected |
| Production review queue clearance for `[REVIEW:money] [REVIEW:pii]` | NOT_RUN | Not cleared; owner clearance pending after verifier report |

## Reality Gate Evaluation

- REALITY-2026-003 (evidence-based DoD): PARTIAL. Local adapter/consumer tests and config checks pass with independent verifier PASS; live sandbox B2B token verified, but live payout is blocked by DOKU partner registration (4034215/BS02), reconciliation path and owner clearance remain open.
- REALITY-2026-011 (no fake completeness): PASS. Status is PARTIAL; live payout/CI/tests not run are labelled NOT_RUN or PARTIAL, no fabricated results.

## External Blockers

- Kirim DOKU/KD SNAP partner activation is not available on this sandbox brand: live Account Inquiry fails HTTP 403 `4034215`, Check Status fails HTTP 403 `4035315`, dashboard Kirimdoku APIs fail HTTP 400 `BS02`. `Tambah Layanan` has no Kirim DOKU activation, and Payout Reports shows deposit balance 0. Official docs require DOKU Sales/Integration coordination and ASPI approval.

## Owner Action Required

### Why Owner Action Is Required

The DOKU sandbox dashboard has no self-service activation for Kirim DOKU/Transfer Service, and the provider rejects this partner as unregistered. The agent cannot contact DOKU sales, accept ASPI/platform onboarding terms, or authorize deposit/top-up. Owner clearance of `[REVIEW:money] [REVIEW:pii]` is also an owner authority.

### Exact Action Required

1. Contact DOKU Sales/Integration for existing brand sandbox: request Kirim DOKU (KD SNAP) partner registration/activation, sandbox functional test access, and ASPI developer site onboarding steps.
2. Ask how to top up sandbox deposit and whether balance is required before inquiry/transfer.
3. Ask for the approved `CHANNEL-ID` header value for Kirim DOKU, approved sender identity fields, and whether `channelCode` 07/11 must match the account.
4. After activation, populate `DOKU_PRIVATE_KEY_PATH`, `DOKU_SENDER_*`, and `DOKU_PAYOUT_*` in integration-gateway env (see `docs/runbooks/doku-kirim-payout.md`) and notify agent to run live Account Inquiry/Transfer/Check Status probe with sandbox dummy data.
5. Review and clear `docs/agent/review-queue/2027-01-02-doku-payout.md` after reading verifier report; keep production disabled until clearance and production credentials/key separation are configured.

### Where To Configure It

DOKU sandbox dashboard (`sandbox.doku.com`) and DOKU Sales/Integration channel; environment/secret manager for integration-gateway; `docs/agent/review-queue/2027-01-02-doku-payout.md` for owner clearance.

### Security Handling

Private key, Client ID, Secret Key, access token, `.env`, and real PII must not be committed, pasted into evidence/logs/screenshots, or sent in plain chat. Only the public key belongs in the DOKU dashboard. Use dummy non-real data in sandbox and never bypass fail-closed validation.

### What The Agent Needs Afterwards

Signal that Kirim DOKU sandbox partner registration is active, the approved `CHANNEL-ID` (or confirmation `H2H` is accepted), and where the sandbox private key/sender env is configured. Do not send secret values in the reply.

## Unproven / Remaining

- Independent VERIFIER signoff PASS for local code is recorded in `docs/agent/verification/DOKU-PAYOUT.md`; owner clearance of review queue entries (`[REVIEW:money] [REVIEW:pii]`) remains pending.
- Live Account Inquiry `2004200` + `sessionId`, Transfer Bank `2004300/2024300`, and Check Status success in DOKU sandbox not run; blocked by partner registration `4034215`/`BS02`.
- Pending payouts remain PROCESSING/PENDING with no reconciler worker or DOKU callback handler; manual reconciliation required. Needs owner/design decision on status ownership and automatic querying.
- Beneficiary phone/customer number for bank transfer currently comes from request or platform env fallback (`DOKU_PAYOUT_CUSTOMER_NUMBER`); per-user `users.phone_number` wiring was not added.
- Order-service/payment-service live end-to-end payout with real gateway and DOKU not run.
- Check-status request field set follows docs prose including beneficiary fields; docs schema lists only `originalPartnerReferenceNo`, `originalReferenceNo`, `originalExternalId`, `serviceCode` (inconsistency recorded, live sandbox validation blocked by partner registration).
- `CHANNEL-ID` default `H2H` is the only published example (for VA) and is UNVERIFIED for Kirim DOKU; configurable via `DOKU_PAYOUT_CHANNEL_ID` (already env-driven).
