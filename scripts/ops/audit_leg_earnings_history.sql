-- LEG-2026-001 decision 4.3 — historical earnings audit for orders that were
-- born before (or without) execution legs.
--
-- Money truth lives in courier_earnings_ledger. State truth lives in
-- order_legs (LEG-2026-001). The delivery credit is born ONLY from an
-- order_legs row reaching status 'delivered' with a courier attached
-- (sync_courier_delivery_earning, migration 20260907000014). Every divergence
-- between the two truths on terminal orders is either money the ledger cannot
-- explain or work the ledger never paid.
--
-- READ-ONLY. Run with: psql --set=ON_ERROR_STOP=1 --file=<this file>
-- Each section reports its count and up to 20 sample rows.

-- ── Section A: delivery credits whose order has no leg 1 ───────────────────
-- The credit claims a delivery happened on an order whose state says no
-- execution leg ever existed. Money recorded against state that does not
-- exist — the legacy orders.courier_id era made this possible.
SELECT 'A_ledger_credits_for_legless_orders' AS finding, count(*) AS total
  FROM courier_earnings_ledger l
 WHERE l.source = 'delivery'
   AND NOT EXISTS (
       SELECT 1 FROM order_legs ol
        WHERE ol.order_id = l.order_id AND ol.leg_number = 1);

SELECT l.courier_id::text, l.order_id::text, l.amount_idr, l.created_at
  FROM courier_earnings_ledger l
 WHERE l.source = 'delivery'
   AND NOT EXISTS (
       SELECT 1 FROM order_legs ol
        WHERE ol.order_id = l.order_id AND ol.leg_number = 1)
 ORDER BY l.created_at
 LIMIT 20;

-- ── Section B: delivery credits paid to a courier the leg does not name ────
-- The leg is the state of record for who did the work. A credit whose courier
-- differs from leg 1's courier paid the wrong party, or the leg was edited
-- after the money moved.
SELECT 'B_credits_paid_to_wrong_courier' AS finding, count(*) AS total
  FROM courier_earnings_ledger l
  JOIN order_legs ol ON ol.order_id = l.order_id AND ol.leg_number = 1
 WHERE l.source = 'delivery'
   AND ol.courier_id IS DISTINCT FROM l.courier_id;

SELECT l.courier_id::text AS paid_courier, ol.courier_id::text AS leg_courier,
       l.order_id::text, l.amount_idr, l.created_at
  FROM courier_earnings_ledger l
  JOIN order_legs ol ON ol.order_id = l.order_id AND ol.leg_number = 1
 WHERE l.source = 'delivery'
   AND ol.courier_id IS DISTINCT FROM l.courier_id
 ORDER BY l.created_at
 LIMIT 20;

-- ── Section C: delivered legs with a courier and no delivery credit ────────
-- The leg says the work was done and by whom; the ledger says nobody was
-- paid. The sync only fires when the leg row itself reaches 'delivered', so
-- a leg whose order went delivered while the leg stayed behind is silently
-- unpaid.
SELECT 'C_delivered_legs_without_credit' AS finding, count(*) AS total
  FROM order_legs ol
 WHERE ol.status = 'delivered'
   AND ol.courier_id IS NOT NULL
   AND NOT EXISTS (
       SELECT 1 FROM courier_earnings_ledger l
        WHERE l.order_id = ol.order_id
          AND l.source = 'delivery'
          AND l.courier_id = ol.courier_id);

SELECT ol.order_id::text, ol.courier_id::text, ol.assigned_fee_idr, ol.completed_at
  FROM order_legs ol
 WHERE ol.status = 'delivered'
   AND ol.courier_id IS NOT NULL
   AND NOT EXISTS (
       SELECT 1 FROM courier_earnings_ledger l
        WHERE l.order_id = ol.order_id
          AND l.source = 'delivery'
          AND l.courier_id = ol.courier_id)
 ORDER BY ol.completed_at DESC NULLS LAST
 LIMIT 20;

-- ── Section D: delivered legs whose zero-amount credit is genuinely zero ───
-- The sync skips credits of 0, so a delivered leg with no ledger row is only
-- a finding when the leg's fee math says money was owed. This section
-- measures delivered legs with a positive fee basis but no ledger row at all
-- (the strict version of Section C, independent of which courier is named).
SELECT 'D_positive_fee_legs_without_any_credit' AS finding, count(*) AS total
  FROM order_legs ol
 WHERE ol.status = 'delivered'
   AND COALESCE(ol.assigned_fee_idr, 0) > 0
   AND NOT EXISTS (
       SELECT 1 FROM courier_earnings_ledger l
        WHERE l.order_id = ol.order_id
          AND l.source = 'delivery');

SELECT ol.order_id::text, ol.courier_id::text, ol.assigned_fee_idr, ol.completed_at
  FROM order_legs ol
 WHERE ol.status = 'delivered'
   AND COALESCE(ol.assigned_fee_idr, 0) > 0
   AND NOT EXISTS (
       SELECT 1 FROM courier_earnings_ledger l
        WHERE l.order_id = ol.order_id
          AND l.source = 'delivery')
 ORDER BY ol.completed_at DESC NULLS LAST
 LIMIT 20;

-- ── Section E: size of the audit population ────────────────────────────────
-- Terminal orders total, how many have a leg, and how many were born into
-- the leg regime at all. Gives every count above its denominator.
SELECT
  (SELECT count(*) FROM orders
    WHERE status IN ('delivered', 'completed')) AS terminal_orders,
  (SELECT count(*) FROM orders o
    WHERE o.status IN ('delivered', 'completed')
      AND EXISTS (SELECT 1 FROM order_legs ol
                   WHERE ol.order_id = o.id AND ol.leg_number = 1)) AS terminal_with_leg,
  (SELECT count(*) FROM courier_earnings_ledger WHERE source = 'delivery') AS delivery_credits;
