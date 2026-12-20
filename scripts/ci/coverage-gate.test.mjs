/**
 * Regression tests for the per-service coverage gate configuration
 * (DX-2026-003).
 *
 * Why these exist: the gate only measures services listed in
 * `ci/coverage-thresholds.json`. A Go module that is missing from that file is
 * not "at 0%" - it is not measured at all, which is worse, because the report
 * looks complete while a whole service is invisible. That is exactly what
 * happened to `notification-service` and `support-ai-service`.
 *
 * These tests make that failure mode loud: any `backend/STAR/go.mod` that is
 * not in the manifest, and not covered by a written exclusion, fails the suite.
 *
 * Run: node --test scripts/ci/coverage-gate.test.mjs
 */

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync, existsSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '..', '..');
const THRESHOLDS = join(ROOT, 'ci', 'coverage-thresholds.json');

function config() {
  return JSON.parse(readFileSync(THRESHOLDS, 'utf8'));
}

/** Every directory under backend/ that contains a go.mod file. */
function goModuleDirs() {
  const backend = join(ROOT, 'backend');
  return readdirSync(backend, { withFileTypes: true })
    .filter((e) => e.isDirectory())
    .map((e) => 'backend/' + e.name)
    .filter((dir) => existsSync(join(ROOT, dir, 'go.mod')))
    .sort();
}

test('every Go module in backend/ is either measured or excluded with a reason', () => {
  const cfg = config();
  const measured = new Set(
    Object.entries(cfg.services)
      .filter((entry) => entry[1].ecosystem === 'go')
      .map((entry) => entry[0])
  );
  const excluded = cfg.excluded ?? {};

  const unmeasured = goModuleDirs().filter(
    (dir) => !measured.has(dir) && !(dir in excluded)
  );

  assert.deepEqual(
    unmeasured,
    [],
    'Go module(s) with no coverage floor and no written exclusion: ' +
      unmeasured.join(', ') +
      '. Add them to ci/coverage-thresholds.json after measuring them in CI, ' +
      'or record an exclusion with a reason under "excluded".'
  );
});

test('every excluded Go module states why it is excluded', () => {
  const cfg = config();
  for (const entry of Object.entries(cfg.excluded ?? {})) {
    const name = entry[0];
    const reason = entry[1];
    if (!name.startsWith('backend/')) continue;
    assert.equal(
      typeof reason,
      'string',
      'exclusion for ' + name + ' must be a reason string, not ' + typeof reason
    );
    assert.ok(
      reason.trim().length >= 20,
      'exclusion for ' + name + ' must explain why (got: ' + JSON.stringify(reason) + ')'
    );
  }
});

test('every measured Go service has a comparable floor and a profile path', () => {
  const cfg = config();
  for (const entry of Object.entries(cfg.services)) {
    const name = entry[0];
    const s = entry[1];
    if (s.ecosystem !== 'go') continue;
    assert.ok(s.profile, name + ': missing "profile"');
    assert.equal(s.metric, 'statement', name + ': Go metric must be "statement"');
    assert.equal(typeof s.baseline, 'number', name + ': baseline must be a number');
    assert.equal(typeof s.minimum, 'number', name + ': minimum must be a number');
    assert.ok(
      s.minimum <= s.baseline,
      name + ': minimum (' + s.minimum + ') must not exceed baseline (' + s.baseline + ')'
    );
    assert.ok(
      s.baseline - s.minimum <= 0.3 + 1e-9,
      name + ': floor may sit at most 0.3pp below baseline (baseline ' +
        s.baseline + ', minimum ' + s.minimum + ')'
    );
  }
});
