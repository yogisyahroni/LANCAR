-- +goose Up
-- ============================================================
-- Migration 20261125000001: Native range partitioning for the
-- append-heavy audit / proof tables (PERF-2026-002)
-- TEMBUS Hyperlocal Delivery Platform
-- ============================================================
-- Applied here:
--   audit_logs              -> RANGE (created_at), 0 inbound FK
--   courier_proof_attempts  -> RANGE (created_at), 1 inbound FK
--                              (courier_gps_risk_actions) becomes composite
--
-- Already partitioned before this migration (verified, not recreated):
--   courier_locations       -> RANGE (recorded_at)
--   courier_gps_logs        -> RANGE (recorded_at)
--
-- Deferred with measured proof, see docs/task-evidence/PERF-2026-002.md:
--   orders          -> 83 inbound FKs on orders(id); PostgreSQL 15 requires
--                      the partition key inside every PK/UNIQUE constraint, so
--                      orders_pkey would become (id, created_at) and all 83
--                      child tables would need order_created_at + FK rewrite.
--   order_events    -> UNIQUE (order_id, version) WHERE version > 0 would have
--                      to include created_at, losing per-order version
--                      uniqueness.
-- ============================================================

-- Fail fast instead of leaving a half-swapped schema.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM pg_partitioned_table
        WHERE partrelid IN ('audit_logs'::regclass, 'courier_proof_attempts'::regclass)
    ) THEN
        RAISE EXCEPTION 'PERF-2026-002 partitioning already applied';
    END IF;
END $$;
-- +goose StatementEnd


-- ─────────────────────────────────────────────────────────────
-- Part A: audit_logs
-- ─────────────────────────────────────────────────────────────
-- created_at becomes NOT NULL: a nullable range key would route NULL rows to
-- the default partition instead of a monthly one. Measured 0 NULL rows.
CREATE TABLE audit_logs_new (
    id          UUID        NOT NULL DEFAULT gen_random_uuid(),
    actor_id    UUID        NOT NULL,
    action      TEXT        NOT NULL,
    target_id   UUID,
    payload     TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    merchant_id UUID,
    CONSTRAINT audit_logs_new_pkey PRIMARY KEY (id, created_at),
    CONSTRAINT audit_logs_new_merchant_id_fkey
        FOREIGN KEY (merchant_id) REFERENCES merchants(id) ON DELETE CASCADE
) PARTITION BY RANGE (created_at);

-- Mirrors the live grant matrix. Partitions do NOT inherit these (PostgreSQL
-- 15.8 only applies pg_default_acl), so tembus_grant_partition_privileges()
-- below re-applies them to every partition.
-- +goose StatementBegin
DO $$
DECLARE
    role_name TEXT;
BEGIN
    FOREACH role_name IN ARRAY ARRAY['tembus_admin', 'tembus_auth', 'tembus_order', 'tembus_payment', 'tembus_readonly'] LOOP
        CONTINUE WHEN NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = role_name);

        IF role_name = 'tembus_admin' THEN
            EXECUTE 'GRANT SELECT, INSERT, UPDATE, DELETE, TRUNCATE, REFERENCES, TRIGGER ON audit_logs_new TO tembus_admin';
        ELSIF role_name IN ('tembus_auth', 'tembus_order', 'tembus_payment') THEN
            EXECUTE format('GRANT INSERT ON audit_logs_new TO %I', role_name);
            IF role_name = 'tembus_auth' THEN
                EXECUTE 'GRANT SELECT ON audit_logs_new TO tembus_auth';
            END IF;
        ELSE
            EXECUTE format('GRANT SELECT ON audit_logs_new TO %I', role_name);
        END IF;
    END LOOP;
END $$;
-- +goose StatementEnd

-- Monthly partitions from the oldest live row through 12 months of headroom.
-- +goose StatementBegin
DO $$
DECLARE
    m_first DATE;
    m_last  DATE;
    m_stop  DATE;
    m       DATE;
    part    TEXT;
