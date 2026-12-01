const assert = require('assert');
const { internalApiKeyAccepted, createInternalApiKeyGate } = require('../dist/internalAuth');

assert.strictEqual(internalApiKeyAccepted('shared-key', 'shared-key'), true);
assert.strictEqual(internalApiKeyAccepted('shared-key', 'other-key'), false);
assert.strictEqual(internalApiKeyAccepted('', 'shared-key'), false);
assert.strictEqual(internalApiKeyAccepted('shared-key', undefined), false, 'gate fails closed without configured key');
assert.strictEqual(internalApiKeyAccepted('shared-k', 'shared-key'), false, 'length mismatch rejected');

const runGate = (path, headers, env) => {
  const gate = createInternalApiKeyGate(env);
  let statusCode = 200;
  let body = null;
  let passed = false;
  const res = {
    status(code) { statusCode = code; return this; },
    json(payload) { body = payload; return this; },
  };
  const req = { path, headers };
  gate(req, res, () => { passed = true; });
  return { statusCode, body, passed };
};

const withKey = { INTERNAL_API_KEY: 'shared-key' };

let result = runGate('/api/v1/internal/ml/predict/eta', { 'x-internal-api-key': 'shared-key' }, withKey);
assert.strictEqual(result.passed, true, 'valid key reaches internal route');

result = runGate('/api/v1/internal/ml/predict/eta', {}, withKey);
assert.strictEqual(result.passed, false);
assert.strictEqual(result.statusCode, 403);
assert.strictEqual(result.body.code, 'ERR_INTERNAL_ROUTE_FORBIDDEN');

result = runGate('/api/v1/internal/ml/predict/eta', { 'x-internal-api-key': 'wrong' }, withKey);
assert.strictEqual(result.statusCode, 403, 'wrong key rejected');

result = runGate('/api/v1/internal/ml/predict/eta', { 'x-internal-api-key': 'shared-key' }, {});
assert.strictEqual(result.statusCode, 403, 'unset gateway key fails closed');

result = runGate('/api/v1/orders', {}, withKey);
assert.strictEqual(result.passed, true, 'non-internal routes are untouched');

console.log('internal api key gate: PASS');
