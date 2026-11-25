import { NextFunction, Request, Response } from 'express';

// App-layer mirror of the edge rules in docs/cloudflare-waf-rules.json.
// The edge rules need CLOUDFLARE_API_TOKEN to deploy; this guard keeps the
// same SQLi/XSS signature control enforced inside the gateway regardless.
export type WafRule = 'sqli' | 'xss';

type WafMatch = { rule: WafRule; field: string };

const SQLI_PATTERNS: RegExp[] = [
  /\bunion\b[\s/*+(]+(?:all\b[\s/*+(]+)?select\b/i,
  /(?:'|%27)\s*(?:or|and)\s*(?:'|%27)?\d+(?:'|%27)?\s*=\s*(?:'|%27)?\d+/i,
  /\b(?:or|and)\s+\d+\s*=\s*\d+\b/i,
  /;\s*(?:drop|truncate|alter)\s+(?:table|database)\b/i,
  /\b(?:sleep|benchmark|pg_sleep)\s*\(/i,
  /\binformation_schema\b/i,
];

const XSS_PATTERNS: RegExp[] = [
  /<script\b/i,
  /<iframe\b/i,
  /<svg\b[^>]*\bon\w+\s*=/i,
  /\bon(?:error|load|click|mouseover|focus)\s*=/i,
  /\bjavascript\s*:/i,
  /\bdocument\.cookie\b/i,
];

// Percent-decode twice: a single pass leaves %2527 as %27, which is the
// classic double-encoding bypass for signature matching.
const decodeDeep = (value: string): string => {
  let decoded = value;
  for (let pass = 0; pass < 2; pass += 1) {
    try {
      const next = decodeURIComponent(decoded);
      if (next === decoded) break;
      decoded = next;
    } catch {
      break;
    }
  }
  return decoded;
};

const MAX_SCAN_CHARS = 8192;

const matchRule = (raw: string, field: string): WafMatch | null => {
  const value = decodeDeep(raw).slice(0, MAX_SCAN_CHARS);
  if (!value) return null;
  for (const pattern of SQLI_PATTERNS) {
    if (pattern.test(value)) return { rule: 'sqli', field };
  }
  for (const pattern of XSS_PATTERNS) {
    if (pattern.test(value)) return { rule: 'xss', field };
  }
  return null;
};

const collectBodyStrings = (body: unknown, field: string, out: Array<{ value: string; field: string }>, depth = 0) => {
  if (depth > 6 || out.length >= 200) return;
  if (typeof body === 'string') {
    out.push({ value: body, field });
    return;
  }
  if (Array.isArray(body)) {
    body.forEach((item, index) => collectBodyStrings(item, `${field}[${index}]`, out, depth + 1));
    return;
  }
  if (body && typeof body === 'object') {
    for (const [key, value] of Object.entries(body as Record<string, unknown>)) {
      collectBodyStrings(value, `${field}.${key}`, out, depth + 1);
    }
  }
};

/**
 * Pure classifier so the rules can be unit tested without an HTTP server.
 * `query` is the raw (still encoded) query string, `path` the decoded path.
 */
export const classifyMaliciousRequest = (input: {
  path?: string;
  query?: string;
  body?: unknown;
}): WafMatch | null => {
  const pathMatch = matchRule(input.path || '', 'path');
  if (pathMatch) return pathMatch;

  const queryMatch = matchRule(input.query || '', 'query');
  if (queryMatch) return queryMatch;

  if (input.body !== undefined) {
    const strings: Array<{ value: string; field: string }> = [];
    collectBodyStrings(input.body, 'body', strings);
    for (const entry of strings) {
      const bodyMatch = matchRule(entry.value, entry.field);
      if (bodyMatch) return bodyMatch;
    }
  }

  return null;
};

const isEnabled = () => String(process.env.WAF_SIGNATURE_GUARD_ENABLED || 'true').toLowerCase() !== 'false';

export const wafSignatureGuard = (req: Request, res: Response, next: NextFunction) => {
  if (!isEnabled()) return next();

  const queryIndex = req.originalUrl.indexOf('?');
  const query = queryIndex >= 0 ? req.originalUrl.slice(queryIndex + 1) : '';
  // req.body is only populated when a body parser already ran for this route,
  // which is enough: JSON endpoints are the ones that carry user text.
  const match = classifyMaliciousRequest({ path: req.path, query, body: req.body });

  if (!match) return next();

  res.status(403).json({
    status: 'error',
    code: 'ERR_WAF_BLOCKED',
    message: 'Request blocked by security policy',
    rule: match.rule,
  });
  return undefined;
};
