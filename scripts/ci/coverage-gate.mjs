#!/usr/bin/env node
/**
 * Per-service coverage gate (DX-2026-003).
 *
 * Reads ci/coverage-thresholds.json, measures every service from its coverage
 * artifact, fails the build when a service drops below its floor, and emits:
 *   - ci/coverage-badge.json   shields.io endpoint schema
 *   - ci/coverage-badge.svg    self-contained flat badge for the README
 *   - ci/coverage-report.md    markdown table (also used for the PR comment)
 *   - $GITHUB_STEP_SUMMARY     when running under GitHub Actions
 *
 * Usage:
 *   node scripts/ci/coverage-gate.mjs                 # gate everything present
 *   node scripts/ci/coverage-gate.mjs --service frontend
 *   node scripts/ci/coverage-gate.mjs --allow-missing # local partial runs
 *   node scripts/ci/coverage-gate.mjs --list-go       # Go module dirs, one per line
 *
 * A missing artifact is a failure unless --allow-missing is passed: a gate that
 * silently skips the services it cannot see is not a gate.
 */

import { readFileSync, writeFileSync, existsSync, mkdirSync } from 'node:fs';
import { dirname, resolve, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '..', '..');
const THRESHOLDS = join(ROOT, 'ci', 'coverage-thresholds.json');

const argv = process.argv.slice(2);
const allowMissing = argv.includes('--allow-missing');
const listGo = argv.includes('--list-go');
const onlyService = (() => {
  const i = argv.indexOf('--service');
  return i >= 0 ? argv[i + 1] : null;
})();

if (listGo) {
  const cfg = JSON.parse(readFileSync(THRESHOLDS, 'utf8'));
  for (const [name, s] of Object.entries(cfg.services)) {
    if (s.ecosystem === 'go') console.log(name);
  }
  process.exit(0);
}

/** Statement coverage from a Go cover profile: covered stmt / total stmt. */
function goProfilePct(profilePath) {
  const text = readFileSync(profilePath, 'utf8');
  let covered = 0;
  let total = 0;
  for (const raw of text.split(/\r?\n/)) {
    const line = raw.trim();
    if (!line || line.startsWith('mode:')) continue;
    const m = /:(\d+)\.(\d+),(\d+)\.(\d+)\s+(\d+)\s+(\d+)$/.exec(line);
    if (!m) throw new Error(`unparsable cover profile line: ${line}`);
    const numStmt = Number(m[5]);
    const count = Number(m[6]);
    total += numStmt;
    if (count > 0) covered += numStmt;
  }
  if (total === 0) return 0;
  return (covered / total) * 100;
}

function nodeSummaryPct(summaryPath, metric) {
  const summary = JSON.parse(readFileSync(summaryPath, 'utf8'));
  const total = summary.total;
  if (!total || !total[metric]) {
    throw new Error(`coverage-summary.json has no total.${metric}`);
  }
  return Number(total[metric].pct);
}

function measure(name, cfg) {
  if (cfg.ecosystem === 'go') {
    const p = join(ROOT, cfg.profile);
    if (!existsSync(p)) return { state: 'missing', path: cfg.profile };
    return { state: 'ok', pct: goProfilePct(p), path: cfg.profile };
  }
  const p = join(ROOT, cfg.summary);
  if (!existsSync(p)) return { state: 'missing', path: cfg.summary };
  return { state: 'ok', pct: nodeSummaryPct(p, cfg.metric), path: cfg.summary };
}

function badgeColor(pct) {
  if (pct >= 80) return '#4c1';
  if (pct >= 60) return '#97ca00';
  if (pct >= 40) return '#dfb317';
  if (pct >= 20) return '#fe7d37';
  return '#e05d44';
}

function badgeSvg(label, message, color) {
  // 11px Verdana approximations, flat style, no external fonts.
  const w = (s) => Math.round(s.length * 6.2) + 10;
  const lw = w(label);
  const mw = w(message);
  const total = lw + mw;
  return `<svg xmlns="http://www.w3.org/2000/svg" width="${total}" height="20" role="img" aria-label="${label}: ${message}">
  <title>${label}: ${message}</title>
  <linearGradient id="s" x2="0" y2="100%">
    <stop offset="0" stop-color="#bbb" stop-opacity=".1"/>
    <stop offset="1" stop-opacity=".1"/>
  </linearGradient>
  <clipPath id="r"><rect width="${total}" height="20" rx="3" fill="#fff"/></clipPath>
  <g clip-path="url(#r)">
    <rect width="${lw}" height="20" fill="#555"/>
    <rect x="${lw}" width="${mw}" height="20" fill="${color}"/>
    <rect width="${total}" height="20" fill="url(#s)"/>
  </g>
  <g fill="#fff" text-anchor="middle" font-family="Verdana,Geneva,DejaVu Sans,sans-serif" font-size="11">
    <text x="${lw / 2}" y="14" fill="#010101" fill-opacity=".3">${label}</text>
    <text x="${lw / 2}" y="13">${label}</text>
    <text x="${lw + mw / 2}" y="14" fill="#010101" fill-opacity=".3">${message}</text>
    <text x="${lw + mw / 2}" y="13">${message}</text>
  </g>
</svg>
`;
}

