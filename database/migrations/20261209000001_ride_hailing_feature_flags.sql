-- +goose Up
-- RH-001 / RH-022: register the ride-hailing feature flags reproducibly.
--
-- Gap this closes (found 2026-12-09): `ride_hailing` and `ride_hailing_enabled`
-- existed only as ad-hoc rows in one development database. A fresh database,
-- CI, or staging never got them, so the ride vertical could not be switched on
-- anywhere else and the emulator evidence could not be reproduced.
--
-- Locked-by-flag rule (index 00, rule 12): both flags are inserted DISABLED.
-- The ON CONFLICT branch deliberately does NOT touch `is_enabled`. Operators
-- own the runtime state and change it only through the audited control plane
-- (admin toggle with TOTP, or scripts/ops/ride-hailing-flag.sh which writes the
-- same `feature_flag_logs` audit row). A migration silently re-enabling a
-- feature in production would be an unaudited change.
--
-- Categories:
--   ride_hailing         -> `pricing`: server-authoritative vertical gate
--                           (quote/dispatch). Protected category, so it is
--                           never exposed by the public flags endpoint.
--   ride_hailing_enabled -> `ride`: customer-app visibility switch, safe to
--                           expose to the mobile client.

INSERT INTO feature_flags (
  key,
  name,
  description,
  is_enabled,
  category,
  require_checklist,
  config
)
VALUES
  (
    'ride_hailing',
    'Ride Hailing Vertical',
    'RH-001: gerbang server-side pricing/dispatch ride-hailing (server-authoritative, tidak diekspos ke klien)',
    FALSE,
    'pricing',
    FALSE,
    NULL
  ),
  (
    'ride_hailing_enabled',
    'Ride Hailing Customer Entry',
    'RH-022: visibilitas entri ride di aplikasi customer',
    FALSE,
    'ride',
    FALSE,
    -- The customer app sends X-App-Type: customer (AuthInterceptor.kt), and
    -- the evaluator only knows customer/courier/merchant/web. Any other value
    -- here would silently drop the flag as client_type_mismatch.
    '{"client_types":["customer"]}'::jsonb
  )
ON CONFLICT (key) DO UPDATE SET
  name = EXCLUDED.name,
  description = EXCLUDED.description,
  category = EXCLUDED.category,
  require_checklist = EXCLUDED.require_checklist
WHERE feature_flags.name IS DISTINCT FROM EXCLUDED.name
   OR feature_flags.description IS DISTINCT FROM EXCLUDED.description
   OR feature_flags.category IS DISTINCT FROM EXCLUDED.category
   OR feature_flags.require_checklist IS DISTINCT FROM EXCLUDED.require_checklist;

-- +goose Down
-- Rollback: removing the rows makes both flags fail closed (absent flag =
-- disabled), which is the documented behaviour of the ride gate.
DELETE FROM feature_flags WHERE key IN ('ride_hailing', 'ride_hailing_enabled');
