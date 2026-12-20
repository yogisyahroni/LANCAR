/**
 * Tests for per-file ("critical files") coverage floors in the coverage gate.
 *
 * Why these exist: a service-wide percentage hides the money paths. order-service
 * can clear its 38% floor while its refund and payout files sit far below that,
 * and nothing in the report would say so. The floor below only helps if it can
 * actually fail, so every dangerous shape is pinned here:
 *
 *   - a pattern matching no file  -> FAIL  (otherwise it reports PASS forever
 *                                          while measuring nothing)
 *   - an empty pattern list       -> FAIL  (same risk, different typo)
 *   - a missing profile           -> FAIL  (nothing to measure)
 *   - coverage below the floor    -> FAIL
 *   - coverage at/above the floor -> PASS  (proves the test is not just "always red")
 *
 * Run: node --test scripts/ci/critical-files.test.mjs
 */

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, mkdirSync, writeFileSync, cpSync, rmSync, readFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { spawnSync } from 'node:child_process';

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '..', '..');

/**
 * Build a cover profile whose lines use a realistic import path
 * (`tembus/order-service/internal/...`), so the gate's prefix stripping is
 * exercised rather than assumed.
 */
function profile(lines) {
  const out = ['mode: set'];
  for (const l of lines) {
    const count = l.covered ? 1 : 0;
    out.push(`tembus/order-service/${l.file}:1.1,1.20 ${l.stmts ?? 1} ${count}`);
  }
  return out.join('\n') + '\n';
}

function makeRepo({ criticalFiles, profileLines, omitProfile = false }) {
  const dir = mkdtempSync(join(tmpdir(), 'critfiles-'));
  mkdirSync(join(dir, 'ci'), { recursive: true });
  mkdirSync(join(dir, 'scripts', 'ci'), { recursive: true });
  mkdirSync(join(dir, 'backend', 'svc'), { recursive: true });

  cpSync(join(ROOT, 'scripts', 'ci', 'coverage-gate.mjs'), join(dir, 'scripts', 'ci', 'coverage-gate.mjs'));

  writeFileSync(
    join(dir, 'ci', 'coverage-thresholds.json'),
    JSON.stringify(
      {
        services: {
          'backend/svc': {
            ecosystem: 'go',
            profile: 'backend/svc/coverage.out',
            metric: 'statement',
            baseline: 10,
            minimum: 10,
            criticalFiles,
          },
        },
      },
      null,
      2
    )
  );

  if (!omitProfile) {
    writeFileSync(join(dir, 'backend', 'svc', 'coverage.out'), profile(profileLines));
  }
  return dir;
}

function runGate(dir) {
  const r = spawnSync(process.execPath, [join(dir, 'scripts', 'ci', 'coverage-gate.mjs')], {
    cwd: dir,
    encoding: 'utf8',
  });
  return { code: r.status, out: (r.stdout || '') + (r.stderr || '') };
}

function withRepo(opts, fn) {
  const dir = makeRepo(opts);
  try {
    return fn(dir);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

// 1 covered out of 2 statements = 50%.
const HALF = {
  file: 'internal/service/refund_service.go',
  covered: true,
};
const HALF_MISS = {
  file: 'internal/service/refund_service.go',
  covered: false,
};

test('fails when a pattern matches no file', () => {
  withRepo(
    {
      criticalFiles: [{ name: 'refund', patterns: ['internal/service/no_such_file'], minimum: 1 }],
      profileLines: [HALF, HALF_MISS],
    },
    (dir) => {
      const r = runGate(dir);
      assert.equal(r.code, 1, r.out);
      assert.match(r.out, /NO-MATCH/);
    }
  );
});

test('fails when the pattern list is empty', () => {
  withRepo(
    {
      criticalFiles: [{ name: 'refund', patterns: [], minimum: 1 }],
      profileLines: [HALF, HALF_MISS],
    },
    (dir) => {
      const r = runGate(dir);
      assert.equal(r.code, 1, r.out);
      assert.match(r.out, /EMPTY-PATTERN/);
    }
  );
});

test('fails when the profile is missing', () => {
  withRepo(
    {
      criticalFiles: [{ name: 'refund', patterns: ['internal/service/refund'], minimum: 1 }],
      profileLines: [],
      omitProfile: true,
    },
    (dir) => {
      const r = runGate(dir);
      assert.equal(r.code, 1, r.out);
    }
  );
});

test('fails when critical coverage is below its floor', () => {
  // 1 of 2 statements covered = 50%, floor 80%.
  withRepo(
    {
      criticalFiles: [{ name: 'refund', patterns: ['internal/service/refund'], minimum: 80 }],
      profileLines: [HALF, HALF_MISS],
    },
    (dir) => {
      const r = runGate(dir);
      assert.equal(r.code, 1, r.out);
      assert.match(r.out, /FAIL/);
    }
  );
});

test('passes when critical coverage meets its floor', () => {
  // Both statements covered = 100%, floor 80%. This case exists so the ones
  // above cannot pass by the gate simply being red all the time.
  withRepo(
    {
      criticalFiles: [{ name: 'refund', patterns: ['internal/service/refund'], minimum: 80 }],
      profileLines: [
        { file: 'internal/service/refund_service.go', covered: true },
        { file: 'internal/service/refund_service.go', covered: true },
      ],
    },
    (dir) => {
      const r = runGate(dir);
      assert.equal(r.code, 0, r.out);
      assert.match(r.out, /Critical files/);
    }
  );
});

test('ignores _test.go files when measuring critical coverage', () => {
  // A test file in the profile must not be counted as money-path code, or the
  // percentage would be inflated by the tests themselves.
  withRepo(
    {
      criticalFiles: [{ name: 'refund', patterns: ['internal/service/refund'], minimum: 1 }],
      profileLines: [
        { file: 'internal/service/refund_service_test.go', covered: true, stmts: 100 },
        { file: 'internal/service/refund_service.go', covered: false, stmts: 1 },
      ],
    },
    (dir) => {
      const r = runGate(dir);
      // 0 of 1 real money-path statement covered, floor is 1 -> fails.
      assert.equal(r.code, 1, r.out);
      const report = readFileSync(join(dir, 'ci', 'coverage-report.md'), 'utf8');
      assert.match(report, /0\.00%/);
    }
  );
});
