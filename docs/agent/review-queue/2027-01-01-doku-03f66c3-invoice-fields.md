# Review queue - DOKU 03f66c3 invoice fields

- task: DOKU 03f66c3 decode internal invoice fields with snake_case JSON tags
- tags: [REVIEW:money]
- reason: Adds `json` tags `reference_id`, `amount`, `description`, `customer_name`, `customer_email` to `domain.InvoiceRequest` so payment-service's snake_case payload decodes with a non-zero amount. Verifier must re-check the producer (`backend/payment-service/internal/service/wallet_invoice.go`) and consumer (`backend/integration-gateway/internal/domain/provider.go`) stay aligned, and that the multi-party scenario `TestWalletTopUpCustomerInvoiceThenDokuWebhookCreditsOnce` exercises the full path.
- tests: `cd backend/integration-gateway && go test ./internal/provider/... -count=1`; `cd backend/payment-service && go test ./internal/service -run TestWalletTopUp -count=1`
- evidence: docs/task-evidence/DOKU-SANDBOX-LIFECYCLE.md
