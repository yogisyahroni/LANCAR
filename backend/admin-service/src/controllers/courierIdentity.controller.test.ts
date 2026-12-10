import { db } from '../db';
import { uploadCourierIdentityDocument } from './courierIdentity.controller';

jest.mock('../db', () => ({
  db: {
    query: jest.fn(),
    connect: jest.fn(),
  },
}));

jest.mock('../security/uploadSecurity', () => ({
  saveSecureUploadBuffer: jest.fn(() => ({
    fileUrl: '/uploads/courier-identity/2026-12-10/identity-ktp.jpg',
    storageKey: 'courier-identity/2026-12-10/identity-ktp.jpg',
  })),
}));

jest.mock('../security/logRedaction', () => ({
  securityLog: { info: jest.fn(), warn: jest.fn(), error: jest.fn() },
}));

/**
 * These tests pin the refusals, because the refusals are what stop a KTP photo
 * from being stored in the wrong place or attached to the wrong courier. The
 * insert path is exercised against a pooled client mock, not a real database.
 */
describe('uploadCourierIdentityDocument', () => {
  const makeRes = () => {
    const res: any = {};
    res.status = jest.fn((code: number) => {
      res.statusCode = code;
      return res;
    });
    res.json = jest.fn((payload: unknown) => {
      res.body = payload;
      return res;
    });
    return res;
  };

  let client: any;

  beforeEach(() => {
    client = {
      query: jest.fn().mockResolvedValue({ rows: [] }),
      release: jest.fn(),
    };
    (db.connect as jest.Mock).mockResolvedValue(client);
  });

  afterEach(() => jest.clearAllMocks());

  it('rejects a document type outside the identity scope before touching storage', async () => {
    const res = makeRes();
    const req: any = { user: { id: 'user-1' }, body: { doc_type: 'sim' }, file: { size: 1 } };

    await uploadCourierIdentityDocument(req, res);

    expect(res.statusCode).toBe(400);
    expect(res.body.code).toBe('ERR_IDENTITY_DOC_TYPE_INVALID');
    expect(db.connect).not.toHaveBeenCalled();
  });

  it('rejects a request with no file', async () => {
    const res = makeRes();
    const req: any = { user: { id: 'user-1' }, body: { doc_type: 'ktp' } };

    await uploadCourierIdentityDocument(req, res);

    expect(res.statusCode).toBe(400);
    expect(res.body.code).toBe('ERR_PHOTO_REQUIRED');
  });

  it('rejects an unauthenticated caller', async () => {
    const res = makeRes();
    const req: any = { body: { doc_type: 'ktp' }, file: { size: 1 } };

    await uploadCourierIdentityDocument(req, res);

    expect(res.statusCode).toBe(401);
    expect(res.body.code).toBe('ERR_UNAUTHORIZED');
    expect(db.connect).not.toHaveBeenCalled();
  });

  it('reports a missing courier profile instead of writing an orphan document', async () => {
    client.query.mockResolvedValueOnce({ rows: [] });
    const res = makeRes();
    const req: any = {
      user: { id: 'user-1' },
      body: { doc_type: 'ktp' },
      file: { size: 10, originalname: 'ktp.jpg', detectedMimeType: 'image/jpeg', checksumSha256: 'a'.repeat(64) },
    };

    await uploadCourierIdentityDocument(req, res);

    expect(res.statusCode).toBe(404);
    expect(res.body.code).toBe('ERR_COURIER_PROFILE_NOT_FOUND');
    expect(client.release).toHaveBeenCalled();
  });

  it('stores the second document and opens the identity review', async () => {
    client.query
      .mockResolvedValueOnce({ rows: [{ id: 'profile-1' }] }) // profile lookup
      .mockResolvedValueOnce({ rows: [] }) // BEGIN
      .mockResolvedValueOnce({ rows: [] }) // delete pending of same type
      .mockResolvedValueOnce({ rows: [{ id: 'doc-1', document_status: 'pending_review' }] }) // insert
      .mockResolvedValueOnce({ rows: [{ doc_type: 'ktp' }, { doc_type: 'selfie' }] }) // both present
      .mockResolvedValueOnce({ rows: [] }) // update profile
      .mockResolvedValueOnce({ rows: [] }); // COMMIT

    const res = makeRes();
    const req: any = {
      user: { id: 'user-1' },
      body: { doc_type: 'selfie' },
      file: {
        size: 2048,
        originalname: 'selfie.jpg',
        detectedMimeType: 'image/jpeg',
        checksumSha256: 'b'.repeat(64),
        safeExtension: '.jpg',
      },
    };

    await uploadCourierIdentityDocument(req, res);

    expect(res.statusCode).toBe(201);
    expect(res.body.data.doc_type).toBe('selfie');
    expect(res.body.data.document_status).toBe('pending_review');
    expect(res.body.data.identity_review_required).toBe(true);
    // The document is scoped to the ride vertical, not to everything.
    const insertCall = client.query.mock.calls.find((call: any[]) =>
      String(call[0]).includes('INSERT INTO courier_documents')
    );
    expect(String(insertCall[0])).toContain("ARRAY['ride_hailing']");
  });

  it('does not open the review until both documents are present', async () => {
    client.query
      .mockResolvedValueOnce({ rows: [{ id: 'profile-1' }] })
      .mockResolvedValueOnce({ rows: [] })
      .mockResolvedValueOnce({ rows: [] })
      .mockResolvedValueOnce({ rows: [{ id: 'doc-1', document_status: 'pending_review' }] })
      .mockResolvedValueOnce({ rows: [{ doc_type: 'ktp' }] }) // only one so far
      .mockResolvedValueOnce({ rows: [] });

    const res = makeRes();
    const req: any = {
      user: { id: 'user-1' },
      body: { doc_type: 'ktp' },
      file: {
        size: 2048,
        originalname: 'ktp.jpg',
        detectedMimeType: 'image/jpeg',
        checksumSha256: 'c'.repeat(64),
        safeExtension: '.jpg',
      },
    };

    await uploadCourierIdentityDocument(req, res);

    expect(res.statusCode).toBe(201);
    expect(res.body.data.identity_review_required).toBe(false);
    const updateCall = client.query.mock.calls.find((call: any[]) =>
      String(call[0]).includes('identity_review_required = TRUE')
    );
    expect(updateCall).toBeUndefined();
  });
});
