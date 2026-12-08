#!/usr/bin/env bash
# scripts/ops/ride-hailing-flag.sh
#
# Enable or disable the ride-hailing feature flags in ONE environment, through
# the same audit contract the admin control plane uses.
#
# Why this exists
# ---------------
# `ride_hailing_enabled` (customer-app visibility) and `ride_hailing` (server
# pricing/dispatch gate) are locked behind feature flags and default OFF in
# every environment (index 00, rule 12). Turning them on used to be an ad-hoc
# `UPDATE feature_flags` in one developer database: no audit row, no revision
# bump, no cache invalidation. That is exactly what an incident review cannot
# reconstruct.
#
# This script mirrors PATCH /admin/feature-flags/:key/toggle:
#   * requires a reason of at least 10 characters,
#   * bumps evaluation_revision,
#   * appends an immutable row to feature_flag_logs (key, actor, reason, config),
#   * drops the Redis flag cache and the public flag snapshot caches so the
#     mobile client sees the new value on its next fetch.
#
# Usage
# -----
#   scripts/ops/ride-hailing-flag.sh status
#   scripts/ops/ride-hailing-flag.sh enable  --reason "uji emulator ride booking 2026-12-09"
#   scripts/ops/ride-hailing-flag.sh disable --reason "rollback setelah uji emulator"
#   scripts/ops/ride-hailing-flag.sh enable  --reason "..." --key ride_hailing_enabled
#
# Target selection (first match wins):
#   DATABASE_URL   psql against that URL (CI / staging / VPS)
#   DB_CONTAINER   docker exec psql against that container (default tembus-db)
#
# The actor is the first super_admin/ops_security user in the target database so
# the audit row always resolves to a real user. Override with --actor <uuid>.
set -euo pipefail

DB_USER="${POSTGRES_USER:-postgres}"
DB_NAME="${POSTGRES_DB:-tembus}"
DB_CONTAINER="${DB_CONTAINER:-tembus-db}"
REDIS_CONTAINER="${REDIS_CONTAINER:-tembus-redis}"

RIDE_FLAGS=("ride_hailing_enabled" "ride_hailing")
DEFAULT_KEYS=("ride_hailing_enabled")

usage() {
  sed -n '2,40p' "$0" | sed 's/^# \{0,1\}//'
  exit "${1:-1}"
}

psql_q() {
  # $1 = SQL, prints unaligned tuples
  if [ -n "${DATABASE_URL:-}" ]; then
    psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -tAc "$1"
  else
    MSYS_NO_PATHCONV=1 docker exec -i "$DB_CONTAINER" \
      psql -U "$DB_USER" -d "$DB_NAME" -v ON_ERROR_STOP=1 -tAc "$1"
  fi
}

redis_del() {
  # Cache invalidation is best effort: a stale cache must never block an
  # audit-correct database write, and the TTLs are 30-60s anyway.
  if [ -n "${REDIS_URL:-}" ]; then
    redis-cli -u "$REDIS_URL" DEL "$@" >/dev/null 2>&1 || true
  elif docker ps --format '{{.Names}}' | grep -qx "$REDIS_CONTAINER"; then
    docker exec -i "$REDIS_CONTAINER" redis-cli DEL "$@" >/dev/null 2>&1 || true
  fi
}

ACTION="${1:-}"
[ -z "$ACTION" ] && usage 1
shift || true

REASON=""
ACTOR=""
KEYS=()
while [ $# -gt 0 ]; do
  case "$1" in
    --reason) REASON="${2:-}"; shift 2 ;;
    --actor)  ACTOR="${2:-}";  shift 2 ;;
    --key)    KEYS+=("${2:-}"); shift 2 ;;
    -h|--help) usage 0 ;;
    *) echo "Unknown argument: $1" >&2; usage 1 ;;
  esac
done

if [ ${#KEYS[@]} -eq 0 ]; then
  KEYS=("${DEFAULT_KEYS[@]}")
fi

case "$ACTION" in
  status) ;;
  enable|disable) ;;
  *) echo "Unknown action: $ACTION" >&2; usage 1 ;;
esac

if [ "$ACTION" != "status" ] && [ ${#REASON} -lt 10 ]; then
  echo "ERROR: --reason must be at least 10 characters (same rule as the admin toggle)." >&2
  exit 1
fi

for KEY in "${KEYS[@]}"; do
  allowed=0
  for candidate in "${RIDE_FLAGS[@]}"; do
    [ "$KEY" = "$candidate" ] && allowed=1
  done
  if [ "$allowed" -ne 1 ]; then
    echo "ERROR: refusing unknown flag '$KEY'. Allowed: ${RIDE_FLAGS[*]}" >&2
    exit 1
  fi
done

if [ "$ACTION" = "status" ]; then
  printf '%-24s %-10s %-10s %s\n' KEY ENABLED CATEGORY REV
  for KEY in "${KEYS[@]}"; do
    psql_q "SELECT key || '|' || is_enabled || '|' || COALESCE(category,'-') || '|' || COALESCE(evaluation_revision,1)
            FROM feature_flags WHERE key = '$KEY'" \
      | awk -F'|' '{printf "%-24s %-10s %-10s %s\n", $1, $2, $3, $4}'
  done
  exit 0
fi

TARGET_ENABLED=false
[ "$ACTION" = "enable" ] && TARGET_ENABLED=true

if [ -z "$ACTOR" ]; then
  ACTOR="$(psql_q "SELECT id FROM users
                   WHERE role IN ('super_admin','ops_security')
                   ORDER BY CASE role WHEN 'super_admin' THEN 0 ELSE 1 END, created_at
                   LIMIT 1")"
fi
if [ -z "$ACTOR" ]; then
  echo "ERROR: no super_admin/ops_security user found for the audit row. Pass --actor <uuid>." >&2
  exit 1
fi

for KEY in "${KEYS[@]}"; do
  EXISTS="$(psql_q "SELECT count(*) FROM feature_flags WHERE key = '$KEY'")"
  if [ "$EXISTS" != "1" ]; then
    echo "ERROR: flag '$KEY' does not exist in this database. Run migrations first" >&2
    echo "       (database/migrations/20261209000001_ride_hailing_feature_flags.sql)." >&2
    exit 1
  fi

  # One transaction: audit row and state change must never diverge.
  psql_q "
    BEGIN;
    INSERT INTO feature_flag_logs (key, is_enabled, updated_by, change_reason, config, category, evaluation_revision, checklist_data)
    SELECT '$KEY', $TARGET_ENABLED, '$ACTOR'::uuid, \$\$${REASON}\$\$,
           config, category,
           COALESCE(evaluation_revision, 1) + 1,
           '{\"source\":\"scripts/ops/ride-hailing-flag.sh\"}'::jsonb
    FROM feature_flags WHERE key = '$KEY';
    UPDATE feature_flags
       SET is_enabled = $TARGET_ENABLED,
           evaluation_revision = COALESCE(evaluation_revision, 1) + 1,
           updated_at = NOW()
     WHERE key = '$KEY';
    COMMIT;
  " >/dev/null

  redis_del "flag:$KEY" "flags:public:v3:mobile" "flags:public:v3:web"
  printf '%-24s -> %s (audited, revision bumped)\n' "$KEY" "$TARGET_ENABLED"
done

echo
echo "Verify with: $0 status"
