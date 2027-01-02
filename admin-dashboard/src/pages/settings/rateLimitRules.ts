export interface RateLimitBoundsView {
  min: number;
  max: number;
  default: number;
  label: string;
  unit: 'requests' | 'seconds';
}

export interface RateLimitConfigRow {
  key: string;
  value?: unknown;
  description?: string | null;
  category?: string | null;
  bounds?: RateLimitBoundsView;
}

export const RATE_LIMIT_EDITOR_ROLES = ['super_admin', 'admin', 'ops_admin'];

export function canEditRateLimits(role?: string | null): boolean {
  return Boolean(role && RATE_LIMIT_EDITOR_ROLES.includes(role));
}

export function isRateLimitConfigKey(key: string): boolean {
  return key.startsWith('rate_limit.');
}

export function filterRateLimitConfigs(rows: RateLimitConfigRow[]): RateLimitConfigRow[] {
  return [...rows]
    .filter((row) => isRateLimitConfigKey(row.key))
    .sort((left, right) => left.key.localeCompare(right.key));
}

export function extractConfigNumber(value: unknown): number | null {
  if (typeof value === 'number') {
    return Number.isFinite(value) ? value : null;
  }
  if (typeof value !== 'string') return null;
  const trimmed = value.trim();
  if (!trimmed) return null;
  try {
    const parsed = JSON.parse(trimmed);
    if (typeof parsed === 'number' && Number.isFinite(parsed)) return parsed;
    if (typeof parsed === 'string' && /^-?\d+$/.test(parsed.trim())) {
      const nested = Number(parsed.trim());
      return Number.isFinite(nested) ? nested : null;
    }
  } catch {
    // Fall through to direct numeric parsing for plain strings.
  }
  if (!/^-?\d+$/.test(trimmed)) return null;
  const direct = Number(trimmed);
  return Number.isFinite(direct) ? direct : null;
}

export function formatConfigValue(value: unknown): string {
  const parsed = extractConfigNumber(value);
  return parsed === null ? '' : String(parsed);
}

export function rateLimitLabel(row: RateLimitConfigRow): string {
  const label = row.bounds?.label?.trim();
  return label || row.key;
}

export function rateLimitDescription(row: RateLimitConfigRow): string {
  const description = row.description?.trim();
  return description || `Configuration value for ${row.key}.`;
}

export function rateLimitBoundsText(bounds?: RateLimitBoundsView): string {
  if (!bounds) return 'Bounds unavailable';
  const unit = bounds.unit === 'seconds' ? 'seconds' : 'requests';
  return `Allowed range: ${bounds.min} to ${bounds.max} ${unit}`;
}

export function validateRateLimitInput(
  raw: string,
  bounds?: RateLimitBoundsView,
): { ok: true; value: number } | { ok: false; error: string } {
  const trimmed = raw.trim();
  if (!trimmed) return { ok: false, error: 'Enter a value.' };
  if (!/^-?\d+$/.test(trimmed)) return { ok: false, error: 'Enter a whole number.' };
  const value = Number(trimmed);
  if (!Number.isSafeInteger(value)) return { ok: false, error: 'Enter a whole number.' };
  if (bounds) {
    if (value < bounds.min || value > bounds.max) {
      return { ok: false, error: `Value must be between ${bounds.min} and ${bounds.max}.` };
    }
  } else if (value < 1) {
    return { ok: false, error: 'Value must be at least 1.' };
  }
  return { ok: true, value };
}
