-- Fixture yang sah untuk load test ingest GPS (ADR 0004, langkah (a)).
--
-- Masalah yang diperbaiki: perf-2026-001.k6.js memakai SATU courier_id dan
-- koordinat acak. Dua cacat itu membuat setiap ping terbaca teleport, sehingga
-- jalur antifraud jalan di setiap request dan menulis puluhan ribu baris
-- courier_gps_violations. Angka throughput yang keluar karena itu bukan
-- kapasitas sistem.
--
-- Seed ini membuat pool kurir nyata:
--   * id deterministik (uuid_generate_v5), jadi aman dijalankan berulang;
--   * courier_profiles ada, sehingga UPDATE pada ingest benar-benar menyentuh
--     baris (sebelumnya courier_id uji tidak punya profil dan UPDATE
--     short-circuit);
--   * courier_availability_state ada, sehingga heartbeat ikut teruji;
--   * semuanya OFFLINE secara default supaya tidak mengganggu dispatch nyata.
--
-- Jalankan (dari repo root):
--   docker exec -i tembus-db psql -U postgres -d tembus -v count=500 -f - \
--     < scripts/load/seed-tracking-couriers.sql
--
-- Hapus pool:
--   docker exec tembus-db psql -U postgres -d tembus -c \
--     "DELETE FROM courier_availability_state WHERE courier_id IN (SELECT cp.id FROM courier_profiles cp JOIN users u ON u.id=cp.user_id WHERE u.phone_number LIKE 'perf-courier-%'); \
--      DELETE FROM courier_profiles WHERE user_id IN (SELECT id FROM users WHERE phone_number LIKE 'perf-courier-%'); \
--      DELETE FROM users WHERE phone_number LIKE 'perf-courier-%';"

\set ON_ERROR_STOP on

-- Namespace tetap: mengubahnya akan mengubah seluruh id pool.
-- 6ba7b810-9dad-11d1-80b4-00c04fd430c8 adalah namespace DNS standar RFC 4122.
INSERT INTO users (id, phone_number, full_name, role, status, is_verified)
SELECT
    uuid_generate_v5('6ba7b810-9dad-11d1-80b4-00c04fd430c8'::uuid, 'lancar-perf-courier-' || i) AS id,
    'perf-courier-' || i,
    'Perf Courier ' || i,
    'courier',
    'active',
    TRUE
FROM generate_series(1, :count) AS i
ON CONFLICT (id) DO NOTHING;

INSERT INTO courier_profiles (
    user_id, vehicle_type, vehicle_plate, verification_status, status,
    onboarding_status, onboarding_checklist, is_verified, is_online, tier, courier_score
)
SELECT
    u.id,
    'matic',
    'B' || lpad(((row_number() OVER (ORDER BY u.phone_number)) % 9000 + 1000)::text, 4, '0') || 'PF',
    'approved',
    'offline',
    -- ACTIVE butuh verification_status='approved', is_verified, DAN
    -- onboarding_checklist->>'passed' = true (trigger
    -- enforce_courier_onboarding_state). Seed yang tidak memenuhinya akan
    -- ditolak database, jadi checklist ditulis eksplisit di sini.
    'ACTIVE',
    '{"passed": true, "source": "perf-load-fixture"}'::jsonb,
    TRUE,
    FALSE,
    'standart',
    5.00
FROM users u
WHERE u.phone_number LIKE 'perf-courier-%'
ON CONFLICT (user_id) DO NOTHING;

-- Heartbeat row. Ingest memperbarui baris ini pada setiap fix; tanpa baris,
-- jalur heartbeat tidak teruji.
INSERT INTO courier_availability_state (
    courier_id, current_state, presence_state, heartbeat_at, last_transition_at
)
SELECT cp.id, 'idle', 'offline', now(), now()
FROM courier_profiles cp
JOIN users u ON u.id = cp.user_id
WHERE u.phone_number LIKE 'perf-courier-%'
ON CONFLICT (courier_id) DO NOTHING;

-- Ringkasan supaya operator tahu apa yang barusan terjadi.
SELECT
    count(*) AS perf_couriers,
    count(*) FILTER (WHERE cp.verification_status = 'approved') AS approved
FROM users u
JOIN courier_profiles cp ON cp.user_id = u.id
WHERE u.phone_number LIKE 'perf-courier-%';
