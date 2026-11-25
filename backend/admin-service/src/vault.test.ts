import http from 'http';
import { initSecrets } from './vault';

type Stub = { url: string; close: () => Promise<void> };

function startVaultStub(payload: string, status = 200): Promise<Stub> {
  return new Promise((resolve) => {
    const server = http.createServer((_req, res) => {
      res.writeHead(status, { 'Content-Type': 'application/json' });
      res.end(payload);
    });
    server.listen(0, '127.0.0.1', () => {
      const addr = server.address();
      const port = typeof addr === 'object' && addr ? addr.port : 0;
      resolve({
        url: `http://127.0.0.1:${port}`,
        close: () => new Promise((done) => server.close(() => done())),
      });
    });
  });
}

const saved = { ...process.env };

afterEach(() => {
  process.env = { ...saved };
});

describe('vault secret loader', () => {
  it('copies KV v2 values into process.env', async () => {
    const stub = await startVaultStub(
      JSON.stringify({ data: { data: { VAULT_PROBE_A: 'from-vault' } } }),
    );
    process.env.VAULT_ADDR = stub.url;
    process.env.VAULT_TOKEN = 'test-token';
    delete process.env.VAULT_PROBE_A;

    await initSecrets();

    expect(process.env.VAULT_PROBE_A).toBe('from-vault');
    await stub.close();
  });

  it('never overrides a value that is already set', async () => {
    const stub = await startVaultStub(
      JSON.stringify({ data: { data: { VAULT_PROBE_B: 'from-vault' } } }),
    );
    process.env.VAULT_ADDR = stub.url;
    process.env.VAULT_TOKEN = 'test-token';
    process.env.VAULT_PROBE_B = 'from-env';

    await initSecrets();

    expect(process.env.VAULT_PROBE_B).toBe('from-env');
    await stub.close();
  });

  it('falls back to env when Vault is unreachable', async () => {
    process.env.VAULT_ADDR = 'http://127.0.0.1:1';
    process.env.VAULT_TOKEN = 'test-token';

    await expect(initSecrets()).resolves.toBeUndefined();
  });

  it('does nothing when VAULT_ADDR is unset', async () => {
    delete process.env.VAULT_ADDR;
    delete process.env.VAULT_TOKEN;

    await expect(initSecrets()).resolves.toBeUndefined();
  });

  it('survives a non-JSON Vault response', async () => {
    const stub = await startVaultStub('not json');
    process.env.VAULT_ADDR = stub.url;
    process.env.VAULT_TOKEN = 'test-token';

    await expect(initSecrets()).resolves.toBeUndefined();
    await stub.close();
  });
});
