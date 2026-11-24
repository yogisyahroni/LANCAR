import { Request, Response } from 'express';
import { db } from '../db';

const CONSENT_TYPES = ['location_tracking', 'marketing', 'analytics'] as const;
type ConsentType = typeof CONSENT_TYPES[number];

const isConsentType = (v: unknown): v is ConsentType =>
  typeof v === 'string' && (CONSENT_TYPES as readonly string[]).includes(v);

export const setLocationConsent = async (req: Request, res: Response): Promise<void> => {
  try {
    const userId = (req as any).user?.id;
    if (!userId) { res.status(401).json({ error: 'Unauthorized' }); return; }
    const { consent_type, granted } = req.body || {};
    if (!isConsentType(consent_type)) {
      res.status(400).json({ error: 'Invalid consent_type' });
      return;
    }
    const grantedBool = granted === true;
    await db.query(
      `INSERT INTO user_consents (user_id, consent_type, granted, granted_at, revoked_at, updated_at)
       VALUES ($1, $2, $3, CASE WHEN $3 THEN NOW() ELSE NULL END, CASE WHEN $3 THEN NULL ELSE NOW() END, NOW())
       ON CONFLICT (user_id, consent_type) DO UPDATE SET
         granted = EXCLUDED.granted,
         granted_at = CASE WHEN EXCLUDED.granted THEN NOW() ELSE user_consents.granted_at END,
         revoked_at = CASE WHEN EXCLUDED.granted THEN NULL ELSE NOW() END,
         updated_at = NOW()`,
      [userId, consent_type, grantedBool]
    );
    res.json({ status: 'ok', consent_type, granted: grantedBool });
  } catch (error) {
    res.status(500).json({ error: 'Internal server error' });
  }
};

export const getLocationConsent = async (req: Request, res: Response): Promise<void> => {
  try {
    const userId = (req as any).user?.id;
    if (!userId) { res.status(401).json({ error: 'Unauthorized' }); return; }
    const r = await db.query(
      `SELECT consent_type, granted, granted_at, revoked_at FROM user_consents WHERE user_id = $1`,
      [userId]
    );
    res.json({ consents: r.rows });
  } catch (error) {
    res.status(500).json({ error: 'Internal server error' });
  }
};