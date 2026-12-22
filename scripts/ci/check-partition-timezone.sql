-- Regresi kebijakan partisi: BUG-TIMEZONE-PARTITION-MULTIZONE-001
--
-- Kebijakan yang diuji:
--   Partition = UTC. Business logic = IANA timezone entitas. Display = lokal.
--
-- Yang dibuktikan skrip ini:
--   1. tembus_ensure_partitions punya parameter waktu (testability),
--   2. nama DAN bound partisi identik lintas session TimeZone,
--   3. bound selalu tengah malam UTC, bukan tengah malam zona lokal mana pun,
--   4. instant yang sama menghasilkan bulan UTC yang sama untuk WIB/WITA/WIT,
--      walaupun tanggal bisnis lokal ketiganya 1 April.
--
-- Seluruh langkah berjalan dalam satu transaksi yang di-ROLLBACK, jadi tidak ada
-- partisi uji yang tertinggal di database.
--
-- Dipakai oleh: .github/workflows/coverage-gate.yml (setelah migrasi).
-- Jalankan manual:
--   psql "$DSN" -v ON_ERROR_STOP=1 -f scripts/ci/check-partition-timezone.sql
--
-- Keluar non-zero bila kebijakan dilanggar.

\set ON_ERROR_STOP on

BEGIN;

DO $$
DECLARE
    -- Instant uji jauh di luar jangkauan partisi hidup (headroom 12 bulan),
    -- supaya tidak bentrok dengan partisi yang sudah ada.
    v_probe   CONSTANT TIMESTAMPTZ := TIMESTAMPTZ '2031-03-31 17:30:00+00';  -- 2031-04-01 00:30 WIB
    v_wita    CONSTANT TIMESTAMPTZ := TIMESTAMPTZ '2031-03-31 16:30:00+00';  -- 2031-04-01 00:30 WITA
    v_wit     CONSTANT TIMESTAMPTZ := TIMESTAMPTZ '2031-03-31 15:30:00+00';  -- 2031-04-01 00:30 WIT
    v_dari_utc TEXT;
    v_dari_jkt TEXT;
    v_dari_jyp TEXT;
    v_range    TEXT;
    v_suffix   TEXT;
    v_bound    TEXT;
    v_hitung   INT;
BEGIN
    -- 1. Fungsi harus punya parameter kedua untuk disuntik instant uji.
    --    Dihitung dari pronargs, bukan dari teks argumen: Postgres merender
    --    TIMESTAMPTZ sebagai "timestamp with time zone", sehingga pencocokan
    --    string memberi MERAH palsu pada fungsi yang sudah benar.
    SELECT count(*) INTO v_hitung
      FROM pg_proc p
     WHERE p.proname = 'tembus_ensure_partitions'
       AND p.pronargs = 2
       AND pg_get_function_identity_arguments(p.oid) LIKE '%p_now%';

    IF v_hitung = 0 THEN
        RAISE EXCEPTION 'MERAH: tembus_ensure_partitions masih 1-parameter tanpa p_now; tidak bisa diuji lintas session';
    END IF;

    -- 2. Nama partisi di tiga session timezone berbeda. Inilah inti bug lama:
    --    nama dan literal tanggal dulu mengikuti SET TIME ZONE. set_config(...,
    --    true) mengubah nilai untuk transaksi ini saja.
    PERFORM set_config('TimeZone', 'UTC', true);
    SELECT partition_name, partition_range INTO v_dari_utc, v_range
      FROM tembus_ensure_partitions(0, v_probe) WHERE parent_table = 'courier_gps_logs';

    PERFORM set_config('TimeZone', 'Asia/Jakarta', true);
    SELECT partition_name INTO v_dari_jkt
      FROM tembus_ensure_partitions(0, v_probe) WHERE parent_table = 'courier_gps_logs';

    PERFORM set_config('TimeZone', 'Asia/Jayapura', true);
    SELECT partition_name INTO v_dari_jyp
      FROM tembus_ensure_partitions(0, v_probe) WHERE parent_table = 'courier_gps_logs';

    PERFORM set_config('TimeZone', 'UTC', true);

    IF v_dari_utc IS DISTINCT FROM v_dari_jkt OR v_dari_utc IS DISTINCT FROM v_dari_jyp THEN
        RAISE EXCEPTION 'MERAH: nama partisi berbeda antar session (UTC=%, Jakarta=%, Jayapura=%)',
            v_dari_utc, v_dari_jkt, v_dari_jyp;
    END IF;

    -- 3. 2031-03-31 17:30Z adalah 1 April WIB/WITA/WIT tetapi MASIH 31 Maret
    --    menurut UTC. Kebijakan UTC berarti partisi bulan Maret.
    v_suffix := to_char(v_probe AT TIME ZONE 'UTC', 'YYYY_MM');
    IF v_dari_utc IS DISTINCT FROM 'courier_gps_logs_' || v_suffix THEN
        RAISE EXCEPTION 'MERAH: partisi % tidak mengikuti bulan UTC %', v_dari_utc, v_suffix;
    END IF;

    -- 4. Bound fisik harus 00:00 UTC tanggal 1, bukan 00:00 lokal.
    SELECT pg_get_expr(c.relpartbound, c.oid) INTO v_bound
      FROM pg_class c WHERE c.relname = v_dari_utc;

    IF v_bound IS NULL THEN
        RAISE EXCEPTION 'MERAH: partisi % tidak terbentuk, bound tidak bisa diperiksa', v_dari_utc;
    END IF;

    IF position('2031-03-01 00:00:00+00' IN v_bound) = 0 THEN
        RAISE EXCEPTION 'MERAH: bound bukan tengah malam UTC: %', v_bound;
    END IF;

    -- 5. Boundary WITA dan WIT harus mendarat di bulan UTC yang sama.
    IF to_char(v_wita AT TIME ZONE 'UTC', 'YYYY_MM') <> v_suffix
       OR to_char(v_wit AT TIME ZONE 'UTC', 'YYYY_MM') <> v_suffix THEN
        RAISE EXCEPTION 'MERAH: boundary WITA/WIT tidak memakai bulan UTC %', v_suffix;
    END IF;

    -- 6. Tanggal bisnis lokal memang BERBEDA dari bulan partisi; pemisahan itu
    --    yang ditegakkan kebijakan ini, jadi harus terbukti benar.
    IF to_char(v_probe AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD') <> '2031-04-01'
       OR to_char(v_wita AT TIME ZONE 'Asia/Makassar', 'YYYY-MM-DD') <> '2031-04-01'
       OR to_char(v_wit  AT TIME ZONE 'Asia/Jayapura', 'YYYY-MM-DD') <> '2031-04-01' THEN
        RAISE EXCEPTION 'MERAH: tanggal bisnis lokal WIB/WITA/WIT tidak sesuai harapan';
    END IF;

    RAISE NOTICE 'HIJAU: partisi % ber-anchor UTC (%) dan identik lintas session WIB/WITA/WIT',
        v_dari_utc, v_bound;
END
$$;

-- Tidak ada perubahan permanen: semua DDL partisi uji dibatalkan di sini.
ROLLBACK;
