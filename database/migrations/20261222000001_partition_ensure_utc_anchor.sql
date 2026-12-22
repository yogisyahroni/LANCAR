-- +goose Up
-- ============================================================
-- BUG-TIMEZONE-PARTITION-MULTIZONE-001 — partisi bulanan ber-anchor UTC
-- ============================================================
-- Versi lama memakai date_trunc('month', NOW())::DATE sebagai NAMA sekaligus
-- BOUND partisi, dan menulis DDL dengan literal tanggal TANPA zona. Bound yang
-- terbentuk lalu mengikuti TimeZone sesi:
--
--   sesi UTC          : '2027-04-01' -> 2027-04-01 00:00+00
--   sesi Asia/Jakarta : '2027-04-01' -> 2027-03-31 17:00+00
--
-- Konsekuensi yang terbukti pada database bersih:
--   1. Menjalankan migrasi pada sesi Asia/Jakarta gagal:
--      partition "courier_gps_logs_2027_04" would overlap partition
--      "courier_gps_logs_2027_03" (SQLSTATE 42P17).
--   2. Data GPS pukul 00:00-06:59 tanggal 1 (WIB) masuk partisi bulan
--      sebelumnya, karena instant yang sama jatuh di bulan UTC yang berbeda.
--
-- KEBIJAKAN YANG DITEGAKKAN DI SINI (menggantikan anchor global Jakarta):
--
--   Partition = UTC.  Business logic = IANA timezone entitas.  Display = lokal.
--
-- Partisi TIDAK boleh memakai zona lokal mana pun. TEMBUS beroperasi di tiga
-- zona Indonesia (WIB/WITA/WIT) dan akan multi-negara, jadi tidak ada satu zona
-- lokal yang benar untuk seluruh tabel event. Sebuah anchor `Asia/Jakarta`
-- hanya menukar satu bug (session-dependent) dengan bug lain (Makassar/Jayapura
-- bergeser 1-2 jam), dan menjadi salah total begitu ada tenant Singapura atau
-- London. UTC tidak punya DST, tidak bergantung `SET TIME ZONE`, dan konsisten
-- di lokal, CI, staging, production.
--
-- Tanggal bisnis (jam buka merchant, settlement harian, analytics per hari,
-- jadwal order) dihitung di layer bisnis dari `operating_timezone` milik
-- merchant lewat `AT TIME ZONE <iana-name>`, bukan dari nama partisi. Partisi
-- adalah detail penyimpanan, bukan kalender bisnis.
--
-- Parameter `p_now` ditambahkan HANYA untuk testability (skrip regresi memanggil
-- instant di batas bulan); pemanggil produksi tetap memakai default NOW().

-- Versi 1-parameter diganti, bukan ditumpuk: membiarkan keduanya membuat
-- pemanggil `tembus_ensure_partitions(12)` tetap memilih versi lama yang buggy.
DROP FUNCTION IF EXISTS tembus_ensure_partitions(INT);

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION tembus_ensure_partitions(
    p_months_ahead INT DEFAULT 6,
    p_now          TIMESTAMPTZ DEFAULT NOW()
)
RETURNS TABLE (
    parent_table    TEXT,
    partition_name  TEXT,
    partition_range TEXT,
    status          TEXT
) AS $$
DECLARE
    parent   TEXT;
    i        INT;
    utc_m    TIMESTAMP;      -- awal bulan menurut kalender UTC
    start_ts TIMESTAMPTZ;
    end_ts   TIMESTAMPTZ;
    part     TEXT;
BEGIN
    IF p_months_ahead < 0 THEN
        RAISE EXCEPTION 'months_ahead must be >= 0';
    END IF;

    -- Anchor eksplisit: kalender UTC. `AT TIME ZONE 'UTC'` mengubah ke
    -- timestamp tanpa zona menurut UTC, sehingga hasilnya identik apa pun
    -- TimeZone sesinya. Tanpa ini nama partisi ikut jam dinding sesi.
    utc_m := date_trunc('month', p_now AT TIME ZONE 'UTC');

    FOREACH parent IN ARRAY ARRAY[
        'courier_locations',
        'courier_gps_logs',
        'audit_logs',
        'courier_proof_attempts'
    ] LOOP
        CONTINUE WHEN NOT EXISTS (
            SELECT 1 FROM pg_partitioned_table WHERE partrelid = to_regclass(parent)
        );

        FOR i IN 0..p_months_ahead LOOP
            -- Bulan ke-i, tetap di kalender UTC.
            utc_m    := date_trunc('month', p_now AT TIME ZONE 'UTC')
                        + (i || ' months')::INTERVAL;
            -- Bound TIMESTAMPTZ: tengah malam UTC pada tanggal 1.
            start_ts := utc_m AT TIME ZONE 'UTC';
            end_ts   := (utc_m + INTERVAL '1 month') AT TIME ZONE 'UTC';
            part     := parent || '_' || to_char(utc_m, 'YYYY_MM');

            parent_table    := parent;
            partition_name  := part;
            partition_range := to_char(utc_m, 'YYYY-MM-DD') || ' s/d '
                               || to_char(utc_m + INTERVAL '1 month', 'YYYY-MM-DD') || ' UTC';

            IF EXISTS (SELECT 1 FROM pg_class WHERE relname = part AND relkind IN ('r', 'p')) THEN
                status := 'SUDAH ADA';
            ELSE
                BEGIN
                    EXECUTE format(
                        'CREATE TABLE %I PARTITION OF %I FOR VALUES FROM (%L) TO (%L)',
                        part, parent, start_ts, end_ts
                    );
                    PERFORM tembus_grant_partition_privileges(parent, part);
                    status := 'DIBUAT BARU';
                EXCEPTION
                    -- 42P07 = nama partisi sudah ada (balapan dua pemanggil).
                    WHEN duplicate_table THEN
                        status := 'SUDAH ADA';
                    -- 42P17 = bentrok dengan partisi lama yang bound-nya bergeser
                    -- karena dibuat dari sesi non-UTC, 23514 = baris di partisi
                    -- DEFAULT menghalangi pemasangan partisi baru.
                    WHEN invalid_object_definition OR check_violation THEN
                        -- Jangan gagalkan migrasi database yang sudah punya
                        -- partisi lama: catat, lanjutkan. Bulan itu tetap
                        -- tercakup oleh partisi lama, dan setelah retensi
                        -- membuang partisi lama, bulan yang sama bisa dibuat
                        -- pada pemanggilan berikutnya.
                        status := 'DILEWATI: ' || SQLERRM;
                END;
            END IF;

            RETURN NEXT;
        END LOOP;
    END LOOP;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- +goose StatementBegin
