import { readDb } from './db';
import {
  RATE_LIMIT_BOUNDS,
  resolveRateLimitValue,
  type RateLimitPolicyConfig,
} from './services/rateLimitConfig';

const CACHE_TTL_MS = 5000;
const cache = new Map<string, { value: number; expiresAt: number }>();

export function clearRateLimitConfigCache(): void {
  cache.clear();
}

export async function readRateLimitNumber(key: string): Promise<number> {
  const bounds = RATE_LIMIT_BOUNDS[key];
  if (!bounds) return RATE_LIMIT_BOUNDS['rate_limit.public_tracking.max'].default;

  const cached = cache.get(key);
  if (cached && cached.expiresAt > Date.now()) return cached.value;

  try {
    if (!readDb || typeof readDb.query !== 'function') return bounds.default;
    const result = await readDb.query(
      `SELECT (value #>> '{}') AS value FROM system_configs WHERE key = $1 LIMIT 1`,
      [key],
    );
    const resolved = resolveRateLimitValue(key, result?.rows?.[0]?.value);
    cache.set(key, { value: resolved, expiresAt: Date.now() + CACHE_TTL_MS });
    return resolved;
  } catch (error) {
    // Config storage problems must not take down public or courier endpoints;
    // consumers fall back to the bounded default and recover on the next read.
    console.error('Rate limit config read error:', error);
    return bounds.default;
  }
}

export async function readRateLimitPolicy(prefix: string): Promise<RateLimitPolicyConfig> {
  const [limit, windowSeconds] = await Promise.all([
    readRateLimitNumber(`${prefix}.max`),
    readRateLimitNumber(`${prefix}.window_seconds`),
  ]);
  return { limit, windowSeconds };
}
