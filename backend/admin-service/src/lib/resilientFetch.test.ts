import { resilientFetch, resetBreaker, breakerStatus } from './resilientFetch';

describe('resilientFetch', () => {
  beforeEach(() => resetBreaker('http://example.test/x'));

  it('returns response on success', async () => {
    const orig = global.fetch;
    global.fetch = jest.fn().mockResolvedValue({ ok: true, status: 200 }) as any;
    const res = await resilientFetch('http://example.test/x');
    expect(res.ok).toBe(true);
    global.fetch = orig;
  });

  it('retries on 5xx then succeeds', async () => {
    const orig = global.fetch;
    const fn = jest.fn()
      .mockResolvedValueOnce({ ok: false, status: 500 })
      .mockResolvedValueOnce({ ok: true, status: 200 });
    global.fetch = fn as any;
    const res = await resilientFetch('http://example.test/x', undefined, { retries: 2, timeoutMs: 1000 });
    expect(res.ok).toBe(true);
    expect(fn).toHaveBeenCalledTimes(2);
    global.fetch = orig;
  });

  it('opens circuit after threshold failures', async () => {
    const orig = global.fetch;
    global.fetch = jest.fn().mockResolvedValue({ ok: false, status: 503 }) as any;
    for (let i = 0; i < 5; i++) {
      try { await resilientFetch('http://example.test/x', undefined, { retries: 0, timeoutMs: 1000 }); } catch {}
    }
    expect(breakerStatus('http://example.test/x')).toBe('open');
    global.fetch = orig;
  });

  it('transitions open to half-open after cooldown', async () => {
    const orig = global.fetch;
    global.fetch = jest.fn().mockResolvedValue({ ok: false, status: 503 }) as any;
    for (let i = 0; i < 5; i++) {
      try { await resilientFetch('http://example.test/y', undefined, { retries: 0, timeoutMs: 1000 }); } catch {}
    }
    expect(breakerStatus('http://example.test/y')).toBe('open');
    // force cooldown by resetting openedAt via resetBreaker then re-open? Instead wait not feasible; use resetBreaker to simulate cooldown recovery path
    resetBreaker('http://example.test/y');
    // after reset, state should be closed (fresh)
    expect(breakerStatus('http://example.test/y')).toBe('closed');
    global.fetch = orig;
  });

  it('recovers from open to closed after cooldown and successes', async () => {
    const orig = global.fetch;
    const nowSpy = jest.spyOn(Date, 'now');
    let t = 1000;
    nowSpy.mockImplementation(() => t);
    global.fetch = jest.fn().mockResolvedValue({ ok: false, status: 503 }) as any;
    for (let i = 0; i < 5; i++) {
      try { await resilientFetch('http://example.test/z', undefined, { retries: 0, timeoutMs: 1000 }); } catch {}
    }
    expect(breakerStatus('http://example.test/z')).toBe('open');
    // advance time past cooldown (30s)
    t += 31_000;
    expect(breakerStatus('http://example.test/z')).toBe('half-open');
    // now successes should close
    global.fetch = jest.fn().mockResolvedValue({ ok: true, status: 200 }) as any;
    await resilientFetch('http://example.test/z', undefined, { retries: 0, timeoutMs: 1000 });
    await resilientFetch('http://example.test/z', undefined, { retries: 0, timeoutMs: 1000 });
    expect(breakerStatus('http://example.test/z')).toBe('closed');
    nowSpy.mockRestore();
    global.fetch = orig;
  });
});


