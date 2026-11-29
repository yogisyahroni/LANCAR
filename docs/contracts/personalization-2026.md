# Personalization contract - 2026

PROD-2026-004 asks for a user preference store and a rule-based recommendation
hook. This document fixes the ownership boundary first, because a preference
store is the kind of feature that quietly duplicates a profile API.

## Ownership boundary

`GET/PUT /api/v1/customer/profile` (`admin-service`,
`controllers/order/customerOrderProfile.controller.ts`) stays the only source of
truth for identity, wallet balance, photo and `default_pickup_address`. Delivery
and billing read from it.

Portal preferences are presentation hints and live in the browser only, in
`localStorage` key `tembus-portal-preferences`, next to the offline queue. No
server table, no migration, no second profile record. Losing the payload costs
the customer nothing: the store falls back to defaults and every order flow
still works, because nothing on the order path reads it as an input.

## What is stored

```ts
interface PortalPreferences {
  preferred_mode: 'instan' | 'ekspedisi' | null; // explicit toggle choice
  recent_modes: ('instan' | 'ekspedisi')[];      // modes of placed orders, newest last
}
```

`preferred_mode` is written only when the customer picks a mode. `recent_modes`
is written only when an order is actually persisted: `orders/new/ondemand` on a
successful order, and `AggregatorWizard.startPaymentForOrder` for ekspedisi,
which is the single choke point every aggregator order passes through.

Reads are validated field by field: unknown modes are dropped, a non-array
history is ignored, a malformed JSON payload returns defaults, and history is
capped at 20 entries. A corrupt entry can never throw into a render path.

## Recommendation rules

`recommendMode()` is a pure function over a `PortalPreferences` value. Rules run
in order, first match wins:

| # | Condition | Result | `source` |
|---|-----------|--------|----------|
| 1 | `preferred_mode` is set | that mode | `preference` |
| 2 | at least 2 orders and a strict majority for one mode | the majority mode | `history` |
| 3 | otherwise | `instan` | `default` |

A tie, or a single order, is not a signal, so rule 2 requires a strict majority
over at least two orders. The reason string is generated from the real counts,
so the UI never shows a number that the store does not contain.

`usePortalPersonalization()` is the React surface: it reads the store after
mount (it is unavailable during SSR), exposes the current recommendation, and
persists an explicit choice through `chooseMode`.

## Surface

The customer dashboard (`app/(portal)/dashboard`) renders one recommendation
card and routes the existing Instan/Ekspedisi toggle through `chooseMode`, so
the toggle is a real explicit preference rather than transient component state.

## Explicitly out of scope

- No ML model, no embedding, no server-side scoring. The rule set is the MVP
  the checklist asks for ("rule-based awal").
- No preference endpoint, no schema change, no cross-device sync. A server
  store is only worth adding once a real product requirement needs preferences
  outside one browser, and it would then belong in `customer_profiles` next to
  the fields that already exist there.
- No tracking of PII in the store: only two enum values.
- No behavioural tracking beyond the orders the customer already placed, which
  the server already records authoritatively.
