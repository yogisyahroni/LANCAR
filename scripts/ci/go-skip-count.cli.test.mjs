/**
 * End-to-end tests for scripts/ci/go-skip-count.py.
 *
 * Why these exist: the counter's own unit tests passed while the workflow step
 * using it failed in CI with `JSONDecodeError`. The unit tests exercised the
 * counting function; the bug was in how the CLI assembled the output file. A
 * test that never runs the CLI cannot catch that class of failure, which is the
 * only class that mattered here.
 *
 * So these tests spawn the real process, with real input files, and parse the
 * result with a real JSON parser.
 *
 * Run: node --test scripts/ci/go-skip-count.cli.test.mjs
 */

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, writeFileSync, readFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { spawnSync } from 'node:child_process';

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '..', '..');
const SCRIPT = join(ROOT, 'scripts', 'ci', 'go-skip-count.py');

/**
 * Pick the Python the platform actually has.
 *
 * CI runners expose `python3`; Windows developers usually have only `python`.
 * Hardcoding one of them makes these tests either fail on a developer machine
 * or, worse, "pass" because the interpreter could not be found and the spawn
 * error was mistaken for the behaviour under test. Resolving it up front means
 * a missing interpreter fails loudly and for the right reason.
 */
function pythonBin() {
  for (const candidate of ['python3', 'python']) {
    const probe = spawnSync(candidate, ['--version'], { encoding: 'utf8' });
    if (probe.status === 0) return candidate;
  }
  throw new Error('no python3/python on PATH; these tests need one to run the CLI');
}

const PYTHON = pythonBin();

const ev = (obj) => JSON.stringify(obj);

function withTmp(fn) {
  const dir = mkdtempSync(join(tmpdir(), 'skipcount-'));
  try {
    return fn(dir);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

function runCli(dir, pairs) {
  const out = join(dir, 'skip-counts.json');
  const r = spawnSync(PYTHON, [SCRIPT, out, ...pairs], {
    cwd: dir,
    encoding: 'utf8',
  });
  return { code: r.status, out, stdout: r.stdout || '', stderr: r.stderr || '' };
}

test('writes one valid JSON object for several services', () => {
  // Two services with different skip counts. If the writer appends entries and
  // forgets the closing brace - the bug this file exists for - the parse below
  // throws and the test fails.
  withTmp((dir) => {
    const a = join(dir, 'a.json');
    const b = join(dir, 'b.json');
    writeFileSync(
      a,
      [
        ev({ Action: 'skip', Package: 'p', Test: 'TestDbOne' }),
        ev({ Action: 'skip', Package: 'p', Test: 'TestDbTwo' }),
        ev({ Action: 'pass', Package: 'p', Test: 'TestRuns' }),
      ].join('\n')
    );
    writeFileSync(
      b,
      [ev({ Action: 'pass', Package: 'q', Test: 'TestOkay' })].join('\n')
    );

    const r = runCli(dir, ['backend/one=' + a, 'backend/two=' + b]);
    assert.equal(r.code, 0, r.stderr || r.stdout);

    const parsed = JSON.parse(readFileSync(r.out, 'utf8'));
    assert.equal(parsed['backend/one'].skips, 2);
    assert.equal(parsed['backend/two'].skips, 0);
    assert.deepEqual(parsed['backend/one'].names, ['p.TestDbOne', 'p.TestDbTwo']);
  });
});

test('a single service still produces a parseable object', () => {
  withTmp((dir) => {
    const a = join(dir, 'a.json');
    writeFileSync(a, [ev({ Action: 'skip', Package: 'p', Test: 'TestOnly' })].join('\n'));

    const r = runCli(dir, ['backend/only=' + a]);
    assert.equal(r.code, 0, r.stderr || r.stdout);
    const parsed = JSON.parse(readFileSync(r.out, 'utf8'));
    assert.equal(Object.keys(parsed).length, 1);
    assert.equal(parsed['backend/only'].skips, 1);
  });
});

test('a missing input file is recorded as unmeasured, not as zero', () => {
  // "not measured" and "zero skips" are different facts. Reporting the first
  // as the second would let a broken measurement look like a clean run.
  withTmp((dir) => {
    const r = runCli(dir, ['backend/gone=' + join(dir, 'does-not-exist.json')]);
    assert.equal(r.code, 0, r.stderr || r.stdout);
    const parsed = JSON.parse(readFileSync(r.out, 'utf8'));
    assert.equal(parsed['backend/gone'].skips, null);
    assert.ok(parsed['backend/gone'].error);
  });
});

test('rejects a malformed pair argument', () => {
  // This used to "pass" for the wrong reason: python3 was missing on Windows,
  // so the spawn failed non-zero and the assertion saw a bad exit code without
  // the CLI ever rejecting anything. Now the interpreter is resolved, and the
  // stderr is checked so a crash cannot impersonate a validation error.
  withTmp((dir) => {
    const r = runCli(dir, ['backend/one']);
    assert.notEqual(r.code, 0);
    assert.match(r.stderr, /<service>=<input\.json>/);
  });
});
