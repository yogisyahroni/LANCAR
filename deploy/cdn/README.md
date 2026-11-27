# CDN & edge caching (PERF-2026-004)

Both production hostnames are already served through Cloudflare:

| Host | Purpose | Verified |
| --- | --- | --- |
| `app.bawain.my.id` | customer web app (Next.js standalone) | `HTTP/1.1 200 OK`, `Server: cloudflare`, `CF-RAY: a60195d4…-SIN`, `alt-svc: h3=":443"` |
| `api.bawain.my.id` | API gateway + uploaded media | `GET /health` → `200`, `Server: cloudflare` |

So the CDN half of this task is live, not aspirational. What was missing is a
**declared, reproducible cache contract**. This folder holds it.

## What is deployed

`cloudflare-cache-rules.json` is the entry-point ruleset body for the
`http_request_cache_settings` phase. It contains four rules, written so their
expressions are mutually exclusive (Cloudflare applies every matching rule, so
overlap would make the result order-dependent):

1. `/api/*` and `/uploads/*` → `cache: false`. This is a security boundary,
   not an optimisation: those paths require `web-session-or-jwt`
   (`backend/api-gateway/src/routeAuthMatrix.ts`), and a cached `401`/`200`
   would leak one user's state to another.
2. `/_next/static/*` → edge and browser TTL 1 year. Build output is
   content-addressed, so this is safe forever.
3. `/_next/image*` → 1 day, matching `images.minimumCacheTTL` in
   `frontend/next.config.ts`.
4. Remaining static extensions (fonts, images, manifests) → 30 days, minus the
   bypassed prefixes.

Self-hosted deployments use `nginx-cache-headers.conf` instead, which encodes
the same four rules as nginx locations.

## How to apply

```bash
export CLOUDFLARE_API_TOKEN=...      # Zone:Cache Rules:Edit (read is enough to dry-run)
export CF_ZONE_ID=...                # zone holding bawain.my.id

# dry run: show what would be sent
curl -s "https://api.cloudflare.com/client/v4/zones/$CF_ZONE_ID/rulesets/phases/http_request_cache_settings/entrypoint" \
  -H "Authorization: Bearer $CLOUDFLARE_API_TOKEN"

# apply
curl -s -X PUT \
  "https://api.cloudflare.com/client/v4/zones/$CF_ZONE_ID/rulesets/phases/http_request_cache_settings/entrypoint" \
  -H "Authorization: Bearer $CLOUDFLARE_API_TOKEN" \
  -H "Content-Type: application/json" \
  --data @deploy/cdn/cloudflare-cache-rules.json
```

The PUT replaces the whole entry-point ruleset, so re-run the GET first and
merge any rule added outside this folder.

**Not applied automatically.** No `CLOUDFLARE_API_TOKEN` is available in this
environment (same owner action as SEC-2026-101). The live behaviour below is
the origin's own headers plus Cloudflare's default asset caching, which already
covers `/_next/static` correctly; the ruleset makes the bypass for `/uploads`
explicit and pins the image TTL.

## Live evidence (2026-11-25, from this machine, proxy env cleared)

```text
$ curl -sI https://app.bawain.my.id/login
HTTP/1.1 200 OK
Cache-Control: private, no-cache, no-store, max-age=0, must-revalidate
cf-cache-status: DYNAMIC
Server: cloudflare
CF-RAY: a60195d4192a5fc0-SIN
alt-svc: h3=":443"; ma=86400

$ curl -sI https://app.bawain.my.id/_next/static/css/a6fc798b75e96a95.css
HTTP/1.1 200 OK
Cache-Control: public, max-age=31536000, immutable
Age: 2943
cf-cache-status: HIT
Server: cloudflare

$ curl -sI https://api.bawain.my.id/health
HTTP/1.1 200 OK
cf-cache-status: DYNAMIC
Server: cloudflare

$ curl -sI https://api.bawain.my.id/uploads/nonexistent-probe.webp
HTTP/1.1 401 Unauthorized
cf-cache-status: BYPASS
Server: cloudflare
```

`Age: 2943` on an `immutable` asset with `cf-cache-status: HIT` is the edge
serving a cached copy, not the origin.

The `401` on `/uploads/…` is the auth middleware rejecting before the file
existence check. It is also why the Next image optimizer cannot serve those
paths: `next/dist/server/image-optimizer.js` sends a fixed header set with no
cookie forwarding. Upload images therefore stay plain `<img loading="lazy"
decoding="async">` and are optimised at ingestion, not at the edge.
