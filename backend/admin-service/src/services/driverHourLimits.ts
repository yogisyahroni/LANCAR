// RH-014: driver hour limits (paket 05, docs/paket-task-ride-hailing/05-IDENTITAS-KESELAMATAN-PANGGILAN.md).
// Single source of policy truth is the SQL function driver_hour_limit_state;
// this module owns configuration parsing, session bookkeeping, and the
// enforcement decision at the duty toggle. Thresholds come from env with
// conservative UNVERIFIED defaults (decision 2.16 — no verified regulation
// numbers yet; see evidence).

import { db } from '../db';
import { securityLog } from '../security/logRedaction';

type QueryResult<T> = { rows: T[]; rowCount?: number | null };

export type HourLimitState = 'ok' | 'warning' | 'forced_offline' | 'break_required' | 'active_trip_protected';

export type DriverHourLimits = {
  maxContinuousMinutes: number;
  mandatoryBreakMinutes: number;
  warnRatio: number;
  unverifiedDefaults: true;
};

const readPositiveInt = (raw: string | undefined, fallback: number): number => {
  const parsed = Number.parseInt(String(raw || ''), 10);
  return Number.isFinite(parsed) && parsed > 0 ? parsed : fallback;
};

const readRatio = (raw: string | undefined, fallback: number): number => {
  const parsed = Number.parseFloat(String(raw || ''));
  return Number.isFinite(parsed) && parsed > 0 && parsed <= 1 ? parsed : fallback;
};

// resolveDriverHourLimits reads env config. Conservative UNVERIFIED defaults:
// 4h continuous driving, 30min mandatory break, warn at 80%.
export const resolveDriverHourLimits = (env: NodeJS.ProcessEnv = process.env): DriverHourLimits => ({
  maxContinuousMinutes: readPositiveInt(env.DRIVER_MAX_CONTINUOUS_MINUTES, 240),
  mandatoryBreakMinutes: readPositiveInt(env.DRIVER_MANDATORY_BREAK_MINUTES, 30),
  warnRatio: readRatio(env.DRIVER_HOUR_WARN_RATIO, 0.8),
  unverifiedDefaults: true,
});

export type Queryable = { query: <T = any>(text: string, values?: readonly unknown[]) => Promise<QueryResult<T>> };

// evaluateDriverHourLimit calls the SQL policy function. All thresholds are
// passed as arguments so the same function serves every caller.
export const evaluateDriverHourLimit = async (
  courierId: string,
  limits: DriverHourLimits,
  querier: Queryable = db as unknown as Queryable,
): Promise<HourLimitState> => {
  const result = await querier.query<{ state: HourLimitState }>(
    `SELECT driver_hour_limit_state($1::uuid, $2::int, $3::int, $4::numeric) AS state`,
    [courierId, limits.maxContinuousMinutes, limits.mandatoryBreakMinutes, limits.warnRatio],
  );
  const state = result.rows[0]?.state;
  if (!state) {
    // Fail closed: an unknown state must never grant more freedom.
    return 'forced_offline';
  }
  return state;
};

// Enforcement decision for the duty toggle. Kept pure for unit tests.
// - break_required / forced_offline block the online transition;
// - warning allows online but must surface a driver-facing warning;
// - active_trip_protected never blocks (RH-014.4: no unilateral cancellation
//   of an in-flight order by this rule).
export type HourLimitDecision =
  | { allow: true; warn: boolean; state: HourLimitState }
  | { allow: false; warn: false; state: 'forced_offline' | 'break_required'; code: string; message: string };

export const decideDutyToggle = (state: HourLimitState): HourLimitDecision => {
  switch (state) {
    case 'ok':
    case 'active_trip_protected':
      return { allow: true, warn: false, state };
    case 'warning':
      return { allow: true, warn: true, state };
    case 'break_required':
      return {
        allow: false,
        warn: false,
        state,
        code: 'ERR_MANDATORY_BREAK_NOT_MET',
        message: 'Jeda wajib belum terpenuhi setelah sesi mengemudi sebelumnya. Silakan istirahat dulu.',
      };
    case 'forced_offline':
    default:
      return {
        allow: false,
        warn: false,
        state: 'forced_offline',
        code: 'ERR_HOURS_LIMIT_REACHED',
        message: 'Batas jam mengemudi berurutan tercapai. Anda dipaksa offline demi keselamatan.',
      };
  }
};

// openDriverOnlineSession closes any stale open session (defensive — the
// partial unique index normally prevents this) and opens a fresh one.
export const openDriverOnlineSession = async (courierId: string, querier: Queryable = db as unknown as Queryable): Promise<void> => {
  await querier.query(
    `UPDATE driver_online_sessions
     SET ended_at = now(), end_reason = 'session_superseded',
         minutes_online = FLOOR(EXTRACT(EPOCH FROM (now() - started_at)) / 60)::int
     WHERE courier_id = $1 AND ended_at IS NULL`,
    [courierId],
  );
  await querier.query(
    `INSERT INTO driver_online_sessions (courier_id) VALUES ($1)`,
    [courierId],
  );
};

// closeDriverOnlineSession closes the open session and records the reason.
// Returns the closed session minutes (or null when nothing was open).
export const closeDriverOnlineSession = async (
  courierId: string,
  endReason: 'manual_offline' | 'forced_offline' | 'break_required' | 'admin_override',
  querier: Queryable = db as unknown as Queryable,
): Promise<number | null> => {
  const result = await querier.query<{ minutes_online: number }>(
    `UPDATE driver_online_sessions
     SET ended_at = now(), end_reason = $2,
         minutes_online = FLOOR(EXTRACT(EPOCH FROM (now() - started_at)) / 60)::int
     WHERE courier_id = $1 AND ended_at IS NULL
     RETURNING minutes_online`,
    [courierId, endReason],
  );
  return result.rows[0]?.minutes_online ?? null;
};

// Admin override: forces a driver offline despite hour limits, with an audit
// trail (who, when, why) — RH-014.3. Only callable from an admin-authenticated
// path; this module refuses empty reasons so overrides are never silent.
export const adminOverrideOffline = async (
  courierId: string,
  adminId: string,
  reason: string,
  querier: Queryable = db as unknown as Queryable,
): Promise<{ closed: boolean; minutes_online: number | null }> => {
  const trimmed = String(reason || '').trim();
  if (!trimmed) {
    throw new Error('admin override requires a non-empty reason');
  }
  const minutes = await closeDriverOnlineSession(courierId, 'admin_override', querier);
  const closed = minutes !== null;
  await querier.query(
    `INSERT INTO audit_logs (actor_id, actor_role, action, entity_type, entity_id, payload)
     VALUES ($1, 'admin', 'driver_hour_limit_override', 'courier_profile', $2, $3::jsonb)`,
    [adminId, courierId, JSON.stringify({ reason: trimmed, closed, minutes_online: minutes })],
  );
  securityLog.info('driver_hour_limit_override', { courier_id: courierId, admin_id: adminId, closed });
  return { closed, minutes_online: minutes };
};
