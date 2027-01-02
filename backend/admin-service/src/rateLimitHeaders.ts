import type { Response } from 'express';
import { redis } from './redis';

export async function resolveRetryAfterSeconds(
  redisKey: string,
  fallbackWindowSeconds: number,
): Promise<number> {
  const fallback = Math.max(1, Math.ceil(fallbackWindowSeconds));
  try {
    const ttl = await redis.ttl(redisKey);
    if (Number.isFinite(ttl) && ttl > 0) {
      return Math.max(1, Math.ceil(ttl));
    }
  } catch {
    // Redis failure falls back to the configured window length.
  }
  return fallback;
}

export function setRateLimitHeaders(
  res: Response,
  limit: number,
  remaining: number,
  retryAfterSeconds?: number,
): void {
  res.setHeader('X-RateLimit-Limit', String(limit));
  res.setHeader('X-RateLimit-Remaining', String(Math.max(0, remaining)));
  if (retryAfterSeconds !== undefined) {
    res.setHeader('Retry-After', String(Math.max(1, Math.ceil(retryAfterSeconds))));
  }
}
