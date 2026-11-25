const assert = require('assert');
const { classifyMaliciousRequest, wafSignatureGuard } = require('../dist/wafSignatureGuard');

const classify = (input) => classifyMaliciousRequest(input);

// Benign traffic must never be blocked.
assert.strictEqual(classify({ path: '/api/v1/orders' }), null);
assert.strictEqual(classify({ path: '/api/v1/search', query: 'q=nasi+goreng&limit=20' }), null);
assert.strictEqual(classify({ path: '/api/v1/orders', body: { notes: 'tolong dibungkus rapi', items: [1, 2] } }), null);
// A lone keyword is not an injection signature.
assert.strictEqual(classify({ query: 'q=select' }), null);
assert.strictEqual(classify({ query: 'q=union' }), null);

// SQL injection, raw and encoded.
assert.deepStrictEqual(classify({ query: 'q=union select 1' }), { rule: 'sqli', field: 'query' });
assert.deepStrictEqual(classify({ query: 'q=union%20select%201' }), { rule: 'sqli', field: 'query' });
assert.deepStrictEqual(classify({ query: "q=' or 1=1--" }), { rule: 'sqli', field: 'query' });
assert.deepStrictEqual(classify({ query: 'q=%27%20or%201%3D1' }), { rule: 'sqli', field: 'query' });
// Double encoding must not bypass the guard.
assert.deepStrictEqual(classify({ query: 'q=%2527%2520or%25201%253D1' }), { rule: 'sqli', field: 'query' });
assert.deepStrictEqual(classify({ query: 'q=1; drop table users' }), { rule: 'sqli', field: 'query' });
assert.deepStrictEqual(classify({ query: 'q=sleep(5)' }), { rule: 'sqli', field: 'query' });

// XSS in query, path and JSON body.
assert.deepStrictEqual(classify({ query: 'q=<script>alert(1)</script>' }), { rule: 'xss', field: 'query' });
assert.deepStrictEqual(classify({ query: 'q=%3Cscript%3Ealert(1)%3C%2Fscript%3E' }), { rule: 'xss', field: 'query' });
assert.deepStrictEqual(classify({ path: '/api/v1/<script>' }), { rule: 'xss', field: 'path' });
assert.deepStrictEqual(
  classify({ body: { profile: { bio: 'javascript:alert(1)' } } }),
  { rule: 'xss', field: 'body.profile.bio' },
);
assert.deepStrictEqual(
  classify({ body: [{ image: '<svg onload=alert(1)>' }] }),
  { rule: 'xss', field: 'body[0].image' },
);

// Middleware contract: 403 with a stable code, or next() when disabled.
const invoke = (req) => {
  let nextCalled = false;
  const response = {
    statusCode: 200,
    body: undefined,
    status(code) {
      this.statusCode = code;
      return this;
    },
    json(payload) {
      this.body = payload;
      return this;
    },
  };
  wafSignatureGuard(req, response, () => {
    nextCalled = true;
  });
  return { nextCalled, response };
};

let result = invoke({ path: '/api/v1/orders', originalUrl: '/api/v1/orders?q=union%20select%201', body: undefined });
assert.strictEqual(result.nextCalled, false);
assert.strictEqual(result.response.statusCode, 403);
assert.strictEqual(result.response.body.code, 'ERR_WAF_BLOCKED');
assert.strictEqual(result.response.body.rule, 'sqli');

result = invoke({ path: '/api/v1/orders', originalUrl: '/api/v1/orders?limit=10', body: undefined });
assert.strictEqual(result.nextCalled, true);

process.env.WAF_SIGNATURE_GUARD_ENABLED = 'false';
result = invoke({ path: '/api/v1/orders', originalUrl: '/api/v1/orders?q=union%20select%201', body: undefined });
assert.strictEqual(result.nextCalled, true);
delete process.env.WAF_SIGNATURE_GUARD_ENABLED;

console.log('wafSignatureGuard.test.js: PASS');
