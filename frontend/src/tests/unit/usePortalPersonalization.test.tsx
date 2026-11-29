import { act, renderHook } from '@testing-library/react';
import { beforeEach, describe, expect, it } from 'vitest';
import { usePortalPersonalization } from '@/hooks/usePortalPersonalization';
import { recordOrderMode } from '@/lib/personalization';

describe('usePortalPersonalization', () => {
  beforeEach(() => {
    window.localStorage.clear();
  });

  it('applies the stored preference after mount', () => {
    window.localStorage.setItem(
      'tembus-portal-preferences',
      JSON.stringify({ preferred_mode: 'ekspedisi', recent_modes: [] }),
    );

    const { result } = renderHook(() => usePortalPersonalization());

    expect(result.current.recommendation.mode).toBe('ekspedisi');
    expect(result.current.recommendation.source).toBe('preference');
  });

  it('persists an explicit choice and can hand control back to the rules', () => {
    recordOrderMode('ekspedisi');
    recordOrderMode('ekspedisi');

    const { result } = renderHook(() => usePortalPersonalization());

    expect(result.current.recommendation.source).toBe('history');

    act(() => result.current.chooseMode('instan'));
    expect(result.current.preferences.preferred_mode).toBe('instan');
    expect(result.current.recommendation.mode).toBe('instan');

    act(() => result.current.chooseMode(null));
    expect(result.current.preferences.preferred_mode).toBeNull();
    expect(result.current.recommendation.source).toBe('history');
    expect(result.current.recommendation.mode).toBe('ekspedisi');
  });
});
