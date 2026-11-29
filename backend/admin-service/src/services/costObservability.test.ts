import {
  COST_OBSERVABILITY_VERSION,
  COST_USAGE_QUERY,
  evaluateCostAnomalies,
  normalizeCostUsageRow,
  summarizeFinOpsSnapshot,
} from './costObservability';

describe('cost observability', () => {
  it('normalizes persisted usage rows without turning missing cost into a fake zero', () => {
    expect(normalizeCostUsageRow({ unit_code: 'communication_delivery:sms', unit_count: '4', actual_cost_idr: null, costed_unit_count: '0', unpriced_unit_count: '4', source_table: 'communication_deliveries' })).toEqual({
      unit_code: 'communication_delivery:sms',
      unit_label: 'communication_delivery:sms',
      unit_count: 4,
      actual_cost_idr: 0,
      costed_unit_count: 0,
      unpriced_unit_count: 4,
      source_table: 'communication_deliveries',
    });
  });

  it('raises a critical anomaly when provider cost grows beyond the policy', () => {
    const anomalies = evaluateCostAnomalies(
      [{ unit_code: 'carrier_invoice_item', unit_label: 'Carrier', unit_count: 20, actual_cost_idr: 30000, costed_unit_count: 20, unpriced_unit_count: 0, source_table: 'provider_invoice_items' }],
      [{ unit_code: 'carrier_invoice_item', unit_label: 'Carrier', unit_count: 20, actual_cost_idr: 10000, costed_unit_count: 20, unpriced_unit_count: 0, source_table: 'provider_invoice_items' }],
      { min_units: 5, min_cost_idr: 1000, max_growth_pct: 50, max_unit_cost_growth_pct: 50 },
    );

    expect(anomalies).toHaveLength(1);
    expect(anomalies[0]).toEqual(expect.objectContaining({ severity: 'critical', cost_growth_pct: 200, unit_cost_growth_pct: 200 }));
  });

  it('raises a warning for unpriced usage even when the recorded amount is zero', () => {
    const anomalies = evaluateCostAnomalies(
      [{ unit_code: 'communication_delivery:sms', unit_label: 'SMS', unit_count: 5, actual_cost_idr: 0, costed_unit_count: 0, unpriced_unit_count: 5, source_table: 'communication_deliveries' }],
      [{ unit_code: 'communication_delivery:sms', unit_label: 'SMS', unit_count: 5, actual_cost_idr: 0, costed_unit_count: 0, unpriced_unit_count: 0, source_table: 'communication_deliveries' }],
      { min_units: 5, min_cost_idr: 1000, max_growth_pct: 50, max_unit_cost_growth_pct: 50 },
    );

    expect(anomalies).toHaveLength(1);
    expect(anomalies[0].severity).toBe('warning');
  });

  it('summarizes measured spend without letting negative ledger rows reduce cost', () => {
    const summary = summarizeFinOpsSnapshot(
      [
        { unit_code: 'realized_order', unit_label: 'Order', unit_count: 100, actual_cost_idr: 0, costed_unit_count: 0, unpriced_unit_count: 0, source_table: 'orders' },
        { unit_code: 'carrier_invoice_item', unit_label: 'Carrier', unit_count: 100, actual_cost_idr: 250000, costed_unit_count: 100, unpriced_unit_count: 0, source_table: 'provider_invoice_items' },
        { unit_code: 'courier_payable_entry', unit_label: 'Courier', unit_count: 4, actual_cost_idr: -50000, costed_unit_count: 4, unpriced_unit_count: 0, source_table: 'courier_ledger_entries' },
        { unit_code: 'communication_delivery:sms', unit_label: 'SMS', unit_count: 3, actual_cost_idr: 0, costed_unit_count: 0, unpriced_unit_count: 3, source_table: 'communication_deliveries' },
      ],
      1_000_000,
    );

    expect(summary).toEqual({
      spend_idr: 250000,
      realized_orders: 100,
      cost_per_order_idr: 2500,
      monthly_budget_idr: 1_000_000,
      budget_utilization_ratio: 0.25,
      unpriced_units: 3,
    });
  });

  it('reports a zero cost per order instead of dividing by zero', () => {
    const summary = summarizeFinOpsSnapshot([], 0);
    expect(summary.cost_per_order_idr).toBe(0);
    expect(summary.budget_utilization_ratio).toBe(0);
  });

  it('queries only persisted operational usage sources and keeps a versioned contract', () => {
    expect(COST_OBSERVABILITY_VERSION).toBe('cost-observability-2026-v1');
    expect(COST_USAGE_QUERY).toContain('communication_deliveries');
    expect(COST_USAGE_QUERY).toContain('provider_invoice_items');
    expect(COST_USAGE_QUERY).toContain('ads_billing_events');
    expect(COST_USAGE_QUERY).toContain('payments');
    expect(COST_USAGE_QUERY).toContain('promo_redemptions');
  });
});
