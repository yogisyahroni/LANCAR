#!/bin/bash
# fresh_install.sh — RISK-REM-R7 (docs/RISK_REMEDIATION_PLAN_2026-12-07.md)
#
# Fast fresh-install path: apply the consolidated baseline schema, then stamp
# goose_db_version so `goose up` only applies migrations newer than the baseline.
# The historical migrations in ../migrations are append-only and are NEVER
# rewritten; existing environments keep replaying them normally.
#
# Usage:
#   bash fresh_install.sh <host> <port> <user> <password> <dbname>
# Example (fresh docker compose db):
#   bash fresh_install.sh 127.0.0.1 5432 postgres "$POSTGRES_PASSWORD" tembus
#
# Safe to re-run on an already-stamped database: it detects an existing
# goose_db_version and exits without touching anything.

set -euo pipefail

HOST="${1:?host}"
PORT="${2:?port}"
USER_NAME="${3:?user}"
PASSWORD="${4:?password}"
DB_NAME="${5:?dbname}"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BASELINE_FILE="${BASELINE_FILE:-$SCRIPT_DIR/tembus_baseline_20261207000001.sql}"
STAMP_VERSION="${STAMP_VERSION:-20261207000001}"
export PGPASSWORD="$PASSWORD"

PSQL="psql -h $HOST -p $PORT -U $USER_NAME -d $DB_NAME -v ON_ERROR_STOP=1 -q"

echo "== RISK-REM-R7 fresh-install =="
echo "   target: $USER_NAME@$HOST:$PORT/$DB_NAME"

# 0) Refuse to touch an already-initialized database.
ALREADY=$($PSQL -t -A -c "SELECT to_regclass('public.goose_db_version') IS NOT NULL;")
if [ "$ALREADY" = "t" ]; then
  echo "   goose_db_version already exists — this database is not fresh. Nothing done."
  exit 0
fi

# 1) Apply the consolidated baseline schema.
echo "== applying baseline: $(basename "$BASELINE_FILE") =="
$PSQL -f "$BASELINE_FILE"

# 2) Create goose's version table and stamp EVERY migration version up to
#    the baseline version. goose tracks each version_id individually, so a
#    single row would leave all older migrations 'Pending' and goose up
#    would re-run them. Stamp-all is the canonical goose baseline pattern.
echo "== stamping goose_db_version -> all versions up to $STAMP_VERSION =="
$PSQL <<SQL
CREATE TABLE IF NOT EXISTS goose_db_version (
  id            serial NOT NULL PRIMARY KEY,
  version_id    bigint NOT NULL,
  is_applied    boolean NOT NULL,
  tstamp        timestamp NULL DEFAULT now()
);
INSERT INTO goose_db_version (version_id, is_applied) VALUES (0, true);
SQL

# Collect version ids from the migration filenames (leading digits), sorted
# numerically, and insert one 'applied' row per version <= STAMP_VERSION.
for f in "$SCRIPT_DIR"/../migrations/*.sql; do
  base=$(basename "$f")
  case "$base" in *.sql) ;; *) continue ;; esac
  v=${base%%_*}
  case "$v" in (*[!0-9]*|"") continue ;; esac
  if [ "$v" -le "$STAMP_VERSION" ]; then
    echo "$v"
  fi
done | sort -n | awk '!seen[$0]++' > "$SCRIPT_DIR/.stamp_versions.tmp"

while read -r v; do
  $PSQL -q -c "INSERT INTO goose_db_version (version_id, is_applied) VALUES ($v, true);"
done < "$SCRIPT_DIR/.stamp_versions.tmp"
rm -f "$SCRIPT_DIR/.stamp_versions.tmp"
STAMPED=$($PSQL -t -A -c "SELECT count(*) FROM goose_db_version WHERE is_applied AND version_id > 0;")
echo "   stamped $STAMPED migration versions as applied."

echo "== done: baseline applied; $(basename "$BASELINE_FILE") stamped up to $STAMP_VERSION =="
echo "   next: run 'goose up' (or the compose 'migrate' service) - it applies only"
echo "   migrations newer than the baseline."
