const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');

const { readGatewaySource } = require('./gatewaySource');
const source = readGatewaySource();

// Courier identity/KYC routes are owned by auth-service
// (backend/auth-service/cmd/api/main.go:472-473), but the broad
// '/api/v1/couriers' proxy claims the whole prefix for order-service.
// order-service does not register these paths, so without an explicit,
// earlier claim the request never reaches its handler.
//
// Both selection points are first-match-wins:
//   - Express runs app.use in registration order;
//   - createDirectProxyResilienceMiddleware uses policies.find()
//     (src/resilience/directProxy.ts:43).
// So the specific claim must be declared BEFORE the broad one at both points.

const identityProxy = source.indexOf("logProxyForward('courier_identity'");
assert.ok(
  identityProxy >= 0,
  'gateway must proxy the courier identity paths to auth-service',
);

const identityFilter = source.indexOf("pathname === '/api/v1/couriers/verify-liveness'");
const identityKtp = source.indexOf("pathname === '/api/v1/couriers/verify-ktp'");
assert.ok(identityFilter >= 0, 'identity proxy filter must claim verify-liveness');
assert.ok(identityKtp > identityFilter, 'identity proxy filter must claim verify-ktp');

// local-security-log is the third courier identity path owned by auth-service
// (backend/auth-service/cmd/api/main.go:474) AND actually called by the courier
// app (android-app/.../TEMBUSApiService.kt:169, @POST). Unlike register,
// documents and me, it has a verified caller on top of a verified handler, so
// leaving it on order-service breaks a real client call.
const identityLocalSecurity = source.indexOf(
  "pathname === '/api/v1/couriers/local-security-log'",
);
assert.ok(
  identityLocalSecurity > 0,
  'identity proxy filter must claim couriers/local-security-log',
);

const broadCourierProxy = source.indexOf("logProxyForward('couriers', req, ORDER_SERVICE_URL)");
assert.ok(
  broadCourierProxy >= 0,
  'gateway must still proxy the remaining courier paths to order-service',
);
assert.ok(
  identityProxy < broadCourierProxy,
  'courier identity proxy must be registered before the broad /api/v1/couriers proxy',
);

// The resilience policy table must also claim it before the broad entry,
// otherwise the bulkhead/breaker of the wrong service is applied.
const identityPolicy = source.indexOf(
  "matches: (path) => path === '/api/v1/couriers/verify-liveness'",
);
assert.ok(identityPolicy >= 0, 'resilience table must have a courier identity policy');

// The policy is a single-line expression; every identity path must be named on
// it, otherwise the wrong bulkhead/breaker matrix is applied to that route even
// if the proxy itself is routed correctly.
const identityPolicyLine = source.slice(
  identityPolicy,
  source.indexOf('\n', identityPolicy),
);
assert.ok(
  identityPolicyLine.includes("'/api/v1/couriers/local-security-log'"),
  'resilience policy must claim couriers/local-security-log',
);

const broadCourierPolicy = source.indexOf("matches: (path) => path.startsWith('/api/v1/couriers'),");
assert.ok(broadCourierPolicy >= 0, 'broad /api/v1/couriers policy must still exist');
assert.ok(
  identityPolicy < broadCourierPolicy,
  'courier identity policy must precede the broad /api/v1/couriers policy',
);

console.log('courier identity routing contract passed');
