import { db } from '../db';

type Queryable = { query: (text: string, values?: readonly unknown[]) => Promise<{ rows: any[]; rowCount?: number | null }> };

let started = false;
let running = false;
const workerId = `${process.env.HOSTNAME || 'admin-service'}:${process.pid}:data-retention`;

const structuredLog = (level: 'info' | 'warn' | 'error', event: string, fields: Record<string, unknown>) => {
  console[level](JSON.stringify({ level, event, worker_id: workerId, ...fields }));
};

const boundedInt = (raw: string | undefined, fallback: number, max: number) => {
  const parsed = Number.parseInt(String(raw || ''), 10);
  return Number.isFinite(parsed) && parsed > 0 ? Math.min(parsed, max) : fallback;
};

export type DataRetentionTickResult = { claimed: number; anonymized: number; failed: number };

export const runDataRetentionTick = async (queryable: Queryable = db): Promise<DataRetentionTickResult> => {
  const batchSize = boundedInt(process.env.DATA_RETENTION_BATCH_SIZE, 50, 200);
  const retentionDays = boundedInt(process.env.DATA_RETENTION_DAYS, 30, 365);
  // Claim soft-deleted users older than retention period
  const claimed = await queryable.query(
    `WITH ready AS (
       SELECT id FROM users
        WHERE deleted_at IS NOT NULL
          AND deleted_at <= NOW() - ($2 || ' days')::interval
          AND (anonymized_at IS NULL)
        ORDER BY deleted_at ASC, id ASC
        FOR UPDATE SKIP LOCKED
        LIMIT $1
     )
     UPDATE users u
        SET anonymized_at = NOW(), updated_at = NOW(),
            full_name = 'ANONYMIZED', email = CONCAT('anonymized-', u.id, '@deleted.local'),
            phone_number = CONCAT('anonymized-', u.id), phone_number_hash = NULL, photo_url = NULL
       FROM ready
      WHERE u.id = ready.id
     RETURNING u.id`,
    [batchSize, retentionDays],
  );
  const result = { claimed: claimed.rows.length, anonymized: claimed.rows.length, failed: 0 };
  if (result.claimed > 0) structuredLog('info', 'data_retention_tick', result);
  return result;
};

export const startDataRetentionWorker = () => {
  if (started) return;
  started = true;
  if (process.env.DATA_RETENTION_WORKER_ENABLED === 'false') {
    structuredLog('info', 'data_retention_worker_disabled', {});
    return;
  }
  const intervalMs = boundedInt(process.env.DATA_RETENTION_INTERVAL_MS, 86400000, 86400000);
  const tick = async () => {
    if (running) return;
    running = true;
    try { await runDataRetentionTick(); }
    catch (error) {
      structuredLog('error', 'data_retention_worker_error', { message: error instanceof Error ? error.message : String(error) });
    } finally { running = false; }
  };
  setTimeout(tick, Math.min(intervalMs, 5000)).unref();
  setInterval(tick, intervalMs).unref();
  structuredLog('info', 'data_retention_worker_started', { interval_ms: intervalMs });
};