// Bulkhead: per-dependency concurrency limiter (REL-2026-002).
// Usage: await bulkhead('payout-vault', 5, async () => { ... });

type BulkheadState = { active: number; queue: Array<() => void> };

const bulkheads = new Map<string, BulkheadState>();

function getState(key: string): BulkheadState {
  let s = bulkheads.get(key);
  if (!s) { s = { active: 0, queue: [] }; bulkheads.set(key, s); }
  return s;
}

export function resetBulkhead(key: string): void { bulkheads.delete(key); }

export async function bulkhead<T>(key: string, maxConcurrency: number, fn: () => Promise<T>): Promise<T> {
  const s = getState(key);
  if (s.active >= maxConcurrency) {
    await new Promise<void>((resolve) => { s.queue.push(resolve); });
  }
  s.active += 1;
  try {
    return await fn();
  } finally {
    s.active -= 1;
    const next = s.queue.shift();
    if (next) next();
  }
}

export function bulkheadStats(key: string): { active: number; queued: number } {
  const s = bulkheads.get(key) || { active: 0, queue: [] };
  return { active: s.active, queued: s.queue.length };
}