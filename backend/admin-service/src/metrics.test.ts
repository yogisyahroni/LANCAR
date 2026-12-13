import { incCounter, metricsHandler } from './metrics';

// RH-034: ride-hailing feature counters (safety, calls) share the lightweight
// Prometheus renderer, so they must actually appear in the /metrics payload.
const render = (): string => {
  const res: any = { set: jest.fn(), send: jest.fn() };
  metricsHandler({}, res);
  return res.send.mock.calls[0][0] as string;
};

describe('RH-034 feature counters in metricsHandler', () => {
  it('renders SOS trigger counter with escalation state labels', () => {
    incCounter('tembus_safety_sos_triggered_total', { escalation_state: 'FALLBACK_INSTRUCTIONS' });
    expect(render()).toContain('tembus_safety_sos_triggered_total{escalation_state="FALLBACK_INSTRUCTIONS"} 1');
  });

  it('accumulates repeated counters and renders call degradation reason', () => {
    incCounter('tembus_call_sessions_degraded_total', { reason: 'no_relay' });
    incCounter('tembus_call_sessions_degraded_total', { reason: 'no_relay' });
    expect(render()).toContain('tembus_call_sessions_degraded_total{reason="no_relay"} 2');
  });
});
