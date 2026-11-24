export const PROBE_TIMEOUT_MS = Number(process.env.HEALTH_PROBE_TIMEOUT_MS || 3000);

// A dependency client can hang instead of failing: ioredis queues commands while
// it reconnects, so redis.ping() never settles and /health itself becomes
// unavailable. Every health probe is bounded for that reason.
export const probeWithTimeout = async <T>(
  probe: () => Promise<T>,
  timeoutMs: number = PROBE_TIMEOUT_MS,
): Promise<T> => {
  let timer: NodeJS.Timeout | undefined;
  try {
    return await Promise.race([
      probe(),
      new Promise<T>((_resolve, reject) => {
        timer = setTimeout(() => reject(new Error(`probe timed out after ${timeoutMs}ms`)), timeoutMs);
        timer.unref?.();
      }),
    ]);
  } finally {
    if (timer) clearTimeout(timer);
  }
};
