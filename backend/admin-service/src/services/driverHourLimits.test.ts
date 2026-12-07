import {
  decideDutyToggle,
  resolveDriverHourLimits,
  adminOverrideOffline,
  openDriverOnlineSession,
  closeDriverOnlineSession,
} from './driverHourLimits';

// RH-014 unit tests: policy decisions, config parsing, session bookkeeping,
// and the admin-override audit trail. The SQL function driver_hour_limit_state
// itself is verified against a real PostgreSQL in the migration evidence.

describe('RH-014 driver hour limits', () => {
  describe('resolveDriverHourLimits', () => {
    it('uses conservative UNVERIFIED defaults when env is empty', () => {
      const limits = resolveDriverHourLimits({});
      expect(limits).toEqual({
        maxContinuousMinutes: 240,
        mandatoryBreakMinutes: 30,
        warnRatio: 0.8,
        unverifiedDefaults: true,
      });
    });

    it('accepts valid overrides and rejects nonsense values', () => {
      expect(resolveDriverHourLimits({ DRIVER_MAX_CONTINUOUS_MINUTES: '300', DRIVER_MANDATORY_BREAK_MINUTES: '45', DRIVER_HOUR_WARN_RATIO: '0.9' }))
        .toMatchObject({ maxContinuousMinutes: 300, mandatoryBreakMinutes: 45, warnRatio: 0.9 });
      expect(resolveDriverHourLimits({ DRIVER_MAX_CONTINUOUS_MINUTES: '-5' })).toMatchObject({ maxContinuousMinutes: 240 });
      expect(resolveDriverHourLimits({ DRIVER_HOUR_WARN_RATIO: '1.5' })).toMatchObject({ warnRatio: 0.8 });
      expect(resolveDriverHourLimits({ DRIVER_HOUR_WARN_RATIO: 'abc' })).toMatchObject({ warnRatio: 0.8 });
    });
  });

  describe('decideDutyToggle', () => {
    it('allows ok and active_trip_protected without warning', () => {
      expect(decideDutyToggle('ok')).toEqual({ allow: true, warn: false, state: 'ok' });
      expect(decideDutyToggle('active_trip_protected')).toEqual({ allow: true, warn: false, state: 'active_trip_protected' });
    });

    it('allows warning but flags it', () => {
      expect(decideDutyToggle('warning')).toEqual({ allow: true, warn: true, state: 'warning' });
    });

    it('blocks break_required with a specific code', () => {
      const decision = decideDutyToggle('break_required');
      expect(decision.allow).toBe(false);
      expect(decision).toMatchObject({ code: 'ERR_MANDATORY_BREAK_NOT_MET' });
    });

    it('blocks forced_offline and fails closed on unknown states', () => {
      const forced = decideDutyToggle('forced_offline');
      expect(forced.allow).toBe(false);
      expect(forced).toMatchObject({ code: 'ERR_HOURS_LIMIT_REACHED', state: 'forced_offline' });
      const unknown = decideDutyToggle('mystery' as never);
      expect(unknown.allow).toBe(false);
      expect(unknown).toMatchObject({ state: 'forced_offline' });
    });
  });

  describe('session bookkeeping', () => {
    it('supersedes a stale open session before opening a new one', async () => {
      const queries: Array<{ text: string; values: readonly unknown[] }> = [];
      const querier = {
        query: jest.fn(async (text: string, values?: readonly unknown[]) => {
          queries.push({ text, values: values ?? [] });
          return { rows: [], rowCount: 0 };
        }),
      };
      await openDriverOnlineSession('11111111-1111-4111-8111-111111111111', querier as never);
      expect(queries).toHaveLength(2);
      expect(queries[0].text).toContain("end_reason = 'session_superseded'");
      expect(queries[1].text).toContain('INSERT INTO driver_online_sessions');
    });

    it('closes the open session with the given reason and returns minutes', async () => {
      const querier = {
        query: jest.fn(async () => ({ rows: [{ minutes_online: 155 }], rowCount: 1 })),
      };
      const minutes = await closeDriverOnlineSession('11111111-1111-4111-8111-111111111111', 'manual_offline', querier as never);
      expect(minutes).toBe(155);
      expect(querier.query).toHaveBeenCalledWith(
        expect.stringContaining("end_reason = $2"),
        expect.arrayContaining(['11111111-1111-4111-8111-111111111111', 'manual_offline']),
      );
    });

    it('returns null when no session was open', async () => {
      const querier = { query: jest.fn(async () => ({ rows: [], rowCount: 0 })) };
      const minutes = await closeDriverOnlineSession('11111111-1111-4111-8111-111111111111', 'forced_offline', querier as never);
      expect(minutes).toBeNull();
    });
  });

  describe('adminOverrideOffline', () => {
    const courierId = '11111111-1111-4111-8111-111111111111';
    const adminId = '22222222-2222-4222-8222-222222222222';

    it('refuses to override without a reason', async () => {
      const querier = { query: jest.fn() };
      await expect(adminOverrideOffline(courierId, adminId, '   ', querier as never)).rejects.toThrow('non-empty reason');
      expect(querier.query).not.toHaveBeenCalled();
    });

    it('closes the session and writes who, when, and why to audit_logs', async () => {
      const queries: Array<{ text: string; values: readonly unknown[] }> = [];
      const querier = {
        query: jest.fn(async (text: string, values?: readonly unknown[]) => {
          queries.push({ text, values: values ?? [] });
          return text.includes('UPDATE driver_online_sessions')
            ? { rows: [{ minutes_online: 261 }], rowCount: 1 }
            : { rows: [], rowCount: 1 };
        }),
      };
      const result = await adminOverrideOffline(courierId, adminId, 'kelelahan terdeteksi ops', querier as never);
      expect(result).toEqual({ closed: true, minutes_online: 261 });
      const audit = queries.find((q) => q.text.includes('audit_logs'));
      expect(audit).toBeDefined();
      expect(audit!.values[0]).toBe(adminId);
      expect(audit!.values[1]).toBe(courierId);
      expect(JSON.parse(String(audit!.values[2]))).toEqual({
        reason: 'kelelahan terdeteksi ops',
        closed: true,
        minutes_online: 261,
      });
      expect(queries.find((q) => q.text.includes('driver_online_sessions'))!.values[1]).toBe('admin_override');
    });
  });
});
