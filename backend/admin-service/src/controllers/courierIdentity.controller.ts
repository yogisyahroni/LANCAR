import { Request, Response } from 'express';
import crypto from 'crypto';
import { db } from '../db';
import { saveSecureUploadBuffer } from '../security/uploadSecurity';
import { securityLog } from '../security/logRedaction';

/**
 * RH-026: identity documents for a courier who already has an account.
 *
 * The existing upload endpoint (/api/v1/auth/courier/documents/upload) is the
 * registration path: it stores the file and returns a key, but it never ties the
 * document to a courier, and it accepts every document type including `sim` and
 * `bank_account`. Reusing it here would put a KTP photo in the same bucket as
 * unrestricted onboarding material with nothing linking it to a person.
 *
 * This controller does the two things the ride application actually needs:
 * attach the file to the authenticated courier, and open an identity review.
 */

/** Identity scope only. Anything else is refused, not silently accepted. */
const IDENTITY_DOCUMENT_TYPES = ['ktp', 'selfie'] as const;
type IdentityDocumentType = (typeof IDENTITY_DOCUMENT_TYPES)[number];

const isIdentityDocumentType = (value: string): value is IdentityDocumentType =>
  (IDENTITY_DOCUMENT_TYPES as readonly string[]).includes(value);

/** Five years, matching the retention the onboarding documents already use. */
const RETENTION_DAYS = 1825;

const fail = (res: Response, status: number, code: string, message: string): void => {
  res.status(status).json({ success: false, data: null, code, message });
};

export const uploadCourierIdentityDocument = async (req: Request, res: Response): Promise<void> => {
  const userId = req.user?.id;
  if (!userId) {
    fail(res, 401, 'ERR_UNAUTHORIZED', 'Unauthorized');
    return;
  }

  const docType = String(req.body?.doc_type || '').trim().toLowerCase();
  if (!isIdentityDocumentType(docType)) {
    fail(
      res,
      400,
      'ERR_IDENTITY_DOC_TYPE_INVALID',
      'Jenis dokumen identitas harus ktp atau selfie.'
    );
    return;
  }

  if (!req.file) {
    fail(res, 400, 'ERR_PHOTO_REQUIRED', 'Foto dokumen wajib dikirim.');
    return;
  }

  const client = await db.connect();
  try {
    const profileRes = await client.query<{ id: string }>(
      'SELECT id FROM courier_profiles WHERE user_id = $1',
      [userId]
    );
    const courierProfileId = profileRes.rows[0]?.id;
    if (!courierProfileId) {
      await client.release();
      fail(res, 404, 'ERR_COURIER_PROFILE_NOT_FOUND', 'Profil kurir tidak ditemukan.');
      return;
    }

    const today = new Date().toISOString().slice(0, 10);
    const filename = `identity-${docType}-${crypto.randomUUID()}${req.file.safeExtension || '.jpg'}`;
    const savedUpload = saveSecureUploadBuffer(
      req.file,
      `courier-identity/${today}`,
      filename
    );

    await client.query('BEGIN');

    // A retake replaces the pending row instead of stacking duplicates in the
    // review queue. Verified rows are never touched: withdrawing an approved
    // identity document is an ops decision, not something a retry should do.
    await client.query(
      `DELETE FROM courier_documents
        WHERE courier_id = $1
          AND doc_type = $2
          AND document_status = 'pending_review'`,
      [courierProfileId, docType]
    );

    const inserted = await client.query<{ id: string; document_status: string }>(
      `INSERT INTO courier_documents (
         courier_id, doc_type, file_url, document_status, verification_source,
         storage_key, storage_access_class, original_file_name, mime_type,
         checksum_sha256, retention_until, uploaded_by, service_scope
       )
       VALUES ($1, $2, $3, 'pending_review', 'self_declared',
               $4, 'restricted', $5, $6, $7, CURRENT_DATE + $8, $9, ARRAY['ride_hailing'])
       RETURNING id, document_status`,
      [
        courierProfileId,
        docType,
        savedUpload.fileUrl,
        savedUpload.storageKey,
        req.file.originalname,
        req.file.detectedMimeType,
        req.file.checksumSha256,
        RETENTION_DAYS,
        userId,
      ]
    );

    // Once both documents are in, ops has a complete packet to review. Setting
    // the flag here keeps the review queue truthful without a second call.
    const pendingRes = await client.query<{ doc_type: string }>(
      `SELECT DISTINCT doc_type
         FROM courier_documents
        WHERE courier_id = $1
          AND doc_type = ANY($2::text[])
          AND deleted_at IS NULL
          AND revoked_at IS NULL
          AND document_status IN ('pending_review', 'verified')`,
      [courierProfileId, IDENTITY_DOCUMENT_TYPES]
    );
    const submitted = pendingRes.rows.map((row) => row.doc_type);
    const bothSubmitted = IDENTITY_DOCUMENT_TYPES.every((type) => submitted.includes(type));

    if (bothSubmitted) {
      await client.query(
        `UPDATE courier_profiles
            SET identity_review_required = TRUE,
                updated_at = NOW()
          WHERE id = $1
            AND identity_verified_at IS NULL`,
        [courierProfileId]
      );
    }

    await client.query('COMMIT');

    securityLog.info('courier_identity_document_uploaded', {
      courier_profile_id: courierProfileId,
      doc_type: docType,
      document_id: inserted.rows[0]?.id,
      // The file itself and its key stay out of the log on purpose.
    });

    res.status(201).json({
      success: true,
      data: {
        document_id: inserted.rows[0]?.id ?? null,
        doc_type: docType,
        document_status: inserted.rows[0]?.document_status ?? 'pending_review',
        file_url: savedUpload.fileUrl,
        storage_key: savedUpload.storageKey,
        storage_access_class: 'restricted',
        checksum_sha256: req.file.checksumSha256,
        mime_type: req.file.detectedMimeType,
        file_size_bytes: req.file.size,
        identity_review_required: bothSubmitted,
      },
      message: 'Dokumen identitas diterima dan menunggu tinjauan.',
    });
  } catch (error: any) {
    await client.query('ROLLBACK').catch(() => undefined);
    securityLog.error('courier_identity_document_upload_failed', {
      user_id: userId,
      doc_type: docType,
      error: error?.message,
    });
    fail(res, 500, 'ERR_IDENTITY_UPLOAD_FAILED', 'Dokumen identitas gagal disimpan.');
  } finally {
    client.release();
  }
};
