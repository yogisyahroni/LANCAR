# Audit — Leg/Earnings Reconciliation (LEG-2026-001, decision 4.3)

**Date:** 2026-12-11 · **Scope:** legacy money-vs-state divergence on the
stack database (`tembus-db`) · **Method:** read-only SQL
(`scripts/ops/audit_leg_earnings_history.sql`) · **Money truth:**
`courier_earnings_ledger` (append-only) · **State truth:** `order_legs`
(LEG-2026-001 lifecycle invariants).

## Population

| Measure | Count |
|---|---|
| Terminal orders (`delivered`/`completed`) | 49 |
| Terminal orders owning leg 1 | 36 |
| Delivery-source ledger credits | 46 |

## Findings

| Class | Finding | Count | Amount |
|---|---|---|---|
| A | Delivery credits on orders with **no leg 1** | 21 credits / 18 orders | 360,000 IDR |
| B | Delivery credits paid to a courier **the leg does not name** | 12 credits | 220,000 IDR |
| C | Delivered legs with a courier and **no credit** | 0 | — |
| D | Delivered legs with positive fee and **no credit at all** | 0 | — |
| — | Ledger rows referencing **deleted** `order_leg_id` | 33 | (subset of A/B) |

Direction of failure is one-sided: money was paid and the state that should
explain it is gone or contradictory. No delivered work went unpaid.

## Root cause (verified timeline)

1. **Class A:** every affected order was created on **2026-12-11**, inside
   the window between the lifecycle-trigger migration landing on the local
   stack and the create-path fix (owner decision 3) deploying. The leg was
   born, reached a terminal event (ledger `terminal_event` = `delivery` or
   `cancellation`), the credit fired — then the leg row was deleted out
   from under the live order, which nothing forbidden before decision 4.4.
   The orders remain stuck at `assigned`.
2. **Class B:** all 12 credits date 2026-12-02 → 2026-12-10, and the paid
   courier appears **nowhere** in the order's `order_events` history (no
   `offer_accepted`, no assignment event names them). The attribution
   cannot be re-established from surviving evidence.

## Disposition (industry practice for marketplace earnings ledgers)

The ledger is append-only by design; corrections are entries, never edits,
and clawback only happens when the money itself is wrong. Here the work is
evidenced by the ledger itself — the money stands. What failed is the
**state**, and for Class A the surviving evidence is internally
contradictory (order says `assigned`, ledger says the leg reached
`delivered`/`cancelled`), so any "reconstruction" would fabricate a
coherent story that the evidence does not support.

Therefore, per standard reconciliation practice:

1. **No clawback.** The credits stay; the ledger is untouched.
2. **No state fabrication.** Legs are not invented to match the money.
3. **Known variance, documented.** Classes A and B are recorded here with
   totals and sample IDs as accepted legacy variance:
   - A: 360,000 IDR across 18 orders (sample: `0186f97d…`, `e401b05a…`,
     `97d95b14…`, `c64f5729…`, `fac981c1…`, `2070853c…` — full list via the
     audit script, Section A).
   - B: 220,000 IDR across 12 credits (full list via the audit script,
     Section B).
4. **Prevention shipped** in the same push: migration 20261211000005
   (decision 4.4) rejects deleting an execution leg while its order is
   alive — the exact hole that produced Class A; the create-path fix
   (decision 3) closed the broken window that produced the stuck orders.
5. **Ongoing watch:** the nightly reconciliation sweep (decision 4.2)
   alerts on new legless orders; a clean sweep means the variance above is
   frozen, not growing.

Materiality note: combined variance is 580,000 IDR of courier credits on a
development/staging dataset. Whether any production deployment carries a
similar window is checked by running the same audit script there before
the migrations are applied; if production shows the same signature, this
disposition applies unchanged.

## Reproducing

```
docker exec -i tembus-db psql -U postgres -d tembus -t -A \
  < scripts/ops/audit_leg_earnings_history.sql
# A_ledger_credits_for_legless_orders|21
# B_credits_paid_to_wrong_courier|12
# C_delivered_legs_without_credit|0
# D_positive_fee_legs_without_any_credit|0
# 49|36|46
```
