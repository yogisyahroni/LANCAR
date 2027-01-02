import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  canEditRateLimits,
  extractConfigNumber,
  filterRateLimitConfigs,
  formatConfigValue,
  rateLimitBoundsText,
  rateLimitLabel,
  validateRateLimitInput,
} from '../src/pages/settings/rateLimitRules.ts';

const bounds = {
  min: 1,
  max: 1000,
  default: 50,
  label: 'Order creation per-user requests',
  unit: 'requests',
};

test('only rate limit editors can update values', () => {
  for (const role of ['super_admin', 'admin', 'ops_admin']) {
    assert.equal(canEditRateLimits(role), true);
  }
  for (const role of ['ops_security', 'finance_admin', 'finance', 'cs_agent', 'zone_manager', null, undefined]) {
    assert.equal(canEditRateLimits(role), false);
  }
});

test('config values parse numbers and JSON strings without losing zero', () => {
  assert.equal(extractConfigNumber(50), 50);
  assert.equal(extractConfigNumber('"50"'), 50);
  assert.equal(extractConfigNumber('0'), 0);
  assert.equal(extractConfigNumber('abc'), null);
  assert.equal(extractConfigNumber(null), null);
  assert.equal(formatConfigValue(0), '0');
  assert.equal(formatConfigValue('50'), '50');
  assert.equal(formatConfigValue('abc'), '');
});

test('validation rejects empty, fractional, non-numeric and out-of-range values', () => {
  assert.deepEqual(validateRateLimitInput('1', bounds), { ok: true, value: 1 });
  assert.deepEqual(validateRateLimitInput('1000', bounds), { ok: true, value: 1000 });
  assert.match(validateRateLimitInput('0', bounds).error, /between 1 and 1000/);
  assert.match(validateRateLimitInput('1001', bounds).error, /between 1 and 1000/);
  assert.match(validateRateLimitInput('1.5', bounds).error, /whole number/);
  assert.match(validateRateLimitInput('abc', bounds).error, /whole number/);
  assert.match(validateRateLimitInput('', bounds).error, /Enter a value/);
});

test('rows are filtered to rate_limit keys and sorted with readable labels', () => {
  const rows = filterRateLimitConfigs([
    { key: 'platform_name', value: 'TEMBUS' },
    { key: 'rate_limit.public_tracking.max', value: 20 },
    { key: 'rate_limit.order_create.max', value: 50, bounds },
  ]);
  assert.deepEqual(rows.map((row) => row.key), [
    'rate_limit.order_create.max',
    'rate_limit.public_tracking.max',
  ]);
  assert.equal(rateLimitLabel(rows[0]), 'Order creation per-user requests');
  assert.equal(rateLimitLabel(rows[1]), 'rate_limit.public_tracking.max');
  assert.equal(rateLimitBoundsText(bounds), 'Allowed range: 1 to 1000 requests');
  assert.equal(
    rateLimitBoundsText({ ...bounds, min: 10, max: 3600, unit: 'seconds' }),
    'Allowed range: 10 to 3600 seconds',
  );
  assert.equal(rateLimitBoundsText(undefined), 'Bounds unavailable');
});
