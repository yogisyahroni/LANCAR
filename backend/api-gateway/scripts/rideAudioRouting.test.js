const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');

const { readGatewaySource } = require('./gatewaySource');
const source = readGatewaySource();

// F8 safety audio lives on order-service, but the courier endpoints sit inside
// the /api/v1/courier/orders prefix that the admin-service proxy claims. Both
// the resilience policy and the proxy filter must claim the audio paths first,
// exactly like F1/F7 passenger rating.
const orderPolicy = source.indexOf("serviceName: 'order-service', breaker: orderBreaker");
const audioPolicy = source.indexOf("path.endsWith('/audio')");
assert.ok(audioPolicy >= 0, 'gateway must claim the courier audio paths for order-service');
assert.ok(
  orderPolicy >= 0 && orderPolicy < audioPolicy,
  'order-service policy must declare the order breaker and bulkhead',
);
const adminCourierPolicy = source.indexOf(
  "(path.startsWith('/api/v1/courier/') && !path.startsWith('/api/v1/courier/service-report'))",
);
assert.ok(
  audioPolicy < adminCourierPolicy,
  'courier audio policy must precede the broad courier policy',
);

const proxyAudioFilter = source.indexOf("pathname.endsWith('/audio')");
assert.ok(proxyAudioFilter >= 0, 'gateway must proxy the courier audio paths to order-service');
assert.ok(
  source.indexOf("pathname.endsWith('/audio/start')") > proxyAudioFilter,
  'proxy filter must include the recording start endpoint',
);
const adminCourierProxy = source.indexOf("pathname.startsWith('/api/v1/courier/orders') ||");
assert.ok(
  proxyAudioFilter < adminCourierProxy,
  'courier audio proxy must precede the broad courier orders proxy',
);

// Customer audio consent/status live under /api/v1/ride/orders and had no
// gateway proxy at all. The prefix proxy must exist, target order-service, and
// be registered before the broad /api/v1/customer proxy.
const rideProxy = source.indexOf("pathname.startsWith('/api/v1/ride/orders')");
assert.ok(rideProxy >= 0, 'gateway must proxy /api/v1/ride/orders to order-service');
const rideProxyBlock = source.slice(rideProxy, rideProxy + 700);
assert.ok(
  rideProxyBlock.includes('target: ORDER_SERVICE_URL'),
  'ride orders proxy must target order-service',
);
const serviceClassesRoute = source.indexOf("'/api/v1/ride/service-classes',");
assert.ok(
  serviceClassesRoute >= 0 && serviceClassesRoute < rideProxy,
  'public ride class selector must keep its own rate-limited route',
);
const customerProxy = source.indexOf("pathFilter: '/api/v1/customer'");
assert.ok(
  customerProxy >= 0 && rideProxy < customerProxy,
  'ride orders proxy must precede the broad customer proxy',
);

console.log('ride audio routing contract passed');
