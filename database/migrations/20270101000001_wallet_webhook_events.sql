-- +goose Up
-- One row per provider webhook event id. Written inside the same transaction
-- as the balance/ledger update so duplicate deliveries are acknowledged
-- without crediting twice, and a rolled-back credit leaves the event free to
-- retry.
CREATE TABLE IF NOT EXISTS wallet_webhook_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    provider VARCHAR(40) NOT NULL,
    event_id VARCHAR(255) NOT NULL,
    reference_id VARCHAR(150) NOT NULL,
    raw_status VARCHAR(50) NOT NULL DEFAULT '',
    amount BIGINT NOT NULL DEFAULT 0,
    currency VARCHAR(3) NOT NULL DEFAULT 'IDR',
    received_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_wallet_webhook_events_provider_event UNIQUE (provider, event_id)
);

CREATE INDEX IF NOT EXISTS idx_wallet_webhook_events_reference
    ON wallet_webhook_events(provider, reference_id);

-- +goose Down
DROP TABLE IF EXISTS wallet_webhook_events;
