# Review queue - DOKU 253cdfe topup redirect and idempotency

- task: DOKU 253cdfe complete DOKU wallet topup redirect and idempotency
- tags: [REVIEW:money]
- reason: Points `CreateTransaction` conflict handling at the partial unique index `(reference_id) WHERE type = 'DEPOSIT' AND reference_id LIKE 'TOPUP-%'`, stores the actual provider, accepts an invoice-URL-only top-up session, and makes the wallet widget redirect to `invoice_url`. Verifier must re-check the `ON CONFLICT` target matches migration `20260921000001_wallet_topup_idempotency.sql`, that an idempotent replay returns the existing transaction without creating a duplicate or calling the gateway twice, and that missing token and URL still fails closed.
- tests: `cd backend/payment-service && go test ./internal/service -run TestWalletTopUp -count=1` (with `TEMBUS_PAYMENT_SERVICE_TEST_DATABASE_URL`)
- evidence: docs/task-evidence/DOKU-SANDBOX-LIFECYCLE.md
