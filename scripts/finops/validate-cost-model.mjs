#!/usr/bin/env node
// Validates deploy/finops/cost-model.json (OPS-2026-002).
//
// The cost model is the tagging and budget source of truth. A service that
// exists in docker compose but has no owner/tier is an untagged cost, so this
// check fails instead of letting spend disappear from the dashboard.
//
//   node scripts/finops/validate-cost-model.mjs
//   node scripts/finops/validate-cost-model.mjs --services a,b,c   # test override

import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', '..');
const args = process.argv.slice(2);
const argValue = (name) => {
  const index = args.indexOf(name);
  return index >= 0 ? args[index + 1] : undefined;
};

const modelPath = argValue('--model') || path.join(repoRoot, 'deploy', 'finops', 'cost-model.json');
const costSourcePath = path.join(
  repoRoot,
  'backend',
  'admin-service',
  'src',
  'services',
  'costObservability.ts',
);

const errors = [];
const fail = (message) => errors.push(message);

const composeServices = () => {
  const override = argValue('--services');
  if (override) return override.split(',').map((value) => value.trim()).filter(Boolean);
  try {
    return execFileSync('docker', ['compose', 'config', '--services'], {
      cwd: repoRoot,
      encoding: 'utf8',
      stdio: ['ignore', 'pipe', 'pipe'],
    })
      .split(/\r?\n/)
      .map((value) => value.trim())
      .filter(Boolean);
  } catch (error) {
    console.error(
      `Cannot enumerate docker compose services: ${error instanceof Error ? error.message : String(error)}`,
    );
    process.exit(2);
  }
};

let model;
try {
  model = JSON.parse(fs.readFileSync(modelPath, 'utf8'));
} catch (error) {
  console.error(`Cannot read cost model at ${modelPath}: ${error instanceof Error ? error.message : String(error)}`);
  process.exit(2);
}

const positive = (value) => Number.isFinite(Number(value)) && Number(value) > 0;

if (!model.version) fail('model.version is required');
if (model.currency !== 'IDR') fail(`model.currency must be IDR, got ${JSON.stringify(model.currency)}`);
if (!model.budget_basis) fail('model.budget_basis is required');

if (!positive(model.targets?.cost_per_order_idr)) {
  fail('model.targets.cost_per_order_idr must be a positive number');
}

const owners = model.owners || {};
if (Object.keys(owners).length === 0) fail('model.owners must declare at least one owner');
for (const [name, owner] of Object.entries(owners)) {
  if (!owner?.cost_centre) fail(`owners.${name} needs a cost_centre`);
}

const tiers = model.tiers || {};
if (Object.keys(tiers).length === 0) fail('model.tiers must declare at least one tier');
for (const [name, tier] of Object.entries(tiers)) {
  if (!positive(tier?.monthly_budget_idr)) {
    fail(`tiers.${name}.monthly_budget_idr must be a positive number`);
  }
}

const environments = model.environments || {};
if (Object.keys(environments).length === 0) fail('model.environments must declare at least one environment');
for (const [name, environment] of Object.entries(environments)) {
  const share = Number(environment?.monthly_budget_share_of_production);
  if (!Number.isFinite(share) || share <= 0 || share > 1) {
    fail(`environments.${name}.monthly_budget_share_of_production must be within (0, 1]`);
  }
  if (!environment?.cost_centre_suffix) fail(`environments.${name} needs a cost_centre_suffix`);
}

const services = model.services || {};
const compose = composeServices();
for (const service of compose) {
  const tag = services[service];
  if (!tag) {
    fail(`service "${service}" runs in docker compose but has no owner/tier tag`);
    continue;
  }
  if (!owners[tag.owner]) fail(`services.${service}.owner "${tag.owner}" is not declared in owners`);
  if (!tiers[tag.tier]) fail(`services.${service}.tier "${tag.tier}" is not declared in tiers`);
}
for (const service of Object.keys(services)) {
  if (!compose.includes(service)) {
    fail(`services.${service} is tagged but no such service exists in docker compose`);
  }
}

let costSource = '';
try {
  costSource = fs.readFileSync(costSourcePath, 'utf8');
} catch (error) {
  fail(`cannot read the cost usage query at ${costSourcePath}: ${error instanceof Error ? error.message : String(error)}`);
}

const unitOwners = model.cost_unit_owners || {};
if (Object.keys(unitOwners).length === 0) fail('model.cost_unit_owners must map usage units to services');
for (const [unitCode, service] of Object.entries(unitOwners)) {
  if (!/^[a-z][a-z0-9_]*(:)?$/.test(unitCode)) {
    fail(`cost_unit_owners key "${unitCode}" must be a unit code, or a prefix ending in ":"`);
  }
  if (!services[service]) {
    fail(`cost_unit_owners["${unitCode}"] points at "${service}", which is not a tagged service`);
  }
  const lookup = unitCode.endsWith(':') ? unitCode.slice(0, -1) : unitCode;
  if (costSource && !costSource.includes(`'${lookup}`)) {
    fail(`cost_unit_owners["${unitCode}"] has no matching unit code in costObservability.ts`);
  }
}

if (errors.length > 0) {
  console.error(`FinOps cost model INVALID (${errors.length} problem${errors.length === 1 ? '' : 's'}):`);
  for (const error of errors) console.error(`  - ${error}`);
  process.exit(1);
}

const totalProductionBudget = Object.values(services).reduce(
  (sum, tag) => sum + Number(tiers[tag.tier].monthly_budget_idr),
  0,
);
console.log(
  `FinOps cost model OK: ${Object.keys(services).length} tagged services, ` +
    `${Object.keys(unitOwners).length} cost units, production budget IDR ${totalProductionBudget.toLocaleString('id-ID')}`,
);
for (const [name, environment] of Object.entries(environments)) {
  const budget = Math.round(totalProductionBudget * Number(environment.monthly_budget_share_of_production));
  console.log(`  ${name}: IDR ${budget.toLocaleString('id-ID')}/month`);
}
