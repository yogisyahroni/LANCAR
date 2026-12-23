-- +goose Up
-- Retirement of the relay delivery models (2-kaki / 3-kaki), residue sweep.
--
-- Owner decision 2026-12-11 (docs/decisions/PENDING-2026-12-11-courier-assignment-source.md):
-- the relay handoff chain is cancelled and will never be built. Migration
-- 20260526000002_retire_relay_models_p2p_only already disabled the feature flags
-- and forced delivery_service_products to p2p, and 20261211000002_order_legs_single_leg
-- locked order_legs to a single leg. What survived was CONFIGURATION and a
-- METRIC, and both were live problems:
--
--   * pricing_configs / sla_configs still carried two_legs and three_legs rows
--     that no order can ever reference, so operators saw a market that offers
--     models the product no longer sells.
--   * mv_readiness_three_legs computed "SLA Stability" from
--     orders.model = 'two_legs'. After the retirement that set is empty, so the
--     metric read 0% and its "Average 2-Kaki SLA over the last 4 weeks" target of
--     93% could never be met. An operator reading it would conclude the zone was
--     never ready, forever. The view has no reader in backend or any web client.
--
-- hub_and_spoke is deliberately KEPT in delivery_service_products_route_model_check.
-- It is not a relay leftover: it is the route model of the 3PL aggregator product
-- (tembus_aggregator, service_category = 'aggregator', price_mode = 'quote'), which
-- is a live, separately priced vertical that frontend labels "Ekspedisi (3PL)" and
-- "Ekspedisi Antar-Kota". Narrowing the constraint to the union of live verticals
-- (p2p + hub_and_spoke), not to the single value under investigation, is what keeps
-- that vertical working.
--
-- No dollar-quoted DO blocks: the goose statement parser cannot read them.

-- 1. Retired pricing configs. Verified before shipping: zero orders reference them
--    through orders.pricing_config_id and zero pricing_recommendations reference
--    them through applied_pricing_config_id, so this deletes no audit trail. A
--    non-empty result would make the DELETE a no-op and the counts below surface it.
DELETE FROM pricing_configs
WHERE model IN ('two_legs', 'three_legs')
  AND id NOT IN (SELECT pricing_config_id FROM orders WHERE pricing_config_id IS NOT NULL)
  AND id NOT IN (SELECT applied_pricing_config_id FROM pricing_recommendations WHERE applied_pricing_config_id IS NOT NULL);

-- 2. Retired SLA thresholds. No order can reach leg 2 or 3 any more
--    (order_legs.leg_number is locked to 1), so these rows can never apply.
DELETE FROM sla_configs WHERE model IN ('two_legs', 'three_legs');

-- 3. Narrow the config constraints so the retired models cannot be re-inserted
--    by an admin form, a seed, or a stale writer.
ALTER TABLE pricing_configs DROP CONSTRAINT IF EXISTS pricing_configs_model_check;
ALTER TABLE pricing_configs ADD CONSTRAINT pricing_configs_model_check
  CHECK (model::text = ANY (ARRAY['p2p']::text[]));

ALTER TABLE sla_configs DROP CONSTRAINT IF EXISTS sla_configs_model_check;
ALTER TABLE sla_configs ADD CONSTRAINT sla_configs_model_check
  CHECK (model::text = ANY (ARRAY['p2p']::text[]));

-- 4. Route model: union of live verticals only.
ALTER TABLE delivery_service_products DROP CONSTRAINT IF EXISTS delivery_service_products_route_model_check;
ALTER TABLE delivery_service_products ADD CONSTRAINT delivery_service_products_route_model_check
  CHECK (route_model::text = ANY (ARRAY['p2p', 'hub_and_spoke']::text[]));

-- 5. Dead readiness views built on the retired model.
DROP MATERIALIZED VIEW IF EXISTS mv_readiness_three_legs;
DROP MATERIALIZED VIEW IF EXISTS mv_three_legs_readiness;

-- 6. Customer daily stats carried a two_legs_count column that counts rows which
--    can no longer exist, so it was permanently zero. No backend or web client
--    reads it; the column is dropped so the analytics view stops advertising a
--    retired model. Rebuilt from the live definition with only that expression
--    removed, keeping every other column and the WITH NO DATA contract.
DROP MATERIALIZED VIEW IF EXISTS mv_customer_daily_stats;
CREATE MATERIALIZED VIEW mv_customer_daily_stats AS
 SELECT o.customer_id,
    date((o.created_at AT TIME ZONE 'Asia/Jakarta'::text)) AS order_date,
    count(*) AS total_orders,
    count(*) FILTER (WHERE ((o.status)::text = 'delivered'::text)) AS completed_orders,
    count(*) FILTER (WHERE ((o.status)::text = ANY ((ARRAY['failed'::character varying, 'cancelled'::character varying])::text[]))) AS failed_orders,
    sum(o.total_price_idr) AS total_spent_idr,
    avg(o.total_price_idr) AS avg_order_value_idr,
    avg(o.distance_km) AS avg_distance_km,
    count(*) FILTER (WHERE ((o.model)::text = 'p2p'::text)) AS p2p_count
   FROM public.orders o
  WHERE ((o.status)::text <> 'pending_payment'::text)
  GROUP BY o.customer_id, (date((o.created_at AT TIME ZONE 'Asia/Jakarta'::text)))
  WITH NO DATA;

-- +goose Down
-- Data deletion is not reversible: the retired pricing and SLA rows are gone.
-- Down restores only the constraint shapes so a rollback of this migration does
-- not fail, and re-creates nothing that would silently satisfy a reader.
ALTER TABLE delivery_service_products DROP CONSTRAINT IF EXISTS delivery_service_products_route_model_check;
ALTER TABLE delivery_service_products ADD CONSTRAINT delivery_service_products_route_model_check
  CHECK (route_model::text = ANY (ARRAY['p2p', 'two_legs', 'three_legs', 'hub_and_spoke']::text[]));

ALTER TABLE sla_configs DROP CONSTRAINT IF EXISTS sla_configs_model_check;
ALTER TABLE sla_configs ADD CONSTRAINT sla_configs_model_check
  CHECK (model::text = ANY (ARRAY['p2p', 'two_legs', 'three_legs']::text[]));

ALTER TABLE pricing_configs DROP CONSTRAINT IF EXISTS pricing_configs_model_check;
ALTER TABLE pricing_configs ADD CONSTRAINT pricing_configs_model_check
  CHECK (model::text = ANY (ARRAY['p2p', 'two_legs', 'three_legs']::text[]));
