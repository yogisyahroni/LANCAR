'use client';

import { useCallback, useEffect, useState } from 'react';
import {
  DEFAULT_PREFERENCES,
  readPreferences,
  recommendMode,
  setPreferredMode,
  type ModeRecommendation,
  type PortalMode,
  type PortalPreferences,
} from '@/lib/personalization';

export interface PortalPersonalization {
  preferences: PortalPreferences;
  recommendation: ModeRecommendation;
  chooseMode: (mode: PortalMode | null) => void;
}

/**
 * Preferences live in `localStorage`, so they are read after mount. Until then
 * the default recommendation renders, which is the same output an empty store
 * produces.
 */
export function usePortalPersonalization(): PortalPersonalization {
  const [preferences, setPreferences] = useState<PortalPreferences>(DEFAULT_PREFERENCES);

  useEffect(() => {
    setPreferences(readPreferences());
  }, []);

  const chooseMode = useCallback((mode: PortalMode | null) => {
    setPreferences(setPreferredMode(mode));
  }, []);

  return { preferences, recommendation: recommendMode(preferences), chooseMode };
}
