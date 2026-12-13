#!/usr/bin/env bash
# Measures the api-gateway CPU cost per proxied request, with and without the
# Redis rate-limit store, so the EVAL round trip can be isolated instead of
# guessed at.
#
# Usage: DURATION=60s RATE=400 scripts/load/gateway-cpu-ab.sh <redis|memory>
#
#   redis  -> default production wiring (REDIS_URL set, one EVAL per request)
#   memory -> REDIS_URL cleared for the gateway only, so express-rate-limit
#             falls back to its per-instance MemoryStore.
#
# REDIS_URL is used by nothing else in api-gateway (verified: the only reader is
# redisRateLimitStore.ts), so clearing it isolates the limiter and nothing else.
# The memory variant is for measurement only: per-instance buckets multiply the
# effective limit by the replica count, so it is not a shippable configuration.
set -euo pipefail

LABEL="${1:?usage: gateway-cpu-ab.sh <redis|memory>}"
POINTS_PER_SEC="${POINTS_PER_SEC:-400}"
DURATION="${DURATION:-60s}"
BATCH=20
RPS=$((POINTS_PER_SEC / BATCH))
GW=http://127.0.0.1:18080
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT"

OVERRIDE=""
if [ "$LABEL" = "memory" ]; then
  OVERRIDE="$(mktemp /tmp/gw-mem-XXXX.yml)"
  cat > "$OVERRIDE" <<'YML'
services:
  api-gateway:
    environment:
      REDIS_URL: ""
      GENERAL_RATE_LIMIT_PER_MINUTE: "100000"
YML
  COMPOSE_FILES=(-f docker-compose.yml -f "$OVERRIDE")
else
  COMPOSE_FILES=(-f docker-compose.yml)
fi

export GENERAL_RATE_LIMIT_PER_MINUTE=100000

echo "=== [$LABEL] recreate gateway ==="
docker compose "${COMPOSE_FILES[@]}" up -d --no-deps --force-recreate \
  -e 2>/dev/null || docker compose "${COMPOSE_FILES[@]}" up -d --no-deps --force-recreate api-gateway >/dev/null

for _ in $(seq 1 45); do
  curl -sf -o /dev/null "$GW/health" && break
  sleep 1
done
curl -sf -o /dev/null "$GW/health" || { echo "gateway not healthy"; exit 1; }

echo "REDIS_URL seen by gateway: '$(docker exec tembus-gateway printenv REDIS_URL 2>/dev/null || true)'"
echo "rate limit seen by gateway: '$(docker exec tembus-gateway printenv GENERAL_RATE_LIMIT_PER_MINUTE 2>/dev/null || true)'"

TOKEN=$(pwsh -NoProfile -File scripts/load/perf-token.ps1 -Role courier 2>&1 | tail -1)

echo "=== [$LABEL] load ${POINTS_PER_SEC} pts/s (PERF_RPS=${RPS} x batch ${BATCH}) for ${DURATION} ==="
k6 run --quiet \
  -e PERF_PATH=sync \
  -e PERF_RPS="$RPS" \
  -e PERF_BATCH="$BATCH" \
  -e PERF_DURATION="$DURATION" \
  -e TOKEN="$TOKEN" \
  -e GATEWAY_URL="$GW" \
  scripts/load/tracking-ingest.k6.js > "/tmp/k6-$LABEL.log" 2>&1 &
K6_PID=$!

sleep 20
docker stats --no-stream --format '{{.Name}} {{.CPUPerc}}' tembus-gateway tembus-order | tee "/tmp/stats-$LABEL.txt"
wait $K6_PID || true

echo "--- k6 ---"
grep -E "^\s+(http_reqs|http_req_duration|http_req_failed)" "/tmp/k6-$LABEL.log" | head -6

if [ -n "$OVERRIDE" ]; then rm -f "$OVERRIDE"; fi