BEGIN
    SELECT date_trunc('month', min(created_at))::DATE,
           date_trunc('month', max(created_at))::DATE
      INTO m_first, m_last
      FROM audit_logs;

    IF m_first IS NULL THEN
        m_first := date_trunc('month', NOW())::DATE;
        m_last  := m_first;
    END IF;

    m_stop := (GREATEST(m_last, date_trunc('month', NOW())::DATE) + INTERVAL '13 months')::DATE;

    m := m_first;
    WHILE m < m_stop LOOP
        part := 'audit_logs_' || to_char(m, 'YYYY_MM');
        EXECUTE format(
            'CREATE TABLE %I PARTITION OF audit_logs_new FOR VALUES FROM (%L) TO (%L)',
            part, m, (m + INTERVAL '1 month')::DATE
        );
        m := (m + INTERVAL '1 month')::DATE;
    END LOOP;
END $$;
-- +goose StatementEnd

CREATE TABLE audit_logs_default PARTITION OF audit_logs_new DEFAULT;

-- Backfill: one month at a time, bounded by the newest live row. The same loop
-- is what a large production table would run with a smaller batch window (see
-- the backfill strategy in docs/task-evidence/PERF-2026-002.md).
-- +goose StatementBegin
DO $$
DECLARE
    m_first DATE;
    m_last  DATE;
    m       DATE;
    moved   BIGINT;
    total   BIGINT := 0;
    src     BIGINT;
    dst     BIGINT;
BEGIN
    SELECT date_trunc('month', min(created_at))::DATE,
           date_trunc('month', max(created_at))::DATE
      INTO m_first, m_last
      FROM audit_logs;

    IF m_first IS NULL THEN
        RAISE NOTICE 'audit_logs backfill: source empty';
        RETURN;
    END IF;

    m := m_first;
    WHILE m <= m_last LOOP
        INSERT INTO audit_logs_new (id, actor_id, action, target_id, payload, created_at, merchant_id)
        SELECT id, actor_id, action, target_id, payload, created_at, merchant_id
        FROM audit_logs
        WHERE created_at >= m AND created_at < (m + INTERVAL '1 month')::DATE;

        GET DIAGNOSTICS moved = ROW_COUNT;
        total := total + moved;
        m := (m + INTERVAL '1 month')::DATE;
    END LOOP;

    SELECT count(*) INTO src FROM audit_logs;
    SELECT count(*) INTO dst FROM audit_logs_new;
    IF src <> dst THEN
        RAISE EXCEPTION 'audit_logs backfill mismatch: source=% target=%', src, dst;
    END IF;

    RAISE NOTICE 'audit_logs backfill: % rows copied via monthly batches', total;
END $$;
-- +goose StatementEnd

DROP TABLE audit_logs;

ALTER TABLE audit_logs_new RENAME TO audit_logs;
ALTER TABLE audit_logs RENAME CONSTRAINT audit_logs_new_pkey TO audit_logs_pkey;
ALTER TABLE audit_logs RENAME CONSTRAINT audit_logs_new_merchant_id_fkey TO audit_logs_merchant_id_fkey;

-- Indexes are created only after the old table is gone, because index names
-- are schema-wide: idx_audit_logs_action etc. were still owned by the old
-- table until the DROP above. Declared on the partitioned parent, PostgreSQL
-- creates the child index in every existing partition and in future ones.
CREATE INDEX idx_audit_logs_action              ON audit_logs (action);
CREATE INDEX idx_audit_logs_actor_id            ON audit_logs (actor_id);
CREATE INDEX idx_audit_logs_created_at          ON audit_logs (created_at);
CREATE INDEX idx_audit_logs_merchant_created_at ON audit_logs (merchant_id, created_at DESC);

-- Immutability guard must survive the swap. Declared on the partitioned parent
-- so existing partitions get a clone and future partitions inherit it.
CREATE TRIGGER trg_audit_logs_immutable
    BEFORE DELETE OR UPDATE ON audit_logs
    FOR EACH ROW EXECUTE FUNCTION reject_audit_log_mutation();

COMMENT ON TABLE audit_logs IS
    'Append-only admin/user audit trail. Native RANGE partitioned by created_at (PERF-2026-002). Retention is applied by dropping whole monthly partitions.';

-- Partition-safe retention. The previous ctid-only batch could match rows in a
-- different partition (ctid is unique per relation, not per partitioned table).
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION tembus_cleanup_audit_logs(
    max_age_days INTEGER DEFAULT 365,
    batch_size INTEGER DEFAULT 1000
)
RETURNS BIGINT
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = public, pg_temp
AS $$
DECLARE
    cutoff TIMESTAMPTZ;
    deleted_rows BIGINT := 0;
    batch_deleted BIGINT;
