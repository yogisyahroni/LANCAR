import {
  evaluateFeatureFlag,
  isHighBlastRadiusFlag,
  isProtectedFeatureFlag,
  validateFeatureFlagChangeGovernance,
} from './featureFlagEvaluator';

describe('feature flag evaluator', () => {
  const baseContext = {
    actorId: 'customer-123',
    clientType: 'customer' as const,
    appVersionCode: 12,
    marketCode: 'id-jk',
    cityCode: 'jakarta-selatan',
    cohort: 'beta',
    capabilities: ['orders', 'food'],
  };

  it('supports on/off and bounded targeting conditions', () => {
    expect(evaluateFeatureFlag({ key: 'food', is_enabled: true, evaluation_revision: 7, config: {
      mode: 'on', market_codes: ['ID-JK'], city_codes: ['JAKARTA-SELATAN'], cohorts: ['beta'],
      min_app_version_code: 10, required_capabilities: ['food'], variant: 'v2',
    } }, baseContext)).toEqual({
      enabled: true, variant: 'v2', evaluationRevision: 7, reason: 'enabled',
    });
    expect(evaluateFeatureFlag({ key: 'food', is_enabled: true, config: { mode: 'off' } }, baseContext).enabled).toBe(false);
    expect(evaluateFeatureFlag({ key: 'food', is_enabled: true, config: { mode: 'on', cities: ['bandung'] } }, baseContext).reason).toBe('city_mismatch');
  });

  it('uses a stable actor bucket for percentage rollout and fails closed anonymously', () => {
    const flag = { key: 'experiment', is_enabled: true, evaluation_revision: 3, config: { rollout_pct: 50 } };
    const first = evaluateFeatureFlag(flag, baseContext);
    expect(evaluateFeatureFlag(flag, baseContext)).toEqual(first);
    expect(evaluateFeatureFlag(flag, { ...baseContext, actorId: null }).reason).toBe('actor_required_for_rollout');
  });

  it('distributes percentage rollout evenly and deterministically across actors', () => {
    const actors = Array.from({ length: 4000 }, (_unused, index) => `customer-${index}`);
    const included = (flagKey: string, rolloutPct: number) => {
      const flag = { key: flagKey, is_enabled: true, evaluation_revision: 1, config: { mode: 'percentage', rollout_pct: rolloutPct } };
      return actors.filter((actorId) => evaluateFeatureFlag(flag, { ...baseContext, actorId }).enabled);
    };

    const quarter = included('experiment_rollout', 25);
    const half = included('experiment_rollout', 50);
    expect(quarter.length / actors.length).toBeGreaterThan(0.22);
    expect(quarter.length / actors.length).toBeLessThan(0.28);
    expect(half.length / actors.length).toBeGreaterThan(0.47);
    expect(half.length / actors.length).toBeLessThan(0.53);

    // Same actor set, same flag, same bucket on every evaluation.
    expect(included('experiment_rollout', 50)).toEqual(half);
    // Rollout is monotonic: everyone in 25% is also in 50%.
    expect(quarter.every((actorId) => half.includes(actorId))).toBe(true);
    // Two different flags bucketed independently (not one global bucket).
    expect(included('experiment_other', 50).length).toBeGreaterThan(0.4);
    expect(included('experiment_other', 50)).not.toEqual(half);

    expect(included('experiment_off', 0)).toHaveLength(0);
    expect(included('experiment_all', 100)).toHaveLength(actors.length);
  });

  it('fails closed for anonymous and invalid rollout configuration', () => {
    const flag = (config: Record<string, unknown>) => ({ key: 'rollout', is_enabled: true, config });
    expect(evaluateFeatureFlag(flag({ mode: 'percentage', rollout_pct: 25 }), {}).reason).toBe('actor_required_for_rollout');
    expect(evaluateFeatureFlag(flag({ mode: 'percentage', rollout_pct: 101 }), baseContext).reason).toBe('invalid_rollout');
    expect(evaluateFeatureFlag(flag({ mode: 'percentage', rollout_pct: -1 }), baseContext).reason).toBe('invalid_rollout');
    expect(evaluateFeatureFlag(flag({ mode: 'percentage', rollout_pct: 'abc' }), baseContext).reason).toBe('invalid_rollout');
    expect(evaluateFeatureFlag(flag({ mode: 'sometimes' }), baseContext).reason).toBe('invalid_mode');
  });

  it('identifies protected/high-blast flags', () => {
    expect(isProtectedFeatureFlag({ key: 'require_payment_gateway', category: 'feature' })).toBe(true);
    expect(isProtectedFeatureFlag({ key: 'experience.new_order_gate.food_delivery.id-jk.all', category: 'experience_kill_switch' })).toBe(true);
    expect(isHighBlastRadiusFlag({ key: 'marketing_banner', category: 'feature', config: { high_blast_radius: true }, require_checklist: false })).toBe(true);
    expect(isHighBlastRadiusFlag({ key: 'safe_banner', category: 'feature', config: {}, require_checklist: false })).toBe(false);
  });

  it('requires elevated approval and a rollback plan for high-blast changes', () => {
    const flag = { key: 'pricing_override', category: 'pricing', config: {}, require_checklist: false };
    expect(validateFeatureFlagChangeGovernance(flag, 'ops_admin', 'disable and monitor')).toEqual({
      allowed: false,
      statusCode: 403,
      error: 'High-blast-radius flags require super_admin or ops_security approval',
    });
    expect(validateFeatureFlagChangeGovernance(flag, 'super_admin', 'too short')).toEqual({
      allowed: false,
      statusCode: 400,
      error: 'Rollback plan must be at least 20 characters for high-blast-radius flags',
    });
    expect(validateFeatureFlagChangeGovernance(flag, 'ops_security', 'disable, verify recovery, monitor')).toEqual({ allowed: true });
    expect(validateFeatureFlagChangeGovernance({ key: 'safe_banner', category: 'feature', config: {}, require_checklist: false }, 'ops_admin', null)).toEqual({ allowed: true });
  });
});
