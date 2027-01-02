const assert = require('assert');
const {
  createGatewayAuthMatrixMiddleware,
  resolveGatewayRoutePolicy,
} = require('../dist/routeAuthMatrix');

const assertPolicy = (method, path, requirement, id) => {
  const policy = resolveGatewayRoutePolicy(method, path);
  assert.strictEqual(policy.requirement, requirement, `${method} ${path} requirement`);
  if (id) {
    assert.strictEqual(policy.id, id, `${method} ${path} policy id`);
  }
};

assertPolicy('POST', '/api/v1/auth/otp/send', 'public', 'auth-service-public');
assertPolicy('POST', '/api/v1/auth/password-reset/request', 'public', 'auth-service-public');
assertPolicy('POST', '/api/v1/auth/password-reset/confirm', 'public', 'auth-service-public');
assertPolicy('POST', '/api/v1/auth/customer/apple/start', 'public', 'auth-service-public');
assertPolicy('POST', '/api/v1/auth/customer/apple/complete', 'public', 'auth-service-public');
assertPolicy('POST', '/api/v1/auth/courier/login', 'public', 'courier-auth-public');
assertPolicy('GET', '/api/v1/system/latest-version', 'public', 'mobile-update-version-public');
assertPolicy('GET', '/api/v1/markets/config', 'public', 'market-config-public-runtime');
assertPolicy('GET', '/api/v1/experience/manifest', 'public', 'experience-config-public-runtime');
assertPolicy('GET', '/api/v1/maps/config', 'public', 'maps-public-runtime');
assertPolicy('GET', '/uploads/banners/tembus.png', 'public', 'public-uploaded-banners');
assertPolicy('HEAD', '/uploads/banners/tembus.png', 'public', 'public-uploaded-banners');
assertPolicy('GET', '/uploads/courier-documents/2026/document.pdf', 'web-session-or-jwt', 'private-uploaded-assets');
assertPolicy('GET', '/track/scoped-token-value', 'public', 'public-trip-share');
assertPolicy('POST', '/api/v1/public/location-requests/token-1', 'public', 'customer-public-handoff');
assertPolicy('POST', '/api/v1/pricing/estimate', 'public', 'pricing-estimate-public');
assertPolicy('POST', '/api/v1/payments/midtrans/callback', 'public', 'payment-provider-webhook');
assertPolicy('POST', '/api/v1/payments/xendit/webhooks', 'public', 'payment-provider-webhook');
assertPolicy('POST', '/api/v1/payments/doku', 'public', 'payment-provider-webhook');
assertPolicy('GET', '/api/v1/payments/doku', 'jwt', 'payment-api');
assertPolicy('POST', '/api/v1/developer/v1/orders', 'developer-api', 'developer-api-credential');
assertPolicy('GET', '/api/v1/developer/v1/orders/order-1', 'developer-api', 'developer-api-credential');
assertPolicy('GET', '/api/v1/auth/web/delivery-services', 'public', 'web-auth-public');
assertPolicy('GET', '/api/v1/auth/web/orders', 'web-session-or-jwt', 'web-session-routes');
assertPolicy('POST', '/api/v1/auth/web/orders', 'web-session-or-jwt', 'web-session-routes');
assertPolicy('GET', '/api/v1/customer/orders', 'web-session-or-jwt', 'customer-portal-api');
assertPolicy('POST', '/api/v1/device-tokens', 'web-session-or-jwt', 'device-token-api');
assertPolicy('DELETE', '/api/v1/device-tokens/unregister', 'web-session-or-jwt', 'device-token-api');
assertPolicy('GET', '/api/v1/merchant/context', 'web-session-or-jwt', 'merchant-portal-api');
assertPolicy('POST', '/api/v1/merchant/order-settings/auto-accept', 'web-session-or-jwt', 'merchant-portal-api');
assertPolicy('GET', '/api/v1/resi/render/JNE0095175545', 'web-session-or-jwt', 'customer-resi-render');
assertPolicy('GET', '/api/v1/notifications', 'web-session-or-jwt', 'notification-api');
assertPolicy('GET', '/api/v1/admin/orders', 'admin-session-or-jwt', 'admin-management');
assertPolicy('GET', '/api/v1/admin/ads/inventory', 'admin-session-or-jwt', 'commerce-ads-admin-api');
assertPolicy('GET', '/api/v1/admin/ads/campaigns', 'admin-session-or-jwt', 'commerce-ads-admin-api');
assertPolicy('GET', '/api/v1/admin/ads/audit', 'admin-session-or-jwt', 'commerce-ads-admin-api');
assertPolicy('GET', '/api/v1/ride/abuse/appeals/pending', 'admin-session-or-jwt', 'ride-admin-api');
assertPolicy('POST', '/api/v1/ride/abuse/appeals/123/review', 'admin-session-or-jwt', 'ride-admin-api');
assertPolicy('GET', '/api/v1/ride/incentive-holds/pending', 'admin-session-or-jwt', 'ride-admin-api');
assertPolicy('POST', '/api/v1/auth/pin/set', 'jwt', 'auth-service-protected');
assertPolicy('GET', '/api/v1/auth/presign', 'jwt', 'auth-service-protected');
assertPolicy('PATCH', '/api/v1/profile/bank', 'web-session-or-jwt', 'customer-bank-profile');
assertPolicy('GET', '/api/v1/ads/delivery', 'jwt', 'commerce-ads-api');
assertPolicy('GET', '/api/v1/merchant/ads/campaigns', 'jwt', 'commerce-ads-api');
assertPolicy('POST', '/api/v1/orders', 'jwt', 'order-domain-api');
assertPolicy('GET', '/api/v1/orders/detail', 'jwt', 'order-domain-api');
assertPolicy('POST', '/api/v1/orders/status', 'jwt', 'order-domain-api');
assertPolicy('GET', '/api/v1/couriers/me', 'jwt', 'order-domain-api');
assertPolicy('POST', '/api/v1/tracking/sync', 'jwt', 'order-domain-api');
assertPolicy('POST', '/api/v1/experiments/food-home-layout-v1/assignment', 'jwt', 'experiment-assignment-api');
assertPolicy('POST', '/api/v1/experiments/food-home-layout-v1/exposure', 'jwt', 'experiment-assignment-api');
assertPolicy('POST', '/api/v1/routing/plan', 'jwt', 'routing-api');
assertPolicy('GET', '/api/v1/wallet/balance', 'jwt', 'wallet-api');
assertPolicy('POST', '/api/v1/bnpl/loans', 'jwt', 'bnpl-api');
assertPolicy('GET', '/api/v1/dining/availability', 'jwt', 'dining-api');
assertPolicy('POST', '/api/v1/dining/reservations', 'jwt', 'dining-api');
assertPolicy('POST', '/api/v1/support/ai/messages', 'web-session-or-jwt', 'support-ai-api');
assertPolicy('GET', '/api/v1/support/ai/conversations/abc', 'web-session-or-jwt', 'support-ai-api');
assertPolicy('GET', '/docs/auth', 'ops-protected', 'swagger-docs');
assertPolicy('GET', '/metrics', 'ops-protected', 'gateway-metrics');
assertPolicy('POST', '/api/v1/internal/ml/predict/eta', 'ops-protected', 'internal-service-api');
assertPolicy('GET', '/api/v1/internal/ml/health', 'ops-protected', 'internal-service-api');

