#!/usr/bin/env node
/**
 * Count tests that were SKIPPED rather than run, from `go test -json` output.
 *
 * Why this exists: the coverage gate fails when a profile is missing, but a
 * skipped test leaves a perfectly valid profile behind. A database-backed test
 * that silently skips still contributes its un-covered statements, so coverage
 * quietly falls and nobody can tell whether the number dropped because code
 * changed or because a test stopped running. The difference matters: the first
 * is a real regression, the second is a gate that measures nothing.
 *
 * `go test -json` emits Action:"skip" both for a whole package (no Test field)
 * and for individual tests (Test field present). Only the latter is a test
 * that was skipped; a package-level skip usually means "no test files", which
 * is a different fact and is already visible in the coverage profile.
 *
 * Usage:
 *   node scripts/ci/go-skip-count.mjs --input fixtures/go.json --output out.json
 *   cat fixtures/go.json | node scripts/ci/go-skip-count.mjs
 */

import { readFileSync, writeFileSync } from 'node:fs';

/**
 * @param {string} text raw `go test -json` output (JSON Lines)
 * @returns {{skips: number, names: string[]}} skipped test count and names
 */
export function countSkips(text) {
  const names = [];
  for (const raw of text.split(/\r?\n/)) {
    const line = raw.trim();
    if (!line.startsWith('{')) continue; // build errors and go's own chatter
    let ev;
    try {
      ev = JSON.parse(line);
    } catch {
      continue; // a truncated stream must not crash the counter
    }
    if (ev.Action !== 'skip') continue;
    if (!ev.Test) continue; // package-level skip, not a skipped test
    names.push(ev.Package ? ev.Package + '.' + ev.Test : ev.Test);
  }
  names.sort();
  return { skips: names.length, names };
}

function main(argv) {
  const i = argv.indexOf('--input');
  const o = argv.indexOf('--output');
  const inputPath = i >= 0 ? argv[i + 1] : null;
  const outputPath = o >= 0 ? argv[o + 1] : null;

  const text = inputPath ? readFileSync(inputPath, 'utf8') : readFileSync(0, 'utf8');
  const result = countSkips(text);

  const payload = JSON.stringify(result, null, 2) + '\n';
  if (outputPath) writeFileSync(outputPath, payload, 'utf8');
  else process.stdout.write(payload);

  return 0;
}

const invokedDirectly =
  process.argv[1] && process.argv[1].endsWith('go-skip-count.mjs');
if (invokedDirectly) process.exit(main(process.argv.slice(2)));
