// Chaos drill for REL-2026-002: drives the real resilientFetch circuit breaker
// against a live admin-service /health through a toxiproxy fault-injecting proxy.
//
// Setup (once):
//   docker run -d --name tembus-toxiproxy --network tembus-net -p 8474:8474 -p 8666:8666 ghcr.io/shopify/toxiproxy:2.9.0
//   POST http://127.0.0.1:8474/proxies  {name:admin-health, listen:0.0.0.0:8666, upstream:tembus-admin:3000}
//
// Run: node --no-warnings scripts/chaos/resilient-fetch-chaos.ts
//
// Asserts the three breaker transitions the unit tests mock: closed -> open ->
// half-open -> closed, with real sockets and a real downstream.

import {
  breakerStatus,
  resetBreaker,
  resilientFetch,
} from '../../backend/admin-service/src/lib/resilientFetch.ts';

const TOXIPROXY = process.env.TOXIPROXY ?? 'http://127.0.0.1:8474';
const PROXY = process.env.TOXIPROXY_PROXY ?? 'admin-health';
const TARGET = process.env.CHAOS_TARGET ?? 'http://127.0.0.1:8666/health';
const BREAKER_KEY = 'chaos:admin-health';
const OPEN_DURATION_MS = 30_000; // matches OPEN_DURATION_MS in resilientFetch.ts

type Observation = {
  phase: string;
  attempt: number;
  ok: boolean;
  status: number | null;
  ms: number;
  breaker: string;
  error: string | null;
};

const observations: Observation[] = [];
let failures = 0;

const check = (label: string, condition: boolean, detail: string): void => {
  console.log(`${condition ? 'PASS' : 'FAIL'} ${label} — ${detail}`);
  if (!condition) failures += 1;
};

const toxiproxy = async (method: string, path: string, body?: unknown): Promise<unknown> => {
  const res = await fetch(`${TOXIPROXY}${path}`, {
    method,
    headers: {
      // toxiproxy 2.9.0 rejects the default undici user agent.
      'user-agent': 'toxiproxy-cli/2.9.0',
      ...(body ? { 'content-type': 'application/json' } : {}),
    },
    body: body ? JSON.stringify(body) : undefined,
  });
  if (!res.ok) throw new Error(`${method} ${path} -> ${res.status} ${await res.text()}`);
  return res.status === 204 ? null : res.json().catch(() => null);
};

const probe = async (phase: string, attempt: number, timeoutMs = 3000): Promise<Observation> => {
  const started = Date.now();
  let ok = false;
  let status: number | null = null;
  let error: string | null = null;
  try {
    const res = await resilientFetch(TARGET, undefined, {
      retries: 0,
      timeoutMs,
      breakerKey: BREAKER_KEY,
    });
    ok = res.ok;
    status = res.status;
  } catch (err) {
    error = err instanceof Error ? err.message : String(err);
  }
  const obs: Observation = {
    phase,
    attempt,
    ok,
    status,
    ms: Date.now() - started,
    breaker: breakerStatus(BREAKER_KEY),
    error,
  };
  observations.push(obs);
  console.log(
    `  ${phase} #${attempt}: ok=${obs.ok} status=${obs.status} ms=${obs.ms} breaker=${obs.breaker}${
      obs.error ? ` error="${obs.error}"` : ''
    }`,
  );
  return obs;
};

const main = async (): Promise<void> => {
  console.log(`toxiproxy=${TOXIPROXY} proxy=${PROXY} target=${TARGET}`);
  resetBreaker(BREAKER_KEY);

  // Phase 1: healthy downstream, breaker stays closed.
  console.log('\n[1] healthy baseline');
  const baseline = [await probe('healthy', 1), await probe('healthy', 2), await probe('healthy', 3)];
  check('baseline requests succeed', baseline.every((o) => o.ok && o.status === 200), '3x HTTP 200');
  check('breaker closed after successes', breakerStatus(BREAKER_KEY) === 'closed', breakerStatus(BREAKER_KEY));

  // Phase 2: downstream stops answering -> 5 consecutive failures open the breaker.
  console.log('\n[2] inject timeout toxic (downstream hang)');
  await toxiproxy('POST', `/proxies/${PROXY}/toxics`, { type: 'timeout', attributes: { timeout: 100 } });
  const failing: Observation[] = [];
  for (let i = 1; i <= 6; i += 1) failing.push(await probe('down', i, 800));
  check('every call during outage fails', failing.every((o) => !o.ok), `${failing.length}/${failing.length} failed`);
  check('breaker open after 5 failures', breakerStatus(BREAKER_KEY) === 'open', breakerStatus(BREAKER_KEY));

  // Phase 3: while open, calls must fail fast without touching the network.
  console.log('\n[3] fail-fast while open');
  const fast = await probe('open', 1, 3000);
  check('open breaker rejects without network call', fast.ms < 100, `${fast.ms}ms`);
  check('rejection names the breaker key', (fast.error ?? '').includes('circuit open'), fast.error ?? 'none');

  // Phase 4: remove the fault, wait out the open window -> half-open, then closed.
  console.log('\n[4] heal downstream, wait for half-open window');
  // unnamed toxics are auto-named "<type>_downstream" by toxiproxy.
  await toxiproxy('DELETE', `/proxies/${PROXY}/toxics/timeout_downstream`);
  const deadline = Date.now() + OPEN_DURATION_MS + 10_000;
  while (breakerStatus(BREAKER_KEY) !== 'half-open' && Date.now() < deadline) {
    await new Promise((r) => setTimeout(r, 1000));
  }
  check('breaker reaches half-open after open window', breakerStatus(BREAKER_KEY) === 'half-open', breakerStatus(BREAKER_KEY));

  const recovery = [await probe('recovering', 1), await probe('recovering', 2), await probe('recovering', 3)];
  check('half-open probes succeed', recovery.every((o) => o.ok), '3x HTTP 200');
  check('breaker closed after 2 half-open successes', breakerStatus(BREAKER_KEY) === 'closed', breakerStatus(BREAKER_KEY));

  console.log(`\nsummary: ${observations.length} observations, ${failures} failed assertions`);
  console.log(JSON.stringify(observations, null, 2));
  process.exit(failures === 0 ? 0 : 1);
};

main().catch((err) => {
  console.error('chaos drill error:', err);
  process.exit(1);
});
