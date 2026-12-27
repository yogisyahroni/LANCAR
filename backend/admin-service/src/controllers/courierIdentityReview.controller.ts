import { Request, Response } from 'express';
import { PoolClient } from 'pg';
import { db, readDb } from '../db';
import { getActorId } from '../utils/authUtils';
import { securityLog } from '../security/logRedaction';

/**
 * RH-026 follow-up: the queue nobody could drain.
 *
 * When a courier uploads both KTP and selfie, the upload path sets
 * `courier_profiles.identity_review_required = TRUE` — and when the KTP attempt
 * budget is exhausted, auth-service sets the same flag. Nothing in admin-service
 * cleared it: the only writer of the opposite direction was auth-service's
 * automatic verification, which by definition is what did not happen. The
 * courier therefore waited forever, and ops had no screen to look at.
 *
 * This controller drains that queue with the columns that already exist. No new
 * table, no parallel review model: the decision lands on `courier_documents`
 * (the same fields a manual review always used) and in `audit_logs`.
 */

const IDENTITY_DOCUMENT_TYPES = ['ktp', 'selfie'] as const;
const REVIEW_DECISIONS = ['approve', 'reject'] as const;
type ReviewDecision = (typeof REVIEW_DECISIONS)[number];

const UUID_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;

/** Bound on an operator note. Long enough to be useful, short enough to store. */
const MAX_REJECTION_NOTE = 1000;

const fail = (res: Response, status: number, code: string, message: string): void => {
  res.status(status).json({ success: false, data: null, code, message });
};

const boundLimit = (raw: unknown): number => {
  const parsed = Number.parseInt(String(raw ?? '50'), 10);
  return Number.isFinite(parsed) ? Math.min(Math.max(parsed, 1), 250) : 50;
};

/**
 * The queue is defined by the flag, not by a document status guess: the flag is
 * what the upload and the attempt budget actually set.
 */
const queueQuery = `
  SELECT cp.id AS courier_id,
         cp.user_id,
         cp.verification_status,
         cp.identity_verification_attempts,
         cp.updated_at,
         COUNT(cd.id) FILTER (WHERE cd.document_status = 'pending_review') AS pending_documents
    FROM courier_profiles cp
    LEFT JOIN courier_documents cd
      ON cd.courier_id = cp.id
     AND cd.doc_type = ANY($1::text[])
     AND cd.deleted_at IS NULL
     AND cd.revoked_at IS NULL
   WHERE cp.identity_review_required = TRUE
   GROUP BY cp.id, cp.user_id, cp.verification_status,
            cp.identity_verification_attempts, cp.updated_at
   ORDER BY cp.updated_at ASC
   LIMIT $2`;

export const listCourierIdentityReviews = async (req: Request, res: Response): Promise<void> => {
  const limit = boundLimit(req.query.limit);
  try {
    const result = await readDb.query(queueQuery, [IDENTITY_DOCUMENT_TYPES, limit]);
    res.json({ data: result.rows, total: result.rows.length, limit });
  } catch (error: any) {
    securityLog.error('admin_courier_identity_list_failed', { error: error?.message });
    fail(res, 500, 'ERR_IDENTITY_QUEUE_UNAVAILABLE', 'Antrean tinjauan identitas gagal dimuat.');
  }
};

/**
 * The document projection deliberately omits `storage_key` and `file_url`. An
 * operator deciding KTP legibility does not need a download key in an API
 * response, and a key in a response is a key in a log sooner or later.
 */
const documentQuery = `
  SELECT id, courier_id, doc_type, document_status, verification_source,
         rejection_note, verified_at, verified_by, retention_until,
         original_file_name, mime_type, created_at, updated_at
    FROM courier_documents
   WHERE courier_id = $1
     AND doc_type = ANY($2::text[])
     AND deleted_at IS NULL
     AND revoked_at IS NULL
   ORDER BY created_at DESC`;

export const getCourierIdentityReview = async (req: Request, res: Response): Promise<void> => {
  const id = String(req.params.id || '').trim();
  if (!UUID_PATTERN.test(id)) {
    fail(res, 400, 'ERR_IDENTITY_REVIEW_ID_INVALID', 'Id kurir tidak valid.');
    return;
  }

  try {
    const profile = await readDb.query(
      `SELECT id, user_id, verification_status, identity_verification_attempts,
              identity_review_required, identity_verified_at, updated_at
         FROM courier_profiles
        WHERE id = $1`,
      [id],
    );
    if (profile.rows.length === 0) {
      fail(res, 404, 'ERR_COURIER_PROFILE_NOT_FOUND', 'Profil kurir tidak ditemukan.');
      return;
    }

    const documents = await readDb.query(documentQuery, [id, IDENTITY_DOCUMENT_TYPES]);
    res.json({ data: { profile: profile.rows[0], documents: documents.rows } });
  } catch (error: any) {
    securityLog.error('admin_courier_identity_detail_failed', { error: error?.message, courierId: id });
    fail(res, 500, 'ERR_IDENTITY_REVIEW_UNAVAILABLE', 'Detail tinjauan identitas gagal dimuat.');
  }
};

