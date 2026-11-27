import {
  buildExperimentAnalysis,
  inverseNormal,
  normalCdf,
  sampleSizePerVariant,
  twoProportionTest,
} from './experimentAnalysis';

describe('experiment analysis statistics', () => {
  it('inverts the normal CDF accurately enough for planning', () => {
    expect(inverseNormal(0.975)).toBeCloseTo(1.959964, 5);
    expect(inverseNormal(0.8)).toBeCloseTo(0.841621, 5);
    expect(normalCdf(0)).toBeCloseTo(0.5, 7);
    expect(normalCdf(-1.959964)).toBeCloseTo(0.025, 5);
  });

  it('calculates a sample size per variant that shrinks with a larger effect', () => {
    const plan = sampleSizePerVariant({ baseline_rate: 0.1, minimum_detectable_effect: 0.02 });
    expect(plan.per_variant).toBeGreaterThanOrEqual(3840);
    expect(plan.per_variant).toBeLessThanOrEqual(3843);
    expect(plan.total).toBe(plan.per_variant * 2);

    const largerEffect = sampleSizePerVariant({ baseline_rate: 0.1, minimum_detectable_effect: 0.04 });
    expect(largerEffect.per_variant).toBeLessThan(plan.per_variant);

    const morePower = sampleSizePerVariant({ baseline_rate: 0.1, minimum_detectable_effect: 0.02, power: 0.9 });
    expect(morePower.per_variant).toBeGreaterThan(plan.per_variant);
  });

  it('rejects impossible planning inputs instead of returning a fake number', () => {
    expect(() => sampleSizePerVariant({ baseline_rate: 0, minimum_detectable_effect: 0.02 })).toThrow();
    expect(() => sampleSizePerVariant({ baseline_rate: 0.99, minimum_detectable_effect: 0.02 })).toThrow();
    expect(() => sampleSizePerVariant({ baseline_rate: 0.1, minimum_detectable_effect: 0 })).toThrow();
  });

  it('does not call a 10% vs 11% difference significant at 5000 visitors per variant', () => {
    const result = twoProportionTest({ visitors: 5000, conversions: 500 }, { visitors: 5000, conversions: 550 }, 'control', 'treatment');
    expect(result.insufficient_data).toBe(false);
    expect(result.control_rate).toBeCloseTo(0.1, 6);
    expect(result.treatment_rate).toBeCloseTo(0.11, 6);
    expect(result.absolute_lift).toBeCloseTo(0.01, 6);
    expect(result.relative_lift).toBeCloseTo(0.1, 6);
    expect(result.significant).toBe(false);
    expect(result.p_value as number).toBeGreaterThan(0.05);
    expect(result.confidence_interval?.[0] as number).toBeLessThan(0);
    expect(result.confidence_interval?.[1] as number).toBeGreaterThan(0);
    expect(result.chi_square).toBeCloseTo((result.z_score as number) ** 2, 9);
  });

  it('detects a real lift and excludes zero from the interval', () => {
    const result = twoProportionTest({ visitors: 5000, conversions: 400 }, { visitors: 5000, conversions: 550 }, 'control', 'treatment');
    expect(result.significant).toBe(true);
    expect(result.p_value as number).toBeLessThan(0.00001);
    expect(result.confidence_interval?.[0] as number).toBeGreaterThan(0);
    expect(result.relative_lift as number).toBeGreaterThan(0.3);
  });

  it('fails closed when a variant has no exposures yet', () => {
    const result = twoProportionTest({ visitors: 0, conversions: 0 }, { visitors: 10, conversions: 1 });
    expect(result.insufficient_data).toBe(true);
    expect(result.p_value).toBeNull();
    expect(result.significant).toBe(false);
  });

  it('builds a readout from assignment and exposure rows', async () => {
    const query = jest.fn()
      .mockResolvedValueOnce({
        rows: [{
          id: 'exp-1', key: 'food_home_layout_v1', name: 'Food home layout v1', status: 'running',
          variants: [{ key: 'control' }, { key: 'treatment' }],
        }],
      })
      .mockResolvedValueOnce({ rows: [{ variant: 'control', count: 6000 }, { variant: 'treatment', count: 6000 }] })
      .mockResolvedValueOnce({
        rows: [
          { variant: 'control', exposure_type: 'seen', count: 5000 },
          { variant: 'control', exposure_type: 'used', count: 400 },
          { variant: 'treatment', exposure_type: 'seen', count: 5000 },
          { variant: 'treatment', exposure_type: 'used', count: 550 },
        ],
      });

    const analysis = await buildExperimentAnalysis(query, 'food_home_layout_v1');
    expect(analysis?.key).toBe('food_home_layout_v1');
    expect(analysis?.variants).toEqual([
      { variant: 'control', assignments: 6000, seen: 5000, used: 400, conversion_rate: 0.08 },
      { variant: 'treatment', assignments: 6000, seen: 5000, used: 550, conversion_rate: 0.11 },
    ]);
    expect(analysis?.comparisons).toHaveLength(1);
    expect(analysis?.comparisons[0].significant).toBe(true);
    expect(analysis?.sample_size.reached).toBe(true);
    expect(analysis?.sample_size.per_variant_required).toBeGreaterThan(0);
  });

  it('returns null for an unknown experiment key', async () => {
    const query = jest.fn().mockResolvedValueOnce({ rows: [] });
    await expect(buildExperimentAnalysis(query, 'missing')).resolves.toBeNull();
  });
});