BEGIN
    IF max_age_days < 1 OR batch_size < 1 THEN
        RAISE EXCEPTION 'audit retention parameters must be positive';
    END IF;

    cutoff := NOW() - make_interval(days => max_age_days);
    LOOP
        WITH batch AS (
            SELECT tableoid, ctid
            FROM audit_logs
            WHERE created_at < cutoff
            ORDER BY created_at, id
            LIMIT batch_size
        )
        DELETE FROM audit_logs AS target
        USING batch
        WHERE target.tableoid = batch.tableoid
          AND target.ctid = batch.ctid;

        GET DIAGNOSTICS batch_deleted = ROW_COUNT;
        deleted_rows := deleted_rows + batch_deleted;
        EXIT WHEN batch_deleted < batch_size;
    END LOOP;

    RETURN deleted_rows;
END;
$$;
-- +goose StatementEnd


-- ─────────────────────────────────────────────────────────────
-- Part B: courier_proof_attempts
-- ─────────────────────────────────────────────────────────────
-- The single inbound FK (courier_gps_risk_actions.proof_attempt_id) must carry
-- the partition key, otherwise PostgreSQL 15 refuses to reference a
-- partitioned table.
ALTER TABLE courier_gps_risk_actions ADD COLUMN IF NOT EXISTS proof_created_at TIMESTAMPTZ;

UPDATE courier_gps_risk_actions g
SET proof_created_at = p.created_at
FROM courier_proof_attempts p
WHERE p.id = g.proof_attempt_id;

ALTER TABLE courier_gps_risk_actions ALTER COLUMN proof_created_at SET NOT NULL;
ALTER TABLE courier_gps_risk_actions
    DROP CONSTRAINT IF EXISTS courier_gps_risk_actions_proof_attempt_id_fkey;

CREATE TABLE courier_proof_attempts_new (
    id                     UUID        NOT NULL DEFAULT uuid_generate_v4(),
    order_id               UUID        NOT NULL,
    courier_id             UUID,
    proof_step             VARCHAR(20) NOT NULL,
    proof_status           VARCHAR(20) NOT NULL,
    rejection_reason       TEXT,
    distance_m             INTEGER,
    radius_m               INTEGER     NOT NULL DEFAULT 150,
    latitude               DOUBLE PRECISION,
    longitude              DOUBLE PRECISION,
    accuracy_m             DOUBLE PRECISION,
    spoof_risk             VARCHAR(40) NOT NULL DEFAULT 'normal',
    barcode_value          TEXT,
    photo_url              TEXT,
    created_at             TIMESTAMPTZ NOT NULL DEFAULT now(),
    service_code           VARCHAR(50),
    face_verification_id   UUID,
    override_reason        TEXT,
    manual_review_required BOOLEAN     NOT NULL DEFAULT false,
    policy_snapshot        JSONB       NOT NULL DEFAULT '{}'::jsonb,
    CONSTRAINT courier_proof_attempts_new_pkey PRIMARY KEY (id, created_at),
    CONSTRAINT courier_proof_attempts_new_proof_status_check
        CHECK (proof_status IN ('accepted', 'rejected')),
    CONSTRAINT courier_proof_attempts_new_proof_step_check
        CHECK (proof_step IN ('pickup', 'delivery')),
    CONSTRAINT courier_proof_attempts_new_courier_id_fkey
        FOREIGN KEY (courier_id) REFERENCES users(id) ON DELETE SET NULL,
    CONSTRAINT courier_proof_attempts_new_face_verification_id_fkey
        FOREIGN KEY (face_verification_id) REFERENCES courier_face_verifications(id) ON DELETE SET NULL,
    CONSTRAINT courier_proof_attempts_new_order_id_fkey
        FOREIGN KEY (order_id) REFERENCES orders(id) ON DELETE CASCADE
) PARTITION BY RANGE (created_at);

-- +goose StatementBegin
DO $$
DECLARE
    role_name TEXT;
