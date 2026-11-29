/**
 * Client-side personalization for the customer portal.
 *
 * `GET /customer/profile` returns identity, wallet and default pickup address
 * only, and it is the server's source of truth for delivery and billing. Portal
 * preferences are presentation hints, so they stay in `localStorage` next to
 * the offline queue instead of becoming a second profile record. A corrupt or
 * foreign payload falls back to defaults and can never block an order.
 */

export type PortalMode = 'instan' | 'ekspedisi';

export interface PortalPreferences {
  /** Explicit choice from the mode toggle. `null` means "follow the recommendation". */
  preferred_mode: PortalMode | null;
  /** Modes of orders the customer actually placed, newest last. */
  recent_modes: PortalMode[];
}

export interface ModeRecommendation {
  mode: PortalMode;
  reason: string;
  source: 'preference' | 'history' | 'default';
}

const PREFS_KEY = 'tembus-portal-preferences';
const MAX_HISTORY = 20;
const MODES: readonly PortalMode[] = ['instan', 'ekspedisi'];

export const DEFAULT_PREFERENCES: PortalPreferences = { preferred_mode: null, recent_modes: [] };

export const PORTAL_MODE_LABEL: Record<PortalMode, string> = {
  instan: 'Instan',
  ekspedisi: 'Ekspedisi',
};

function isMode(value: unknown): value is PortalMode {
  return MODES.includes(value as PortalMode);
}

function storage(): Storage | null {
  try {
    if (typeof window === 'undefined') return null;
    return window.localStorage;
  } catch {
    return null;
  }
}

export function readPreferences(): PortalPreferences {
  const store = storage();
  if (!store) return { ...DEFAULT_PREFERENCES };
  try {
    const parsed = JSON.parse(store.getItem(PREFS_KEY) || 'null') as unknown;
    if (!parsed || typeof parsed !== 'object') return { ...DEFAULT_PREFERENCES };
    const entry = parsed as Record<string, unknown>;
    return {
      preferred_mode: isMode(entry.preferred_mode) ? entry.preferred_mode : null,
      recent_modes: Array.isArray(entry.recent_modes)
        ? entry.recent_modes.filter(isMode).slice(-MAX_HISTORY)
        : [],
    };
  } catch {
    return { ...DEFAULT_PREFERENCES };
  }
}

function writePreferences(next: PortalPreferences): PortalPreferences {
  const store = storage();
  if (!store) return next;
  try {
    store.setItem(PREFS_KEY, JSON.stringify(next));
  } catch {
    // Quota or private mode: the value applies for this page only.
  }
  return next;
}

/** Persists the customer's explicit choice, or clears it with `null`. */
export function setPreferredMode(mode: PortalMode | null): PortalPreferences {
  const current = readPreferences();
  return writePreferences({ ...current, preferred_mode: mode });
}

/** Appends one placed order so the history rule has real input. */
export function recordOrderMode(mode: PortalMode): PortalPreferences {
  const current = readPreferences();
  return writePreferences({
    ...current,
    recent_modes: [...current.recent_modes, mode].slice(-MAX_HISTORY),
  });
}

export function clearPreferences(): void {
  const store = storage();
  if (!store) return;
  try {
    store.removeItem(PREFS_KEY);
  } catch {
    // Nothing to clean up when storage is unavailable.
  }
}

/**
 * Rule-based recommendation. Rules run in order and the first match wins:
 * explicit preference, then a strict majority over the last orders placed,
 * then the instant default.
 */
export function recommendMode(prefs: PortalPreferences = readPreferences()): ModeRecommendation {
  if (prefs.preferred_mode) {
    return {
      mode: prefs.preferred_mode,
      source: 'preference',
      reason: 'Sesuai mode yang kamu simpan terakhir.',
    };
  }

  const total = prefs.recent_modes.length;
  const ekspedisi = prefs.recent_modes.filter((mode) => mode === 'ekspedisi').length;
  const instan = total - ekspedisi;

  if (total >= 2 && ekspedisi !== instan) {
    const mode: PortalMode = ekspedisi > instan ? 'ekspedisi' : 'instan';
    return {
      mode,
      source: 'history',
      reason: `${Math.max(ekspedisi, instan)} dari ${total} order terakhirmu pakai mode ${PORTAL_MODE_LABEL[mode].toLowerCase()}.`,
    };
  }

  return {
    mode: 'instan',
    source: 'default',
    reason: 'Mode instan paling cepat untuk paket harian.',
  };
}
