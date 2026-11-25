// Vault secret loader (SEC-2026-002). Loads secrets from HashiCorp Vault when
// VAULT_ADDR is set; falls back to process.env otherwise.

import http from 'http';
import https from 'https';

type VaultConfig = {
  addr: string;
  token: string;
  mount: string;
  path: string;
};

function vaultConfig(): VaultConfig | null {
  const addr = process.env.VAULT_ADDR;
  const token = process.env.VAULT_TOKEN;
  if (!addr || !token) return null;
  return {
    addr: addr.replace(/\/$/, ''),
    token,
    mount: process.env.VAULT_MOUNT || 'secret',
    path: process.env.VAULT_PATH || 'tembus',
  };
}

export async function loadSecretsFromVault(): Promise<Record<string, string>> {
  const cfg = vaultConfig();
  if (!cfg) return {};
  const url = `${cfg.addr}/v1/${cfg.mount}/data/${cfg.path}`;
  return new Promise((resolve, reject) => {
    const lib = url.startsWith('https') ? https : http;
    const req = lib.get(url, { headers: { 'X-Vault-Token': cfg.token } }, (res) => {
      let data = '';
      res.on('data', (c) => (data += c));
      res.on('end', () => {
        try {
          const parsed = JSON.parse(data);
          const secrets = parsed?.data?.data || {};
          resolve(secrets);
        } catch (e) {
          reject(e);
        }
      });
    });
    req.on('error', reject);
    req.setTimeout(5000, () => { req.destroy(); reject(new Error('vault timeout')); });
  });
}

export async function initSecrets(): Promise<void> {
  try {
    const secrets = await loadSecretsFromVault();
    const filled: string[] = [];
    for (const [k, v] of Object.entries(secrets)) {
      if (process.env[k] === undefined) {
        process.env[k] = String(v);
        filled.push(k);
      }
    }
    const total = Object.keys(secrets).length;
    if (total > 0) {
      // Names only: values must never reach the log.
      console.log(`[vault] loaded ${total} secrets, filled ${filled.length} from vault${filled.length ? `: ${filled.join(',')}` : ''}`);
    }
  } catch (e) {
    console.warn('[vault] failed to load secrets, using env fallback:', (e as Error).message);
  }
}