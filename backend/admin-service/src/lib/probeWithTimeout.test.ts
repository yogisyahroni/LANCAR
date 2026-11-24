import { probeWithTimeout } from './probeWithTimeout';

describe('probeWithTimeout', () => {
  it('returns the probe result when it settles inside the budget', async () => {
    await expect(probeWithTimeout(async () => 'UP', 50)).resolves.toBe('UP');
  });

  it('rejects a hanging probe instead of letting /health hang', async () => {
    // Mirrors ioredis queueing commands while Redis is unreachable.
    const hanging = () => new Promise<string>(() => {});
    await expect(probeWithTimeout(hanging, 20)).rejects.toThrow('probe timed out after 20ms');
  });

  it('propagates a probe error unchanged', async () => {
    await expect(probeWithTimeout(async () => { throw new Error('ECONNREFUSED'); }, 50)).rejects.toThrow(
      'ECONNREFUSED',
    );
  });
});
