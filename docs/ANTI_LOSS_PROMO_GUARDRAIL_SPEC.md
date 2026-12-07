# Technical Specification: Anti-Loss Automated Promo Guardrail & Capital BEP Engine

## 1. Overview
Automated financial guardrail system to prevent cash burn (bakar uang) by enforcing real-time net margin checks per order, factoring in Variable Operating Costs (OTP, Maps API, Server Traffic, MDR, PPN 11%, PPh), initial capital amortization, and predictive Break-Even Point (BEP) modeling.

---

## 2. Database Schema Changes
Migration file: `database/migrations/20261025000001_anti_loss_capital_be_engine.sql`

```sql
-- 1. Extend platform_cost_configs with initial capital & variable cost components
ALTER TABLE platform_cost_configs
    ADD COLUMN IF NOT EXISTS initial_capital_idr NUMERIC(15,2) NOT NULL DEFAULT 0.00,
    ADD COLUMN IF NOT EXISTS server_traffic_cost_per_request_idr NUMERIC(10,2) NOT NULL DEFAULT 5.00,
    ADD COLUMN IF NOT EXISTS otp_cost_per_hit_idr NUMERIC(10,2) NOT NULL DEFAULT 300.00,
    ADD COLUMN IF NOT EXISTS maps_cost_per_hit_idr NUMERIC(10,2) NOT NULL DEFAULT 150.00,
    ADD COLUMN IF NOT EXISTS target_monthly_profit_idr NUMERIC(15,2) NOT NULL DEFAULT 0.00;

-- 2. Promo Guardrail Audit Table
CREATE TABLE IF NOT EXISTS promo_margin_audits (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    promo_code VARCHAR(50) NOT NULL,
    feature_type VARCHAR(50) NOT NULL, -- on_demand, food, aggregator_3pl, towing, tambal_ban
    order_id UUID,
    base_revenue_idr NUMERIC(12,2) NOT NULL,
    variable_cost_idr NUMERIC(12,2) NOT NULL,
    tax_liability_idr NUMERIC(12,2) NOT NULL,
    promo_discount_idr NUMERIC(12,2) NOT NULL,
    net_margin_idr NUMERIC(12,2) NOT NULL,
    status VARCHAR(20) NOT NULL CHECK (status IN ('profitable', 'break_even', 'rejected_loss')),
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_promo_margin_audits_code ON promo_margin_audits(promo_code);
CREATE INDEX IF NOT EXISTS idx_promo_margin_audits_status ON promo_margin_audits(status);
```

---

## 3. Files to Modify & Create

### A. Backend (`backend/admin-service` & `backend/order-service`)
1. **Create:** `backend/admin-service/src/services/antiLossEngine.service.ts`
   - Calculates real-time net margin per order type.
   - Computes predictive BEP days: $\text{BEP Days} = \frac{\text{Initial Capital}}{\text{Net Profit Daily}}$.
2. **Modify:** `backend/admin-service/src/controllers/costIntelligence.controller.ts`
   - Accept `initial_capital_idr`, `server_traffic_cost_per_request_idr`, `otp_cost_per_hit_idr`, `maps_cost_per_hit_idr`.
3. **Modify:** `backend/order-service/internal/domain/pricing.go` / promo validator
   - Intercept promo application. Reject or cap discount if `Net Margin < 0`.

### B. Admin Dashboard (`admin-dashboard`)
1. **Modify:** `admin-dashboard/src/services/costIntelligenceService.ts`
   - Support new capital & variable cost fields.
2. **Modify:** `admin-dashboard/src/pages/CostIntelligence.tsx` (or PricingConfig.tsx)
   - Add Initial Capital input card & Predictive BEP countdown graph/metric (Days to BEP, Daily Burn vs Profit).

---

## 4. Integration Flow (Anti-Loss Automation)
1. **Capital Input:** Admin inputs Initial Capital & fixed/variable operational cost baselines in `/cost-intelligence`.
2. **Order Creation / Promo Validation:** When customer applies promo code on order placement:
   - Order Service queries active `platform_cost_configs`.
   - Computes: $\text{Net Margin} = \text{Revenue} - (\text{MDR} + \text{OTP} + \text{Maps} + \text{Server Traffic} + \text{VAT/Tax}) - \text{Promo Discount}$.
   - If `Net Margin < 0` $\rightarrow$ Status: `rejected_loss` (Promo blocked / reduced).
   - If `Net Margin == 0` $\rightarrow$ Status: `break_even` (Impas, allowed).
   - If `Net Margin > 0` $\rightarrow$ Status: `profitable` (Allowed).
3. **Ledger & Analytics Recording:** Every transaction logs entry into `promo_margin_audits` and general ledger for real-time dashboard tracking.
