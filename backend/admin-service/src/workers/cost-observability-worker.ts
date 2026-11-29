import { db, readDb } from '../db';
import { setGauge } from '../metrics';
import { enqueueOutboxEvent } from '../services/eventOutbox';
import {
  COST_OBSERVABILITY_VERSION,
  costAnomalyPolicyFromEnv,
  evaluateCostAnomalies,
  getCostUsageSnapshot,
  summarizeFinOpsSnapshot,
} from '../services/costObservability';
import { loadFinOpsCostModel } from '../services/finopsCostModel';

let started = false;
let running = false;

const workerId = `${process.env.HOSTNAME || 'admin-service'}:${process.pid}:cost-observability`;

const structuredLog = (
  level: 'info' | 'warn' | 'error',
  event: string,
  fields: Record<string, unknown>,
) => {
  console[level](JSON.stringify({ level, event, worker_id: workerId, ...fields }));
};

const resolvePositiveInt = (raw: string | undefined, fallback: number): number => {
  const parsed = Number.parseInt(String(raw || ''), 10);
  return Number.isFinite(parsed) && parsed > 0 ? parsed : fallback;
};

const alignedHour = (value: Date): Date => {
  const result = new Date(value);
  result.setUTCMinutes(0, 0, 0);
  return result;
};

const monthStart = (value: Date): Date =>
  new Date(Date.UTC(value.getUTCFullYear(), value.getUTCMonth(), 1));

/**
 * Publishes the FinOps gauges consumed by the budget alerts and the cost
 * dashboard. Budget comes from the committed cost model, spend comes from
 * measured persisted cost facts; neither is derived from a cloud bill.
 */
export const publishFinOpsGauges = (
  current: Awaited<ReturnType<typeof getCostUsageSnapshot>>,
  monthToDate: Awaited<ReturnType<typeof getCostUsageSnapshot>>,
  budget: ReturnType<typeof loadFinOpsCostModel>,
) => {
  const summary = summarizeFinOpsSnapshot(monthToDate, budget.monthly_budget_idr);
  const hourSpend = summarizeFinOpsSnapshot(current, 0).spend_idr;
  const labels = { environment: budget.environment };
  setGauge('tembus_finops_spend_idr', 'Measured provider cost in IDR', hourSpend, {
    ...labels,
    window: 'hour',
  });
  setGauge('tembus_finops_spend_idr', 'Measured provider cost in IDR', summary.spend_idr, {
    ...labels,
    window: 'month_to_date',
  });
  setGauge(
    'tembus_finops_monthly_budget_idr',
    'Declared monthly budget ceiling from deploy/finops/cost-model.json',
    summary.monthly_budget_idr,
    labels,
  );
  setGauge(
    'tembus_finops_budget_utilization_ratio',
    'Month-to-date measured cost divided by the declared monthly budget',
    summary.budget_utilization_ratio,
    labels,
  );
  setGauge(
    'tembus_finops_cost_per_order_idr',
    'Month-to-date measured provider cost per realized order',
    summary.cost_per_order_idr,
    labels,
  );
  setGauge(
    'tembus_finops_cost_per_order_target_idr',
    'Cost per order target from deploy/finops/cost-model.json',
    budget.cost_per_order_target_idr,
    labels,
  );
  setGauge(
    'tembus_finops_realized_orders',
    'Month-to-date realized orders used as the cost-per-order denominator',
    summary.realized_orders,
    labels,
  );
  setGauge(
    'tembus_finops_unpriced_units',
    'Month-to-date usage units with no configured cost',
    summary.unpriced_units,
    labels,
  );
  setGauge(
    'tembus_finops_last_evaluation_timestamp_seconds',
    'Unix time of the last successful FinOps evaluation',
    Math.floor(Date.now() / 1000),
    labels,
  );
  return summary;
};

export const evaluateCostObservability = async (now = new Date()) => {
  const end = alignedHour(now);
  const start = new Date(end.getTime() - 60 * 60 * 1000);
  const previousStart = new Date(start.getTime() - 60 * 60 * 1000);
  const [current, previous, monthToDate] = await Promise.all([
    getCostUsageSnapshot(start, end, readDb),
    getCostUsageSnapshot(previousStart, start, readDb),
    getCostUsageSnapshot(monthStart(end), end, readDb),
  ]);
  const anomalies = evaluateCostAnomalies(current, previous, costAnomalyPolicyFromEnv());
  const finops = publishFinOpsGauges(current, monthToDate, loadFinOpsCostModel());

  for (const anomaly of anomalies) {
    await enqueueOutboxEvent(db, {
      aggregateType: 'finance_cost_observability',
      eventType: 'finance.cost.anomaly',
      eventVersion: 1,
      payload: {
        version: COST_OBSERVABILITY_VERSION,
        window_start: start.toISOString(),
        window_end: end.toISOString(),
        anomaly,
      },
      marketCode: 'id-jk',
      serviceName: 'admin-service',
      actorPseudonymousId: 'system',
      entityId: anomaly.unit_code,
      correlationId: `cost-observability:${start.toISOString()}`,
      traceId: `cost-observability:${start.toISOString()}`,
      piiClassification: 'internal',
      fieldPiiClassification: { payload: 'internal' },
      retentionClass: 'financial',
      dedupeKey: `finance.cost.anomaly:${anomaly.unit_code}:${start.toISOString()}`,
    });
  }

  return {
    window_start: start.toISOString(),
    window_end: end.toISOString(),
    anomalies: anomalies.length,
    finops,
  };
};

export const startCostObservabilityWorker = () => {
  if (started) return;
  started = true;

  if (process.env.COST_OBSERVABILITY_WORKER_ENABLED === 'false') {
    structuredLog('info', 'cost_observability_worker_disabled', {});
    return;
  }

  const intervalMs = Math.max(
    5 * 60 * 1000,
    resolvePositiveInt(process.env.COST_OBSERVABILITY_INTERVAL_MS, 15 * 60 * 1000),
  );

  const tick = async () => {
    if (running) return;
    running = true;
    try {
      const result = await evaluateCostObservability();
      structuredLog(result.anomalies > 0 ? 'warn' : 'info', 'cost_observability_evaluated', result);
    } catch (error) {
      structuredLog('error', 'cost_observability_failed', {
        message: error instanceof Error ? error.message : String(error),
      });
    } finally {
      running = false;
    }
  };

  setTimeout(tick, Math.min(intervalMs, 10_000)).unref();
  setInterval(tick, intervalMs).unref();
  structuredLog('info', 'cost_observability_worker_started', { interval_ms: intervalMs });
};
