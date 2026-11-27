import fs from 'fs';
import path from 'path';
import { buildSpec, renderContractsModule } from '../src/openapi/buildSpec';
import { collectRoutes, installHooks } from '../src/openapi/introspect';

/**
 * Regenerates `docs/api/admin-service.openapi.json` and the shared contract
 * types from the live router. Run from `backend/admin-service`:
 *   npm run openapi:generate
 */

process.env.INTERNAL_GATEWAY_SECRET =
  process.env.INTERNAL_GATEWAY_SECRET || 'openapi-generator-internal-gateway-secret-32b';

const records = installHooks();
const { routes } = require('../src/routes') as { routes: any };
const descriptors = collectRoutes(routes, records);
const spec = buildSpec(descriptors);

const repoRoot = path.resolve(__dirname, '../../..');
const specPath = path.join(repoRoot, 'docs/api/admin-service.openapi.json');
const contractsPath = path.join(repoRoot, 'packages/api-contracts/src/generated.ts');

fs.mkdirSync(path.dirname(specPath), { recursive: true });
fs.mkdirSync(path.dirname(contractsPath), { recursive: true });
fs.writeFileSync(specPath, `${JSON.stringify(spec, null, 2)}\n`);
fs.writeFileSync(contractsPath, renderContractsModule(spec));

const operations = Object.values(spec.paths).reduce((sum, byMethod) => sum + Object.keys(byMethod).length, 0);
console.log(`openapi: ${Object.keys(spec.paths).length} paths, ${operations} operations, ${descriptors.length} route layers`);
console.log(`openapi: wrote ${specPath}`);
console.log(`openapi: wrote ${contractsPath}`);

// Importing the router opens pg/redis handles; exit so the CLI does not hang.
process.exit(0);
