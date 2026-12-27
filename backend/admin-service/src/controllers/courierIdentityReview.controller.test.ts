import {
  getCourierIdentityReview,
  listCourierIdentityReviews,
  resolveCourierIdentityReview,
} from './courierIdentityReview.controller';

jest.mock('../db', () => ({
  db: { connect: jest.fn(), query: jest.fn() },
  readDb: { query: jest.fn() },
}));

jest.mock('../security/logRedaction', () => ({
  securityLog: { error: jest.fn(), info: jest.fn() },
}));

const { db, readDb } = jest.requireMock('../db') as {
  db: { connect: jest.Mock; query: jest.Mock };
  readDb: { query: jest.Mock };
};

const COURIER_ID = '11111111-1111-4111-8111-111111111111';

const response = () => ({
  json: jest.fn(),
  status: jest.fn().mockReturnThis(),
});

/**
 * The identity review queue exists because a courier who exhausts the KTP
 * attempt budget is flagged `identity_review_required` and then has nowhere to
 * go: auth-service only clears that flag through an automatic verification that
 * succeeded, which is exactly what did not happen. Without an admin decision
 * the courier waits forever.
 *
 * These tests pin the three things that make the queue usable: it can be read,
 * it can be read in detail, and a decision is transactional, attributed to a
 * real actor, and refuses to resolve the same review twice.
 */
