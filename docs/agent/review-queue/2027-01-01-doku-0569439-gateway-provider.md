# Review queue - DOKU 0569439 gateway provider

- task: DOKU 0569439 add DOKU provider to integration-gateway and payment factory
- tags: [REVIEW:money]
- reason: Adds `DokuProvider` and resolves it from `X-Payment-Provider` or `ACTIVE_PAYMENT_PROVIDER`. Verifier must re-check that unknown/empty provider names still fail closed (`GetPaymentProvider`), DOKU `configured()` rejects missing credentials and sandbox/production mismatch, `CreateInvoice` rejects empty reference and non-positive amount, and a missing `response.payment.url` is an error. Check `backend/integration-gateway/internal/provider/payment_factory_test.go` and `doku_provider_test.go`.
- tests: `cd backend/integration-gateway && go test ./internal/provider/... -count=1`
- evidence: docs/task-evidence/DOKU-SANDBOX-LIFECYCLE.md
