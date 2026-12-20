#!/usr/bin/env node
// Asserts that deploy/observability/alertmanager.yml.tmpl routes by severity:
// critical pages PagerDuty AND posts to the critical Slack channel, warning
// posts to Slack only, and a critical alert inhibits the warning copy of the
// same alertname + service_name.
//
// It starts the real prom/alertmanager image with the real rendered config and
// points both receivers at a local sink, so a broken route tree fails here
// instead of during an incident. Requires Docker.
//
//   node scripts/observability/check-alert-routing.mjs

import { spawnSync } from 'node:child_process';
import { createServer } from 'node:http';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const repoRoot = resolve(dirname(fileURLToPath(import.meta.url)), '..', '..');
const configDir = join(repoRoot, 'deploy', 'observability');
const image = process.env.ALERTMANAGER_IMAGE ?? 'prom/alertmanager:v0.28.1';
const sinkPort = Number(process.env.SINK_PORT ?? 18080);
const apiPort = Number(process.env.ALERTMANAGER_TEST_PORT ?? 19093);
const container = 'tembus-alertmanager-routing-test';
const CRITICAL_CHANNEL = '#critical';
// Root group_wait is 30s and the warning route inherits it, so the warning
// notification cannot arrive sooner than that.
const deadline = 90_000;

const received = [];
const sink = createServer((req, res) => {
  let raw = '';
  req.on('data', (chunk) => {
    raw += chunk;
  });
  req.on('end', () => {
    let body = null;
    try {
      body = JSON.parse(raw);
    } catch {
      body = raw;
    }
    received.push({ path: req.url ?? '', body });
    res.writeHead(200, { 'content-type': 'application/json' });
    res.end('{}');
  });
});

const failures = [];
const check = (name, ok, detail) => {
  if (ok) {
    console.log(`  PASS  ${name}`);
  } else {
    failures.push(`${name}${detail ? `: ${detail}` : ''}`);
    console.log(`  FAIL  ${name}${detail ? ` -> ${detail}` : ''}`);
  }
};

const sleep = (ms) => new Promise((done) => setTimeout(done, ms));

const docker = (...args) => {
  const result = spawnSync('docker', args, { encoding: 'utf8' });
  if (result.error) throw result.error;
  return result;
};

const postAlerts = async (alerts) => {
  const response = await fetch(`http://127.0.0.1:${apiPort}/api/v2/alerts`, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify(alerts),
  });
  if (response.status !== 200) {
    throw new Error(`POST /api/v2/alerts -> ${response.status} ${await response.text()}`);
  }
};

const waitForReady = async () => {
  const until = Date.now() + 30_000;
  while (Date.now() < until) {
    try {
      const response = await fetch(`http://127.0.0.1:${apiPort}/-/ready`);
      if (response.ok) return;
    } catch {
      // not listening yet
    }
    await sleep(500);
  }
  throw new Error(`Alertmanager did not become ready on 127.0.0.1:${apiPort}`);
};

const pagerdutyPayloads = () =>
  received.filter((r) => r.path === '/pagerduty').map((r) => r.body);
const slackPayloads = () =>
  received.filter((r) => r.path === '/slack').map((r) => r.body);
const slackTitle = (payload) => payload?.attachments?.[0]?.title ?? '';
const slackText = (payload) =>
  [payload?.text, payload?.attachments?.[0]?.text].filter(Boolean).join(' ');

