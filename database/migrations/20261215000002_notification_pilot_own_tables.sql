-- NOTIFICATION PILOT — tabel milik layanan pilot, nama unik (RISK-REM-R2)
--
-- Kenapa migrasi ini ada padahal 20261207000002 sudah "menerapkan" tabel pilot:
-- migrasi itu memakai CREATE TABLE IF NOT EXISTS dengan nama generik, sementara
-- `notifications` sudah lebih dulu dimiliki admin-service dengan bentuk yang
-- sama sekali berbeda (id uuid, user_id uuid ber-FK ke users, type NOT NULL,
-- body NOT NULL). Akibatnya CREATE TABLE dilewati tanpa suara, versi migrasi
-- tercatat "sudah diterapkan", dan setiap enqueue gagal 500 di runtime dengan
-- "column n.intent_id does not exist".
--
-- Pelajarannya bukan "tambahkan kolom": id uuid tidak bisa diisi ID heksadesimal
-- milik layanan pilot, dan type NOT NULL akan menolak insert-nya. Dua layanan
-- tidak boleh berbagi satu nama tabel dengan bentuk berbeda. Karena itu tabel
-- pilot dipisahkan dengan nama yang jelas miliknya.
--
-- Sengaja TANPA IF NOT EXISTS: kalau nama ini suatu hari bentrok lagi, migrasi
-- harus gagal keras saat diterapkan, bukan lewat diam-diam dan baru ketahuan
-- sebagai 500 di produksi.
--
-- +goose Up
CREATE TABLE notification_pilot_intents (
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
  CONSTRAINT uq_notification_pilot_intents_idem UNIQUE (idempotency_key)
);

CREATE INDEX idx_notification_pilot_intents_user
  ON notification_pilot_intents (user_id, created_at DESC);

CREATE TABLE notification_pilot_notifications (
  id              VARCHAR(64) PRIMARY KEY,
  intent_id       BIGINT NOT NULL REFERENCES notification_pilot_intents (id),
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
  CONSTRAINT ck_notification_pilot_notifications_status
    CHECK (status IN ('pending','sent','read','failed'))
);

CREATE INDEX idx_notification_pilot_notifications_user
  ON notification_pilot_notifications (user_id, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS notification_pilot_notifications;
DROP TABLE IF EXISTS notification_pilot_intents;