export const resolveCourierIdentityReview = async (req: Request, res: Response): Promise<void> => {
  const id = String(req.params.id || '').trim();
  const decision = String(req.body?.decision || '').trim().toLowerCase() as ReviewDecision;
  const reason = typeof req.body?.reason === 'string' ? req.body.reason.trim() : '';

  if (!UUID_PATTERN.test(id)) {
    fail(res, 400, 'ERR_IDENTITY_REVIEW_ID_INVALID', 'Id kurir tidak valid.');
    return;
  }
  if (!REVIEW_DECISIONS.includes(decision)) {
    fail(res, 400, 'ERR_IDENTITY_DECISION_INVALID', `Keputusan harus salah satu dari ${REVIEW_DECISIONS.join(', ')}.`);
    return;
  }
  if (!reason) {
    // A decision without a reason cannot be defended to the courier later, and
    // Perpres 27/2026 requires an explainable basis for waitlist/review calls.
    fail(res, 400, 'ERR_IDENTITY_REASON_REQUIRED', 'Alasan keputusan wajib diisi.');
    return;
  }

  let client: PoolClient | undefined;
  try {
    client = await db.connect();
    await client.query('BEGIN');

    const current = await client.query(
      `SELECT id, identity_review_required
         FROM courier_profiles
        WHERE id = $1
        FOR UPDATE`,
      [id],
    );
    if (current.rows.length === 0) {
      await client.query('ROLLBACK');
      fail(res, 404, 'ERR_COURIER_PROFILE_NOT_FOUND', 'Profil kurir tidak ditemukan.');
      return;
    }
    if (!current.rows[0].identity_review_required) {
      // Someone else already decided. Resolving again would overwrite a
      // decision that has already been communicated.
      await client.query('ROLLBACK');
      fail(res, 409, 'ERR_IDENTITY_REVIEW_ALREADY_RESOLVED', 'Tinjauan identitas ini sudah diputuskan.');
      return;
    }

    const actorId = getActorId(req);

    if (decision === 'approve') {
      await client.query(
        `UPDATE courier_documents
            SET document_status = 'verified',
                is_verified = TRUE,
                verified_at = NOW(),
                verified_by = $2::uuid,
                verification_source = 'manual_review',
                rejection_note = NULL,
                updated_at = NOW()
          WHERE courier_id = $1
            AND doc_type = ANY($3::text[])
            AND document_status = 'pending_review'
            AND deleted_at IS NULL
            AND revoked_at IS NULL`,
        [id, actorId, IDENTITY_DOCUMENT_TYPES],
      );
    } else {
      await client.query(
        `UPDATE courier_documents
            SET document_status = 'rejected',
                is_verified = FALSE,
                verified_by = $2::uuid,
                verification_source = 'manual_review',
                rejection_note = $3,
                updated_at = NOW()
          WHERE courier_id = $1
            AND doc_type = ANY($4::text[])
            AND document_status = 'pending_review'
            AND deleted_at IS NULL
            AND revoked_at IS NULL`,
        [id, actorId, reason.slice(0, MAX_REJECTION_NOTE), IDENTITY_DOCUMENT_TYPES],
      );
    }

    // The flag is cleared on BOTH decisions. That is the point: on rejection the
    // courier becomes able to retake the documents, and a retake re-opens the
    // queue through the upload path. Leaving the flag set would mean the only
    // exit from the queue is an approval, which is not a decision.
    //
    // On approval the attempt budget is reset as well; otherwise the very next
    // verification attempt re-flags the courier for review.
    await client.query(
      `UPDATE courier_profiles
          SET identity_review_required = FALSE,
              identity_verification_attempts = CASE WHEN $2 = 'approve' THEN 0 ELSE identity_verification_attempts END,
              identity_verified_at = CASE WHEN $2 = 'approve' THEN NOW() ELSE identity_verified_at END,
              updated_at = NOW()
        WHERE id = $1`,
      [id, decision],
    );

    await client.query(
      `INSERT INTO audit_logs (actor_id, action, target_id, payload)
       VALUES ($1, $2, $3, $4::jsonb)`,
      [
        actorId,
        `courier_identity.${decision === 'approve' ? 'approved' : 'rejected'}`,
        id,
        JSON.stringify({ decision, reason: reason.slice(0, MAX_REJECTION_NOTE) }),
      ],
    );

    await client.query('COMMIT');
    res.json({ data: { courier_id: id, decision, reviewer_id: actorId } });
  } catch (error: any) {
    await client?.query('ROLLBACK').catch(() => undefined);
    securityLog.error('admin_courier_identity_resolve_failed', {
      error: error?.message,
      courierId: id,
    });
    fail(res, 500, 'ERR_IDENTITY_REVIEW_RESOLVE_FAILED', 'Keputusan tinjauan identitas gagal disimpan.');
  } finally {
    client?.release();
  }
};
