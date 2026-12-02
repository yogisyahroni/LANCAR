-- +goose Up
-- ============================================================
-- LANCAR - BNPL / PayLater foundation (PARITY-2026-005)
--
-- BNPL reuses the canonical finance ledger. These tables hold the
-- product entity state (credit, loans, schedule, disbursement, dunning);
-- money movement stays in ledger_journals / ledger_entries only.
-- ============================================================

-- BNPL chart of accounts. The base chart has no BNPL accounts, so they
-- are added here; ON CONFLICT keeps the migration re-runnable.
INSERT INTO chart_of_accounts (account_code, account_name, account_type, description) VALUES
('1005', 'bnpl_receivable', 'Asset', 'Outstanding BNPL principal plus fee owed by customers'),
('2006', 'bnpl_partner_payable', 'Liability', 'Funds advanced by the BNPL financing partner'),
('4005', 'bnpl_fee_revenue', 'Revenue', 'BNPL interest and fee revenue'),
('5007', 'bnpl_partner_cost', 'Expense', 'Cost of funds charged by the BNPL financing partner')
ON CONFLICT (account_code) DO NOTHING;

-- Server-side eligibility is configuration, never a client parameter.
CREATE TABLE IF NOT EXISTS bnpl_eligibility_rules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    market_code VARCHAR(32) NOT NULL,
    currency CHAR(3) NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    min_amount_minor BIGINT NOT NULL CHECK (min_amount_minor > 0),
    max_amount_minor BIGINT NOT NULL CHECK (max_amount_minor >= min_amount_minor),
    max_limit_minor BIGINT NOT NULL CHECK (max_limit_minor > 0),
    allowed_tenors INT[] NOT NULL,
    monthly_interest_bps INT NOT NULL DEFAULT 0 CHECK (monthly_interest_bps >= 0 AND monthly_interest_bps <= 10000),
    min_account_age_days INT NOT NULL DEFAULT 0 CHECK (min_account_age_days >= 0),
    max_utilization_bps INT NOT NULL DEFAULT 10000 CHECK (max_utilization_bps > 0 AND max_utilization_bps <= 10000),
    version BIGINT NOT NULL DEFAULT 1,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (market_code, currency)
);

INSERT INTO bnpl_eligibility_rules
    (market_code, currency, min_amount_minor, max_amount_minor, max_limit_minor,
     allowed_tenors, monthly_interest_bps, min_account_age_days, max_utilization_bps)
VALUES
    ('id-jk', 'IDR', 50000, 10000000, 15000000, ARRAY[1, 3, 6, 12], 250, 30, 8000)
ON CONFLICT (market_code, currency) DO NOTHING;

CREATE TABLE IF NOT EXISTS bnpl_credit_profiles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    customer_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    market_code VARCHAR(32) NOT NULL,
    currency CHAR(3) NOT NULL,
    credit_limit_minor BIGINT NOT NULL DEFAULT 0 CHECK (credit_limit_minor >= 0),
    used_limit_minor BIGINT NOT NULL DEFAULT 0 CHECK (used_limit_minor >= 0),
    account_age_days INT NOT NULL DEFAULT 0 CHECK (account_age_days >= 0),
    status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'SUSPENDED')),
    risk_tier VARCHAR(32) NOT NULL DEFAULT 'STANDARD',
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (customer_id, market_code, currency)
);

