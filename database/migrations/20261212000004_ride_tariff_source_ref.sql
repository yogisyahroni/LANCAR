-- +goose Up
-- L3 / Perpres 27/2026: tariffs must be versioned and carry source_ref, and an
-- operator must be able to see which regulation baseline a band follows.
--
-- The three zone bands (I, II, III) were seeded with an empty source_ref while their
-- sibling JKT-* rows carried a note. This annotates them with the baseline the values
-- actually follow.
--
-- is_fixture is deliberately NOT flipped. Flipping it would claim the corridor values
-- were checked against the official regulation text, which did not happen: no official
-- source could be fetched. A band whose source_ref says UNVERIFIED while is_fixture
-- stays true is honest; one marked verified is not.
UPDATE ride_tariff_bands
   SET source_ref = 'KP 667/2022 sebagaimana diubah KP 1001/2022 - koridor UNVERIFIED, belum dicocokkan ke teks resmi',
       updated_at = NOW()
 WHERE vehicle_type = 'MOTOR'
   AND zone_code IN ('I', 'II', 'III')
   AND is_fixture = true
   AND (source_ref IS NULL OR btrim(source_ref) = '');

-- +goose Down
UPDATE ride_tariff_bands
   SET source_ref = NULL,
       updated_at = NOW()
 WHERE vehicle_type = 'MOTOR'
   AND zone_code IN ('I', 'II', 'III')
   AND is_fixture = true
   AND source_ref = 'KP 667/2022 sebagaimana diubah KP 1001/2022 - koridor UNVERIFIED, belum dicocokkan ke teks resmi';
