import {
  authorizeCallSocketRoom,
  createOrderCallSession,
  CONTACT_ACCESS_POLICY,
  endOrderCallSession,
  getConversationAccess,
  joinOrderCallSession,
  listConversationChats,
  maskContactDetails,
  reportOrderCallSession,
  sendConversationChat,
  sweepStaleCallSessions,
} from './orderCommunication';
import crypto from 'crypto';

jest.mock('../db', () => ({
  db: { query: jest.fn() },
}));

jest.mock('./realtimeObservability', () => ({
  recordRealtimeMetric: jest.fn().mockResolvedValue(undefined),
  realtimeStructuredLog: jest.fn(),
}));

describe('orderCommunication', () => {
  const { db } = jest.requireMock('../db');
  const { recordRealtimeMetric } = jest.requireMock('./realtimeObservability');
  const orderId = '11111111-1111-4111-8111-111111111111';
  const customerId = '22222222-2222-4222-8222-222222222222';
  const courierId = '33333333-3333-4333-8333-333333333333';
  const conversationId = '44444444-4444-4444-8444-444444444444';
  const callId = '55555555-5555-4555-8555-555555555555';
  const recipientId = '66666666-6666-4666-8666-666666666666';

  const orderRow: any = {
    id: orderId,
    order_number: 'TMB-UNIT-1',
    customer_id: customerId,
    courier_id: courierId,
    courier_has_access: false,
    status: 'accepted',
    recipient_name: 'Penerima',
  };

  beforeEach(() => {
    jest.clearAllMocks();
    delete process.env.STUN_URLS;
    delete process.env.TURN_URLS;
    delete process.env.COTURN_URLS;
    delete process.env.COTURN_STATIC_AUTH_SECRET;
    delete process.env.TURN_STATIC_AUTH_SECRET;
    delete process.env.TURN_STATIC_USERNAME;
    delete process.env.TURN_STATIC_PASSWORD;
  });

  it('masks contact data and keeps support reveal disabled by policy', () => {
    const masked = maskContactDetails('Hubungi 081234567890 atau test@example.com via https://wa.me/6281234567890');
    expect(masked).not.toContain('081234567890');
    expect(masked).not.toContain('test@example.com');
    expect(masked).not.toContain('wa.me');
    expect(CONTACT_ACCESS_POLICY).toMatchObject({
      chatMode: 'masked',
      callMode: 'masked_call_preferred',
      callSessionTtlSeconds: 300,
      postServiceContactWindowSeconds: 0,
      supportOverrideAllowed: false,
      supportOverrideRequiresTotp: true,
      supportOverrideRequiresAudit: true,
    });
  });

  const mockConversationBootstrap = (row = orderRow) => {
    const isGroup = ['picked_up', 'in_transit', 'delivering', 'delivered', 'completed'].includes(String(row.status).toLowerCase()) && row.recipient_name;
    db.query
      .mockResolvedValueOnce({ rows: [row] })
      .mockResolvedValueOnce({
        rows: [{
          id: conversationId,
          order_id: orderId,
          phase: isGroup ? 'customer_courier_recipient' : 'customer_courier',
          status: 'active'
        }],
      })
      .mockResolvedValueOnce({ rows: [] })
      .mockResolvedValueOnce({ rows: [] });
    if (isGroup) {
      db.query.mockResolvedValueOnce({ rows: [] });
      db.query.mockResolvedValueOnce({ rows: [] });
    }
    db.query.mockResolvedValueOnce({
      rows: [{
        participant_count: isGroup ? 2 : 2,
        recipient_joined: isGroup,
        current_member_joined_at: null,
      }],
    });
  };

  it('rejects message send without client_message_id', async () => {
    mockConversationBootstrap();

    await expect(sendConversationChat(
      orderId,
      { id: customerId, role: 'customer', full_name: 'Customer' },
      { message: 'Halo kurir', message_type: 'text' },
    )).rejects.toMatchObject({ message: 'client_message_id is required', statusCode: 400 });

    expect(db.query).toHaveBeenCalledTimes(5);
  });

  it('masks phone/email before persisting an order chat message', async () => {
    mockConversationBootstrap();
    db.query
      .mockResolvedValueOnce({ rows: [] })
      .mockResolvedValueOnce({ rows: [{ id: 'chat-1', message: '[kontak disamarkan]', message_type: 'text' }] })
      .mockResolvedValueOnce({ rows: [] })
      .mockResolvedValueOnce({ rows: [] });

    await sendConversationChat(
      orderId,
      { id: customerId, role: 'customer', full_name: 'Customer' },
      { message: 'Nomor kurir 081234567890, email test@example.com', client_message_id: 'client-mask-1' },
    );

    const insertCall = db.query.mock.calls.find(([query]: [string]) => query.includes('INSERT INTO order_chats'));
    expect(insertCall).toBeTruthy();
    expect(insertCall[1][3]).toBe('Nomor kurir [kontak disamarkan], email [kontak disamarkan]');
    expect(JSON.parse(insertCall[1][7])).toMatchObject({ contact_masked: true });
  });

  it('masks historical unmasked chat text at the response boundary', async () => {
    mockConversationBootstrap();
    db.query
      .mockResolvedValueOnce({ rows: [{ id: 'chat-2', message: 'Call 081234567890 or test@example.com', sender_id: courierId }] })
      .mockResolvedValueOnce({ rows: [] });

    const result = await listConversationChats(orderId, { id: customerId, role: 'customer' });

    expect(result.chats[0].message).toBe('Call [kontak disamarkan] or [kontak disamarkan]');
  });

  it('keeps one conversation per order and exposes delivery group context after pickup', async () => {
    mockConversationBootstrap({
      ...orderRow,
      status: 'picked_up',
      recipient_phone_hash: 'recipient-phone-hash',
    });

    const access = await getConversationAccess(
      orderId,
      { id: courierId, role: 'courier', full_name: 'Kurir' },
    );

    const conversationUpsert = db.query.mock.calls.find(([query]: [string]) =>
      query.includes('INSERT INTO order_conversations'),
    );
    const systemMessageInsert = db.query.mock.calls.find(([query]: [string]) =>
      query.includes('INSERT INTO order_chats') && query.includes("'system'"),
    );

    expect(conversationUpsert).toBeTruthy();
    expect(conversationUpsert[1][0]).toBe(orderId);
    expect(conversationUpsert[1][1]).toBe('customer_courier_recipient');
    expect(access.conversationId).toBe(conversationId);
    expect(access.conversationPhase).toBe('delivery_group');
    expect(access.isGroup).toBe(true);
    expect(access.visibilityNotice).toContain('ruang koordinasi');
    expect(systemMessageInsert).toBeTruthy();
    expect(systemMessageInsert[1][4]).toBe(`system:delivery_group:${orderId}`);
  });

  it('restricts recipient chat history to system messages and messages after join', async () => {
    process.env.PHONE_HASH_SECRET = 'unit-test-phone-secret';
    const joinedAt = '2026-06-06T10:00:00.000Z';
    const recipientPhoneHash = crypto
      .createHmac('sha256', process.env.PHONE_HASH_SECRET)
      .update('6281234567890')
      .digest('hex');

    db.query
      .mockResolvedValueOnce({
        rows: [{
          ...orderRow,
          status: 'picked_up',
          recipient_phone_hash: recipientPhoneHash,
          actor_phone_number: '081234567890',
        }],
      })
      .mockResolvedValueOnce({
        rows: [{ id: conversationId, order_id: orderId, phase: 'customer_courier_recipient', status: 'active' }],
      })
      .mockResolvedValueOnce({ rows: [] })
      .mockResolvedValueOnce({ rows: [] })
      .mockResolvedValueOnce({ rows: [] })
      .mockResolvedValueOnce({ rows: [] })
      .mockResolvedValueOnce({ rows: [] })
      .mockResolvedValueOnce({
        rows: [{
          participant_count: 3,
          recipient_joined: true,
          current_member_joined_at: joinedAt,
        }],
      })
      .mockResolvedValueOnce({ rows: [] })
      .mockResolvedValueOnce({ rows: [] });

    await listConversationChats(
      orderId,
      { id: recipientId, role: 'customer', full_name: 'Penerima' },
    );

    const chatListCall = db.query.mock.calls.find(([query]: [string]) =>
      query.includes('FROM order_chats c') && query.includes("c.message_type = 'system'"),
    );
    expect(chatListCall).toBeTruthy();
    expect(chatListCall[1]).toEqual([orderId, true, joinedAt, recipientId]);
  });

  it('stores only a hashed call token and returns short-lived TURN credentials', async () => {
    process.env.STUN_URLS = 'stun:stun.example.test:3478';
    process.env.TURN_URLS = 'turns:turn.example.test:5349';
    process.env.COTURN_STATIC_AUTH_SECRET = 'unit-test-turn-secret';
    mockConversationBootstrap();
    db.query
      .mockResolvedValueOnce({
        rows: [{
          id: callId,
          order_id: orderId,
          conversation_id: conversationId,
          caller_id: customerId,
          target_id: courierId,
          target_type: 'courier',
          status: 'ringing',
          expires_at: new Date(Date.now() + 5 * 60 * 1000).toISOString(),
          ice_servers: null,
        }],
      })
      .mockResolvedValueOnce({ rows: [] });

    const before = Date.now();
    const result = await createOrderCallSession(
      orderId,
      { id: customerId, role: 'customer', full_name: 'Customer' },
      'courier',
    );

    // Raw contact data must never reach the client through the call payload.
    expect(JSON.stringify(result.call)).not.toMatch(/phone|recipient_phone_hash|\+62/);

    const callInsert = db.query.mock.calls.find(([query]: [string]) =>
      query.includes('INSERT INTO order_call_sessions'),
    );
    expect(callInsert).toBeTruthy();
    const callParams = callInsert[1];
    expect(callParams[5]).toHaveLength(64);
    expect(callParams[5]).not.toBe(result.call.call_token);
    expect(new Date(callParams[7]).getTime()).toBeGreaterThanOrEqual(before + (5 * 60 * 1000) - 1000);
    expect(new Date(callParams[7]).getTime()).toBeLessThanOrEqual(before + (5 * 60 * 1000) + 1000);

    const iceServers = JSON.parse(callParams[6]);
    const turnServer = iceServers.find((server: any) => server.urls.includes('turns:turn.example.test:5349'));
    expect(turnServer).toBeTruthy();
    const turnExpiry = Number(String(turnServer.username).split(':')[0]);
    const expectedTurnExpiry = Math.floor(before / 1000) + (10 * 60);
    expect(turnExpiry).toBeGreaterThanOrEqual(expectedTurnExpiry - 1);
    expect(turnExpiry).toBeLessThanOrEqual(expectedTurnExpiry + 1);
  });

  it('prevents a caller from targeting their own role', async () => {
    mockConversationBootstrap();

    await expect(createOrderCallSession(
      orderId,
      { id: courierId, role: 'courier', full_name: 'Kurir' },
      'courier',
    )).rejects.toMatchObject({ message: 'Courier call target is not available', statusCode: 409 });
  });

  it('resolves recipient call target through private phone hash after pickup', async () => {
    process.env.PHONE_HASH_SECRET = 'unit-test-phone-secret';
    const recipientPhoneHash = crypto
      .createHmac('sha256', process.env.PHONE_HASH_SECRET)
      .update('6281234567890')
      .digest('hex');

    mockConversationBootstrap({
      ...orderRow,
      status: 'picked_up',
      recipient_phone_hash: recipientPhoneHash,
    });
    db.query
      .mockResolvedValueOnce({ rows: [{ id: recipientId }] })
      .mockResolvedValueOnce({
        rows: [{
          id: callId,
          order_id: orderId,
          conversation_id: conversationId,
          caller_id: courierId,
          target_id: recipientId,
          target_type: 'recipient',
          status: 'ringing',
          expires_at: new Date(Date.now() + 5 * 60 * 1000).toISOString(),
          ice_servers: null,
        }],
      })
      .mockResolvedValueOnce({ rows: [] });

    const result = await createOrderCallSession(
      orderId,
      { id: courierId, role: 'courier', full_name: 'Kurir' },
      'recipient',
    );

    const callInsert = db.query.mock.calls.find(([query]: [string]) =>
      query.includes('INSERT INTO order_call_sessions'),
    );
    expect(callInsert).toBeTruthy();
    expect(callInsert[1][3]).toBe(recipientId);
    expect(result.call.target_type).toBe('recipient');
    expect(result.call.target_id).toBe(recipientId);
  });

  it('blocks new recipient calls after delivery is already completed', async () => {
    mockConversationBootstrap({
      ...orderRow,
      status: 'delivered',
      recipient_phone_hash: 'recipient-phone-hash',
    });

    await expect(createOrderCallSession(
      orderId,
      { id: courierId, role: 'courier', full_name: 'Kurir' },
      'recipient',
    )).rejects.toMatchObject({
      message: 'Recipient call target is not active for this order',
      statusCode: 409,
    });
  });

  it('blocks customer calls after the live contact window closes', async () => {
    mockConversationBootstrap({ ...orderRow, status: 'delivered' });

    await expect(createOrderCallSession(
      orderId,
      { id: courierId, role: 'courier', full_name: 'Kurir' },
      'customer',
    )).rejects.toMatchObject({ message: 'Customer call target is not available', statusCode: 409 });
  });

  it('tells the caller to fall back to chat when no TURN relay is configured', async () => {
    mockConversationBootstrap();
    db.query
      .mockResolvedValueOnce({
        rows: [{
          id: callId,
          order_id: orderId,
          conversation_id: conversationId,
          caller_id: customerId,
          target_id: courierId,
          target_type: 'courier',
          status: 'ringing',
          expires_at: new Date(Date.now() + 5 * 60 * 1000).toISOString(),
          ice_servers: null,
        }],
      })
      .mockResolvedValueOnce({ rows: [] });

    const result = await createOrderCallSession(
      orderId,
      { id: customerId, role: 'customer', full_name: 'Customer' },
      'courier',
    );

    expect(result.call.relay_available).toBe(false);
    expect(result.call.fallback_channel).toBe('chat');
    expect(result.call.ice_servers.every((server) => !/^turns?:/i.test(String(server.urls[0])))).toBe(true);
    expect(recordRealtimeMetric).toHaveBeenCalledWith('communication_call_degraded', expect.objectContaining({ reason: 'no_relay' }));
  });

  it('rejects an expired call token', async () => {
    mockConversationBootstrap();
    db.query.mockResolvedValueOnce({ rows: [] });

    await expect(joinOrderCallSession(
      orderId,
      callId,
      { id: courierId, role: 'courier', full_name: 'Kurir' },
      'a'.repeat(43),
    )).rejects.toMatchObject({ message: 'Call session not found or expired', statusCode: 404 });

    const joinQuery = db.query.mock.calls.find(([query]: [string]) =>
      query.includes('join_token_hash') && query.includes('FROM order_call_sessions'),
    );
    expect(joinQuery[0]).toContain('expires_at > NOW()');
    expect(joinQuery[1][2]).toHaveLength(64);
  });

  it('scopes a call token to its own order', async () => {
    mockConversationBootstrap();
    db.query.mockResolvedValueOnce({ rows: [] });

    await expect(joinOrderCallSession(
      orderId,
      callId,
      { id: courierId, role: 'courier', full_name: 'Kurir' },
      'b'.repeat(43),
    )).rejects.toMatchObject({ statusCode: 404 });

    const joinQuery = db.query.mock.calls.find(([query]: [string]) =>
      query.includes('join_token_hash') && query.includes('FROM order_call_sessions'),
    );
    expect(joinQuery[0]).toContain('AND order_id = $2');
    expect(joinQuery[1][0]).toBe(callId);
    expect(joinQuery[1][1]).toBe(orderId);
  });

  it('records answered call duration when the session closes', async () => {
    mockConversationBootstrap();
    db.query
      .mockResolvedValueOnce({
        rows: [{
          id: callId,
          order_id: orderId,
          conversation_id: conversationId,
          caller_id: customerId,
          target_id: courierId,
          target_type: 'courier',
          status: 'ended',
          answered_at: '2026-12-02T10:00:00.000Z',
          ended_at: '2026-12-02T10:01:30.000Z',
          failure_code: null,
        }],
      })
      .mockResolvedValue({ rows: [] });

    const result = await endOrderCallSession(
      orderId,
      callId,
      { id: customerId, role: 'customer', full_name: 'Customer' },
      'ended',
    );

    expect(result.call.duration_seconds).toBe(90);
    expect(recordRealtimeMetric).toHaveBeenCalledWith(
      'communication_call_duration_seconds',
      expect.objectContaining({ status: 'ended', target_type: 'courier' }),
      90,
    );
  });

  it('denies the call socket room to a user outside the order', async () => {
    db.query.mockResolvedValueOnce({ rows: [{ ...orderRow }] });

    await expect(authorizeCallSocketRoom(
      orderId,
      callId,
      { id: '99999999-9999-4999-8999-999999999999', role: 'customer', full_name: 'Orang Luar' },
    )).rejects.toMatchObject({ message: 'Order not found or access denied', statusCode: 404 });

    const callQuery = db.query.mock.calls.find(([query]: [string]) =>
      query.includes('FROM order_call_sessions'),
    );
    expect(callQuery).toBeUndefined();
  });

  it('denies the call socket room to an in-order user who is not a call participant', async () => {
    const merchantId = '77777777-7777-4777-8777-777777777777';
    mockConversationBootstrap({ ...orderRow, merchant_id: merchantId });
    db.query.mockResolvedValueOnce({
      rows: [{
        id: callId,
        caller_id: customerId,
        target_id: courierId,
        target_type: 'courier',
        status: 'ringing',
      }],
    });

    await expect(authorizeCallSocketRoom(
      orderId,
      callId,
      { id: merchantId, role: 'merchant', full_name: 'Merchant' },
    )).rejects.toMatchObject({ message: 'Call access denied', statusCode: 403 });
  });

  it('sweeps expired and terminal-order call sessions without touching live ones', async () => {    const queryable = {
      query: jest.fn()
        .mockResolvedValueOnce({
          rows: [{ id: callId, order_id: orderId, caller_id: customerId, target_type: 'courier' }],
        })
        .mockResolvedValueOnce({ rows: [] })
        .mockResolvedValue({ rows: [] }),
    };

    const result = await sweepStaleCallSessions(queryable as any);

    expect(result).toEqual({ expired: 1, orderClosed: 0 });
    const [expireSql, expireParams] = queryable.query.mock.calls[0];
    expect(expireSql).toContain("SET status = 'expired'");
    expect(expireSql).toContain('expires_at <= NOW()');
    expect(expireSql).toContain("status IN ('ringing', 'accepted')");
    expect(expireParams[0]).toBe(200);

    const [orderSql, orderParams] = queryable.query.mock.calls[1];
    expect(orderSql).toContain('JOIN orders o');
    expect(orderSql).toContain("SET status = 'ended'");
    expect(orderSql).toContain('order_terminal');
    expect(orderParams[1]).toEqual(expect.arrayContaining(['delivered', 'cancelled', 'failed']));

    expect(recordRealtimeMetric).toHaveBeenCalledWith(
      'communication_call_expired',
      { reason: 'ttl_expired' },
      1,
    );
  });

  // RH-012 (paket 05 ride-hailing): ride orders must never leak phone numbers
  // through call-session payloads, and call abuse reporting must exist for
  // both sides with metadata only.
  it('RH-012: keeps a ride-hailing call session phone-free', async () => {
    mockConversationBootstrap({
      ...orderRow,
      status: 'accepted',
      service_category: 'ride_hailing',
      service_sub_type: 'can_ride',
      customer_phone_number: '+6281234567890',
      courier_phone_number: '+6281234567891',
    });
    db.query
      .mockResolvedValueOnce({
        rows: [{
          id: callId,
          order_id: orderId,
          conversation_id: conversationId,
          caller_id: courierId,
          target_id: customerId,
          target_type: 'customer',
          status: 'ringing',
          expires_at: new Date(Date.now() + 5 * 60 * 1000).toISOString(),
          ice_servers: null,
        }],
      })
      .mockResolvedValueOnce({ rows: [] });

    const result = await createOrderCallSession(
      orderId,
      { id: courierId, role: 'courier', full_name: 'Driver' },
      'customer',
    );
    const serialized = JSON.stringify(result);
    expect(serialized).not.toContain('+6281234567890');
    expect(serialized).not.toContain('+6281234567891');
    expect(result.call.target_type).toBe('customer');
    expect(result.call.target_id).toBe(customerId);
  });

  it('RH-012: reports call abuse from either side with metadata only', async () => {
    mockConversationBootstrap({ ...orderRow, status: 'accepted' });
    db.query
      .mockResolvedValueOnce({ rows: [{ id: callId }] });

    const result = await reportOrderCallSession(
      orderId,
      callId,
      { id: customerId, role: 'customer', full_name: 'Penumpang' },
      'harassment',
      'Driver minta kontak pribadi 081234567890',
    );
    expect(result).toEqual({ call_id: callId, reason: 'harassment' });
    const insert = db.query.mock.calls.find(([query]: [string]) =>
      query.includes('INSERT INTO order_call_reports'),
    );
    expect(insert).toBeTruthy();
    // Detail must be contact-scrubbed before persisting.
    expect(String(insert![1][4])).not.toContain('081234567890');
  });

  it('RH-012: rejects unknown report reasons and foreign call sessions', async () => {
    mockConversationBootstrap({ ...orderRow, status: 'accepted' });
    await expect(reportOrderCallSession(
      orderId, callId, { id: customerId, role: 'customer', full_name: 'Penumpang' }, 'because',
    )).rejects.toMatchObject({ statusCode: 400 });

    db.query.mockResolvedValueOnce({ rows: [] });
    await expect(reportOrderCallSession(
      orderId, callId, { id: customerId, role: 'customer', full_name: 'Penumpang' }, 'safety',
    )).rejects.toMatchObject({ statusCode: 404 });
  });
});
