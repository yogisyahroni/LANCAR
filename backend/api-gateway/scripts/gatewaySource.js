// Contract tests assert wiring by matching gateway source text. LB-002 split
// src/index.ts into src/app/* and src/routes/*, so the source under test is the
// whole set of those modules joined in deterministic order (index.ts first).
const fs = require('node:fs');
const path = require('node:path');

const SRC = path.join(__dirname, '..', 'src');

function collect(dir) {
  const out = [];
  for (const entry of fs.readdirSync(dir, { withFileTypes: true }).sort((a, b) => a.name.localeCompare(b.name))) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) out.push(...collect(full));
    else if (entry.name.endsWith('.ts')) out.push(full);
  }
  return out;
}

// Registration order in src/index.ts. routes/adminAds registers before the
// generic /api/v1/admin proxy in routes/admin, so it is listed first here.
const ORDER = [
  'index.ts',
  'app/observability.ts',
  'app/directProxyPolicies.ts',
  'app/security.ts',
  'app/rateLimits.ts',
  'app/upstreams.ts',
  'routes/publicGuards.ts',
  'routes/auth.ts',
  'routes/platform.ts',
  'routes/commerce.ts',
  'routes/tracking.ts',
  'routes/support.ts',
  'routes/admin.ts#registerAdminRoutes',
  'routes/adminAds.ts',
  'routes/admin.ts#registerAdminSessionRoutes',
  'routes/payments.ts',
  'routes/mobile.ts',
  'routes/merchant.ts',
  'app/lifecycle.ts',
];

function readModule(rel) {
  const [file, marker] = rel.split('#');
  const text = fs.readFileSync(path.join(SRC, file), 'utf8').replace(/\r\n/g, '\n');
  if (!marker) return text;
  // admin.ts holds two registration functions that run at different points.
  const start = text.indexOf('export function ' + marker + '(');
  if (start < 0) throw new Error('missing function ' + marker + ' in ' + file);
  if (marker === 'registerAdminRoutes') return text.slice(0, start);
  return text.slice(start);
}

function readGatewaySource() {
  return ORDER.map(readModule)
    // registerX wrappers indent the original top-level source by two spaces.
    // Dropping that wrapper indent restores the text the contract needles expect.
    .map((text) => text.split('\n').map((line) => (line.startsWith('  ') ? line.slice(2) : line)).join('\n'))
    .join('\n');
}

module.exports = { readGatewaySource };