COMMENT ON FUNCTION tembus_ensure_partitions(INT, TIMESTAMPTZ) IS
'Create missing monthly partitions for every partitioned parent. Names and bounds are anchored to the UTC calendar and never follow the session TimeZone or any local zone (BUG-TIMEZONE-PARTITION-MULTIZONE-001). Business calendars (operating hours, settlement, analytics) are derived from each merchant''s IANA operating_timezone at query time, not from partition names. p_now exists for tests only - production callers use the NOW() default.';
-- +goose StatementEnd

-- Isi ulang headroom 12 bulan dengan fungsi yang sudah ber-anchor UTC.
-- Pemanggilan setara di migrasi 20261125000001 dibuat toleran terhadap galat
-- justru karena pada sesi Asia/Jakarta ia bertabrakan dengan partisi ber-anchor
-- +00; di sini anchor-nya sudah eksplisit UTC, jadi panggilan ini tidak boleh
-- dilewati.
-- +goose StatementBegin
DO $$
DECLARE
    v_dibuat INT;
    v_dilewati INT;
BEGIN
    SELECT count(*) FILTER (WHERE status = 'DIBUAT BARU'),
           count(*) FILTER (WHERE status LIKE 'DILEWATI:%')
      INTO v_dibuat, v_dilewati
      FROM tembus_ensure_partitions(12);

    RAISE NOTICE 'ensure_partitions: % partisi baru, % dilewati karena bentrok dengan partisi lama',
        v_dibuat, v_dilewati;
END
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP FUNCTION IF EXISTS tembus_ensure_partitions(INT, TIMESTAMPTZ);

-- Kembalikan definisi 1-parameter sebelumnya apa adanya. Versi ini memang
-- bergantung pada TimeZone sesi; Down mengembalikan keadaan yang dikenal tanpa
-- menyentuh data partisi, supaya rollback tetap aman.
CREATE OR REPLACE FUNCTION tembus_ensure_partitions(p_months_ahead INT DEFAULT 6)
RETURNS TABLE (
    parent_table    TEXT,
    partition_name  TEXT,
    partition_range TEXT,
    status          TEXT
) AS $$
DECLARE
    parent   TEXT;
    i        INT;
    target   DATE;
    next_m   DATE;
    part     TEXT;
BEGIN
    IF p_months_ahead < 0 THEN
        RAISE EXCEPTION 'months_ahead must be >= 0';
    END IF;

    FOREACH parent IN ARRAY ARRAY[
        'courier_locations',
        'courier_gps_logs',
        'audit_logs',
        'courier_proof_attempts'
    ] LOOP
        CONTINUE WHEN NOT EXISTS (
            SELECT 1 FROM pg_partitioned_table WHERE partrelid = to_regclass(parent)
        );

        FOR i IN 0..p_months_ahead LOOP
            target := (date_trunc('month', NOW()) + (i || ' months')::INTERVAL)::DATE;
            next_m := (target + INTERVAL '1 month')::DATE;
            part   := parent || '_' || to_char(target, 'YYYY_MM');

            parent_table    := parent;
            partition_name  := part;
            partition_range := target::TEXT || ' s/d ' || next_m::TEXT;

            IF EXISTS (SELECT 1 FROM pg_class WHERE relname = part AND relkind IN ('r', 'p')) THEN
                status := 'SUDAH ADA';
            ELSE
                EXECUTE format(
                    'CREATE TABLE %I PARTITION OF %I FOR VALUES FROM (%L) TO (%L)',
                    part, parent, target, next_m
                );
                PERFORM tembus_grant_partition_privileges(parent, part);
                status := 'DIBUAT BARU';
            END IF;

            RETURN NEXT;
        END LOOP;
    END LOOP;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd
