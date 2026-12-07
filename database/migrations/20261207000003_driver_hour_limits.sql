-- RH-014: batas jam online dan kelelahan driver (paket 05 ride-hailing).
--
-- Sesi online driver dicatat sebagai append-only sessions. Satu sumber kebijakan
-- (fungsi SQL driver_hour_limit_state) dipakai oleh duty toggle admin-service
-- DAN dispatch eligibility order-service agar tidak ada dua definisi batas jam.
-- Nilai ambang datang dari env sebagai argumen fungsi (config berversi, default
-- konservatif bertanda UNVERIFIED di evidence -- tidak ada angka regulasi yang
-- diverifikasi, lihat keputusan 2.16).
--
-- +goose Up
CREATE TABLE IF NOT EXISTS driver_online_sessions (
  id           BIGSERIAL PRIMARY KEY,
  courier_id   UUID NOT NULL REFERENCES courier_profiles(id),
  started_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  ended_at     TIMESTAMPTZ NULL,
  end_reason   VARCHAR(30) NULL
               CHECK (end_reason IN ('manual_offline','forced_offline','break_required','admin_override','session_superseded')),
  minutes_online INTEGER NULL,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  CONSTRAINT ck_driver_online_sessions_minutes CHECK (minutes_online IS NULL OR minutes_online >= 0),
  CONSTRAINT ck_driver_online_sessions_window CHECK (ended_at IS NULL OR ended_at >= started_at)
);

-- Satu sesi terbuka per driver: partial unique index menegakkan invariant.
CREATE UNIQUE INDEX IF NOT EXISTS uq_driver_online_sessions_open
  ON driver_online_sessions (courier_id)
  WHERE ended_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_driver_online_sessions_courier_recent
  ON driver_online_sessions (courier_id, started_at DESC);

-- Satu sumber kebijakan batas jam. Dipanggil dengan ambang dari env sehingga
-- nilai bisa dikalibrasi tanpa deploy ulang skema.
-- Return:
--   'ok'                 -> boleh online / tetap online
--   'warning'            -> masih boleh, tapi harus diberi peringatan
--   'forced_offline'     -> lewat batas; dispatch harus mengecualikan driver
--   'break_required'     -> jeda wajib belum terpenuhi sebelum online lagi
--   'active_trip_protected' -> punya order aktif; aturan ini tidak boleh
--                              membatalkan order berjalan (RH-014.4)
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION driver_hour_limit_state(
  p_courier_id uuid,
  p_max_continuous_minutes int,
  p_break_required_minutes int,
  p_warn_ratio numeric
)
RETURNS text
LANGUAGE plpgsql
STABLE
AS $$
DECLARE
  open_session RECORD;
  last_closed RECORD;
  continuous_minutes int;
  rest_minutes int;
  warn_minutes int;
BEGIN
  IF p_max_continuous_minutes IS NULL OR p_max_continuous_minutes <= 0
     OR p_break_required_minutes IS NULL OR p_break_required_minutes < 0
     OR p_warn_ratio IS NULL OR p_warn_ratio <= 0 OR p_warn_ratio > 1 THEN
    RAISE EXCEPTION 'driver_hour_limit_state: invalid thresholds';
  END IF;

  -- Proteksi order aktif: aturan jam tidak boleh memotong trip berjalan.
  IF EXISTS (
    SELECT 1
    FROM courier_availability_state cas
    WHERE cas.courier_id = p_courier_id
      AND cas.active_order_id IS NOT NULL
  ) THEN
    RETURN 'active_trip_protected';
  END IF;

  SELECT started_at INTO open_session
  FROM driver_online_sessions
  WHERE courier_id = p_courier_id AND ended_at IS NULL
  ORDER BY started_at DESC
  LIMIT 1;

  IF open_session.started_at IS NOT NULL THEN
    continuous_minutes := FLOOR(EXTRACT(EPOCH FROM (now() - open_session.started_at)) / 60)::int;
    IF continuous_minutes >= p_max_continuous_minutes THEN
      RETURN 'forced_offline';
    END IF;
    warn_minutes := FLOOR(p_max_continuous_minutes * p_warn_ratio)::int;
    IF warn_minutes > 0 AND continuous_minutes >= warn_minutes THEN
      RETURN 'warning';
    END IF;
    RETURN 'ok';
  END IF;

  -- Tidak ada sesi terbuka: cek jeda wajib sejak sesi terakhir ditutup.
  SELECT ended_at INTO last_closed
  FROM driver_online_sessions
  WHERE courier_id = p_courier_id AND ended_at IS NOT NULL
  ORDER BY ended_at DESC
  LIMIT 1;

  IF last_closed.ended_at IS NULL THEN
    RETURN 'ok';
  END IF;

  rest_minutes := FLOOR(EXTRACT(EPOCH FROM (now() - last_closed.ended_at)) / 60)::int;
  IF rest_minutes < p_break_required_minutes THEN
    RETURN 'break_required';
  END IF;
  RETURN 'ok';
END;
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION IF EXISTS driver_hour_limit_state(uuid, int, int, numeric);
DROP TABLE IF EXISTS driver_online_sessions;
