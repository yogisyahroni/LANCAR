// Lightweight Prometheus-format metrics endpoint (REL-2026-001).
// Exposes process + HTTP SLI metrics at /metrics for Prometheus scrape.

type Labels = Record<string, string>;

function labelString(labels: Labels): string {
  const keys = Object.keys(labels).sort();
  if (keys.length === 0) return '';
  return '{' + keys.map((k) => `${k}="${labels[k].replace(/"/g, '\\"')}"`).join(',') + '}';
}

const counterValues = new Map<string, { labels: Labels; value: number }>();
const histogramValues = new Map<string, { labels: Labels; values: number[] }>();
const gaugeValues = new Map<string, { labels: Labels; help: string; value: number }>();

// incCounter is exported for feature counters (safety, calls) that share this
// Prometheus renderer instead of pulling in prom-client.
export function incCounter(name: string, labels: Labels = {}, value = 1) {
  const key = name + labelString(labels);
  const entry = counterValues.get(key);
  if (entry) entry.value += value;
  else counterValues.set(key, { labels, value });
}

export function setGauge(name: string, help: string, value: number, labels: Labels = {}) {
  gaugeValues.set(name + labelString(labels), {
    labels,
    help,
    value: Number.isFinite(value) ? value : 0,
  });
}

function observeHistogram(name: string, value: number, labels: Labels = {}) {
  const key = name + labelString(labels);
  const entry = histogramValues.get(key);
  if (entry) entry.values.push(value);
  else histogramValues.set(key, { labels, values: [value] });
}

export function metricsMiddleware(req: any, res: any, next: any) {
  const start = Date.now();
  res.on('finish', () => {
    const route = (req.route && req.route.path) || req.path || 'unknown';
    const method = req.method;
    const status = String(res.statusCode);
    incCounter('http_requests_total', { method, route, status_code: status });
    observeHistogram('http_request_duration_ms', Date.now() - start, { method, route });
  });
  next();
}

export function metricsHandler(_req: any, res: any) {
  const lines: string[] = [];
  lines.push('# HELP process_uptime_seconds Process uptime in seconds');
  lines.push('# TYPE process_uptime_seconds gauge');
  lines.push(`process_uptime_seconds ${process.uptime()}`);
  lines.push('# HELP process_resident_memory_bytes Resident memory in bytes');
  lines.push('# TYPE process_resident_memory_bytes gauge');
  lines.push(`process_resident_memory_bytes ${process.memoryUsage().rss}`);
  lines.push('# HELP http_requests_total Total HTTP requests');
  lines.push('# TYPE http_requests_total counter');
  for (const [key, entry] of counterValues) {
    lines.push(`${key.split('{')[0]}${labelString(entry.labels)} ${entry.value}`);
  }
  const declaredGauges = new Set<string>();
  for (const [key, entry] of gaugeValues) {
    const name = key.split('{')[0];
    if (!declaredGauges.has(name)) {
      declaredGauges.add(name);
      lines.push(`# HELP ${name} ${entry.help}`);
      lines.push(`# TYPE ${name} gauge`);
    }
    lines.push(`${name}${labelString(entry.labels)} ${entry.value}`);
  }
  lines.push('# HELP http_request_duration_ms HTTP request duration in ms');
  lines.push('# TYPE http_request_duration_ms summary');
  for (const [key, entry] of histogramValues) {
    const name = key.split('{')[0];
    const vals = [...entry.values].sort((a, b) => a - b);
    const p50 = vals[Math.floor(vals.length * 0.5)] || 0;
    const p95 = vals[Math.floor(vals.length * 0.95)] || 0;
    const p99 = vals[Math.floor(vals.length * 0.99)] || 0;
    const ls = labelString(entry.labels);
    const inner = ls === '' ? '' : ls.slice(1, -1) + ',';
    lines.push(`${name}{${inner}quantile="0.5"} ${p50}`);
    lines.push(`${name}{${inner}quantile="0.95"} ${p95}`);
    lines.push(`${name}{${inner}quantile="0.99"} ${p99}`);
    lines.push(`${name}_count${ls} ${vals.length}`);
  }
  res.set('Content-Type', 'text/plain; version=0.0.4; charset=utf-8');
  res.send(lines.join('\n') + '\n');
}