const main = async () => {
  await new Promise((done) => sink.listen(sinkPort, '0.0.0.0', done));
  console.log(`sink listening on :${sinkPort}`);

  docker('rm', '-f', container);
  const started = docker(
    'run', '-d', '--name', container,
    '--add-host', 'host.docker.internal:host-gateway',
    '-p', `${apiPort}:9093`,
    '-e', 'ALERTMANAGER_TEMPLATE=/cfg/alertmanager.yml.tmpl',
    '-e', 'PAGERDUTY_SERVICE_KEY=routing-test-key',
    '-e', `PAGERDUTY_EVENTS_URL=http://host.docker.internal:${sinkPort}/pagerduty`,
    '-e', `SLACK_WEBHOOK_URL=http://host.docker.internal:${sinkPort}/slack`,
    '-e', `SLACK_CHANNEL_CRITICAL=${CRITICAL_CHANNEL}`,
    '-v', `${configDir}:/cfg:ro`,
    '--entrypoint', '/bin/sh',
    image, '/cfg/alertmanager-entrypoint.sh',
  );
  if (started.status !== 0) {
    throw new Error(`docker run failed: ${started.stderr.trim()}`);
  }
  console.log(`alertmanager container ${container} started from ${image}`);

  await waitForReady();
  console.log('alertmanager ready, posting probe alerts');

  const startsAt = new Date().toISOString();
  await postAlerts([
    {
      labels: {
        alertname: 'TembusDbConnectionSaturation',
        service_name: 'auth-service',
        slo: 'db-saturation',
        severity: 'critical',
      },
      annotations: { summary: 'routing probe critical', description: 'synthetic critical alert' },
      startsAt,
    },
    {
      labels: {
        alertname: 'TembusHighServerLatency',
        service_name: 'auth-service',
        slo: 'api-latency',
        severity: 'warning',
      },
      annotations: { summary: 'routing probe warning', description: 'synthetic warning alert' },
      startsAt,
    },
    {
      // Same alertname + service_name as the critical above, so the inhibit
      // rule must suppress this copy.
      labels: {
        alertname: 'TembusDbConnectionSaturation',
        service_name: 'auth-service',
        slo: 'db-saturation',
        severity: 'warning',
      },
      annotations: { summary: 'routing probe inhibited', description: 'must not be notified' },
      startsAt,
    },
    {
      // RH-017 butir 3. Alert antrean banding adalah kepatuhan, bukan sekadar
      // operasional, jadi ia harus benar-benar sampai ke kanal — bukan hanya
      // ada di slo.yaml. Probe ini membuktikan rantai rule → receiver →
      // kanal untuk alert itu, membedakan service_name dari probe di atas agar
      // inhibit rule (alertname + service_name) tidak menelannya.
      labels: {
        alertname: 'TembusRideAppealNearHardLimit',
        service_name: 'order-service',
        slo: 'ride-appeal-compliance',
        severity: 'critical',
      },
      annotations: {
        summary: 'routing probe ride appeal near hard limit',
        description: 'synthetic appeal queue compliance alert',
      },
      startsAt,
    },
  ]);

  const until = Date.now() + deadline;
  let apiAlerts = [];
  while (Date.now() < until) {
    const response = await fetch(`http://127.0.0.1:${apiPort}/api/v2/alerts`);
    apiAlerts = response.ok ? await response.json() : [];
    const inhibited = apiAlerts.some(
      (alert) =>
        alert.annotations?.summary === 'routing probe inhibited' &&
        (alert.status?.inhibitedBy?.length ?? 0) > 0,
    );
    const paged = pagerdutyPayloads().length > 0;
    const warned = slackPayloads().some((payload) => slackTitle(payload).startsWith('[WARNING]'));
    if (inhibited && paged && warned) break;
    await sleep(1000);
  }

  console.log('\nassertions');

  const pages = pagerdutyPayloads();
  check(
    'critical pages PagerDuty',
    pages.some((payload) => payload?.payload?.severity === 'critical'),
    JSON.stringify(pages.map((payload) => payload?.payload?.severity)),
  );
  check(
    'PagerDuty page carries the service and rule',
    pages.some(
      (payload) =>
        payload?.payload?.component === 'auth-service' &&
        payload?.payload?.class === 'TembusDbConnectionSaturation',
    ),
    JSON.stringify(pages.map((payload) => [payload?.payload?.component, payload?.payload?.class])),
  );

  const slacks = slackPayloads();
  check(
    `critical posts to the ${CRITICAL_CHANNEL} channel`,
    slacks.some(
      (payload) =>
        payload?.channel === CRITICAL_CHANNEL && slackTitle(payload).startsWith('[CRITICAL]'),
    ),
    JSON.stringify(slacks.map((payload) => [payload?.channel, slackTitle(payload)])),
  );
  check(
    'warning posts to Slack without the critical channel',
    slacks.some(
      (payload) =>
        !payload?.channel && slackTitle(payload).startsWith('[WARNING]'),
    ),
    JSON.stringify(slacks.map((payload) => [payload?.channel, slackTitle(payload)])),
  );

  const inhibitedAlert = apiAlerts.find(
    (alert) => alert.annotations?.summary === 'routing probe inhibited',
  );
  check(
    'critical inhibits the warning copy of the same alertname + service',
    (inhibitedAlert?.status?.inhibitedBy?.length ?? 0) > 0,
    inhibitedAlert ? JSON.stringify(inhibitedAlert.status) : 'alert not found in API',
  );
  check(
    'inhibited alert is not notified to Slack',
    !slacks.some((payload) => slackText(payload).includes('routing probe inhibited')),
  );

  // RH-017 butir 3: alert antrean banding harus benar-benar sampai ke kanal.
  // Tanpa assertion ini, menambahkan alert ke slo.yaml hanya menghasilkan berkas
  // yang terlihat benar; tidak ada yang membuktikan seorang petugas akan
  // menerima kabarnya.
  check(
    'ride-appeal compliance alert pages PagerDuty',
    pages.some(
      (payload) =>
        payload?.payload?.component === 'order-service' &&
        payload?.payload?.class === 'TembusRideAppealNearHardLimit',
    ),
    JSON.stringify(pages.map((payload) => [payload?.payload?.component, payload?.payload?.class])),
  );
  check(
    'ride-appeal compliance alert posts to the critical Slack channel',
    slacks.some(
      (payload) =>
        payload?.channel === CRITICAL_CHANNEL &&
        slackTitle(payload).includes('TembusRideAppealNearHardLimit'),
    ),
    JSON.stringify(slacks.map((payload) => [payload?.channel, slackTitle(payload)])),
  );

  if (failures.length > 0) {
    throw new Error(`${failures.length} routing assertion(s) failed`);
  }
  console.log('\nalert routing OK');
};

try {
  await main();
} catch (error) {
  console.error(`\nFAILED: ${error.message}`);
  const logs = docker('logs', '--tail', '40', container);
  if (logs.stdout?.trim()) console.error(`\nalertmanager logs:\n${logs.stdout.trim()}`);
  process.exitCode = 1;
} finally {
  docker('rm', '-f', container);
  sink.close();
}
