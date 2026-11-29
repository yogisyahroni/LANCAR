import fs from 'fs';

// FinOps cost model (OPS-2026-002). The committed model is the tagging and
// budget source of truth; this loader only resolves it for one environment.
export const DEFAULT_FINOPS_COST_MODEL_PATH = '/app/deploy/finops/cost-model.json';

export type FinOpsCostModel = {
  currency: string;
  targets?: { cost_per_order_idr?: number };
  environments?: Record<string, { monthly_budget_share_of_production?: number }>;
  tiers?: Record<string, { monthly_budget_idr?: number }>;
  services?: Record<string, { owner?: string; tier?: string }>;
};

export type FinOpsBudget = {
  source: string;
  environment: string;
  monthly_budget_idr: number;
  cost_per_order_target_idr: number;
  error?: string;
};

/**
 * Budget for one environment = sum of the per-service tier budgets scaled by
 * that environment's declared share of production. An unknown environment
 * resolves to 0, which makes the budget alerts stay silent instead of firing
 * on a made-up ceiling.
 */
export const monthlyBudgetForEnvironment = (
  model: FinOpsCostModel,
  environment: string,
): number => {
  const share = model.environments?.[environment]?.monthly_budget_share_of_production;
  if (!Number.isFinite(share)) return 0;
  const productionTotal = Object.values(model.services || {}).reduce(
    (sum, service) => sum + (model.tiers?.[service.tier || '']?.monthly_budget_idr || 0),
    0,
  );
  return Math.round(productionTotal * (share as number));
};

export const loadFinOpsCostModel = (
  path = process.env.FINOPS_COST_MODEL_PATH || DEFAULT_FINOPS_COST_MODEL_PATH,
  environment = process.env.OTEL_DEPLOYMENT_ENVIRONMENT || 'development',
): FinOpsBudget => {
  try {
    const model = JSON.parse(fs.readFileSync(path, 'utf8')) as FinOpsCostModel;
    return {
      source: path,
      environment,
      monthly_budget_idr: monthlyBudgetForEnvironment(model, environment),
      cost_per_order_target_idr: Number(model?.targets?.cost_per_order_idr) || 0,
    };
  } catch (error) {
    return {
      source: path,
      environment,
      monthly_budget_idr: 0,
      cost_per_order_target_idr: 0,
      error: error instanceof Error ? error.message : String(error),
    };
  }
};
