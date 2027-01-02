#!/usr/bin/env bash
# WP-40: staging lokal satu perintah (compose, migrasi, seed idempoten, smoke, k6, E2E).
# Tidak menghapus volume atau data lokal yang sudah ada.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

if docker compose version >/dev/null 2>&1; then
  COMPOSE=(docker compose)
elif command -v docker-compose >/dev/null 2>&1; then
  COMPOSE=(docker-compose)
else
  echo "ERROR: docker compose tidak tersedia" >&2
  exit 1
fi

if [ ! -f .env ]; then
  cp .env.example .env
  echo "INFO: .env dibuat dari .env.example"
fi

# Compose memakai ${VAR:?} untuk dua nilai ini; .env.example meninggalkan
# REDIS_PASSWORD kosong, jadi isi nilai lokal acak bila masih kosong.
ensure_local_secret() {
  local name="$1"
  if grep -Eq "^${name}=$" .env; then
    local value
    value="$(openssl rand -hex 16 2>/dev/null || date +%s%N | sha256sum | cut -c1-32)"
    sed -i -E "s/^${name}=$/${name}=${value}/" .env
    echo "INFO: ${name} lokal dibuat di .env (tidak di-commit)"
  elif ! grep -q "^${name}=" .env; then
    local value
    value="$(openssl rand -hex 16 2>/dev/null || date +%s%N | sha256sum | cut -c1-32)"
    printf '\n%s=%s\n' "$name" "$value" >> .env
    echo "INFO: ${name} lokal dibuat di .env (tidak di-commit)"
  fi
}
ensure_local_secret REDIS_PASSWORD
ensure_local_secret INTERNAL_API_KEY

echo "==> compose up -d --build"
"${COMPOSE[@]}" up -d --build

echo "==> menunggu db sehat"
db_cid="$("${COMPOSE[@]}" ps -q db)"
db_status="starting"
for _ in $(seq 1 60); do
  db_status="$(docker inspect -f '{{.State.Health.Status}}' "$db_cid" 2>/dev/null || echo starting)"
  [ "$db_status" = "healthy" ] && break
  sleep 2
done
if [ "$db_status" != "healthy" ]; then
  echo "ERROR: container db tidak sehat (status=$db_status)" >&2
  exit 1
fi
echo "db healthy"

echo "==> migrasi (goose profile migrate)"
"${COMPOSE[@]}" --profile migrate run --rm migrate

echo "==> seed idempoten (database/seed/seed.sql)"
"${COMPOSE[@]}" exec -T db sh -c 'psql -v ON_ERROR_STOP=1 -U "${POSTGRES_USER:-postgres}" -d "${POSTGRES_DB:-tembus}"' < database/seed/seed.sql

port_of() {
  local service="$1" internal="$2" fallback="$3" raw
  raw="$("${COMPOSE[@]}" port "$service" "$internal" 2>/dev/null | tail -n 1 || true)"
  if [ -n "$raw" ]; then printf '%s' "${raw##*:}"; else printf '%s' "$fallback"; fi
}
gateway_port="$(port_of api-gateway 8080 8080)"
frontend_port="$(port_of frontend 3000 3083)"
api_base="http://localhost:${gateway_port}"
web_base="http://localhost:${frontend_port}"

echo "==> menunggu health gateway di ${api_base}/health"
api_status="000"
for _ in $(seq 1 60); do
  api_status="$(curl -s -o /dev/null -w '%{http_code}' "${api_base}/health" || true)"
  [ "$api_status" = "200" ] && break
  sleep 2
done
if [ "$api_status" != "200" ]; then
  echo "ERROR: gateway /health bukan 200 (status=$api_status)" >&2
  exit 1
fi
printf 'SMOKE gateway=%s status=%s\n' "${api_base}/health" "$api_status"

web_status="000"
for _ in $(seq 1 60); do
  web_status="$(curl -s -o /dev/null -w '%{http_code}' "${web_base}/login" || true)"
  case "$web_status" in 2*|3*) break ;; esac
  sleep 2
done
case "$web_status" in
  2*|3*)
    printf 'SMOKE frontend=%s/login status=%s\n' "$web_base" "$web_status" ;;
  *)
    echo "ERROR: frontend /login tidak menjawab 2xx/3xx (status=$web_status)" >&2
    exit 1 ;;
esac

if command -v k6 >/dev/null 2>&1; then
  echo "==> k6 smoke (health-only tanpa kredensial)"
  K6_BASE_URL="$api_base" K6_VUS="${K6_VUS:-1}" K6_DURATION="${K6_DURATION:-5s}" \
    k6 run --quiet scripts/ci/k6/smoke-test.js
else
  echo "SKIP: k6 tidak terpasang; smoke HTTP tetap dijalankan" >&2
fi

if [ -d frontend/node_modules/@playwright/test ]; then
  echo "==> Playwright E2E (chromium navigation)"
  (cd frontend && BASE_URL="$web_base" npx --no-install playwright test e2e/navigation.spec.ts --project=chromium)
else
  echo "SKIP: dependency Playwright belum terpasang di frontend/node_modules" >&2
fi

echo "STAGING-LOCAL OK: gateway=${api_base} frontend=${web_base}"
