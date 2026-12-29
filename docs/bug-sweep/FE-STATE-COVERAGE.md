# FE-STATE-COVERAGE — WP-22

**Status:** VERIFIED source inventory (2026-12-30). This is a source audit, not a runtime coverage claim. Unknown and NOT_RUN are intentional where status-specific behavior is not proven by inspected source.

## Classification key

Each screen is classified for six required families: **loading**, **empty**, **error**, **auth (401/403)**, **conflict/throttle (409/429)**, and **server/offline (5xx/offline)**. `VERIFIED` means the inspected source renders or handles that family; `UNKNOWN` means the source does not establish status-specific behavior; `NOT_RUN` means no browser/runtime test was run.

## Prioritized screen inventory

| Priority / screen | Exact source | Loading | Empty | Error | 401/403 | 409/429 | 5xx/offline | Duplicate-submit protection | Notes |
|---|---|---|---|---|---|---|---|---|---|
| P0 customer login + OTP | `frontend/src/app/(auth)/login/page.tsx:102-136,204-241,350-387`; `frontend/src/app/(auth)/otp-verify/page.tsx:99-178,227-269` | VERIFIED: submitting/resend disables controls | UNKNOWN | VERIFIED: API error alert | UNKNOWN: generic API message only | UNKNOWN: no status-specific branch inspected | UNKNOWN: no offline branch | VERIFIED: submit/resend disabled while submitting | Runtime status mapping NOT_RUN |
| P0 customer registration + OTP | `frontend/src/app/(auth)/daftar/page.tsx:238-281,349-417,639-703` | VERIFIED: `isSubmitting` disables submit/OTP controls | UNKNOWN | VERIFIED: `apiError` rendered | UNKNOWN | UNKNOWN | UNKNOWN | VERIFIED: submit/resend/verify disabled while submitting | Status-specific behavior NOT_RUN |
| P0 order creation summary | `frontend/src/tests/unit/OrderSummary.test.tsx:26-45` | VERIFIED: loading placeholder test | UNKNOWN | VERIFIED: invalid pricing test path | UNKNOWN | UNKNOWN | UNKNOWN | UNKNOWN from inspected test | Source test proves component state only; end-to-end NOT_RUN |
| P0 payment checkout | `frontend/src/app/pay/[id]/CheckoutButton.tsx:12-88`; `frontend/src/components/orders/PaymentModal.tsx:31-106,148-193,271-284` | VERIFIED: loading state/spinner | UNKNOWN | VERIFIED: error state and user message | UNKNOWN | UNKNOWN | UNKNOWN | VERIFIED: button disabled while loading/checking | Provider/runtime NOT_RUN |
| P0 wallet/top-up/withdraw | `frontend/src/components/WalletWidget.tsx:38-160,204-210,365-366,510-511` | VERIFIED: `isLoading`/`isSubmitting` disable controls | UNKNOWN | VERIFIED: notification errors | UNKNOWN | UNKNOWN | UNKNOWN | VERIFIED: mutation buttons disabled | Offline and HTTP status mapping UNKNOWN |
| P0 refund/dispute chat | `frontend/src/components/DisputeChat.tsx:80-100,189-225,384-387` | VERIFIED: query loading and mutation pending | UNKNOWN: default messages list is not an explicit empty state | VERIFIED: query/upload/send errors | UNKNOWN | UNKNOWN | UNKNOWN | VERIFIED: send disabled during pending/upload | Runtime NOT_RUN |
| P1 merchant orders | `merchant-web/src/pages/Orders.tsx:30-45,78-108,159-194`; `merchant-web/src/components/OrderCard.tsx:110-190` | VERIFIED: page loading/refreshing and per-action busy disable | UNKNOWN: list empty branch not established in inspected range | VERIFIED: toast errors | UNKNOWN: generic `apiErrorMessage` | UNKNOWN | UNKNOWN: offline handled by shell only | VERIFIED: `busy` disables actions | Status-specific tests NOT_RUN |
| P1 merchant login/registration | `merchant-web/src/pages/Login.tsx:35-66,181-192,285-293`; `merchant-web/src/pages/Register.tsx:93-157,225-300,486-501` | VERIFIED: loading/OTP submitting | UNKNOWN | VERIFIED: inline error/toast | VERIFIED: Login explicitly branches 403 (`:64`) | UNKNOWN | UNKNOWN | VERIFIED: submit disabled while submitting | 401/429 mapping NOT_RUN |
| P1 merchant finance/settlements | `merchant-web/src/pages/Settlements.tsx:16-111` | VERIFIED: loading and save flags | UNKNOWN | VERIFIED: toast errors | UNKNOWN | UNKNOWN | UNKNOWN | VERIFIED: save/approval flags disable actions | Runtime NOT_RUN |
| P1 admin finance/order operations | `admin-dashboard/src/components/ActiveOrdersTable.tsx:783-869,998-1119,1377-1400,1597-1598`; `admin-dashboard/src/components/ConfirmPayoutModal.tsx:244-296` | VERIFIED: query loading/mutation pending | UNKNOWN | VERIFIED: query errors/toasts | UNKNOWN | UNKNOWN | UNKNOWN | VERIFIED: mutation pending disables submit | Status-specific mapping NOT_RUN |
| P1 admin analytics/finance reports | `admin-dashboard/src/pages/Analytics.tsx:263-296,359-457,507-588,661-670` | VERIFIED: query loading | VERIFIED: reusable empty/error panel path (`:263-296`) | VERIFIED: query error panels | UNKNOWN | UNKNOWN | UNKNOWN | VERIFIED: export/delete mutation busy handling | Runtime NOT_RUN |

