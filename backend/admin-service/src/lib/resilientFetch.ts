// Resilient outbound HTTP helper: retry with exponential backoff + jitter,
// plus a simple circuit breaker (closed/open/half-open).
// Usage: resilientFetch(url, init, { retries, timeoutMs, breakerKey }).

type BreakerState = 'closed' | 'open' | 'half-open';

type Breaker = {
  state: BreakerState;
  failures: number;
  openedAt: number;
  successesInHalfOpen: number;
};

const breakers = new Map<string, Breaker>();
const FAILURE_THRESHOLD = 5;
const OPEN_DURATION_MS = 30_000;
const HALF_OPEN_SUCCESSES = 2;

function getBreaker(key: string): Breaker {
  let b = breakers.get(key);
  if (!b) {
    b = { state: 'closed', failures: 0, openedAt: 0, successesInHalfOpen: 0 };
    breakers.set(key, b);
  }
  return b;
}

export function resetBreaker(key: string): void {
  breakers.delete(key);
}

export function breakerStatus(key: string): BreakerState {
  const b = getBreaker(key);
  if (b.state === 'open' && Date.now() - b.openedAt >= OPEN_DURATION_MS) {
    b.state = 'half-open';
    b.successesInHalfOpen = 0;
  }
  return b.state;
}

export type ResilientFetchOptions = {
  retries?: number;
  timeoutMs?: number;
  breakerKey?: string;
  retryOn?: (status: number) => boolean;
};

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

const withTimeout = async (p: Promise<Response>, ms: number): Promise<Response> => {
  let timer: NodeJS.Timeout | undefined;
  const timeout = new Promise<never>((_, reject) => {
    timer = setTimeout(() => reject(new Error(`timeout after ${ms}ms`)), ms);
  });
  try {
    return await Promise.race([p, timeout]);
  } finally {
    if (timer) clearTimeout(timer);
  }
};

export async function resilientFetch(
  input: RequestInfo | URL,
  init?: RequestInit,
  opts: ResilientFetchOptions = {},
): Promise<Response> {
  const retries = opts.retries ?? 2;
  const timeoutMs = opts.timeoutMs ?? 10_000;
  const breakerKey = opts.breakerKey ?? String(input).split('?')[0];
  const retryOn = opts.retryOn ?? ((s: number) => s >= 500 || s === 429);

  const b = getBreaker(breakerKey);
  if (b.state === 'open' && Date.now() - b.openedAt < OPEN_DURATION_MS) {
    throw new Error(`circuit open for ${breakerKey}`);
  }
  if (b.state === 'open') {
    b.state = 'half-open';
    b.successesInHalfOpen = 0;
  }

  let lastError: unknown;
  for (let attempt = 0; attempt <= retries; attempt++) {
    try {
      const res = await withTimeout(fetch(input, init), timeoutMs);
      if (res.ok || !retryOn(res.status)) {
        // success path
        if (b.state === 'half-open') {
          b.successesInHalfOpen += 1;
          if (b.successesInHalfOpen >= HALF_OPEN_SUCCESSES) {
            b.state = 'closed';
            b.failures = 0;
          }
        } else {
          b.failures = 0;
        }
        return res;
      }
      lastError = new Error(`HTTP ${res.status}`);
      // retryable status
    } catch (err) {
      lastError = err;
    }

    b.failures += 1;
    if (b.failures >= FAILURE_THRESHOLD) {
      b.state = 'open';
      b.openedAt = Date.now();
    }

    if (attempt < retries) {
      const base = Math.min(1000 * 2 ** attempt, 8000);
      const jitter = Math.floor(Math.random() * 250);
      await sleep(base + jitter);
    }
  }

  throw lastError instanceof Error ? lastError : new Error('resilientFetch failed');
}

// shortcut: in-memory breaker state is per-process; multi-instance deployments
// need a shared store (Redis) for consistent circuit state. Upgrade when
// running >1 replica of admin-service.