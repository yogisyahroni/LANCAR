# Review queue - DOKU fea34f5 public allowlist

- task: DOKU fea34f5 route DOKU webhook through public allowlist and notification override
- tags: [REVIEW:authz] [REVIEW:money]
- reason: Publishes `/api/v1/payments/doku` in `routeAuthMatrix.ts` and `directProxyPolicies.ts`, proxies it to payment-service `/webhooks/doku` behind `providerWebhookLimiter`, and adds `DOKU_NOTIFICATION_URL` override, `DOKU_PAYMENT_METHODS`, and `DOKU_PAYMENT_DUE_MINUTES` to checkout. Verifier must re-check that the public route is authenticated only by the downstream DOKU signature, that forged/unsigned callbacks still return 401 before processing, and that method/body size/rate-limit enforcers (`paymentWebhookGuard.ts`, `providerWebhookLimiter`) cover this path.
- tests: `cd backend/api-gateway && npm test`; `cd backend/payment-service && go test ./internal/handler/... -count=1`
- evidence: docs/task-evidence/DOKU-SANDBOX-LIFECYCLE.md
