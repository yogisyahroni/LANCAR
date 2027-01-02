import {
  RATE_LIMIT_BOUNDS,
  attachRateLimitMetadata,
  formatConfigAuditReason,
  resolveRateLimitValue,
  validateSystemConfigUpdate,
} from './rateLimitConfig';

const EXPECTED_KEYS = [
  'rate_limit.global_ip.max',
  'rate_limit.global_ip.window_seconds',
  'rate_limit.auth_ip.max',
  'rate_limit.auth_ip.window_seconds',
  'rate_limit.otp_send_ip.max',
  'rate_limit.otp_send_ip.window_seconds',
  'rate_limit.otp_send_phone.max',
  'rate_limit.otp_send_phone.window_seconds',
  'rate_limit.otp_verify_ip.max',
  'rate_limit.otp_verify_ip.window_seconds',
  'rate_limit.order_create.max',
  'rate_limit.order_create.window_seconds',
  'rate_limit.pod_upload.max',
  'rate_limit.pod_upload.window_seconds',
  'rate_limit.ktp_upload.max',
  'rate_limit.ktp_upload.window_seconds',
  'rate_limit.public_tracking.max',
  'rate_limit.public_tracking.window_seconds',
];

describe('rate limit config bounds', () => {
  it('defines explicit bounds and a valid default for every rate_limit key', () => {
    expect(Object.keys(RATE_LIMIT_BOUNDS).sort()).toEqual([...EXPECTED_KEYS].sort());
    for (const key of EXPECTED_KEYS) {
      const bounds = RATE_LIMIT_BOUNDS[key];
      expect(bounds.min).toBeGreaterThanOrEqual(1);
      expect(bounds.max).toBeGreaterThan(bounds.min);
      expect(bounds.default).toBeGreaterThanOrEqual(bounds.min);
      expect(bounds.default).toBeLessThanOrEqual(bounds.max);
      expect(bounds.label.length).toBeGreaterThan(0);
    }
  });

  it('rejects values below min, above max, zero, non-numeric and non-integer for every key', () => {
    for (const key of EXPECTED_KEYS) {
      const { min, max } = RATE_LIMIT_BOUNDS[key];
      for (const bad of [min - 1, 0, -5, max + 1, '100', 'abc', null, undefined, NaN, 1.5]) {
        const result = validateSystemConfigUpdate(key, bad);
        expect(result.ok).toBe(false);
        if (!result.ok) {
          expect(result.error).toContain('between');
          expect(result.error).toContain(String(min));
          expect(result.error).toContain(String(max));
        }
      }
    }
  });

  it('accepts boundary and interior values for rate_limit keys', () => {
    const key = 'rate_limit.public_tracking.max';
    const { min, max, default: fallback } = RATE_LIMIT_BOUNDS[key];
    for (const good of [min, fallback, max]) {
      expect(validateSystemConfigUpdate(key, good)).toEqual({ ok: true });
    }
  });

  it('rejects unknown rate_limit keys instead of allowing unbounded values', () => {
    const result = validateSystemConfigUpdate('rate_limit.unknown.max', 10);
    expect(result.ok).toBe(false);
  });

  it('keeps legacy non-rate-limit config validation', () => {
    expect(validateSystemConfigUpdate('platform_name', 'TEMBUS')).toEqual({ ok: true });
    expect(validateSystemConfigUpdate('platform_name', NaN).ok).toBe(false);
  });

  it('clamps runtime consumer values and falls back to default for zero or non-numeric', () => {
    const key = 'rate_limit.ktp_upload.max';
    const { min, max, default: fallback } = RATE_LIMIT_BOUNDS[key];
    expect(resolveRateLimitValue(key, 0)).toBe(fallback);
    expect(resolveRateLimitValue(key, -3)).toBe(fallback);
    expect(resolveRateLimitValue(key, 'abc')).toBe(fallback);
    expect(resolveRateLimitValue(key, max + 50)).toBe(max);
    expect(resolveRateLimitValue('rate_limit.ktp_upload.window_seconds', 1)).toBe(
      RATE_LIMIT_BOUNDS['rate_limit.ktp_upload.window_seconds'].min,
    );
    expect(resolveRateLimitValue(key, min)).toBe(min);
  });

  it('attaches bounds metadata only to rate_limit rows', () => {
    expect(attachRateLimitMetadata({ key: 'rate_limit.order_create.max', value: 50 })).toEqual({
      key: 'rate_limit.order_create.max',
      value: 50,
      bounds: RATE_LIMIT_BOUNDS['rate_limit.order_create.max'],
    });
    expect(attachRateLimitMetadata({ key: 'platform_name', value: 'X' })).toEqual({
      key: 'platform_name',
      value: 'X',
    });
  });

  it('formats audit reasons with old and new values', () => {
    expect(formatConfigAuditReason('rate_limit.order_create.max', 100, 50)).toContain('100 -> 50');
  });
});
