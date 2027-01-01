# Review queue - DOKU status signing and refund capability

- task: DOKU provider status lookup signs bodyless GET without Digest; refund capability disabled until documented Refund Service contract is modeled
- tags: [REVIEW:money]
- reason: Live DOKU sandbox probe on 2027-01-02 showed `Lookup` (`GET /orders/v1/status/{invoice_number}`) was rejected 400 because the signature component included `Digest` over an empty body; the documented bodyless GET omits Digest. `dokuSignatureComponent` now appends `Digest` only when non-empty, while webhook verification still always passes the payload digest. `POST /orders/v1/refunds` is not documented by DOKU; documented Refund Service (`POST /refund-service/merchant/api/refund`) requires beneficiary and destination fields absent from `RefundRequest`, so `CapabilityRefund` is false and `Refund` returns `ErrCapabilityUnsupported`. Verifier must mutate the Digest-omission rule and refund capability guard and confirm tests fail, rerun provider and full payment-service tests, and confirm webhook signature tests still require Digest.
- tests: `cd backend/payment-service && go test ./internal/provider/... -count=1`; `cd backend/payment-service && go test ./... -count=1`
- evidence: docs/task-evidence/DOKU-SANDBOX-LIFECYCLE.md
