import { sweepStaleCallSessions } from '../services/orderCommunication';

let started = false;
let running = false;
const workerId = `${process.env.HOSTNAME || 'admin-service'}:${process.pid}:call-session-expiry`;

const structuredLog = (
  level: 'info' | 'warn' | 'error',
  event: string,
  fields: Record<string, unknown>,
) => {
  console[level](JSON.stringify({ level, event, worker_id: workerId, ...fields }));
};

const boundedInt = (raw: string | undefined, fallback: number, max: number) => {
  const parsed = Number.parseInt(String(raw || ''), 10);
  return Number.isFinite(parsed) && parsed > 0 ? Math.min(parsed, max) : fallback;
};

export const startCallSessionExpiryWorker = () => {
  if (started) return;
  started = true;
  if (process.env.CALL_SESSION_EXPIRY_WORKER_ENABLED === 'false') {
    structuredLog('info', 'call_session_expiry_worker_disabled', {});
    return;
  }
  const intervalMs = boundedInt(process.env.CALL_SESSION_EXPIRY_INTERVAL_MS, 60000, 3600000);
  const tick = async () => {
    if (running) return;
    running = true;
    try {
      const result = await sweepStaleCallSessions();
      if (result.expired > 0 || result.orderClosed > 0) {
        structuredLog('info', 'call_session_expiry_tick', result);
      }
    } catch (error) {
      structuredLog('error', 'call_session_expiry_worker_error', {
        message: error instanceof Error ? error.message : String(error),
      });
    } finally {
      running = false;
    }
  };
  setTimeout(tick, Math.min(intervalMs, 5000)).unref();
  setInterval(tick, intervalMs).unref();
  structuredLog('info', 'call_session_expiry_worker_started', { interval_ms: intervalMs });
};