BEGIN
    FOREACH role_name IN ARRAY ARRAY['tembus_admin', 'tembus_readonly'] LOOP
        CONTINUE WHEN NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = role_name);
        IF role_name = 'tembus_admin' THEN
            EXECUTE 'GRANT SELECT, INSERT, UPDATE, DELETE, TRUNCATE, REFERENCES, TRIGGER ON courier_proof_attempts_new TO tembus_admin';
        ELSE
            EXECUTE format('GRANT SELECT ON courier_proof_attempts_new TO %I', role_name);
        END IF;
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$
DECLARE
    m_first DATE;
    m_last  DATE;
    m_stop  DATE;
    m       DATE;
    part    TEXT;
BEGIN
    SELECT date_trunc('month', min(created_at))::DATE,
           date_trunc('month', max(created_at))::DATE
      INTO m_first, m_last
      FROM courier_proof_attempts;

    IF m_first IS NULL THEN
        m_first := date_trunc('month', NOW())::DATE;
        m_last  := m_first;
    END IF;

    m_stop := (GREATEST(m_last, date_trunc('month', NOW())::DATE) + INTERVAL '13 months')::DATE;

    m := m_first;
    WHILE m < m_stop LOOP
        part := 'courier_proof_attempts_' || to_char(m, 'YYYY_MM');
        EXECUTE format(
            'CREATE TABLE %I PARTITION OF courier_proof_attempts_new FOR VALUES FROM (%L) TO (%L)',
            part, m, (m + INTERVAL '1 month')::DATE
        );
        m := (m + INTERVAL '1 month')::DATE;
    END LOOP;
END $$;
-- +goose StatementEnd

CREATE TABLE courier_proof_attempts_default PARTITION OF courier_proof_attempts_new DEFAULT;

INSERT INTO courier_proof_attempts_new (
    id, order_id, courier_id, proof_step, proof_status, rejection_reason, distance_m,
    radius_m, latitude, longitude, accuracy_m, spoof_risk, barcode_value, photo_url,
    created_at, service_code, face_verification_id, override_reason,
    manual_review_required, policy_snapshot
)
SELECT
    id, order_id, courier_id, proof_step, proof_status, rejection_reason, distance_m,
    radius_m, latitude, longitude, accuracy_m, spoof_risk, barcode_value, photo_url,
    created_at, service_code, face_verification_id, override_reason,
    manual_review_required, policy_snapshot
FROM courier_proof_attempts;

-- +goose StatementBegin
DO $$
DECLARE
    src BIGINT;
    dst BIGINT;
BEGIN
    SELECT count(*) INTO src FROM courier_proof_attempts;
    SELECT count(*) INTO dst FROM courier_proof_attempts_new;
    IF src <> dst THEN
        RAISE EXCEPTION 'courier_proof_attempts backfill mismatch: source=% target=%', src, dst;
    END IF;
END $$;
-- +goose StatementEnd

DROP TABLE courier_proof_attempts;

ALTER TABLE courier_proof_attempts_new RENAME TO courier_proof_attempts;
ALTER TABLE courier_proof_attempts RENAME CONSTRAINT courier_proof_attempts_new_pkey TO courier_proof_attempts_pkey;
ALTER TABLE courier_proof_attempts RENAME CONSTRAINT courier_proof_attempts_new_proof_status_check TO courier_proof_attempts_proof_status_check;
ALTER TABLE courier_proof_attempts RENAME CONSTRAINT courier_proof_attempts_new_proof_step_check TO courier_proof_attempts_proof_step_check;
ALTER TABLE courier_proof_attempts RENAME CONSTRAINT courier_proof_attempts_new_courier_id_fkey TO courier_proof_attempts_courier_id_fkey;
ALTER TABLE courier_proof_attempts RENAME CONSTRAINT courier_proof_attempts_new_face_verification_id_fkey TO courier_proof_attempts_face_verification_id_fkey;
ALTER TABLE courier_proof_attempts RENAME CONSTRAINT courier_proof_attempts_new_order_id_fkey TO courier_proof_attempts_order_id_fkey;

-- Indexes after the swap: index names are schema-wide and were still owned by
-- the old table until the DROP above.
CREATE INDEX idx_courier_proof_attempts_face ON courier_proof_attempts (face_verification_id)
    WHERE face_verification_id IS NOT NULL;
