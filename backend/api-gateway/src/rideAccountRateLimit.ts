import type { Request } from 'express';
import { ipKeyGenerator, rateLimit } from 'express-rate-limit';
import { resolveClientIpForRateLimit } from './rateLimitClientIp';
import { rateLimitStoreOptions } from './redisRateLimitStore';

/**
 * RH-021 lingkup butir 2 (paket 04): rate limit PER AKUN untuk jalur ride.
 *
 * Latar: limiter yang ada hanya berbasis IP (`generalLimiter`), sehingga satu
 * akun di belakang NAT/CGNAT berbagi kuota dengan pengguna lain, dan satu akun
 * yang berganti IP (seluler ↔ Wi-Fi) bisa melewati batasnya berkali-kali.
 * Ride punya pola burst alami (quote → create → cancel → SOS) dan endpoint
 * tulisnya mahal (pricing, dispatch), jadi butuh kuota per akun.
 *
 * Prinsip keamanan:
 * - Batas TIDAK PERNAH terbuka: nilai env yang tidak valid/<=0 jatuh ke default
 *   konservatif, bukan ke "tanpa batas".
 * - Kunci memakai `x-user-id` yang HANYA diisi gateway setelah verifikasi token
 *   (lihat `authenticateJWT` + `stripInternalIdentityHeaders`), jadi header
 *   kiriman klien tidak bisa dipakai untuk mengubah bucket.
 * - Permintaan tanpa identitas (endpoint publik pra-auth) memakai IP
 *   (IPv6-aware lewat `ipKeyGenerator`).
 * - Bucket terpisah dari limiter IP supaya kuota ride tidak saling memakan
 *   dengan lalu lintas lain.
 */

/** Batas default per akun per menit untuk permintaan yang menyentuh ride. */
export const DEFAULT_RIDE_ACCOUNT_LIMIT_PER_MINUTE = 60;

/** Batas atas yang masuk akal; nilai env di atas ini dipotong. */
export const MAX_RIDE_ACCOUNT_LIMIT_PER_MINUTE = 6_000;

/**
 * Path yang dihitung ke bucket akun ride. Daftar ini sengaja sempit: hanya
 * permintaan yang memicu pricing, dispatch, tulis order ride, atau aksi
 * keselamatan ride.
 */
const RIDE_EXACT_PATHS = new Set([
  '/api/v1/pricing/estimate',
  '/api/v1/ride/service-classes',
  '/api/v1/orders',
  '/api/v1/orders/status',
  '/api/v1/couriers/orders/accept',
  '/api/v1/couriers/sos/trigger',
  '/api/v1/couriers/sos/accept',
  '/api/v1/couriers/sos/arrive',
  '/api/v1/couriers/sos/report',
  '/api/v1/couriers/sos/tamper',
]);

const RIDE_ORDER_ACTION_PATTERN =
  /^\/api\/v1\/customer\/orders\/[^/]+\/(cancel|sos|safety-share|safety-incidents|rating)\/?$/;

const RIDE_READ_PATTERN = /^\/api\/v1\/ride(\/|$)/;

/** True bila request masuk hitungan kuota akun ride. */
export const isRideAccountScopedPath = (req: Pick<Request, 'path' | 'method'>): boolean => {
  if (req.method === 'OPTIONS') return false;
  const path = req.path;
  if (RIDE_EXACT_PATHS.has(path)) return true;
  if (RIDE_READ_PATTERN.test(path)) return true;
  return RIDE_ORDER_ACTION_PATTERN.test(path);
};

/**
 * Kunci bucket: akun terverifikasi bila ada, kalau tidak IP.
 * Dipisah sebagai fungsi murni supaya bisa diuji tanpa HTTP.
 */
export const rideAccountKey = (req: Request): string => {
  const rawUserId = req.headers['x-user-id'];
  const userId = Array.isArray(rawUserId) ? rawUserId[0] : rawUserId;
  const normalized = typeof userId === 'string' ? userId.trim() : '';
  if (normalized) return `user:${normalized.toLowerCase()}`;
  return `ip:${ipKeyGenerator(resolveClientIpForRateLimit(req))}`;
};

/** Batas efektif per menit, fail-safe terhadap env yang salah. */
export const resolveRideAccountLimitPerMinute = (
  raw = process.env.RIDE_ACCOUNT_RATE_LIMIT_PER_MINUTE,
): number => {
  const parsed = Number.parseInt(String(raw ?? ''), 10);
  if (!Number.isFinite(parsed) || parsed <= 0) return DEFAULT_RIDE_ACCOUNT_LIMIT_PER_MINUTE;
  return Math.min(parsed, MAX_RIDE_ACCOUNT_LIMIT_PER_MINUTE);
};

export const createRideAccountLimiter = (limitPerMinute = resolveRideAccountLimitPerMinute()) =>
  rateLimit({
    windowMs: 60 * 1000,
    max: limitPerMinute,
    keyGenerator: rideAccountKey,
    standardHeaders: true,
    legacyHeaders: false,
    // Limiter ini hanya menghitung lalu lintas ride; sisanya diteruskan tanpa
    // biaya supaya tidak terbentuk bucket kedua yang membayangi generalLimiter.
    skip: (req) => !isRideAccountScopedPath(req),
    message: {
      status: 'error',
      code: 'ERR_RIDE_RATE_LIMITED',
      message:
        'Terlalu banyak permintaan ride dari akun ini. Coba lagi sebentar lagi.',
    },
    ...rateLimitStoreOptions('ride-account', 60 * 1000),
  });
