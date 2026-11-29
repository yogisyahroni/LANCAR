import { beforeEach, describe, expect, it, vi } from 'vitest';
import {
  cacheTrackingSnapshot,
  flushQueuedMessages,
  listQueuedMessages,
  queueChatMessage,
  readTrackingSnapshot,
  removeQueuedMessage,
  type QueuedChatMessage,
} from '@/lib/offlineQueue';

function message(overrides: Partial<QueuedChatMessage> = {}): QueuedChatMessage {
  return {
    client_message_id: 'client-1',
    order_id: 'order-1',
    message: 'Halo',
    message_type: 'text',
    created_at: '2026-01-01T00:00:00.000Z',
    ...overrides,
  };
}

describe('offlineQueue', () => {
  beforeEach(() => {
    window.localStorage.clear();
  });

  it('queues a message once per client_message_id', () => {
    queueChatMessage(message());
    queueChatMessage(message({ message: 'Halo lagi' }));

    const queue = listQueuedMessages('order-1');
    expect(queue).toHaveLength(1);
    expect(queue[0].message).toBe('Halo lagi');
  });

  it('filters the queue by order', () => {
    queueChatMessage(message());
    queueChatMessage(message({ client_message_id: 'client-2', order_id: 'order-2' }));

    expect(listQueuedMessages('order-2').map((item) => item.client_message_id)).toEqual(['client-2']);
    expect(listQueuedMessages()).toHaveLength(2);
  });

  it('ignores malformed persisted entries', () => {
    window.localStorage.setItem('tembus-offline-chat-queue', JSON.stringify([{ nope: true }, message()]));
    expect(listQueuedMessages()).toHaveLength(1);
  });

  it('flushes in order and removes delivered messages', async () => {
    queueChatMessage(message());
    queueChatMessage(message({ client_message_id: 'client-2' }));

    const send = vi.fn().mockResolvedValue(true);
    const result = await flushQueuedMessages('order-1', send);

    expect(result).toEqual({ sent: 2, remaining: 0 });
    expect(send.mock.calls.map(([entry]) => entry.client_message_id)).toEqual(['client-1', 'client-2']);
    expect(listQueuedMessages('order-1')).toHaveLength(0);
  });

  it('keeps the remaining queue when the network fails mid flush', async () => {
    queueChatMessage(message());
    queueChatMessage(message({ client_message_id: 'client-2' }));

    const send = vi.fn().mockResolvedValueOnce(true).mockResolvedValueOnce(false);
    const result = await flushQueuedMessages('order-1', send);

    expect(result).toEqual({ sent: 1, remaining: 1 });
    expect(listQueuedMessages('order-1').map((item) => item.client_message_id)).toEqual(['client-2']);
  });

  it('removes a message by client id', () => {
    queueChatMessage(message());
    removeQueuedMessage('client-1');
    expect(listQueuedMessages()).toHaveLength(0);
  });

  it('caches and reads the last tracking snapshot', () => {
    expect(readTrackingSnapshot('order-1')).toBeNull();
    cacheTrackingSnapshot('order-1', { courier_id: 'courier-1', eta_minutes: 7 });
    expect(readTrackingSnapshot<{ courier_id: string }>('order-1')?.courier_id).toBe('courier-1');
  });
});
