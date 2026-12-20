#!/usr/bin/env node
/**
 * Test the coverage gate itself by running it against fixture repositories.
 *
 * The gate is the thing that decides whether the project ships. A gate that
 * cannot fail is worse than no gate, because it stops people from checking.
 * So each case below builds a throwaway repo with a manifest, an optional
 * cover profile and optional skip counts, runs coverage-gate.mjs against it,
 * and asserts on the exit code.
 *
 * Cases:
 *   1. profile present, at/above floor     -> exit 0
 *   2. profile missing                     -> exit 1
 *   3. profile present but empty (0 stmt)  -> exit 1 (an empty profile is not
 *                                             "100% of nothing")
 *   4. skips above maxSkips                -> exit 1
 *   5. skips at maxSkips                   -> exit 0
 *   6. no skip data at all                 -> exit 0 (reported, not invented)
 *
 * Run: node --test scripts/ci/coverage-gate.behavior.test.mjs
 */

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, mkdirSync, writeFileSync, cpSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { spawnSync } from 'node:child_process';

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '..', '..');

/** A cover profile with `covered` of `total` statements covered. */
function profile({ covered, total }) {
  const lines = ['mode: set'];
  for (let i = 0; i < total; i += 1) {
    const count = i < covered ? 1 : 0;
    lines.push(`example.com/pkg/file.go:${i + 1}.1,${i + 1}.20 1 ${count}`);
  }
  return lines.join('\n') + '\n';
}

function makeRepo({ pct, skipCount, maxSkips, omitProfile = false, emptyProfile = false }) {
  const dir = mkdtempSync(join(tmpdir(), 'covgate-'));
  mkdirSync(join(dir, 'ci'), { recursive: true });
  mkdirSync(join(dir, 'scripts', 'ci'), { recursive: true });
  mkdirSync(join(dir, 'backend', 'svc'), { recursive: true });

  cpSync(join(ROOT, 'scripts', 'ci', 'coverage-gate.mjs'), join(dir, 'scripts', 'ci', 'coverage-gate.mjs'));

  const svc = {
    ecosystem: 'go',
    profile: 'backend/svc/coverage.out',
    metric: 'statement',
    baseline: pct,
    minimum: pct,
  };
  if (typeof maxSkips === 'number') svc.maxSkips = maxSkips;

  writeFileSync(
    join(dir, 'ci', 'coverage-thresholds.json'),
    JSON.stringify({ services: { 'backend/svc': svc } }, null, 2)
  );

  if (!omitProfile) {
    writeFileSync(
      join(dir, 'backend', 'svc', 'coverage.out'),
      emptyProfile ? 'mode: set\n' : profile({ covered: pct, total: 100 })
    );
  }

  if (typeof skipCount === 'number') {
    writeFileSync(
      join(dir, 'ci', 'skip-counts.json'),
      JSON.stringify({ 'backend/svc': { skips: skipCount, names: [] } }, null, 2)
    );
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

test('passes when coverage is at the floor', () => {
  withRepo({ pct: 50 }, (dir) => {
    const r = runGate(dir);
    assert.equal(r.code, 0, r.out);
    assert.match(r.out, /all services at or above floor/);
  });
});

test('fails when the profile is missing', () => {
  withRepo({ pct: 50, omitProfile: true }, (dir) => {
    const r = runGate(dir);
    assert.equal(r.code, 1, r.out);
    assert.match(r.out, /MISSING|missing/i);
  });
});

test('fails when the profile has zero statements', () => {
  // A profile with no statements would divide by nothing; an empty profile must
  // never be read as "perfect coverage".
  withRepo({ pct: 50, emptyProfile: true }, (dir) => {
    const r = runGate(dir);
    assert.equal(r.code, 1, r.out);
  });
});

test('fails when skips exceed maxSkips', () => {
  withRepo({ pct: 50, skipCount: 4, maxSkips: 2 }, (dir) => {
    const r = runGate(dir);
    assert.equal(r.code, 1, r.out);
    assert.match(r.out, /SKIP-FAIL/);
  });
});

test('passes when skips equal maxSkips exactly', () => {
  withRepo({ pct: 50, skipCount: 2, maxSkips: 2 }, (dir) => {
    const r = runGate(dir);
    assert.equal(r.code, 0, r.out);
  });
});

test('passes but reports nothing when skip data is absent', () => {
  // No skip-counts.json means "never looked", not "zero skips". The gate must
  // not invent a number, and must not fail for the absence of a canary input.
  withRepo({ pct: 50 }, (dir) => {
    const r = runGate(dir);
    assert.equal(r.code, 0, r.out);
  });
});
