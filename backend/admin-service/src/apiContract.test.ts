import fs from 'fs';
import path from 'path';
import { buildSpec, renderContractsModule } from './openapi/buildSpec';
import { collectRoutes, installHooks } from './openapi/introspect';

/**
 * Contract test: the committed OpenAPI document and the shared TS contract types
 * must match the router the process actually mounts. Regenerate with
 * `npm run openapi:generate` when this fails; a failure means the spec is stale,
 * not that the router is wrong.
 *
 * The router is introspected from the live Express stack (same code path as the
 * generator), so added, removed or re-pathed routes are caught in both
 * directions.
 */

process.env.INTERNAL_GATEWAY_SECRET =
  process.env.INTERNAL_GATEWAY_SECRET || 'api-contract-test-internal-gateway-secret-32b';

const repoRoot = path.resolve(__dirname, '../../..');
const SPEC_PATH = path.join(repoRoot, 'docs/api/admin-service.openapi.json');
const CONTRACTS_PATH = path.join(repoRoot, 'packages/api-contracts/src/generated.ts');

const records = installHooks();
// eslint-disable-next-line @typescript-eslint/no-var-requires
const { routes } = require('./routes') as { routes: any };
const generated = buildSpec(collectRoutes(routes, records));

type Operation = { operationId?: string; tags?: unknown; responses?: unknown };

const operationsOf = (spec: any): Array<[string, string, Operation]> => {
  const out: Array<[string, string, Operation]> = [];
  for (const [routePath, byMethod] of Object.entries<any>(spec.paths)) {
    for (const [method, operation] of Object.entries<Operation>(byMethod)) {
      out.push([routePath, method, operation]);
    }
  }
  return out;
};

describe('admin-service API contract', () => {
  it('committed OpenAPI document matches the live router', () => {
    const committed = JSON.parse(fs.readFileSync(SPEC_PATH, 'utf8'));
    expect(generated.paths).toEqual(committed.paths);
    expect(generated.info).toEqual(committed.info);
    expect(generated.components).toEqual(committed.components);
    expect(generated.tags).toEqual(committed.tags);
  });

  it('committed shared contract types match the generated module', () => {
    expect(fs.readFileSync(CONTRACTS_PATH, 'utf8')).toBe(renderContractsModule(generated));
  });

  it('is a non-empty OpenAPI 3.1 document with well-formed operations', () => {
    expect(generated.openapi).toBe('3.1.0');
    const operations = operationsOf(generated);
    expect(operations.length).toBeGreaterThan(0);

    const ids = operations.map(([, , operation]) => operation.operationId);
    expect(ids.filter((id) => !id)).toEqual([]);
    expect(new Set(ids).size).toBe(ids.length);

    for (const [routePath, method, operation] of operations) {
      const label = `${method.toUpperCase()} ${routePath}`;
      expect({ label, tags: operation.tags }).toEqual({
        label,
        tags: expect.any(Array),
      });
      expect({ label, responses: operation.responses }).toEqual({
        label,
        responses: expect.any(Object),
      });
    }
  });

  it('documents path parameters for every templated segment', () => {
    for (const [routePath, method, operation] of operationsOf(generated)) {
      const names = [...routePath.matchAll(/\{([A-Za-z0-9_]+)\}/g)].map((m) => m[1]);
      if (names.length === 0) continue;
      const params = ((operation as any).parameters || []) as Array<{ name: string; in: string; required: boolean }>;
      expect({ label: `${method.toUpperCase()} ${routePath}`, params: params.map((p) => p.name).sort() }).toEqual({
        label: `${method.toUpperCase()} ${routePath}`,
        params: [...names].sort(),
      });
      expect(params.every((p) => p.in === 'path' && p.required === true)).toBe(true);
    }
  });
});