CREATE TABLE IF NOT EXISTS bnpl_loans (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    idempotency_key VARCHAR(120) NOT NULL UNIQUE,
    order_id UUID REFERENCES orders(id),
    customer_id UUID NOT NULL REFERENCES users(id),
    merchant_id UUID REFERENCES merchants(id),
    market_code VARCHAR(32) NOT NULL,
    currency CHAR(3) NOT NULL,
    principal_minor BIGINT NOT NULL CHECK (principal_minor > 0),
    fee_minor BIGINT NOT NULL DEFAULT 0 CHECK (fee_minor >= 0),
    total_minor BIGINT NOT NULL CHECK (total_minor = principal_minor + fee_minor),
    tenor_months INT NOT NULL CHECK (tenor_months > 0),
    monthly_interest_bps INT NOT NULL DEFAULT 0 CHECK (monthly_interest_bps >= 0),
    status VARCHAR(20) NOT NULL DEFAULT 'PENDING'
        CHECK (status IN ('PENDING', 'ACTIVE', 'SETTLED', 'CANCELLED', 'DEFAULTED')),
    partner VARCHAR(64) NOT NULL,
    partner_loan_ref VARCHAR(191),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    settled_at TIMESTAMPTZ,
    cancelled_at TIMESTAMPTZ,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb
);

CREATE INDEX IF NOT EXISTS idx_bnpl_loans_customer ON bnpl_loans (customer_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_bnpl_loans_status ON bnpl_loans (status);

CREATE TABLE IF NOT EXISTS bnpl_installments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    loan_id UUID NOT NULL REFERENCES bnpl_loans(id) ON DELETE CASCADE,
    sequence INT NOT NULL CHECK (sequence > 0),
    due_date DATE NOT NULL,
    principal_minor BIGINT NOT NULL CHECK (principal_minor >= 0),
    fee_minor BIGINT NOT NULL CHECK (fee_minor >= 0),
    total_minor BIGINT NOT NULL CHECK (total_minor = principal_minor + fee_minor),
    paid_minor BIGINT NOT NULL DEFAULT 0 CHECK (paid_minor >= 0),
    status VARCHAR(20) NOT NULL DEFAULT 'PENDING'
        CHECK (status IN ('PENDING', 'PAID', 'OVERDUE', 'CANCELLED')),
    partner_installment_ref VARCHAR(191),
    paid_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (loan_id, sequence)
);

CREATE INDEX IF NOT EXISTS idx_bnpl_installments_due ON bnpl_installments (due_date, status);

-- Merchant disbursement is deliberately separate from the customer
-- liability: the merchant is paid early while the customer still owes.
CREATE TABLE IF NOT EXISTS bnpl_merchant_disbursements (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    loan_id UUID NOT NULL UNIQUE REFERENCES bnpl_loans(id) ON DELETE CASCADE,
    merchant_id UUID NOT NULL REFERENCES merchants(id),
    currency CHAR(3) NOT NULL,
    amount_minor BIGINT NOT NULL CHECK (amount_minor > 0),
    status VARCHAR(20) NOT NULL DEFAULT 'PENDING'
        CHECK (status IN ('PENDING', 'PAID', 'FAILED')),
    idempotency_key VARCHAR(120) NOT NULL UNIQUE,
    provider_ref VARCHAR(191),
    failure_reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    paid_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_bnpl_disbursements_status ON bnpl_merchant_disbursements (status, created_at);

CREATE TABLE IF NOT EXISTS bnpl_dunning_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    loan_id UUID NOT NULL REFERENCES bnpl_loans(id) ON DELETE CASCADE,
    installment_id UUID REFERENCES bnpl_installments(id) ON DELETE SET NULL,
    stage INT NOT NULL CHECK (stage > 0),
    action VARCHAR(64) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'OPEN' CHECK (status IN ('OPEN', 'RESOLVED')),
    reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_bnpl_dunning_loan ON bnpl_dunning_events (loan_id, created_at);

-- +goose Down
DROP TABLE IF EXISTS bnpl_dunning_events;
DROP TABLE IF EXISTS bnpl_merchant_disbursements;
DROP TABLE IF EXISTS bnpl_installments;
DROP TABLE IF EXISTS bnpl_loans;
DROP TABLE IF EXISTS bnpl_credit_profiles;
DROP TABLE IF EXISTS bnpl_eligibility_rules;
DELETE FROM chart_of_accounts WHERE account_code IN ('1005', '2006', '4005', '5007');
