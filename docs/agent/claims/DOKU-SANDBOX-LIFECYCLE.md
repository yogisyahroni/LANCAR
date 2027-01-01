# Claim - DOKU-SANDBOX-LIFECYCLE

- task: DOKU integration hardening (webhook signature/replay, event idempotency, credit-once wallet ledger, gateway route guard, config doctor key separation, multi-party scenario tests)
- owner: opencode
- area: B (payment-service, integration-gateway DOKU provider, api-gateway payment webhook route, config doctor DOKU rules)
- opened: 2027-01-01 (Asia/Jakarta)
- tags: [REVIEW:money] [REVIEW:authz] [REVIEW:migration] [REVIEW:pii]

## Kenapa area ini dan kenapa owner ini

Perubahan menyentuh alur uang top-up wallet dan verifikasi webhook DOKU di
`payment-service`, adapter DOKU di `integration-gateway`, rute publik
`/api/v1/payments/doku` di `api-gateway`, serta aturan `scripts/config_doctor.py`.
Semua perubahan berada dalam satu rangkaian kerja DOKU dan tidak memecah berkas
bersama LEAD seperti `Makefile` atau `ci/line-budget-baseline.json`.

## Rencana pembagian

Tidak ada pemecahan berkas (line budget dipenuhi dengan menambah modul baru
berukuran di bawah 300 baris: `provider/doku_webhook.go`,
`provider/doku_adapter_test.go`, `service/wallet_topup_webhook.go`,
`repository/postgres_wallet_webhook_events.go`,
`api-gateway/src/routes/paymentWebhookGuard.ts`, `scripts/config_doctor_checks.py`).
Permintaan ke LEAD dicatat lewat handoff terpisah (target `make test-scenarios`).

## Pembaca atau pemakai yang terdampak

- `payment-service`: handler webhook, service wallet, repository wallet/ledger, migrasi `wallet_webhook_events`
- `integration-gateway`: provider DOKU, factory provider pembayaran
- `api-gateway`: `payments.ts`, `routeAuthMatrix.ts`, `directProxyPolicies.ts`, `proxyPipeline.ts`
- `frontend`: `WalletWidget.tsx`, `useWalletStore.ts`
- operator/deploy: `.env.example`, `.env.production.example`, `docker-compose.yml`, `docker-compose.prod.yml`, `docs/CONFIG-VARIABLES.md`, `scripts/config_doctor.py`
- test dan antrean review: `docs/task-evidence/DOKU-SANDBOX-LIFECYCLE.md`, `docs/agent/review-queue/2027-01-01-doku-*.md`