describe('courier identity review controller', () => {
  beforeEach(() => {
    db.connect.mockReset();
    db.query.mockReset();
    readDb.query.mockReset();
  });

  it('lists only couriers actually waiting for an identity decision', async () => {
    readDb.query.mockResolvedValueOnce({
      rows: [{ courier_id: COURIER_ID, pending_documents: '2' }],
    });
    const res = response();

    await listCourierIdentityReviews({ query: { limit: '9999' } } as any, res as any);

    const [sql, params] = readDb.query.mock.calls[0];
    // The queue is defined by the flag, not by a document status guess.
    expect(String(sql)).toContain('identity_review_required = TRUE');
    // Identity scope only: a bank account is not an identity decision.
    expect(params[0]).toEqual(['ktp', 'selfie']);
    expect(params[1]).toBe(250);
    expect(res.json).toHaveBeenCalledWith({
      data: [{ courier_id: COURIER_ID, pending_documents: '2' }],
      total: 1,
      limit: 250,
    });
  });

  it('rejects a malformed courier id before touching the database', async () => {
    const res = response();
    await getCourierIdentityReview({ params: { id: 'not-a-uuid' } } as any, res as any);
    expect(res.status).toHaveBeenCalledWith(400);
    expect(readDb.query).not.toHaveBeenCalled();
  });

  it('returns 404 for a courier that does not exist', async () => {
    readDb.query.mockResolvedValueOnce({ rows: [] });
    const res = response();
    await getCourierIdentityReview({ params: { id: COURIER_ID } } as any, res as any);
    expect(res.status).toHaveBeenCalledWith(404);
  });

  it('never echoes a storage key or file path in the document projection', async () => {
    readDb.query
      .mockResolvedValueOnce({ rows: [{ id: COURIER_ID, identity_review_required: true }] })
      .mockResolvedValueOnce({ rows: [{ id: 'doc-1', doc_type: 'ktp', document_status: 'pending_review' }] });
    const res = response();

    await getCourierIdentityReview({ params: { id: COURIER_ID } } as any, res as any);

    const documentsSql = String(readDb.query.mock.calls[1][0]);
    expect(documentsSql).not.toContain('storage_key');
    expect(documentsSql).not.toContain('file_url');
    expect(res.json).toHaveBeenCalled();
  });

  it('refuses a decision without a reason', async () => {
    const res = response();
    await resolveCourierIdentityReview(
      { params: { id: COURIER_ID }, body: { decision: 'approve' } } as any,
      res as any,
    );
    expect(res.status).toHaveBeenCalledWith(400);
    expect(db.connect).not.toHaveBeenCalled();
  });

  it('refuses an unknown decision', async () => {
    const res = response();
    await resolveCourierIdentityReview(
      { params: { id: COURIER_ID }, body: { decision: 'maybe', reason: 'because' } } as any,
      res as any,
    );
    expect(res.status).toHaveBeenCalledWith(400);
    expect(db.connect).not.toHaveBeenCalled();
  });

  it('returns 409 when the review was already resolved by someone else', async () => {
    const client = {
      query: jest
        .fn()
        .mockResolvedValueOnce({})
        .mockResolvedValueOnce({ rows: [{ id: COURIER_ID, identity_review_required: false }] })
        .mockResolvedValueOnce({}),
      release: jest.fn(),
    };
    db.connect.mockResolvedValueOnce(client);
    const res = response();

    await resolveCourierIdentityReview(
      {
        params: { id: COURIER_ID },
        body: { decision: 'approve', reason: 'documents legible' },
        user: { id: '99999999-9999-4999-8999-999999999999' },
      } as any,
      res as any,
    );

    expect(res.status).toHaveBeenCalledWith(409);
    expect(client.query.mock.calls.some(([sql]: [string]) => String(sql).includes('UPDATE courier_documents'))).toBe(false);
  });

  it('approves transactionally: documents verified, flag cleared, attempt budget reset, audit written', async () => {
    const client = {
      query: jest
        .fn()
        .mockResolvedValueOnce({})
        .mockResolvedValueOnce({ rows: [{ id: COURIER_ID, identity_review_required: true }] })
        .mockResolvedValueOnce({ rowCount: 2, rows: [{ id: 'doc-1' }] })
        .mockResolvedValueOnce({})
        .mockResolvedValueOnce({}),
      release: jest.fn(),
    };
    db.connect.mockResolvedValueOnce(client);
    const res = response();

    await resolveCourierIdentityReview(
      {
        params: { id: COURIER_ID },
        body: { decision: 'approve', reason: 'ktp and selfie legible' },
        user: { id: '99999999-9999-4999-8999-999999999999' },
      } as any,
      res as any,
    );

    const statements = client.query.mock.calls.map(([sql]: [string]) => String(sql));
    expect(statements[1]).toContain('FOR UPDATE');
    expect(statements[2]).toContain('UPDATE courier_documents');
    expect(statements[2]).toContain("document_status = 'verified'");
    expect(statements[3]).toContain('UPDATE courier_profiles');
    expect(statements[3]).toContain('identity_review_required = FALSE');
    // The attempt counter is what re-flags the courier on the next try, so an
    // approval that leaves it exhausted would send them straight back here.
    expect(statements[3]).toContain('identity_verification_attempts');
    expect(statements[3]).toContain("THEN 0");
    // Both branches are driven by the decision parameter, so the reset only
    // happens on approval and a rejection keeps the recorded attempts.
    expect(statements[3]).toContain("$2 = 'approve'");
    expect(client.query.mock.calls[3][1]).toEqual([COURIER_ID, 'approve']);
    const audit = client.query.mock.calls.find(([sql]: [string]) => String(sql).includes('INSERT INTO audit_logs'));
    expect(audit).toBeTruthy();
    expect(audit[1][0]).toBe('99999999-9999-4999-8999-999999999999');
    expect(String(audit[1][1])).toContain('courier_identity.');
    expect(res.json).toHaveBeenCalled();
  });

  it('rejects with a bounded note and still clears the flag so a retake can reopen it', async () => {
    const client = {
      query: jest
        .fn()
        .mockResolvedValueOnce({})
        .mockResolvedValueOnce({ rows: [{ id: COURIER_ID, identity_review_required: true }] })
        .mockResolvedValueOnce({ rowCount: 1, rows: [{ id: 'doc-1' }] })
        .mockResolvedValueOnce({})
        .mockResolvedValueOnce({}),
      release: jest.fn(),
    };
    db.connect.mockResolvedValueOnce(client);
    const res = response();

    await resolveCourierIdentityReview(
      {
        params: { id: COURIER_ID },
        body: { decision: 'reject', reason: 'x'.repeat(2000) },
        user: { id: '99999999-9999-4999-8999-999999999999' },
      } as any,
      res as any,
    );

    const set = client.query.mock.calls.find(([sql]: [string]) => String(sql).includes('UPDATE courier_documents'));
    expect(String(set[0])).toContain("document_status = 'rejected'");
    // rejection_note is capped so an operator cannot write an essay into the row.
    const note = set[1].find((value: unknown) => typeof value === 'string' && value.startsWith('xxx'));
    expect(String(note).length).toBeLessThanOrEqual(1000);
  });
});