const invokeGuard = ({ method = 'GET', path, headers = {} }) => {
  let jwtCalled = false;
  let nextCalled = false;
  const authenticateJwt = (req, res, next) => {
    jwtCalled = true;
    if (!req.headers.authorization?.startsWith('Bearer ')) {
      res.status(401).json({
        status: 'error',
        code: 'ERR_UNAUTHORIZED',
        message: 'Authentication required',
      });
      return;
    }
    next();
  };
  const guard = createGatewayAuthMatrixMiddleware(authenticateJwt);
  const response = {
    statusCode: 200,
    body: undefined,
    locals: {},
    status(code) {
      this.statusCode = code;
      return this;
    },
    json(payload) {
      this.body = payload;
      return this;
    },
  };

  guard(
    { method, path, headers },
    response,
    () => {
      nextCalled = true;
    },
  );

  return { jwtCalled, nextCalled, response };
};

let result = invokeGuard({ method: 'POST', path: '/api/v1/orders' });
assert.strictEqual(result.jwtCalled, true);
assert.strictEqual(result.nextCalled, false);
assert.strictEqual(result.response.statusCode, 401);

result = invokeGuard({
  method: 'POST',
  path: '/api/v1/orders',
  headers: { authorization: 'Bearer valid-token' },
});
assert.strictEqual(result.jwtCalled, true);
assert.strictEqual(result.nextCalled, true);

