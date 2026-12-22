-- Regression: partisi bulanan TEMBUS ber-anchor Asia/Jakarta, tidak mengikuti
-- TimeZone sesi.
--
-- Latar belakang (terbukti; docs/bug-sweep/BUG-PARTITION-TZ-JAKARTA-001.md):
-- fungsi versi lama menulis DDL `FOR VALUES FROM (<tanggal>) TO (<tanggal>)`
-- dengan literal TANPA zona, sehingga bound yang terbentuk mengikuti TimeZone
-- sesi: pada sesi UTC '2027-04-01' = 2027-04-01 00:00+00, sedangkan pada sesi
-- Asia/Jakarta = 2027-03-31 17:00+00. Akibatnya partisi Jakarta untuk bulan
-- berikutnya OVERLAP dengan partisi UTC bulan sebelumnya (SQLSTATE 42P17), dan
-- data Jakarta pukul 00:00-06:59 tanggal 1 jatuh ke partisi bulan sebelumnya.
--
-- Kontrak yang dijaga:
--   1. Fungsi menerima instant uji (p_now) supaya batas bulan bisa diuji tanpa
--      menunggu tanggal tertentu.
--   2. Untuk instant yang SAMA, bound partisi yang dihasilkan harus IDENTIK
--      pada sesi UTC maupun Asia/Jakarta.
--   3. Bound itu harus 00:00 waktu dinding Jakarta pada tanggal 1 bulan terkait
--      (bukan 00:00 waktu sesi).
--
-- Skrip memakai bulan JAUH ke depan yang belum punya partisi lama, sehingga
-- tidak ada partisi berisi data yang perlu disentuh, dan seluruh perubahan
-- dibatalkan dengan ROLLBACK.
--
-- Mode pakai: psql -v ON_ERROR_STOP=1 -f scripts/ci/check-partition-timezone.sql
-- Exit non-zero = kontrak dilanggar.

\set ON_ERROR_STOP on

-- (1) Fungsi harus punya jalur uji ber-parameter instant. Versi 1-parameter
--     memakai NOW() dan tidak bisa diuji pada batas bulan -> merah.
DO $sig$
BEGIN
    IF to_regprocedure('tembus_ensure_partitions(integer,timestamp with time zone)') IS NULL THEN
        RAISE EXCEPTION
            'MERAH: tembus_ensure_partitions masih versi 1-parameter (memakai NOW()); '
            'anchor Asia/Jakarta dan parameter instant uji belum ada.';
    END IF;
END
$sig$;

BEGIN;

-- (2) Sesi UTC dan sesi Asia/Jakarta harus menghasilkan bound yang sama.
DO $check$
DECLARE
    -- Bulan uji harus JAUH di luar partisi yang sudah ada: migrasi
    -- 20261125000001 memanggil tembus_ensure_partitions(12), jadi partisi
    -- sampai 2027_12 sudah ada dan tidak menguji jalur pembuatan.
    sep_instant TIMESTAMPTZ := TIMESTAMPTZ '2031-09-15 12:00:00+00';
    v_utc       TEXT;
    v_jkt       TEXT;
BEGIN
    -- Sesi UTC.
    PERFORM set_config('TimeZone', 'UTC', true);
    PERFORM * FROM tembus_ensure_partitions(0, sep_instant);
    PERFORM set_config('TimeZone', 'UTC', true);  -- normalisasi rendering bound
    SELECT pg_get_expr(c.relpartbound, c.oid) INTO v_utc
      FROM pg_class c WHERE c.relname = 'courier_gps_logs_2031_09';

    IF v_utc IS NULL THEN
        RAISE EXCEPTION 'MERAH: sesi UTC tidak membuat partisi courier_gps_logs_2031_09';
    END IF;

    -- Buang lagi supaya fase kedua membuatnya dari nol (transaksi dibatalkan di akhir).
    DROP TABLE courier_gps_logs_2031_09;

    -- Sesi Asia/Jakarta.
    PERFORM set_config('TimeZone', 'Asia/Jakarta', true);
    PERFORM * FROM tembus_ensure_partitions(0, sep_instant);
    PERFORM set_config('TimeZone', 'UTC', true);
    SELECT pg_get_expr(c.relpartbound, c.oid) INTO v_jkt
      FROM pg_class c WHERE c.relname = 'courier_gps_logs_2031_09';

    IF v_jkt IS NULL THEN
        RAISE EXCEPTION 'MERAH: sesi Asia/Jakarta tidak membuat partisi courier_gps_logs_2031_09';
    END IF;

    IF v_utc <> v_jkt THEN
        RAISE EXCEPTION
            'MERAH: bound partisi bergantung TimeZone sesi. UTC: % | Asia/Jakarta: %',
            v_utc, v_jkt;
    END IF;

    -- (3) Bound harus 00:00 waktu Jakarta, bukan 00:00 waktu sesi.
    IF position('2031-08-31 17:00:00+00' in v_utc) = 0 THEN
        RAISE EXCEPTION
            'MERAH: lower bound bukan 00:00 Asia/Jakarta (= 2031-08-31 17:00+00). Dapat: %',
            v_utc;
    END IF;

    RAISE NOTICE 'HIJAU: bound identik lintas sesi dan ber-anchor Asia/Jakarta (%)', v_utc;
END
$check$;

ROLLBACK;
