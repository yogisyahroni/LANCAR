-- +goose Up
-- Model registry: one row per trained model version. `reference_dataset` holds
-- the feature distribution the model was trained on and is the baseline drift
-- monitoring compares live traffic against. Metrics are stored as JSON because
-- each model family declares its own error metric (ETA -> MAE, ranking -> AUC).
CREATE TABLE IF NOT EXISTS ml_model_registry (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    model_name          varchar(64)  NOT NULL,
    version             varchar(64)  NOT NULL,
    status              varchar(16)  NOT NULL DEFAULT 'staging',
    metrics             jsonb        NOT NULL DEFAULT '{}'::jsonb,
    reference_dataset   jsonb        NOT NULL DEFAULT '{}'::jsonb,
    traffic_weight      numeric(4,3) NOT NULL DEFAULT 0,
    artifact            jsonb        NOT NULL DEFAULT '{}'::jsonb,
    trained_at          timestamptz  NOT NULL DEFAULT now(),
    promoted_at         timestamptz,
    retired_at          timestamptz,
    created_at          timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT ml_model_registry_status_check
        CHECK (status IN ('staging', 'production', 'retired')),
    CONSTRAINT ml_model_registry_key UNIQUE (model_name, version)
);

-- Serving reads "production" plus at most one weighted "staging" canary.
CREATE INDEX IF NOT EXISTS idx_ml_model_registry_serving
    ON ml_model_registry (model_name, status, traffic_weight DESC);

-- Ranking audit: `ranking_version` names the ranker, `decision_source` records
-- which path produced the ranked result (organic ranker or a served model), so
-- a ranking decision is auditable the same way a dispatch decision is.
ALTER TABLE search_query_events
    ADD COLUMN IF NOT EXISTS decision_source varchar(32) NOT NULL DEFAULT 'organic-v1';

-- +goose Down
ALTER TABLE search_query_events DROP COLUMN IF EXISTS decision_source;
DROP INDEX IF EXISTS idx_ml_model_registry_serving;
DROP TABLE IF EXISTS ml_model_registry;