// ---------------------------------------------------------------- run

const config = JSON.parse(readFileSync(THRESHOLDS, 'utf8'));
const names = Object.keys(config.services).filter((n) => !onlyService || n === onlyService);
if (names.length === 0) {
  console.error(`coverage-gate: no service matched --service ${onlyService}`);
  process.exit(2);
}

const rows = [];
let failed = 0;
let missing = 0;
let totalPct = 0;
let totalWeight = 0;

for (const name of names) {
  const cfg = config.services[name];
  const result = measure(name, cfg);
  if (result.state === 'missing') {
    missing += 1;
    rows.push({
      name,
      metric: cfg.metric,
      pct: null,
      minimum: cfg.minimum,
      delta: null,
      status: allowMissing ? 'SKIPPED' : 'MISSING',
      artifact: result.path,
    });
    if (!allowMissing) failed += 1;
    continue;
  }
  const pct = Math.round(result.pct * 100) / 100;
  const ok = pct >= cfg.minimum;
  if (!ok) failed += 1;
  totalPct += pct;
  totalWeight += 1;
  rows.push({
    name,
    metric: cfg.metric,
    pct,
    minimum: cfg.minimum,
    delta: Math.round((pct - cfg.minimum) * 100) / 100,
    status: ok ? 'PASS' : 'FAIL',
    artifact: result.path,
  });
}

const aggregate = totalWeight > 0 ? Math.round((totalPct / totalWeight) * 100) / 100 : 0;

// ---------------------------------------------------------------- report

const header = [
  '| Service | Metric | Coverage | Floor | Delta | Status |',
  '| --- | --- | ---: | ---: | ---: | :---: |',
];
const body = rows.map((r) => {
  const cov = r.pct === null ? 'n/a' : `${r.pct.toFixed(2)}%`;
  const delta = r.delta === null ? 'n/a' : `${r.delta >= 0 ? '+' : ''}${r.delta.toFixed(2)}`;
  const mark = r.status === 'PASS' ? 'PASS' : r.status === 'SKIPPED' ? 'SKIPPED' : 'FAIL';
  return `| \`${r.name}\` | ${r.metric} | ${cov} | ${r.minimum.toFixed(1)}% | ${delta} | ${mark} |`;
});

const verdict = failed === 0 ? 'PASS' : 'FAIL';
const report = [
  `## Coverage gate: ${verdict}`,
  '',
  `${rows.length - missing} service(s) measured, mean ${aggregate.toFixed(2)}%, ${failed} below floor` +
    (missing > 0 ? `, ${missing} artifact(s) missing.` : '.'),
  '',
  ...header,
  ...body,
  '',
  'Floors live in `ci/coverage-thresholds.json`. Raise a floor only after a green run proves it; lowering one requires an evidence note in `docs/task-evidence/DX-2026-003.md`.',
  '',
].join('\n');

mkdirSync(join(ROOT, 'ci'), { recursive: true });
writeFileSync(join(ROOT, 'ci', 'coverage-report.md'), report, 'utf8');

const badge = {
  schemaVersion: 1,
  label: 'coverage',
  message: `${aggregate.toFixed(1)}%`,
  color: badgeColor(aggregate),
};
writeFileSync(join(ROOT, 'ci', 'coverage-badge.json'), JSON.stringify(badge, null, 2) + '\n', 'utf8');
writeFileSync(
  join(ROOT, 'ci', 'coverage-badge.svg'),
  badgeSvg('coverage', `${aggregate.toFixed(1)}%`, badge.color),
  'utf8'
);

if (process.env.GITHUB_STEP_SUMMARY) {
  writeFileSync(process.env.GITHUB_STEP_SUMMARY, report, { flag: 'a' });
}

console.log(report);
if (failed > 0) {
  console.error(`coverage-gate: ${failed} service(s) below floor or missing artifact`);
  process.exit(1);
}
console.log('coverage-gate: all services at or above floor');
