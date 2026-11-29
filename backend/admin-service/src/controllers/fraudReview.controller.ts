import { Request, Response } from 'express';
import { readDb } from '../db';
import { securityLog } from '../security/logRedaction';

// Only escalations reach the human queue; WARNING rows stay automated noise.
const REVIEW_ACTIONS = ['TEMP_SUSPEND_1H', 'TEMP_SUSPEND_24H', 'MANUAL_REVIEW'] as const;
const RISK_LEVELS = ['SUSPICIOUS', 'FAKE_GPS_DETECTED'] as const;

/**
 * Read-only fraud review queue. Rows come from courier_gps_violations, which
 * the tracking service writes from server-derived integrity telemetry; the
 * dashboard never decides risk or writes enforcement state.
 */
export const listGPSFraudReviews = async (req: Request, res: Response): Promise<void> => {
  const requestedAction = String(req.query.action || '').trim().toUpperCase();
  const action = REVIEW_ACTIONS.includes(requestedAction as (typeof REVIEW_ACTIONS)[number]) ? requestedAction : '';
  const requestedLevel = String(req.query.risk_level || '').trim().toUpperCase();
  const riskLevel = RISK_LEVELS.includes(requestedLevel as (typeof RISK_LEVELS)[number]) ? requestedLevel : '';
  const requestedDays = Number.parseInt(String(req.query.days || '30'), 10);
  const days = Number.isFinite(requestedDays) ? Math.min(Math.max(requestedDays, 1), 90) : 30;
  const requestedLimit = Number.parseInt(String(req.query.limit || '100'), 10);
  const limit = Number.isFinite(requestedLimit) ? Math.min(Math.max(requestedLimit, 1), 250) : 100;

  try {
    const result = await readDb.query(
      `SELECT v.id, v.courier_id, u.full_name AS courier_name, u.phone_number AS courier_phone,
              v.risk_score, v.risk_level, v.action_taken, v.anomaly_rules,
              v.is_mock, v.fake_gps_apps, v.developer_options, v.mock_setting_enabled,
              v.sensor_integrity, v.accelerometer_ok, v.gyroscope_ok, v.barometer_ok, v.step_counter_ok,
              v.is_rooted, v.latitude, v.longitude, v.device_id, v.created_at
       FROM courier_gps_violations v
       LEFT JOIN users u ON u.id = v.courier_id
       WHERE v.action_taken = ANY($1::text[])
         AND v.created_at >= NOW() - ($2 || ' days')::interval
         AND ($3 = '' OR v.action_taken = $3)
         AND ($4 = '' OR v.risk_level = $4)
       ORDER BY v.created_at DESC
       LIMIT $5`,
      [REVIEW_ACTIONS, days, action, riskLevel, limit],
    );
    res.json({ data: result.rows, total: result.rows.length, action: action || null, risk_level: riskLevel || null, days, limit });
  } catch (error: any) {
    securityLog.error('admin_gps_fraud_review_list_failed', { error: error.message });
    res.status(500).json({ error: 'Failed to load GPS fraud review queue' });
  }
};
