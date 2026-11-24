import { bulkhead, resetBulkhead, bulkheadStats } from './bulkhead';

describe('bulkhead', () => {
  beforeEach(() => resetBulkhead('test'));

  it('allows up to maxConcurrency', async () => {
    let resolve1: () => void;
    const p1 = new Promise<void>((r) => { resolve1 = r; });
    const t1 = bulkhead('test', 2, () => p1);
    const t2 = bulkhead('test', 2, async () => 'ok');
    // t2 should complete immediately since active=1 < 2
    expect(await t2).toBe('ok');
    resolve1!();
    await t1;
  });

  it('queues beyond maxConcurrency', async () => {
    let resolve1: () => void;
    const gate = new Promise<void>((r) => { resolve1 = r; });
    const t1 = bulkhead('test', 1, () => gate);
    // t2 should be queued
    let t2Resolved = false;
    const t2 = bulkhead('test', 1, async () => { t2Resolved = true; return 'done'; });
    // give microtask
    await new Promise((r) => setTimeout(r, 10));
    expect(t2Resolved).toBe(false);
    expect(bulkheadStats('test').queued).toBe(1);
    resolve1!();
    expect(await t2).toBe('done');
    await t1;
  });
});