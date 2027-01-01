const assert = require('assert');
const fs = require('fs');
const path = require('path');
const {
  resolveGatewayRoutePolicy,
} = require('../dist/routeAuthMatrix');

// Normalise line endings before matching. The contract below asserts that specific
// route-specific limiters are wired by matching source text, so several needles
// contain "\n". Git stores these files with LF and .gitattributes enforces eol=lf,
// but a Windows checkout with core.autocrlf=true materialises them as CRLF, and then
// every multi-line needle misses even though the wiring is correct. That made this
// suite fail on a Windows checkout while passing in CI - a false red that hides the
// next real regression behind a line-ending complaint. Normalising keeps each
// assertion exactly as strict as it was; it only stops the platform from deciding.
const readSource = (relativePath) =>
  fs.readFileSync(path.join(__dirname, '..', relativePath), 'utf8').replace(/\r\n/g, '\n');

const { readGatewaySource } = require('./gatewaySource');
const source = readGatewaySource();
const csrfSource = readSource(path.join('src', 'middleware', 'csrf.ts'));

const assertPolicy = (method, route, requirement, id) => {
  const policy = resolveGatewayRoutePolicy(method, route);
  assert.strictEqual(policy.requirement, requirement, `${method} ${route} requirement`);
  assert.strictEqual(policy.id, id, `${method} ${route} policy`);
};

// Authentication/abuse-sensitive entrypoints must remain explicitly covered,
// even when their downstream provider is not enabled in staging.
assertPolicy('POST', '/api/v1/auth/otp/send', 'public', 'auth-service-public');
assertPolicy('POST', '/api/v1/auth/customer/login/start', 'public', 'auth-service-public');
assertPolicy('GET', '/api/v1/search', 'web-session-or-jwt', 'search-api');
assertPolicy('GET', '/api/v1/maps/geocode', 'public', 'maps-public-runtime');
assertPolicy('GET', '/uploads/banners/banner.png', 'public', 'public-uploaded-banners');
assertPolicy('GET', '/uploads/safety-evidence/evidence.pdf', 'web-session-or-jwt', 'private-uploaded-assets');
assertPolicy('POST', '/api/v1/pricing/estimate', 'public', 'pricing-estimate-public');
assertPolicy('GET', '/api/v1/tracking/public', 'public', 'public-tracking-lookup');
assertPolicy('POST', '/api/v1/payments/midtrans/notification', 'public', 'payment-provider-webhook');
assertPolicy('POST', '/api/v1/payments/xendit', 'public', 'payment-provider-webhook');
assertPolicy('POST', '/api/v1/payments/doku', 'public', 'payment-provider-webhook');
assertPolicy('GET', '/api/v1/payments/doku', 'jwt', 'payment-api');
assertPolicy('PUT', '/api/v1/payments/xendit', 'jwt', 'payment-api');

// Gateway source wiring is intentionally asserted as a contract: these
// route-specific controls must not regress into the broad 100/minute bucket.
assert(source.includes("app.use('/api/v1/auth/web'") && source.includes("authLimiter(req, res, next)"));
assert(source.includes("app.use('/api/v1/auth/courier', authLimiter);"));
assert(source.includes("app.use('/api/v1/auth/merchant', authLimiter);"));
assert(source.includes("'/api/v1/auth/register',\n  authLimiter,"));
assert(source.includes("app.use('/api/v1/auth/providers/zenziva/webhook', providerWebhookLimiter);"));
assert(source.includes("app.use('/api/v1/payments/midtrans', providerWebhookLimiter);"));
assert(source.includes("app.use('/api/v1/payments/xendit', providerWebhookLimiter);"));
assert(source.includes("app.use('/api/v1/payments/doku', providerWebhookLimiter);"));
assert(source.includes("app.use('/api/v1/payments/midtrans', paymentWebhookGuard);"));
assert(source.includes("app.use('/api/v1/payments/xendit', paymentWebhookGuard);"));
assert(source.includes("app.use('/api/v1/payments/doku', paymentWebhookGuard);"));
assert(source.includes("app.use('/api/v1/maps', publicMapsLimiter, publicMapsAbuseGuard);"));
assert(source.includes('publicPricingLimiter,\n  jsonParser,\n  publicPricingAbuseGuard'));
assert(source.includes("max: Number(process.env.PROVIDER_WEBHOOK_RATE_LIMIT_PER_MINUTE || 600)"));
assert(csrfSource.includes("const CSRF_COOKIE_NAMES = ['csrf_token', 'tembus_admin_csrf'] as const"));
assert(csrfSource.includes('CSRF_COOKIE_NAMES.includes(cookieName'));
assert(csrfSource.includes('parseCsrfFromCookie(req.headers.cookie)'));

console.log('edge security contract tests passed');
