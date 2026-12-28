const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');

const { readGatewaySource } = require('./gatewaySource');
const source = readGatewaySource();

// F1 and F7 live on order-service, but sit inside the /api/v1/courier/orders
// prefix that the admin-service proxy claims. Both the resilience policy and
// the proxy filter must claim them first.
const orderPolicy = source.indexOf('serviceName: \'order-service\', breaker: orderBreaker');
const orderPassengerPolicy = source.indexOf(
  "path.endsWith('/passenger-rating') || path.endsWith('/passenger-verification')",
);
const adminCourierPolicy = source.indexOf(
  "(path.startsWith('/api/v1/courier/') && !path.startsWith('/api/v1/courier/service-report'))",
);
assert.ok(orderPassengerPolicy >= 0, 'gateway must claim the ride passenger paths for order-service');
assert.ok(
  orderPolicy >= 0 && orderPolicy < orderPassengerPolicy,
  'order-service policy must declare the order breaker and bulkhead',
);
assert.ok(
  orderPassengerPolicy < adminCourierPolicy,
  'ride passenger policy must precede the broad courier policy',
);

const proxyPassengerFilter = source.indexOf("(pathname.startsWith('/api/v1/courier/orders/') &&");
assert.ok(proxyPassengerFilter >= 0, 'gateway must proxy the ride passenger paths to order-service');
assert.ok(
  source.indexOf("pathname.endsWith('/passenger-verification')") > proxyPassengerFilter,
  'proxy filter must include both passenger endpoints',
);
const adminCourierProxy = source.indexOf("pathname.startsWith('/api/v1/courier/orders') ||");
assert.ok(
  proxyPassengerFilter < adminCourierProxy,
  'ride passenger proxy must precede the broad courier orders proxy',
);

console.log('courier ride routing contract passed');
