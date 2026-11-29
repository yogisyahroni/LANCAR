/**
 * Offline support for the customer portal.
 *
 * Chat messages are the only customer-initiated writes that can leave the
 * browser while the network is down, so they are persisted to `localStorage`
 * and replayed on reconnect. `client_message_id` is already the server's
 * idempotency key, which makes replay safe.
 *
 * Tracking is read-only (5 second poll), so the last known snapshot is cached
 * and rendered while offline instead of queueing a write.
 */

export interface QueuedChatMessage {
  client_message_id: string;
  order_id: string;
  message: string;
  message_type: string;
  created_at: string;
}

const QUEUE_KEY = 'tembus-offline-chat-queue';
const TRACKING_PREFIX = 'tembus-tracking-snapshot:';
const MAX_QUEUED = 50;

const inFlightOrders = new Set<string>();

function storage(): Storage | null {
  try {
    if (typeof window === 'undefined') return null;
    return window.localStorage;
  } catch {
    return null;
  }
}

function isQueuedMessage(value: unknown): value is QueuedChatMessage {
  if (!value || typeof value !== 'object') return false;
  const entry = value as Record<string, unknown>;
  return (
    typeof entry.client_message_id === 'string' &&
    typeof entry.order_id === 'string' &&
    typeof entry.message === 'string' &&
    typeof entry.message_type === 'string' &&
    typeof entry.created_at === 'string'
  );
}

function readQueue(): QueuedChatMessage[] {
  const store = storage();
  if (!store) return [];
  try {
    const parsed = JSON.parse(store.getItem(QUEUE_KEY) || '[]');
    return Array.isArray(parsed) ? parsed.filter(isQueuedMessage) : [];
  } catch {
    return [];
  }
}

function writeQueue(items: QueuedChatMessage[]): void {
  const store = storage();
  if (!store) return;
  try {
    store.setItem(QUEUE_KEY, JSON.stringify(items.slice(-MAX_QUEUED)));
  } catch {
    // Quota or private mode: the message stays in memory only.
  }
}

export function queueChatMessage(entry: QueuedChatMessage): QueuedChatMessage {
  const queue = readQueue().filter((item) => item.client_message_id !== entry.client_message_id);
  writeQueue([...queue, entry]);
  return entry;
}

export function listQueuedMessages(orderId?: string): QueuedChatMessage[] {
  const queue = readQueue();
  return orderId ? queue.filter((item) => item.order_id === orderId) : queue;
}

export function removeQueuedMessage(clientMessageId: string): void {
  writeQueue(readQueue().filter((item) => item.client_message_id !== clientMessageId));
}

/**
 * Replays queued messages for one order, oldest first, and stops at the first
 * failure so ordering is preserved and the rest stay queued.
 */
export async function flushQueuedMessages(
  orderId: string,
  send: (entry: QueuedChatMessage) => Promise<boolean>,
): Promise<{ sent: number; remaining: number }> {
  const pending = listQueuedMessages(orderId);
  if (!pending.length || inFlightOrders.has(orderId)) {
    return { sent: 0, remaining: pending.length };
  }

  inFlightOrders.add(orderId);
  let sent = 0;
  try {
    for (const entry of pending) {
      const delivered = await send(entry);
      if (!delivered) break;
      removeQueuedMessage(entry.client_message_id);
      sent += 1;
    }
  } finally {
    inFlightOrders.delete(orderId);
  }

  return { sent, remaining: listQueuedMessages(orderId).length };
}

export function cacheTrackingSnapshot(orderId: string, snapshot: unknown): void {
  const store = storage();
  if (!store || !snapshot) return;
  try {
    store.setItem(`${TRACKING_PREFIX}${orderId}`, JSON.stringify(snapshot));
  } catch {
    // Ignore quota failures: the snapshot is an optimisation, not a source of truth.
  }
}

export function readTrackingSnapshot<T>(orderId: string): T | null {
  const store = storage();
  if (!store) return null;
  try {
    const raw = store.getItem(`${TRACKING_PREFIX}${orderId}`);
    return raw ? (JSON.parse(raw) as T) : null;
  } catch {
    return null;
  }
}

type SyncRegistration = ServiceWorkerRegistration & {
  sync?: { register: (tag: string) => Promise<void> };
};

/**
 * Asks the service worker to retry the queue even if the tab is closed.
 * `sync` is unsupported on Safari, where the `online` listener still covers it.
 */
export function requestBackgroundSync(): void {
  if (typeof navigator === 'undefined' || !('serviceWorker' in navigator)) return;
  void navigator.serviceWorker.ready
    .then((registration) => (registration as SyncRegistration).sync?.register('tembus-offline-queue'))
    .catch(() => undefined);
}
