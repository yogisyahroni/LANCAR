-- Local test harness only: make one courier eligible for ride dispatch so the
-- Maestro cancel/SOS flows have an order that stays searchable instead of
-- collapsing to no_courier_found in under a second.
-- Run: docker exec -i tembus-db psql -U postgres -d tembus -v ON_ERROR_STOP=1 -f - < scripts/ops/ride-courier-harness.sql
-- Override the courier with: -v courier_id=<uuid>
\if :{?courier_id}
\else
\set courier_id 'aab30fb0-15ba-4a86-8bb0-6d819aa2f5b7'
\endif

BEGIN;

UPDATE courier_profiles cp SET
    service_categories = (
        SELECT array_agg(DISTINCT category)
        FROM unnest(COALESCE(cp.service_categories, '{}'::text[]) || ARRAY['can_ride']) AS category
    ),
    is_online = TRUE,
    status = 'online',
    current_lat = -6.20903,
    current_lng = 106.82043,
    current_location = ST_SetSRID(ST_MakePoint(106.82043, -6.20903), 4326)::geography,
    last_location_at = NOW(),
    nik_hash = COALESCE(cp.nik_hash, md5('ride-harness') || md5('ride-harness')),
    identity_verified_at = COALESCE(cp.identity_verified_at, NOW()),
    face_verified_at = COALESCE(cp.face_verified_at, NOW()),
    face_enrolled = TRUE,
    identity_review_required = FALSE,
    updated_at = NOW()
WHERE cp.id = :'courier_id';

INSERT INTO courier_vehicles (courier_profile_id, plate_number, vehicle_type, vehicle_category, is_primary, verification_status)
VALUES (:'courier_id', 'B 1234 RH', 'motor', 'motor', TRUE, 'approved')
ON CONFLICT (courier_profile_id, plate_number) DO UPDATE
SET verification_status = 'approved', updated_at = NOW();

INSERT INTO courier_documents (courier_id, doc_type, file_url, is_verified, verified_at, document_status)
SELECT :'courier_id', doc_type, 'file://ride-harness/' || doc_type || '.jpg', TRUE, NOW(), 'verified'
FROM unnest(ARRAY['ktp', 'sim', 'stnk']) AS doc_type
WHERE NOT EXISTS (
    SELECT 1 FROM courier_documents existing
    WHERE existing.courier_id = :'courier_id'
      AND existing.doc_type = doc_type
      AND existing.deleted_at IS NULL
);

-- Close stale online sessions and clear the mandatory rest window: an open
-- session older than the 4h continuous limit makes PATCH /api/v1/courier/duty
-- answer 409 ERR_HOURS_LIMIT_REACHED, and a session closed less than 30 min ago
-- makes matching answer no_courier_found (driver_hour_limit_state =
-- 'break_required'). Local harness only, so rewind the closed_at past the break.
UPDATE driver_online_sessions
SET started_at = NOW() - interval '100 minutes',
    ended_at = NOW() - interval '40 minutes',
    minutes_online = 20,
    end_reason = 'manual_offline'
WHERE courier_id = :'courier_id'
  AND (ended_at IS NULL OR ended_at > NOW() - interval '40 minutes');

INSERT INTO courier_availability_state
    (courier_id, current_state, presence_state, latitude, longitude, last_location_update, heartbeat_at, last_transition_at)
VALUES
    (:'courier_id', 'idle', 'online', -6.20903, 106.82043, NOW(), NOW(), NOW())
ON CONFLICT (courier_id) DO UPDATE
SET current_state = 'idle',
    presence_state = 'online',
    presence_reason = NULL,
    active_order_id = NULL,
    active_order_type = NULL,
    latitude = EXCLUDED.latitude,
    longitude = EXCLUDED.longitude,
    last_location_update = NOW(),
    heartbeat_at = NOW(),
    updated_at = NOW();

COMMIT;

SELECT
    cp.id,
    'can_ride' = ANY(cp.service_categories) AS has_can_ride,
    courier_profile_documents_eligible(cp.id) AS docs_eligible,
    courier_identity_ready_for_ride(cp.id) AS identity_ready,
    courier_presence_is_matchable(cp.id) AS presence_matchable
FROM courier_profiles cp
WHERE cp.id = :'courier_id';
