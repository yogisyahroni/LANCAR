-- RH-012 item 5: pelaporan penyalahgunaan sesi panggilan dari kedua sisi.
-- Hanya metadata (pelapor, peran, kategori alasan, detail ter-scrub) — tanpa
-- audio, tanpa detail kontak.
-- +goose Up
CREATE TABLE IF NOT EXISTS order_call_reports (
  id              BIGSERIAL PRIMARY KEY,
  call_session_id UUID NOT NULL REFERENCES order_call_sessions (id),
  order_id        UUID NOT NULL REFERENCES orders (id),
  reporter_id     UUID NOT NULL,
  reporter_role   VARCHAR(20) NOT NULL,
  reason          VARCHAR(30) NOT NULL CHECK (reason IN ('harassment','impersonation','safety','spam','other')),
  detail          VARCHAR(300) NULL,
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_order_call_reports_order
  ON order_call_reports (order_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_order_call_reports_session
  ON order_call_reports (call_session_id);

-- +goose Down
DROP TABLE IF EXISTS order_call_reports;
