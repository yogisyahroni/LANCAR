/**
 * Tests for the skip counter used by the coverage-gate canary (DX-2026-003).
 *
 * The counter decides whether a green run actually ran its tests. If it
 * over-counts, the gate cries wolf; if it under-counts, a silently skipped
 * database test passes unnoticed - which is the exact failure this canary
 * exists to catch. So both directions are pinned here with fixtures whose
 * expected answer is known by construction.
 *
 * Run: node --test scripts/ci/go-skip-count.test.mjs
 */

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { countSkips } from './go-skip-count.mjs';

const ev = (obj) => JSON.stringify(obj);

test('counts a skipped test', () => {
  const text = [
    ev({ Action: 'run', Package: 'p', Test: 'TestDbThing' }),
    ev({ Action: 'skip', Package: 'p', Test: 'TestDbThing' }),
  ].join('\n');

  const r = countSkips(text);
  assert.equal(r.skips, 1);
  assert.deepEqual(r.names, ['p.TestDbThing']);
});

test('ignores package-level skips (no Test field)', () => {
  // A package with no test files reports Action:skip with no Test. Counting it
  // as a skipped test would make every service with one untested package look
  // like a gate failure.
  const text = [
    ev({ Action: 'skip', Package: 'p/cmd/api' }),
    ev({ Action: 'pass', Package: 'p/internal/domain', Test: 'TestFoo' }),
  ].join('\n');

  assert.equal(countSkips(text).skips, 0);
});

test('counts every skipped test across packages and sorts the names', () => {
  const text = [
    ev({ Action: 'skip', Package: 'z', Test: 'TestB' }),
    ev({ Action: 'skip', Package: 'a', Test: 'TestC' }),
    ev({ Action: 'skip', Package: 'a', Test: 'TestA' }),
    ev({ Action: 'pass', Package: 'a', Test: 'TestRuns' }),
  ].join('\n');

  const r = countSkips(text);
  assert.equal(r.skips, 3);
  assert.deepEqual(r.names, ['a.TestA', 'a.TestC', 'z.TestB']);
});

test('a run with no skips reports zero', () => {
  const text = [
    ev({ Action: 'run', Package: 'p', Test: 'TestFoo' }),
    ev({ Action: 'pass', Package: 'p', Test: 'TestFoo' }),
  ].join('\n');

  assert.equal(countSkips(text).skips, 0);
});

test('tolerates non-JSON lines and malformed JSON', () => {
  // go prints build errors and plain text around the JSON stream; a counter
  // that throws on those would fail the gate for the wrong reason.
  const text = [
    'FAIL\tpkg [build failed]',
    '{ this is not json',
    ev({ Action: 'skip', Package: 'p', Test: 'TestReal' }),
    '',
  ].join('\n');

  const r = countSkips(text);
  assert.equal(r.skips, 1);
  assert.deepEqual(r.names, ['p.TestReal']);
});

test('counts a test that both ran and skipped (table subtests)', () => {
  // Subtests appear as Test: "TestParent/sub"; each skipped subtest is its own
  // skipped test, which is what the canary needs to see.
  const text = [
    ev({ Action: 'skip', Package: 'p', Test: 'TestParent/case_a' }),
    ev({ Action: 'skip', Package: 'p', Test: 'TestParent/case_b' }),
    ev({ Action: 'pass', Package: 'p', Test: 'TestParent/case_c' }),
  ].join('\n');

  assert.equal(countSkips(text).skips, 2);
});
