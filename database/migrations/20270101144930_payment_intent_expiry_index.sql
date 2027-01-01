-- +goose Up
-- The expiry worker sweeps non-terminal intents ordered by expires_at. The
-- existing state index cannot serve that ordering, so a partial index keeps
-- the periodic sweep from sorting every live intent.
CREATE INDEX IF NOT EXISTS idx_payment_intents_due_expiry
    ON payment_intents(expires_at)
    WHERE state IN ('CREATED','REQUIRES_ACTION','PROCESSING','UNKNOWN');

-- +goose Down
DROP INDEX IF EXISTS idx_payment_intents_due_expiry;
