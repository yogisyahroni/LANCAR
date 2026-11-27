// Two-proportion statistics for experiment readouts. Kept pure so the numbers
// on the dashboard can be reproduced without the HTTP layer or a database.
//
// Metric definition: an experiment visitor is an assignment with at least one
// `seen` exposure, and a conversion is an assignment with a `used` exposure.
// Both are written by order-service, so the readout never computes conversion
// from client-side counters.

export type ProportionSample = { visitors: number; conversions: number };

export type SampleSizeInput = {
  baseline_rate: number;
  minimum_detectable_effect: number;
  alpha?: number;
  power?: number;
};

export type SampleSizeResult = {
  per_variant: number;
  total: number;
  baseline_rate: number;
  treatment_rate: number;
  minimum_detectable_effect: number;
  alpha: number;
  power: number;
};

export type ComparisonResult = {
  metric: 'used_per_seen';
  control: string;
  treatment: string;
  control_rate: number | null;
  treatment_rate: number | null;
  absolute_lift: number | null;
  relative_lift: number | null;
  z_score: number | null;
  chi_square: number | null;
  p_value: number | null;
  confidence_interval: [number, number] | null;
  alpha: number;
  significant: boolean;
  insufficient_data: boolean;
};

export type VariantReadout = {
  variant: string;
  assignments: number;
  seen: number;
  used: number;
  conversion_rate: number | null;
};

export type ExperimentAnalysis = {
  key: string;
  name: string;
  status: string;
  generated_at: string;
  variants: VariantReadout[];
  comparisons: ComparisonResult[];
  sample_size: {
    baseline_rate: number | null;
    observed_effect: number | null;
    per_variant_required: number | null;
    total_required: number | null;
    current_total: number;
    reached: boolean;
  };
};

const ERF_T = (x: number): number => {
  // Abramowitz & Stegun 7.1.26, |error| < 1.5e-7.
  const t = 1 / (1 + 0.3275911 * Math.abs(x));
  const poly = (((1.061405429 * t - 1.453152027) * t + 1.421413741) * t - 0.284496736) * t + 0.254829592;
  return 1 - poly * t * Math.exp(-x * x);
};

export const normalCdf = (value: number): number => {
  if (!Number.isFinite(value)) return value > 0 ? 1 : 0;
  const erf = ERF_T(value / Math.SQRT2);
  return value >= 0 ? 0.5 * (1 + erf) : 0.5 * (1 - erf);
};

// Bisection is boring on purpose: one small loop, no coefficient tables.
export const inverseNormal = (probability: number): number => {
  if (!(probability > 0 && probability < 1)) throw new Error('probability must be between 0 and 1');
  let low = -10;
  let high = 10;
  for (let i = 0; i < 120; i += 1) {
    const mid = (low + high) / 2;
    if (normalCdf(mid) < probability) low = mid;
    else high = mid;
  }
  return (low + high) / 2;
};

const requireUnitInterval = (value: number, field: string): void => {
  if (!Number.isFinite(value) || value <= 0 || value >= 1) throw new Error(`${field} must be between 0 and 1`);
};

export const sampleSizePerVariant = (input: SampleSizeInput): SampleSizeResult => {
  const baseline = Number(input.baseline_rate);
  const effect = Number(input.minimum_detectable_effect);
  const alpha = input.alpha === undefined ? 0.05 : Number(input.alpha);
  const power = input.power === undefined ? 0.8 : Number(input.power);
  requireUnitInterval(baseline, 'baseline_rate');
  requireUnitInterval(alpha, 'alpha');
  requireUnitInterval(power, 'power');
  if (!Number.isFinite(effect) || effect <= 0) throw new Error('minimum_detectable_effect must be greater than 0');
  const treatment = baseline + effect;
  if (treatment >= 1) throw new Error('baseline_rate + minimum_detectable_effect must stay below 1');

  const zAlpha = inverseNormal(1 - alpha / 2);
  const zBeta = inverseNormal(power);
  const pooled = (baseline + treatment) / 2;
  const numerator = zAlpha * Math.sqrt(2 * pooled * (1 - pooled))
    + zBeta * Math.sqrt(baseline * (1 - baseline) + treatment * (1 - treatment));
  const perVariant = Math.ceil((numerator * numerator) / (effect * effect));

  return {
    per_variant: perVariant,
    total: perVariant * 2,
    baseline_rate: baseline,
    treatment_rate: treatment,
    minimum_detectable_effect: effect,
    alpha,
    power,
  };
};

const rate = (sample: ProportionSample): number | null => {
  if (!Number.isFinite(sample.visitors) || sample.visitors <= 0) return null;
  return Math.min(1, Math.max(0, sample.conversions / sample.visitors));
};

