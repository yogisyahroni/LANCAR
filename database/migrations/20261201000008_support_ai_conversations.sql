-- +goose Up
-- PARITY-2026-010: auditable record of the tier-1 support assistant.
--
-- Escalation reuses the canonical support_cases queue owned by admin-service.
-- These tables only hold the conversation trail, the per-answer evaluation and
-- the cost facts that the quota is derived from.

CREATE TABLE IF NOT EXISTS support_ai_conversations (
    id UUID PRIMARY KEY,
    customer_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    market_code VARCHAR(80) NOT NULL,
    service_code VARCHAR(80) NOT NULL,
    status VARCHAR(24) NOT NULL DEFAULT 'open'
        CHECK (status IN ('open', 'escalated', 'closed')),
    support_case_id UUID REFERENCES support_cases(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_support_ai_conversations_customer
    ON support_ai_conversations (customer_id, created_at DESC);

CREATE TABLE IF NOT EXISTS support_ai_messages (
    id UUID PRIMARY KEY,
    conversation_id UUID NOT NULL REFERENCES support_ai_conversations(id) ON DELETE CASCADE,
    role VARCHAR(16) NOT NULL CHECK (role IN ('customer', 'assistant')),
    content TEXT NOT NULL,
    redaction_count INTEGER NOT NULL DEFAULT 0 CHECK (redaction_count >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_support_ai_messages_conversation
    ON support_ai_messages (conversation_id, created_at, id);

CREATE TABLE IF NOT EXISTS support_ai_decisions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    conversation_id UUID NOT NULL REFERENCES support_ai_conversations(id) ON DELETE CASCADE,
    message_id UUID NOT NULL,
    confidence DOUBLE PRECISION NOT NULL CHECK (confidence >= 0 AND confidence <= 1),
    escalated BOOLEAN NOT NULL DEFAULT FALSE,
    escalation_reason VARCHAR(120) NOT NULL DEFAULT '',
    action_kind VARCHAR(40) NOT NULL DEFAULT 'none',
    action_executed BOOLEAN NOT NULL DEFAULT FALSE,
    approval_required BOOLEAN NOT NULL DEFAULT FALSE,
    citations JSONB NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(citations) = 'array'),
    provider VARCHAR(80) NOT NULL,
    tokens_in INTEGER NOT NULL DEFAULT 0 CHECK (tokens_in >= 0),
    tokens_out INTEGER NOT NULL DEFAULT 0 CHECK (tokens_out >= 0),
    cost_micros BIGINT NOT NULL DEFAULT 0 CHECK (cost_micros >= 0),
    injection_detected BOOLEAN NOT NULL DEFAULT FALSE,
    latency_ms BIGINT NOT NULL DEFAULT 0 CHECK (latency_ms >= 0),
    policy_version VARCHAR(80) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    -- The assistant never executes a state-changing action from chat.
    CONSTRAINT support_ai_decisions_no_execution_check CHECK (
        NOT action_executed
    )
);

CREATE INDEX IF NOT EXISTS idx_support_ai_decisions_conversation
    ON support_ai_decisions (conversation_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_support_ai_decisions_cost
    ON support_ai_decisions (created_at) INCLUDE (conversation_id, cost_micros);

-- +goose Down
DROP INDEX IF EXISTS idx_support_ai_decisions_cost;
DROP INDEX IF EXISTS idx_support_ai_decisions_conversation;
DROP TABLE IF EXISTS support_ai_decisions;
DROP INDEX IF EXISTS idx_support_ai_messages_conversation;
DROP TABLE IF EXISTS support_ai_messages;
DROP INDEX IF EXISTS idx_support_ai_conversations_customer;
DROP TABLE IF EXISTS support_ai_conversations;
