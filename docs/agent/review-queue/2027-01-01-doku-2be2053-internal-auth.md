# Review queue - DOKU 2be2053 internal auth

- task: DOKU 2be2053 authenticate internal wallet topup invoice calls
- tags: [REVIEW:authz]
- reason: Sends `X-Internal-Api-Key` using `INTERNAL_API_KEY` with fallback to `INTERNAL_PAYMENT_API_KEY`, and wires `INTERNAL_API_KEY` into the payment-service compose env. Verifier must re-check the header matches the integration-gateway expectation, no key is logged or committed, and a deployment with both variables empty fails closed with 401 instead of sending an empty credential.
- tests: `cd backend/payment-service && go test ./internal/service -run TestWalletTopUp -count=1`; `cd backend/api-gateway && npm test`
- evidence: docs/task-evidence/DOKU-SANDBOX-LIFECYCLE.md
