# Review queue - DOKU 29195a7 active provider topup

- task: DOKU 29195a7 route wallet topups through ACTIVE_PAYMENT_PROVIDER
- tags: [REVIEW:money] [REVIEW:authz]
- reason: Selects the wallet top-up provider from `ACTIVE_PAYMENT_PROVIDER` first (sending `X-Payment-Provider`) with feature flag fallback only when unset, records the chosen provider in transaction metadata, and accepts an invoice URL without a Snap token. Verifier must re-check the header matches the configured acquirer, reject responses lacking both token and invoice URL, and confirm the provider recorded for the credit matches the one that issued the invoice.
- tests: `cd backend/payment-service && go test ./internal/service -run TestWalletTopUp -count=1` (with `TEMBUS_PAYMENT_SERVICE_TEST_DATABASE_URL`)
- evidence: docs/task-evidence/DOKU-SANDBOX-LIFECYCLE.md