export const twoProportionTest = (
  controlSample: ProportionSample,
  treatmentSample: ProportionSample,
  controlKey = 'control',
  treatmentKey = 'treatment',
  alpha = 0.05,
): ComparisonResult => {
  requireUnitInterval(alpha, 'alpha');
  const controlRate = rate(controlSample);
  const treatmentRate = rate(treatmentSample);
  const insufficient = controlRate === null || treatmentRate === null
    || controlSample.conversions > controlSample.visitors
    || treatmentSample.conversions > treatmentSample.visitors;

  if (insufficient) {
    return {
      metric: 'used_per_seen',
      control: controlKey,
      treatment: treatmentKey,
      control_rate: controlRate,
      treatment_rate: treatmentRate,
      absolute_lift: null,
      relative_lift: null,
      z_score: null,
      chi_square: null,
      p_value: null,
      confidence_interval: null,
      alpha,
      significant: false,
      insufficient_data: true,
    };
  }

  const n1 = controlSample.visitors;
  const n2 = treatmentSample.visitors;
  const pooled = (controlSample.conversions + treatmentSample.conversions) / (n1 + n2);
  const standardError = Math.sqrt(pooled * (1 - pooled) * (1 / n1 + 1 / n2));
  const difference = treatmentRate - controlRate;
  const zScore = standardError === 0 ? 0 : difference / standardError;
  const pValue = standardError === 0 ? 1 : 2 * (1 - normalCdf(Math.abs(zScore)));
  const zCritical = inverseNormal(1 - alpha / 2);
  const unpooled = Math.sqrt(
    (controlRate * (1 - controlRate)) / n1 + (treatmentRate * (1 - treatmentRate)) / n2,
  );
  const margin = zCritical * unpooled;

  return {
    metric: 'used_per_seen',
    control: controlKey,
    treatment: treatmentKey,
    control_rate: controlRate,
    treatment_rate: treatmentRate,
    absolute_lift: difference,
    relative_lift: controlRate === 0 ? null : difference / controlRate,
    z_score: zScore,
    chi_square: zScore * zScore,
    p_value: pValue,
    confidence_interval: [difference - margin, difference + margin],
    alpha,
    significant: pValue < alpha,
    insufficient_data: false,
  };
};

const countVariants = (rows: Array<Record<string, any>>, field: string): Map<string, number> => {
  const counts = new Map<string, number>();
  for (const row of rows) {
    const key = String(row[field] ?? '');
    if (!key) continue;
    counts.set(key, (counts.get(key) ?? 0) + Number(row.count ?? 0));
  }
  return counts;
};

export const buildExperimentAnalysis = async (
  query: (text: string, values?: unknown[]) => Promise<{ rows: any[] }>,
  key: string,
  alpha = 0.05,
): Promise<ExperimentAnalysis | null> => {
  const experiment = await query(
    'SELECT id, key, name, status, variants FROM experiments WHERE key = $1',
    [key],
  );
  const row = experiment.rows[0];
  if (!row) return null;

  const [assignmentResult, exposureResult] = await Promise.all([
    query(
      'SELECT variant, COUNT(*)::int AS count FROM experiment_assignments WHERE experiment_id = $1 GROUP BY variant',
      [row.id],
    ),
    query(
      `SELECT a.variant, x.exposure_type, COUNT(*)::int AS count
         FROM experiment_exposures x
         JOIN experiment_assignments a ON a.id = x.assignment_id
        WHERE x.experiment_id = $1
        GROUP BY a.variant, x.exposure_type`,
      [row.id],
    ),
  ]);

  const assignments = countVariants(assignmentResult.rows, 'variant');
  const seen = new Map<string, number>();
  const used = new Map<string, number>();
  for (const exposure of exposureResult.rows) {
    const target = exposure.exposure_type === 'used' ? used : seen;
    const variant = String(exposure.variant ?? '');
    target.set(variant, (target.get(variant) ?? 0) + Number(exposure.count ?? 0));
  }

  const configured: string[] = Array.isArray(row.variants)
    ? row.variants.map((variant: any) => String(variant?.key ?? '')).filter(Boolean)
    : [];
  const known = new Set<string>([...configured, ...assignments.keys()]);

  const variants: VariantReadout[] = [...known].map((variant) => {
    const visitors = seen.get(variant) ?? 0;
    const conversions = used.get(variant) ?? 0;
    return {
      variant,
      assignments: assignments.get(variant) ?? 0,
      seen: visitors,
      used: conversions,
      conversion_rate: visitors === 0 ? null : Math.min(1, conversions / visitors),
    };
  });

  const control = variants.find((variant) => variant.variant === 'control') ?? variants[0];
  const comparisons: ComparisonResult[] = control
    ? variants
      .filter((variant) => variant.variant !== control.variant)
      .map((variant) => twoProportionTest(
        { visitors: control.seen, conversions: control.used },
        { visitors: variant.seen, conversions: variant.used },
        control.variant,
        variant.variant,
        alpha,
      ))
    : [];

  const primary = comparisons[0];
  const sampleSize = primary && primary.control_rate !== null && primary.absolute_lift !== null && primary.absolute_lift > 0
    ? (() => {
      const plan = sampleSizePerVariant({
        baseline_rate: primary.control_rate as number,
        minimum_detectable_effect: primary.absolute_lift as number,
        alpha,
      });
      const currentTotal = variants.reduce((sum, variant) => sum + variant.seen, 0);
      return {
        baseline_rate: plan.baseline_rate,
        observed_effect: plan.minimum_detectable_effect,
        per_variant_required: plan.per_variant,
        total_required: plan.total,
        current_total: currentTotal,
        reached: currentTotal >= plan.total,
      };
    })()
    : {
      baseline_rate: primary?.control_rate ?? null,
      observed_effect: primary?.absolute_lift ?? null,
      per_variant_required: null,
      total_required: null,
      current_total: variants.reduce((sum, variant) => sum + variant.seen, 0),
      reached: false,
    };

  return {
    key: row.key,
    name: row.name,
    status: row.status,
    generated_at: new Date().toISOString(),
    variants,
    comparisons,
    sample_size: sampleSize,
  };
};
