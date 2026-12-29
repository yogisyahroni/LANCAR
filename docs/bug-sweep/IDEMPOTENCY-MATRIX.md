# IDEMPOTENCY MATRIX — money operations

**Tanggal pengukuran:** 2026-12-30 (Asia/Jakarta)
**Status:** alat audit; bukan sertifikat keamanan. Klaim yang belum dibuktikan diberi `UNKNOWN`.
**Cakupan:** payment-service, order-service, merchant-service, admin-service. Operasi baca tidak dicantumkan kecuali relevan untuk replay.

## Ringkasan

| Service | Operasi uang yang terpetakan | Strategi teramati | Gap / tindak lanjut |
|---|---|---|---|
| payment-service | payment, refund, withdraw, wallet transaction, ledger/balance entries | scoped reference + unique conflict handling; withdrawal idempotency key; ledger key | **VERIFIED** untuk jalur yang tercantum; audit semua caller masih diperlukan |
| order-service | refund, payout, tip, settlement/claim | **UNKNOWN** dari matriks ini; service memanggil payment/admin paths | perlu verifier membaca setiap handler dan propagation key |
| merchant-service | settlement, refund-on-reject, catalog/price mutations | **UNKNOWN** dari matriks ini | perlu verifier memetakan key dari route sampai repository |
| admin-service | customer top-up/withdraw routes; courier payout review/status; finance mutations | admin payout mutations have middleware; public wallet routes have no route-level middleware visible here | topup/withdraw must be confirmed at controller/service boundary |

## Operasi dan bukti

### payment-service

| Operasi | Strategi | Evidence |
|---|---|---|
| Wallet refund | Requires non-empty order reference and positive amount; checks existing transaction scoped to recipient wallet before credit; replay returns success | **VERIFIED** `backend/payment-service/internal/service/wallet_payment.go:134-165` |
| Wallet withdrawal | Requires non-empty `req.IdempotencyKey`; existing request is compared to user/payload and replay returns success; mismatch returns conflict | **VERIFIED** `backend/payment-service/internal/service/wallet_withdraw.go:44-62` |
| Wallet transaction writes (deposit/refund/hold/etc.) | Database uniqueness `(wallet_id,type,reference_id)` with `ON CONFLICT ... DO NOTHING`; stored transaction is read back on replay | **VERIFIED** `backend/payment-service/internal/repository/postgres_repository.go:338-365` |
| Payment intent creation | Idempotency key and request hash required; insert uses `ON CONFLICT (idempotency_key)` | **VERIFIED** `backend/payment-service/internal/repository/postgres_payment_intent_repository.go:39-46` |
| Payment intent provider events | `(intent_id,event_id)` conflict is ignored; provider-reference duplicate is ignored | **VERIFIED** `backend/payment-service/internal/repository/postgres_payment_intent_repository.go:94-111` |
| Balance operation entries | Looks up by `operation.IdempotencyKey` before insert and stores the key in `payment_balance_entries` | **VERIFIED** `backend/payment-service/internal/repository/postgres_balance_repository.go:66-94` |

### admin-service

| Operation | Strategy | Evidence | Gap classification |
|---|---|---|---|
| Courier payout-account status | `requireIdempotencyKey('admin.payout_account.status')`, after role + TOTP gates | **VERIFIED** `backend/admin-service/src/routes/adminRoutes/courierMerchantFinance.ts:49-50` | none observed at route layer |
| Courier payout review action | `requireIdempotencyKey('admin.payout_request.review')`, after role + TOTP gates | **VERIFIED** `backend/admin-service/src/routes/adminRoutes/courierMerchantFinance.ts:51-54` | none observed at route layer |
| Courier payout request status | `requireIdempotencyKey('admin.payout_request.status')`, after role + TOTP gates | **VERIFIED** `backend/admin-service/src/routes/adminRoutes/courierMerchantFinance.ts:54-55` | none observed at route layer |
| Customer wallet top-up | Route calls `controllers.createTopUp` with web-session auth only; no `requireIdempotencyKey` visible | **VERIFIED** `backend/admin-service/src/routes/public.routes.ts:22-24` | **GAP / UNKNOWN**: controller/service may enforce a key; inspect implementation before release |
| Customer wallet withdrawal | Route calls `controllers.requestWithdrawal` with web-session auth only; no `requireIdempotencyKey` visible | **VERIFIED** `backend/admin-service/src/routes/public.routes.ts:22-24` | **GAP / UNKNOWN**: controller/service may enforce a key; inspect implementation before release |
| Other admin finance mutations | Route-level middleware is not uniform across all finance modules; route inventory and middleware tests are required | **VERIFIED** `backend/admin-service/src/financeMoneyIdempotency.test.ts:14-20,79-115` | **UNKNOWN** until every route is reconciled with controller behavior |

