import fs from 'fs';
import https from 'https';
import axios from 'axios';
import type { IncomingHttpHeaders } from 'http';

// SEC-2026-103: route calls to ORDER_SERVICE_URL over the order-service mTLS
// listener. A global fetch patch plus an axios interceptor keep the existing
// call sites untouched.
export function rewriteUpstreamUrl(raw: string, plainOrigin: string, mtlsOrigin: string): string | null {
  if (!raw.startsWith(plainOrigin)) return null;
  const rest = raw.slice(plainOrigin.length);
  // Only a path/query/fragment boundary counts, so order-service:8083.evil.example is not rewritten.
  if (rest !== '' && !/^[/?#]/.test(rest)) return null;
  return mtlsOrigin + rest;
}

export function installUpstreamMtls(): boolean {
  const plain = process.env.ORDER_SERVICE_URL;
  const mtls = process.env.ORDER_SERVICE_MTLS_URL;
  if (!plain || !mtls) return false;

  const certDir = process.env.MTLS_CERT_DIR || '/certs';
  const agent = new https.Agent({
    ca: fs.readFileSync(`${certDir}/ca.crt`),
    cert: fs.readFileSync(`${certDir}/admin-service.crt`),
    key: fs.readFileSync(`${certDir}/admin-service.key`),
  });
  const plainOrigin = new URL(plain).origin;
  const mtlsOrigin = new URL(mtls).origin;
  const originalFetch = global.fetch;

  global.fetch = ((input: any, init?: any) => {
    const raw = typeof input === 'string' ? input : input instanceof URL ? input.toString() : input?.url;
    const rewritten = typeof raw === 'string' ? rewriteUpstreamUrl(raw, plainOrigin, mtlsOrigin) : null;
    if (!rewritten) return originalFetch(input, init);
    return mtlsFetch(rewritten, init, agent);
  }) as typeof fetch;

  // axios call sites reach order-service too (aggregatorFinance, merchantSettlement).
  axios.interceptors.request.use((config) => {
    const absolute =
      typeof config.url === 'string' && config.baseURL
        ? new URL(config.url, config.baseURL).toString()
        : config.url;
    if (typeof absolute !== 'string') return config;
    const rewritten = rewriteUpstreamUrl(absolute, plainOrigin, mtlsOrigin);
    if (!rewritten) return config;
    config.url = rewritten;
    config.baseURL = undefined;
    config.httpsAgent = agent;
    return config;
  });

  return true;
}

// shortcut: buffers the whole upstream body, fine for JSON APIs but not for
// large streaming downloads; switch to a streamed Response if that changes.
async function mtlsFetch(url: string, init: any, agent: https.Agent): Promise<Response> {
  const target = new URL(url);
  const method = init?.method || 'GET';
  const headers = new Headers(init?.headers);
  const requestBody = init?.body;
  const payload: Buffer | undefined =
    requestBody == null
      ? undefined
      : Buffer.isBuffer(requestBody)
        ? requestBody
        : Buffer.from(requestBody);
  if (payload) headers.set('content-length', String(payload.length));
  headers.delete('connection');

  const res = await new Promise<import('http').IncomingMessage>((resolve, reject) => {
    const req = https.request(
      {
        method,
        hostname: target.hostname,
        port: target.port || 443,
        path: target.pathname + target.search,
        headers: Object.fromEntries(headers.entries()),
        agent,
      },
      resolve,
    );
    req.on('error', reject);
    req.setTimeout(Number(process.env.MTLS_TIMEOUT_MS || 15000), () => req.destroy(new Error('mTLS upstream timeout')));
    if (payload) req.write(payload);
    req.end();
  });

  const body = await new Promise<Buffer>((resolve, reject) => {
    const chunks: Buffer[] = [];
    res.on('data', (chunk) => chunks.push(chunk as Buffer));
    res.on('end', () => resolve(Buffer.concat(chunks)));
    res.on('error', reject);
  });

  const bytes = new Uint8Array(body.byteLength);
  bytes.set(body);
  return new Response(bytes, {
    status: res.statusCode || 502,
    statusText: res.statusMessage,
    headers: toHeaders(res.headers),
  });
}

function toHeaders(raw: IncomingHttpHeaders): Headers {
  const headers = new Headers();
  for (const [key, value] of Object.entries(raw)) {
    if (value !== undefined) headers.set(key, Array.isArray(value) ? value.join(', ') : String(value));
  }
  return headers;
}
