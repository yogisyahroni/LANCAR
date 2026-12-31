# DOKU Sandbox Payment Lifecycle

Scope: DOKU Checkout integration in `integration-gateway` + `payment-service`,
exposed publicly through `api-gateway`.

Label legend: VERIFIED (observed in this run) / INFERRED / ASSUMED / UNKNOWN.

## Environment

| Item | Value | Label |
|---|---|---|
| Sandbox base URL | `https://api-sandbox.doku.com` | VERIFIED (config default) |
| Public webhook URL | `https://api.bawain.my.id/api/v1/payments/doku` | VERIFIED (tunnel config `api.bawain.my.id -> 127.0.0.1:18080`) |
| Gateway proxy | `/api/v1/payments/doku` -> `payment-service:/webhooks/doku` | VERIFIED (`backend/api-gateway/src/routes/payments.ts`) |

## 1. Create invoice

`POST /api/internal/payment/invoice` with `X-Payment-Provider: doku`.

VERIFIED result:

```
DOKU-CH-20261230173651 -> https://staging.doku.com/checkout-link-v2/100f1e...
VA-TEST-20261230175924 -> https://staging.doku.com/checkout-link-v2/e2d66c...
```

Signature component format used (official DOKU non-SNAP):

```
Client-Id:<id>
Request-Id:<id>
Request-Timestamp:<ts>
Request-Target:<path>
Digest:<base64 sha256 body>
```

HMAC-SHA256 base64, prefixed `HMACSHA256=`.

## 2. Channel availability

| Channel | Result | Label |
|---|---|---|
| `QRIS` | `400 {"message":["PAYMENT CHANNEL IS INACTIVE"]}` | VERIFIED |
| `VIRTUAL_ACCOUNT_BCA` | invoice created, VA `1900800000407011` issued | VERIFIED |
| No filter (DOKU default) | invoice created | VERIFIED |

INFERRED: QRIS is not enabled for this merchant's Checkout product even though
`Settings > QRIS` shows `Active`; the two settings are separate surfaces.

Official DOKU QRIS documentation clarifies the root cause: **QRIS is not
supported in DOKU Sandbox**. QRIS registration, credentials, and transaction
simulation are production-only. Therefore a QRIS sandbox test cannot be made to
pass by changing the Checkout payload or by using the MCP server; the merchant
must activate/verify QRIS in the live environment before testing it.

Source read 2026-12-31:
https://docs.doku.com/get-started/manage-business/manage-payment-methods/qris.md

## 3. Webhook signature verification

Unsigned and forged signatures must be rejected; a correctly signed body must be
accepted. Signature computed from the exact request bytes (no trailing newline).

| Case | Public URL result | Label |
|---|---|---|
| Unsigned | `401 {"error":"Invalid webhook credentials"}` | VERIFIED |
| Forged `HMACSHA256=` value | `401 {"error":"Invalid webhook credentials"}` | VERIFIED |
| Correctly signed body | `IGNORED` (signature accepted, reference not tracked) | VERIFIED |

After inserting a real sandbox payment intent and deploying the handler source
fix, the exact signed `EXPIRED` callback returned `SUCCESS` and persisted:

```
VA-TEST-20261230175924 | EXPIRED | EXPIRED
```

The same signed callback replayed twice still left exactly one event row. This
proves signature verification, EXPIRED transition, and callback idempotency.

`IGNORED` is the documented handler response for an authentic callback whose
invoice reference has no local payment intent
(`backend/payment-service/internal/handler/webhook_handler.go:92-94`).

Gateway allowlist note: before the fix, `/api/v1/payments/doku` returned
`401 ERR_UNAUTHORIZED` from `api-gateway` because only `midtrans` and `xendit`
were registered in `routeAuthMatrix.ts` and `directProxyPolicies.ts`. After the
fix the request reaches payment-service signature verification.

## 4. Duplicate invoice reference

Sending the same `reference_id` twice produced two distinct checkout URLs.

VERIFIED: no application-level idempotency exists for invoice creation.
OPEN: a dedupe/idempotency store keyed on reference is required before
production traffic.

## 5. Status and refund contracts

VERIFIED from official DOKU documentation read 2026-12-30:

- Status: `GET /orders/v1/status/{invoice_number}`; GET signature omits `Digest`.
- Status values: `PENDING`, `SUCCESS`, `FAILED`, `EXPIRED`, `REFUNDED`, `TIMEOUT`, `REDIRECT`.
- Refund: `POST /cancellation/credit-card/refund`, body requires
  `order.invoice_number`, `payment.original_request_id`, `refund.amount`.

Refund applicability is documented for Direct API / Cards. `UNKNOWN` whether the
Checkout VA/QRIS transaction in this sandbox account is eligible.

## Party matrix

| Scenario | Actors | Result |
|---|---|---|
| Invoice creation | merchant backend, DOKU | PASS |
| Webhook, valid signature | DOKU, payment-service | PASS |
| Webhook, forged signature | attacker, payment-service | PASS (rejected) |
| Webhook, unsigned | attacker, payment-service | PASS (rejected) |
| Paid transaction end-to-end | customer, DOKU, payment-service | NOT_RUN |
| Expired callback transition | DOKU, payment-service, database | PASS |

## Not run

- Real DOKU-delivered payment notification (`SUCCESS`).
- `EXPIRED` transition.
- Refund execution.

QRIS Sandbox test: NOT_APPLICABLE (official DOKU documentation says QRIS is not
supported in Sandbox). QRIS production test remains OWNER_REQUIRED.

These require a completed eligible transaction on the DOKU side.