### order-service

| Operation | Strategy | Evidence |
|---|---|---|
| Refund calculation/trigger | Money operation exists in `refundService`; this matrix does not assert key propagation or database uniqueness | **VERIFIED existence only** `backend/order-service/internal/service/refund_service.go:50,316,418,466` | **UNKNOWN** — inspect refund handlers/repositories and prove replay |
| Order-leg payout | Money operation exists in `payoutService`; idempotency strategy not established here | **VERIFIED existence only** `backend/order-service/internal/service/payout_service.go:44,194` | **UNKNOWN** — inspect payout persistence and callers |
| Driver tip creation/refund | Money operation exists; key strategy not established here | **VERIFIED existence only** `backend/order-service/internal/service/tip_service.go:79,157` | **UNKNOWN** — inspect handler/repository |
| Merchant chargeback/settlement | Money operations exist; key strategy not established here | **VERIFIED existence only** `backend/order-service/internal/service/merchant_settlement_admin_service.go:70`; `merchant_settlement_helper_service.go:18` | **UNKNOWN** — inspect handler/repository |

### merchant-service

No operation-level claim is marked `VERIFIED` in this run because the service's money-path files were not fully inspected. This is intentionally conservative: **UNKNOWN is not evidence of absence**. Required follow-up: enumerate settlement, refund, payout, commission, and charge paths from routes/controllers through repositories, then add exact file:line evidence and replay tests.

## Required closure work

1. Confirm whether `createTopUp` and `requestWithdrawal` enforce idempotency below the route layer; if not, add an explicit scoped key and replay/conflict behavior.
2. For every order/merchant money mutation, trace caller → service → repository and record the actual key, request hash, unique constraint, and replay response.
3. Add two-party/three-party replay scenarios for payment webhook, refund, payout, and settlement where applicable (`AGENTS.md` §15).
4. Do not mark any `UNKNOWN` row safe for production without an independent verifier rerunning the cited commands/tests.

## Claims table

| Claim | Label | Source |
|---|---|---|
| Wallet refund rejects missing reference and returns success on scoped replay | VERIFIED | `backend/payment-service/internal/service/wallet_payment.go:134-165` |
| Wallet withdrawal requires key and rejects same-key different payload | VERIFIED | `backend/payment-service/internal/service/wallet_withdraw.go:44-62` |
| Wallet transaction insert has scoped uniqueness and read-back replay | VERIFIED | `backend/payment-service/internal/repository/postgres_repository.go:338-365` |
| Admin payout status/review routes require scoped idempotency middleware | VERIFIED | `backend/admin-service/src/routes/adminRoutes/courierMerchantFinance.ts:49-55` |
| Public wallet top-up/withdraw routes show no route-level idempotency middleware | VERIFIED | `backend/admin-service/src/routes/public.routes.ts:22-24` |
| Top-up/withdraw are unsafe below route layer | UNKNOWN | Controller/service implementation not inspected in this run |
| Order and merchant money paths are fully idempotent | UNKNOWN | Full caller-to-repository trace not performed in this run |

## Verification status

`PARTIAL`: payment and selected admin paths are evidenced; order, merchant, and public wallet controller enforcement remain to be independently verified.

**Owner/reviewer note:** this document identifies exact gaps without treating an uninspected path as safe or unsafe.
