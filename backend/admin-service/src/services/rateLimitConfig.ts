export type RateLimitUnit = 'requests' | 'seconds';

export interface RateLimitKeyBounds {
  min: number;
  max: number;
  default: number;
  label: string;
  unit: RateLimitUnit;
}

export interface RateLimitBoundsView {
  min: number;
  max: number;
  default: number;
  label: string;
  unit: RateLimitUnit;
}

export interface RateLimitPolicyConfig {
  limit: number;
  windowSeconds: number;
}

// Single source of truth for every rate_limit.* key in system_configs.
// Consumers clamp to these bounds as defense in depth, and the admin update
// path rejects values outside them before touching the database.
export const RATE_LIMIT_BOUNDS: Record<string, RateLimitKeyBounds> = {
  'rate_limit.global_ip.max': {
    min: 1, max: 10000, default: 100,
    label: 'Global per-IP requests', unit: 'requests',
  },
  'rate_limit.global_ip.window_seconds': {
    min: 10, max: 3600, default: 60,
    label: 'Global per-IP window', unit: 'seconds',
  },
  'rate_limit.auth_ip.max': {
    min: 1, max: 1000, default: 20,
    label: 'Auth endpoints per-IP attempts', unit: 'requests',
  },
  'rate_limit.auth_ip.window_seconds': {
    min: 10, max: 3600, default: 60,
    label: 'Auth per-IP window', unit: 'seconds',
  },
  'rate_limit.otp_send_ip.max': {
    min: 1, max: 100, default: 3,
    label: 'OTP send per-IP requests', unit: 'requests',
  },
  'rate_limit.otp_send_ip.window_seconds': {
    min: 30, max: 3600, default: 300,
    label: 'OTP send per-IP window', unit: 'seconds',
  },
  'rate_limit.otp_send_phone.max': {
    min: 1, max: 50, default: 3,
    label: 'OTP send per-phone requests', unit: 'requests',
  },
  'rate_limit.otp_send_phone.window_seconds': {
    min: 30, max: 3600, default: 300,
    label: 'OTP send per-phone window', unit: 'seconds',
  },
  'rate_limit.otp_verify_ip.max': {
    min: 1, max: 100, default: 5,
    label: 'OTP verify per-IP attempts', unit: 'requests',
  },
  'rate_limit.otp_verify_ip.window_seconds': {
    min: 60, max: 3600, default: 600,
    label: 'OTP verify per-IP window', unit: 'seconds',
  },
  'rate_limit.order_create.max': {
    min: 1, max: 1000, default: 50,
    label: 'Order creation per-user requests', unit: 'requests',
  },
  'rate_limit.order_create.window_seconds': {
    min: 30, max: 3600, default: 300,
    label: 'Order creation window', unit: 'seconds',
  },
  'rate_limit.pod_upload.max': {
    min: 1, max: 600, default: 60,
    label: 'POD upload requests per courier', unit: 'requests',
  },
  'rate_limit.pod_upload.window_seconds': {
    min: 10, max: 3600, default: 60,
    label: 'POD upload window', unit: 'seconds',
  },
  'rate_limit.ktp_upload.max': {
    min: 1, max: 100, default: 5,
    label: 'KTP upload requests per courier', unit: 'requests',
  },
  'rate_limit.ktp_upload.window_seconds': {
    min: 60, max: 3600, default: 600,
    label: 'KTP upload window', unit: 'seconds',
  },
  'rate_limit.public_tracking.max': {
    min: 1, max: 120, default: 20,
    label: 'Public tracking requests per IP', unit: 'requests',
  },
  'rate_limit.public_tracking.window_seconds': {
    min: 10, max: 3600, default: 60,
    label: 'Public tracking window', unit: 'seconds',
  },
};

export function isRateLimitConfigKey(key: string): boolean {
  return key.startsWith('rate_limit.');
}

export type ConfigValidationResult = { ok: true } | { ok: false; error: string };

export function validateSystemConfigUpdate(key: string, value: unknown): ConfigValidationResult {
  if (isRateLimitConfigKey(key)) {
    const bounds = RATE_LIMIT_BOUNDS[key];
    if (!bounds) {
      return { ok: false, error: `No bounds configured for rate limit key: ${key}` };
    }
    if (typeof value !== 'number' || !Number.isFinite(value) || !Number.isInteger(value)) {
      return {
        ok: false,
        error: `${key} must be an integer between ${bounds.min} and ${bounds.max}`,
      };
    }
    if (value < bounds.min || value > bounds.max) {
      return {
        ok: false,
        error: `${key} must be between ${bounds.min} and ${bounds.max} (got ${value})`,
      };
    }
    return { ok: true };
  }

  if (typeof value === 'number' && Number.isNaN(value)) {
    return { ok: false, error: 'Invalid config value: NaN' };
  }
  return { ok: true };
}

// Non-positive values mean "not configured" and fall back to the bounded
// default; positive out-of-range values clamp into the configured interval.
export function resolveRateLimitValue(key: string, raw: unknown): number {
  const bounds = RATE_LIMIT_BOUNDS[key];
  if (!bounds) return 1;
  let parsed: number;
  if (typeof raw === 'number') {
    parsed = raw;
  } else {
    const trimmed = String(raw ?? '').trim();
    if (!/^-?\d+$/.test(trimmed)) return bounds.default;
    parsed = Number(trimmed);
  }
  if (!Number.isFinite(parsed) || parsed <= 0) return bounds.default;
  return Math.min(bounds.max, Math.max(bounds.min, Math.trunc(parsed)));
}

export function attachRateLimitMetadata<T extends { key?: string }>(
  row: T,
): T & { bounds?: RateLimitBoundsView } {
  if (!row.key || !isRateLimitConfigKey(row.key)) return row;
  const bounds = RATE_LIMIT_BOUNDS[row.key];
  if (!bounds) return row;
  return {
    ...row,
    bounds: {
      min: bounds.min,
      max: bounds.max,
      default: bounds.default,
      label: bounds.label,
      unit: bounds.unit,
    },
  };
}

const formatAuditValue = (value: unknown): string => {
  if (value === undefined) return 'null';
  try {
    return JSON.stringify(value);
  } catch {
    return String(value);
  }
};

export function formatConfigAuditReason(key: string, oldValue: unknown, newValue: unknown): string {
  return `Updated system config: ${key} (${formatAuditValue(oldValue)} -> ${formatAuditValue(newValue)})`;
}
