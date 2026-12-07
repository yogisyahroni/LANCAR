-- NOTIFICATION SERVICE — pilot-owned tables (RISK-REM-R2)
-- The pilot notification service owns these tables. admin-service keeps its
-- existing notification tables untouched during dual-write; convergence is
-- verified before any cutover (docs/RISK_REMEDIATION_PLAN_2026-12-07.md).
-- +goose Up
CREATE TABLE IF NOT EXISTS notification_intents (
  id              BIGSERIAL PRIMARY KEY,
  idempotency_key VARCHAR(128) NOT NULL,
  user_id         VARCHAR(64)  NOT NULL,
  channel         VARCHAR(16)  NOT NULL,
  purpose         VARCHAR(16)  NOT NULL,
  title           VARCHAR(200) NOT NULL,
  body            TEXT NULL,
  correlation_id  VARCHAR(64) NULL,
  deep_link       VARCHAR(512) NULL,
  created_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),
  CONSTRAINT uq_notification_intents_idem UNIQUE (idempotency_key)
);
CREATE INDEX IF NOT EXISTS idx_notification_intents_user ON notification_intents (user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS notifications (
  id              VARCHAR(64) PRIMARY KEY,
  intent_id       BIGINT NOT NULL REFERENCES notification_intents (id),
  user_id         VARCHAR(64)  NOT NULL,
  channel         VARCHAR(16)  NOT NULL,
  purpose         VARCHAR(16)  NOT NULL,
  title           VARCHAR(200) NOT NULL,
  body            TEXT NULL,
  deep_link       VARCHAR(512) NULL,
  status          VARCHAR(16)  NOT NULL DEFAULT 'pending',
  read_at         TIMESTAMPTZ NULL,
  created_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),
  sent_at         TIMESTAMPTZ NULL,
  CONSTRAINT ck_notifications_status CHECK (status IN ('pending','sent','read','failed'))
);
CREATE INDEX IF NOT EXISTS idx_notifications_user_created ON notifications (user_id, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS notifications;
DROP TABLE IF EXISTS notification_intents;
