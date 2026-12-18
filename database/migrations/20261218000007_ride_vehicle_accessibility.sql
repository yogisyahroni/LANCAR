-- L14 butir 1: kendaraan harus bisa MENYATAKAN kemampuan aksesibilitasnya,
-- supaya kebutuhan penumpang bisa dipakai memilih kendaraan.
--
-- Kenapa kolom ini baru ada sekarang: `RideVehicleAttributes.Accessibility`
-- sudah ada di Go sejak ronde L14, divalidasi terhadap katalog tertutup, dan
-- punya fungsi pencocokan `RideVehicleSatisfiesAccessibility` — tetapi TIDAK
-- PERNAH disimpan. `ride_vehicle_catalog` tidak punya kolomnya, dan
-- `AddCatalogModel` hanya menulis sembilan kolom tanpa atribut ini. Akibatnya
-- capability kendaraan hidup hanya di memori selama satu permintaan, dan
-- klaim "kendaraan dapat menyatakan kemampuan" tidak pernah benar di data.
-- Tanpa kolom ini, penyaringan kendaraan menurut kebutuhan mustahil dibangun:
-- tidak ada yang bisa dibaca untuk disaring.
--
-- Kenapa TEXT[] dan bukan JSONB: nilainya katalog tertutup dengan empat kode,
-- dan array membuat keanggotaan bisa diuji langsung (`'child_seat' = ANY(...)`)
-- tanpa membongkar JSON di setiap query dispatch.
--
-- Kenapa CHECK, bukan hanya validasi Go: bus yang menyatakan dirinya bisa
-- membawa kursi roda adalah klaim yang harus ditolak sebelum tersimpan. CHECK
-- adalah lapisan yang tetap berlaku bila ada jalur tulis lain di masa depan.
--
-- Kenapa DEFAULT '{}' dan bukan NULL: "tidak menyatakan apa pun" dan "tidak
-- diketahui" tidak perlu dibedakan di sini — keduanya berarti kendaraan itu
-- tidak boleh dipilih untuk kebutuhan apa pun. Array kosong membuat
-- pembacaan tidak memerlukan COALESCE di setiap pemakai.

-- +goose Up
ALTER TABLE ride_vehicle_catalog
  ADD COLUMN IF NOT EXISTS accessibility TEXT[] NOT NULL DEFAULT '{}'
    CHECK (
      accessibility <@ ARRAY['wheelchair_ramp', 'child_seat', 'service_animal', 'hearing_support']::TEXT[]
    );

-- Duplikat ('child_seat','child_seat') ditolak di jalur tulis oleh
-- `domain.NormalizeRideAccessibilityFeatures`, bukan oleh CHECK.
--
-- Kenapa bukan CHECK: PostgreSQL menolak subquery di dalam CHECK
-- ("cannot use subquery in check constraint"), sehingga
-- `cardinality(accessibility) = cardinality(ARRAY(SELECT DISTINCT unnest(...)))`
-- tidak bisa dipasang. Percobaan pertama saya memakainya dan gagal saat
-- diterapkan. Alternatifnya trigger atau fungsi IMMUTABLE, dan keduanya
-- menambah mesin untuk satu katalog berisi empat kode.
--
-- Batas yang dinyatakan: INSERT langsung lewat SQL bisa menyimpan duplikat.
-- Kode pembaca tetap benar untuk itu, karena pencocokan memakai keanggotaan
-- (`RideVehicleSatisfiesAccessibility`), bukan hitungan.

-- Dispatch menyaring kandidat dengan `accessibility @> $n`, jadi indeks GIN
-- adalah yang membuat penyaringan itu tidak menjadi pemindaian penuh saat
-- katalog bertambah.
CREATE INDEX IF NOT EXISTS idx_ride_vehicle_catalog_accessibility
  ON ride_vehicle_catalog USING GIN (accessibility);

-- +goose Down
DROP INDEX IF EXISTS idx_ride_vehicle_catalog_accessibility;
ALTER TABLE ride_vehicle_catalog
  DROP CONSTRAINT IF EXISTS ride_vehicle_catalog_accessibility_no_dup,
  DROP COLUMN IF EXISTS accessibility;
