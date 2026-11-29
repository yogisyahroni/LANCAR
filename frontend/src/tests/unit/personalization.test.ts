import { beforeEach, describe, expect, it } from 'vitest';
import {
  clearPreferences,
  readPreferences,
  recommendMode,
  recordOrderMode,
  setPreferredMode,
  type PortalPreferences,
} from '@/lib/personalization';

const PREFS_KEY = 'tembus-portal-preferences';

function prefs(overrides: Partial<PortalPreferences> = {}): PortalPreferences {
  return { preferred_mode: null, recent_modes: [], ...overrides };
}

describe('personalization', () => {
  beforeEach(() => {
    window.localStorage.clear();
  });

  it('starts from defaults when nothing is stored', () => {
    expect(readPreferences()).toEqual(prefs());
  });

  it('round-trips an explicit preference', () => {
    setPreferredMode('ekspedisi');
    expect(readPreferences().preferred_mode).toBe('ekspedisi');

    setPreferredMode(null);
    expect(readPreferences().preferred_mode).toBeNull();
  });

  it('rejects a corrupt payload instead of throwing', () => {
    window.localStorage.setItem(PREFS_KEY, '{not json');
    expect(readPreferences()).toEqual(prefs());
  });

  it('drops unknown modes and non-array history', () => {
    window.localStorage.setItem(
      PREFS_KEY,
      JSON.stringify({ preferred_mode: 'drone', recent_modes: ['instan', 'rocket', 7, 'ekspedisi'] }),
    );
    expect(readPreferences()).toEqual(prefs({ recent_modes: ['instan', 'ekspedisi'] }));

    window.localStorage.setItem(PREFS_KEY, JSON.stringify({ preferred_mode: 'instan', recent_modes: 'instan' }));
    expect(readPreferences()).toEqual(prefs({ preferred_mode: 'instan' }));
  });

  it('caps the recorded history', () => {
    for (let index = 0; index < 25; index += 1) recordOrderMode('instan');
    expect(readPreferences().recent_modes).toHaveLength(20);
  });

  it('clears everything', () => {
    setPreferredMode('instan');
    recordOrderMode('instan');
    clearPreferences();
    expect(readPreferences()).toEqual(prefs());
  });

  describe('recommendMode', () => {
    it('prefers the explicit choice over history', () => {
      const result = recommendMode(prefs({ preferred_mode: 'ekspedisi', recent_modes: ['instan', 'instan', 'instan'] }));
      expect(result.mode).toBe('ekspedisi');
      expect(result.source).toBe('preference');
    });

    it('follows a strict majority in the order history', () => {
      const ekspedisi = recommendMode(prefs({ recent_modes: ['ekspedisi', 'ekspedisi', 'instan'] }));
      expect(ekspedisi).toMatchObject({ mode: 'ekspedisi', source: 'history' });
      expect(ekspedisi.reason).toBe('2 dari 3 order terakhirmu pakai mode ekspedisi.');

      const instan = recommendMode(prefs({ recent_modes: ['instan', 'instan', 'ekspedisi'] }));
      expect(instan).toMatchObject({ mode: 'instan', source: 'history' });
    });

    it('falls back to the default when history is too small or tied', () => {
      expect(recommendMode(prefs({ recent_modes: ['ekspedisi'] })).source).toBe('default');
      expect(recommendMode(prefs({ recent_modes: ['ekspedisi', 'instan'] })).source).toBe('default');
      expect(recommendMode(prefs()).mode).toBe('instan');
    });
  });
});