CREATE INDEX idx_courier_proof_attempts_order_created ON courier_proof_attempts (order_id, created_at DESC);
CREATE INDEX idx_courier_proof_attempts_rejections ON courier_proof_attempts (proof_status, rejection_reason, created_at DESC)
    WHERE proof_status = 'rejected';

ALTER TABLE courier_gps_risk_actions
    ADD CONSTRAINT courier_gps_risk_actions_proof_attempt_id_fkey
    FOREIGN KEY (proof_attempt_id, proof_created_at)
    REFERENCES courier_proof_attempts(id, created_at) ON DELETE CASCADE;

COMMENT ON TABLE courier_proof_attempts IS
    'Courier pickup/delivery proof attempts. Native RANGE partitioned by created_at (PERF-2026-002). courier_gps_risk_actions references it through the composite key (proof_attempt_id, proof_created_at).';


-- ─────────────────────────────────────────────────────────────
-- Part C: partition maintenance
-- ─────────────────────────────────────────────────────────────
-- CREATE TABLE ... PARTITION OF does NOT copy the parent ACL (verified on
-- PostgreSQL 15.8: new partitions only get pg_default_acl, which grants
-- tembus_readonly SELECT and nothing else). Privileges are therefore applied
-- explicitly, both to the partitions created above and to every future
-- partition created by tembus_ensure_partitions().
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION tembus_grant_partition_privileges(
    p_parent    TEXT,
    p_partition TEXT
) RETURNS VOID AS $$
DECLARE
    role_name  TEXT;
    privileges TEXT;
BEGIN
    IF p_parent = 'audit_logs' THEN
        FOREACH role_name IN ARRAY ARRAY['tembus_admin', 'tembus_auth', 'tembus_order', 'tembus_payment', 'tembus_readonly'] LOOP
            CONTINUE WHEN NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = role_name);

            privileges := CASE role_name
                WHEN 'tembus_admin'                    THEN 'SELECT, INSERT, UPDATE, DELETE, TRUNCATE, REFERENCES, TRIGGER'
                WHEN 'tembus_auth'                     THEN 'SELECT, INSERT'
                WHEN 'tembus_order'                    THEN 'INSERT'
                WHEN 'tembus_payment'                  THEN 'INSERT'
                ELSE                                        'SELECT'
            END;

            EXECUTE format('GRANT %s ON %I TO %I', privileges, p_partition, role_name);
        END LOOP;

    ELSIF p_parent = 'courier_proof_attempts' THEN
        FOREACH role_name IN ARRAY ARRAY['tembus_admin', 'tembus_readonly'] LOOP
            CONTINUE WHEN NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = role_name);

            privileges := CASE role_name
                WHEN 'tembus_admin' THEN 'SELECT, INSERT, UPDATE, DELETE, TRUNCATE, REFERENCES, TRIGGER'
                ELSE                     'SELECT'
            END;

            EXECUTE format('GRANT %s ON %I TO %I', privileges, p_partition, role_name);
        END LOOP;
    END IF;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

COMMENT ON FUNCTION tembus_grant_partition_privileges(TEXT, TEXT) IS
'Apply the parent grant matrix to one partition of audit_logs or courier_proof_attempts. Idempotent; called for existing partitions by the PERF-2026-002 migration and for every new partition by tembus_ensure_partitions().';

-- +goose StatementBegin
DO $$
DECLARE
    rec RECORD;
BEGIN
    FOR rec IN
        SELECT p.relname AS parent, c.relname AS part
        FROM pg_inherits i
        JOIN pg_class p ON p.oid = i.inhparent
        JOIN pg_class c ON c.oid = i.inhrelid
        WHERE p.relname IN ('audit_logs', 'courier_proof_attempts')
    LOOP
        PERFORM tembus_grant_partition_privileges(rec.parent, rec.part);
    END LOOP;
END $$;
-- +goose StatementEnd

-- One entry point for every partitioned parent. The existing
-- tembus_create_monthly_partitions(INT) stays untouched for courier_locations.
-- +goose StatementBegin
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