result = invokeGuard({ method: 'GET', path: '/api/v1/auth/web/orders' });
assert.strictEqual(result.jwtCalled, false);
assert.strictEqual(result.nextCalled, false);
assert.strictEqual(result.response.statusCode, 401);
assert.strictEqual(result.response.body.route_policy, 'web-session-routes');

result = invokeGuard({
  method: 'GET',
  path: '/api/v1/auth/web/orders',
  headers: { cookie: 'customer_session=session-token' },
});
assert.strictEqual(result.jwtCalled, false);
assert.strictEqual(result.nextCalled, true);

result = invokeGuard({ method: 'GET', path: '/api/v1/merchant/context' });
assert.strictEqual(result.jwtCalled, false);
assert.strictEqual(result.nextCalled, false);
assert.strictEqual(result.response.statusCode, 401);
assert.strictEqual(result.response.body.route_policy, 'merchant-portal-api');

result = invokeGuard({
  method: 'GET',
  path: '/api/v1/merchant/context',
  headers: { cookie: 'customer_session=session-token' },
});
assert.strictEqual(result.jwtCalled, false);
assert.strictEqual(result.nextCalled, true);

result = invokeGuard({ method: 'GET', path: '/api/v1/notifications' });
assert.strictEqual(result.jwtCalled, false);
assert.strictEqual(result.nextCalled, false);
assert.strictEqual(result.response.statusCode, 401);
assert.strictEqual(result.response.body.route_policy, 'notification-api');

result = invokeGuard({
  method: 'GET',
  path: '/api/v1/notifications',
  headers: { cookie: 'customer_session=session-token' },
});
assert.strictEqual(result.jwtCalled, false);
assert.strictEqual(result.nextCalled, true);

result = invokeGuard({ method: 'GET', path: '/api/v1/admin/orders' });
assert.strictEqual(result.nextCalled, false);
assert.strictEqual(result.response.statusCode, 401);
assert.strictEqual(result.response.body.route_policy, 'admin-management');

result = invokeGuard({
  method: 'GET',
  path: '/api/v1/admin/orders',
  headers: { cookie: 'admin_session=session-token' },
});
assert.strictEqual(result.nextCalled, true);

result = invokeGuard({ method: 'GET', path: '/api/v1/admin/ads/campaigns' });
assert.strictEqual(result.nextCalled, false);
assert.strictEqual(result.response.statusCode, 401);
assert.strictEqual(result.response.body.route_policy, 'commerce-ads-admin-api');

result = invokeGuard({
  method: 'GET',
  path: '/api/v1/admin/ads/campaigns',
  headers: { cookie: 'admin_session=session-token' },
});
assert.strictEqual(result.nextCalled, true);

result = invokeGuard({ method: 'GET', path: '/api/v1/maps/config' });
assert.strictEqual(result.jwtCalled, false);
assert.strictEqual(result.nextCalled, true);

result = invokeGuard({ method: 'GET', path: '/api/v1/system/latest-version' });
assert.strictEqual(result.jwtCalled, false);
assert.strictEqual(result.nextCalled, true);

result = invokeGuard({ method: 'POST', path: '/api/v1/developer/v1/orders' });
assert.strictEqual(result.jwtCalled, false);
assert.strictEqual(result.nextCalled, true);

console.log('Route auth matrix tests passed');
