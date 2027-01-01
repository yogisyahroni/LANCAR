# Review queue - DOKU df10f2f webhook event source

- task: DOKU df10f2f persist DOKU webhook events with valid payment_intent_events source
- tags: [REVIEW:money]
- reason: Webhook events now record `Source: "provider_webhook"` instead of the provider name so inserts satisfy `payment_intent_events_source_check` (`provider_webhook`, `client_return`, `lookup`, `reconciliation`, `admin`). Verifier must re-check event persistence against the real Postgres constraint and that the updated evidence does not overstate unrun live checks.
- tests: `cd backend/payment-service && go test ./internal/handler/... ./internal/repository/... -count=1`
- evidence: docs/task-evidence/DOKU-SANDBOX-LIFECYCLE.md