-- ─────────────────────────────────────────────────────────────
-- Part D: retention by partition drop
-- ─────────────────────────────────────────────────────────────
-- Per-table windows are inline because one window cannot serve every table:
--   audit_logs              365 days
--   courier_proof_attempts   90 days
--   courier_gps_logs         90 days (forensic class; VALID rows still expire
--                                    at 30 days through tembus_cleanup_old_data)
-- courier_locations keeps its own tembus_drop_old_location_partitions().
-- A partition is dropped only when its whole range is older than the window;
-- the trailing partial month stays on the row-level helpers.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION tembus_drop_expired_partitions(
    p_dry_run BOOLEAN DEFAULT TRUE
) RETURNS TABLE (
    parent_table    TEXT,
    partition_name  TEXT,
    partition_month DATE,
    retention_days  INT,
    action          TEXT
) AS $$
DECLARE
    rec         RECORD;
    month_start DATE;
    cutoff      DATE;
BEGIN
    FOR rec IN
        SELECT i.inhparent::regclass::text AS parent_name,
               c.relname                  AS part_name,
               CASE i.inhparent::regclass::text
                   WHEN 'audit_logs'             THEN 365
                   WHEN 'courier_proof_attempts' THEN 90
                   WHEN 'courier_gps_logs'       THEN 90
               END AS keep_days
        FROM pg_inherits i
        JOIN pg_class c ON c.oid = i.inhrelid
        WHERE i.inhparent IN (
            'audit_logs'::regclass,
            'courier_proof_attempts'::regclass,
            'courier_gps_logs'::regclass
        )
          AND c.relname ~ '_[0-9]{4}_[0-9]{2}$'
        ORDER BY 1, 2
    LOOP
        month_start := to_date(right(rec.part_name, 7), 'YYYY_MM');
        cutoff      := (NOW() - make_interval(days => rec.keep_days))::DATE;

        CONTINUE WHEN (month_start + INTERVAL '1 month')::DATE > cutoff;

        parent_table    := rec.parent_name;
        partition_name  := rec.part_name;
        partition_month := month_start;
        retention_days  := rec.keep_days;

        IF p_dry_run THEN
            action := 'WOULD DROP';
        ELSE
            -- One blocked partition must not abort the whole maintenance run
            -- (e.g. an inbound FK still pointing into that month).
            BEGIN
                EXECUTE format('DROP TABLE %I', rec.part_name);
                action := 'DROPPED';
            EXCEPTION WHEN OTHERS THEN
                action := 'SKIPPED: ' || SQLERRM;
            END;
        END IF;

        RETURN NEXT;
    END LOOP;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

COMMENT ON FUNCTION tembus_drop_expired_partitions(BOOLEAN) IS
'Drop whole monthly partitions older than the per-table retention window
(audit_logs 365d, courier_proof_attempts 90d, courier_gps_logs 90d).
courier_locations is handled by tembus_drop_old_location_partitions().
Default p_dry_run = TRUE; the cron path in scripts/db-maintenance.sh passes
DRY_RUN through.';

-- Make sure every partitioned parent has 12 months of headroom right now.
--
-- Pemanggilan ini TIDAK boleh menggagalkan migrasi. Fungsi versi ini masih
-- menurunkan nama/bound partisi dari `date_trunc('month', NOW())` sesi, jadi
-- pada sesi Asia/Jakarta ia mencoba membuat partisi bulan berikutnya dengan
-- bound yang bergeser 7 jam dan bertabrakan dengan partisi ber-anchor +00 dari
-- migrasi 20261001000002 (SQLSTATE 42P17). Dulu galat itu membatalkan seluruh
-- migrasi, sehingga database baru tidak bisa dibangun dari sesi Jakarta.
--
-- Headroom tetap diisi oleh migrasi 20261222000001, yang mengganti fungsi ini
-- dengan versi ber-anchor Asia/Jakarta dan memanggilnya kembali di akhir.
-- +goose StatementBegin
DO $$
BEGIN
    PERFORM * FROM tembus_ensure_partitions(12);
EXCEPTION WHEN OTHERS THEN
    RAISE NOTICE 'ensure_partitions(12) dilewati pada migrasi ini: % (diisi ulang oleh 20261222000001)', SQLERRM;
END
$$;
-- +goose StatementEnd


-- +goose Down
-- Irreversible in place: the partitioned parents replaced the original tables
-- and the old physical layout cannot be rebuilt from the current one. Restore
-- from a backup instead of running this.
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'PERF-2026-002 is not reversible; restore from backup'; END $$;
-- +goose StatementEnd
