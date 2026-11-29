import { monthlyBudgetForEnvironment } from './finopsCostModel';

describe('finops cost model budget resolution', () => {
  const model = {
    currency: 'IDR',
    targets: { cost_per_order_idr: 5000 },
    environments: {
      production: { monthly_budget_share_of_production: 1 },
      staging: { monthly_budget_share_of_production: 0.25 },
    },
    tiers: {
      critical: { monthly_budget_idr: 6_000_000 },
      standard: { monthly_budget_idr: 1_500_000 },
    },
    services: {
      'order-service': { owner: 'platform', tier: 'critical' },
      'search-service': { owner: 'growth', tier: 'standard' },
    },
  };

  it('sums the tier budgets of every service and scales by the environment share', () => {
    expect(monthlyBudgetForEnvironment(model, 'production')).toBe(7_500_000);
    expect(monthlyBudgetForEnvironment(model, 'staging')).toBe(1_875_000);
  });

  it('resolves an undeclared environment to zero so budget alerts stay silent', () => {
    expect(monthlyBudgetForEnvironment(model, 'sandbox')).toBe(0);
  });
});