## Shared state kit observations

- Customer web has reusable `AsyncRecoveryState` with retry/offline affordance (`frontend/src/components/ui/AsyncRecoveryState.tsx:9-46`) and semantic control states in `TembusCore` (`frontend/src/components/design-system/TembusCore.tsx:8-61,89-117`). Their adoption by every prioritized screen is UNKNOWN.
- Merchant shell has explicit online/offline/degraded tracking and reconnect affordance (`merchant-web/src/components/Layout.tsx:51-70,439-448`). This proves shell-level offline UI, not mutation-level offline recovery.
- Admin dashboard has reusable loading-aware `Button` (`admin-dashboard/src/components/Button.tsx:8-40`) and query-level loading/error panels, but complete adoption is UNKNOWN.

## Gaps and non-claims

1. No claim of complete or 100% state coverage is made; no browser matrix or production runtime was run (`NOT_RUN`).
2. HTTP 401/403, 409, 429 and 5xx are mostly handled through generic error/toast paths; status-specific UI is `UNKNOWN` unless explicitly branched (merchant login 403).
3. Empty states are explicit only where source shows a branch (for example reports analytics panel); otherwise `UNKNOWN`, not absent.
4. Duplicate-submit protection is classified only where disabled/pending flags are visible; idempotency or server-side dedupe is out of scope.

## Claims table

| Claim | Label | Source |
|---|---|---|
| Customer payment modal has explicit loading/error states and disables payment while pending | VERIFIED | `frontend/src/components/orders/PaymentModal.tsx:31-106,148-193,271-284` |
| Merchant shell renders offline/degraded state and reconnect action | VERIFIED | `merchant-web/src/components/Layout.tsx:51-70,439-448` |
| Admin active orders and payout modal disable mutations while pending | VERIFIED | cited ActiveOrdersTable and ConfirmPayoutModal lines |
| All prioritized screens cover all state families | UNKNOWN | No complete test matrix; runtime not run |
| No 100% coverage claim | VERIFIED | This document's non-claims section and NOT_RUN status |

## Party matrix

N/A — frontend state inventory; no multi-actor business flow executed.

## NOT_RUN

No browser, device, production, or backend runtime tests were run. HTTP status permutations, offline transitions, and duplicate-submit races require follow-up tests.

## Next eligible task

Build a browser state matrix for P0 auth/order/payment/refund paths and add explicit status-aware recovery where product owners approve copy/behavior.

## State

WP-22 source inventory complete; no application behavior changed.
