import { installUpstreamMtls, rewriteUpstreamUrl } from './upstreamMtls';

const PLAIN = 'http://order-service:8083';
const MTLS = 'https://order-service:8443';

describe('rewriteUpstreamUrl', () => {
  it('rewrites order-service URLs to the mTLS origin', () => {
    expect(rewriteUpstreamUrl(`${PLAIN}/api/v1/orders?page=2`, PLAIN, MTLS)).toBe(
      `${MTLS}/api/v1/orders?page=2`,
    );
  });

  it('leaves other upstreams and lookalike hosts alone', () => {
    expect(rewriteUpstreamUrl('http://payment-service:8084/pay', PLAIN, MTLS)).toBeNull();
    expect(rewriteUpstreamUrl('https://order-service.evil.example/health', PLAIN, MTLS)).toBeNull();
    expect(rewriteUpstreamUrl('http://order-service:8083.evil.example/health', PLAIN, MTLS)).toBeNull();
  });
});

describe('installUpstreamMtls', () => {
  const originalFetch = global.fetch;

  afterEach(() => {
    global.fetch = originalFetch;
    delete process.env.ORDER_SERVICE_URL;
    delete process.env.ORDER_SERVICE_MTLS_URL;
  });

  it('is a no-op when the mTLS URL is not configured', () => {
    process.env.ORDER_SERVICE_URL = PLAIN;
    expect(installUpstreamMtls()).toBe(false);
    expect(global.fetch).toBe(originalFetch);
  });
});
