#!/usr/bin/env bash
# WP-42: restore drill Linux.
# Memulihkan backup custom-format ke database sementara, menjalankan migrasi goose,
# menjalankan smoke query, menguji migrasi pada database kosong di sesi non-UTC,
# lalu melaporkan RTO dan RPO. Database sementara selalu dihapus.
#
# Env:
#   BACKUP_FILE (wajib)  file pg_dump -Fc
#   BACKUP_EPOCH         epoch detik backup dibuat (default: mtime file)
#   PGHOST/PGPORT/PGUSER/PGPASSWORD
#   MIGRATIONS_DIR       default database/migrations
#   DRILL_TZ             default Asia/Jakarta
#   RTO_MAX_SECONDS      default 1800
#   RPO_MAX_SECONDS      default 86400
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"

PGHOST="${PGHOST:-localhost}"
PGPORT="${PGPORT:-5432}"
PGUSER="${PGUSER:-postgres}"
export PGPASSWORD="${PGPASSWORD:-}"
MIGRATIONS_DIR="${MIGRATIONS_DIR:-$ROOT/database/migrations}"
GOOSE_BIN="${GOOSE_BIN:-goose}"
DRILL_TZ="${DRILL_TZ:-Asia/Jakarta}"
DRILL_TS="$(date +%s)"
RESTORE_DB="${RESTORE_DB:-tembus_restore_check_${DRILL_TS}}"
EMPTY_DB="${EMPTY_DB:-tembus_empty_check_${DRILL_TS}}"
RTO_MAX_SECONDS="${RTO_MAX_SECONDS:-1800}"
RPO_MAX_SECONDS="${RPO_MAX_SECONDS:-86400}"

export TZ="$DRILL_TZ"
export PGTZ="$DRILL_TZ"

if [ -z "${BACKUP_FILE:-}" ] || [ ! -f "$BACKUP_FILE" ]; then
  echo "ERROR: BACKUP_FILE wajib menunjuk file backup yang ada" >&2
  exit 1
fi
for bin in psql pg_restore "$GOOSE_BIN"; do
  if ! command -v "$bin" >/dev/null 2>&1; then
    echo "ERROR: perintah '$bin' tidak ditemukan" >&2
    exit 1
  fi
done
if [ ! -d "$MIGRATIONS_DIR" ]; then
  echo "ERROR: MIGRATIONS_DIR tidak ditemukan: $MIGRATIONS_DIR" >&2
  exit 1
fi

if [ -n "${BACKUP_EPOCH:-}" ]; then
  backup_epoch="$BACKUP_EPOCH"
else
  backup_epoch="$(stat -c %Y "$BACKUP_FILE" 2>/dev/null || date -r "$BACKUP_FILE" +%s)"
fi

dsn_for() {
  printf 'host=%s port=%s user=%s password=%s dbname=%s sslmode=disable' \
    "$PGHOST" "$PGPORT" "$PGUSER" "$PGPASSWORD" "$1"
}

psql_admin() {
  psql -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" -d postgres -v ON_ERROR_STOP=1 "$@"
}

cleanup() {
  psql_admin -c "DROP DATABASE IF EXISTS \"$RESTORE_DB\" WITH (FORCE);" >/dev/null 2>&1 || true
  psql_admin -c "DROP DATABASE IF EXISTS \"$EMPTY_DB\" WITH (FORCE);" >/dev/null 2>&1 || true
}
trap cleanup EXIT

START_EPOCH="$(date +%s)"

psql_admin -c "DROP DATABASE IF EXISTS \"$RESTORE_DB\" WITH (FORCE);" >/dev/null
psql_admin -c "CREATE DATABASE \"$RESTORE_DB\";" >/dev/null

echo "==> restore $BACKUP_FILE ke $RESTORE_DB"
pg_restore -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" -d "$RESTORE_DB" \
  --no-owner --no-privileges --exit-on-error "$BACKUP_FILE"

echo "==> migrasi goose pada database hasil restore (TZ=$DRILL_TZ)"
"$GOOSE_BIN" -dir "$MIGRATIONS_DIR" postgres "$(dsn_for "$RESTORE_DB")" up -allow-missing

echo "==> smoke query database hasil restore"
session_tz="$(psql -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" -d "$RESTORE_DB" -tAc 'SHOW TimeZone;')"
missing="$(psql -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" -d "$RESTORE_DB" -tAc "
  SELECT string_agg(t, ',')
  FROM (VALUES ('orders'),('users'),('payments'),('ledger_entries'),('order_events'),('courier_locations'),('goose_db_version')) AS v(t)
  WHERE to_regclass('public.' || t) IS NULL;")"
if [ -n "$missing" ]; then
  echo "ERROR: tabel wajib hilang setelah restore+migrasi: $missing" >&2
  exit 1
fi
counts="$(psql -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" -d "$RESTORE_DB" -tAc "
  SELECT 'orders=' || (SELECT count(*) FROM orders)
      || ' users=' || (SELECT count(*) FROM users)
      || ' payments=' || (SELECT count(*) FROM payments)
      || ' ledger_entries=' || (SELECT count(*) FROM ledger_entries)
      || ' order_events=' || (SELECT count(*) FROM order_events);")"
echo "RESTORE_SMOKE session_tz=$session_tz $counts"

echo "==> migrasi goose pada database kosong (sesi non-UTC)"
psql_admin -c "DROP DATABASE IF EXISTS \"$EMPTY_DB\" WITH (FORCE);" >/dev/null
psql_admin -c "CREATE DATABASE \"$EMPTY_DB\";" >/dev/null
TZ="$DRILL_TZ" PGTZ="$DRILL_TZ" "$GOOSE_BIN" -dir "$MIGRATIONS_DIR" postgres "$(dsn_for "$EMPTY_DB")" up -allow-missing
empty_missing="$(psql -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" -d "$EMPTY_DB" -tAc "
  SELECT string_agg(t, ',')
  FROM (VALUES ('orders'),('users'),('payments'),('ledger_entries'),('order_events'),('courier_locations'),('goose_db_version')) AS v(t)
  WHERE to_regclass('public.' || t) IS NULL;")"
if [ -n "$empty_missing" ]; then
  echo "ERROR: tabel wajib hilang setelah migrasi database kosong: $empty_missing" >&2
  exit 1
fi
empty_applied="$(psql -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" -d "$EMPTY_DB" -tAc 'SELECT count(*) FROM goose_db_version WHERE is_applied;')"
echo "EMPTY_DB_SMOKE session_tz=$(psql -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" -d "$EMPTY_DB" -tAc 'SHOW TimeZone;') migrations_applied=$empty_applied"

END_EPOCH="$(date +%s)"
RTO_SECONDS=$((END_EPOCH - START_EPOCH))
RPO_SECONDS=$((END_EPOCH - backup_epoch))
if [ "$RPO_SECONDS" -lt 0 ]; then RPO_SECONDS=0; fi
echo "RTO_SECONDS=$RTO_SECONDS"
echo "RPO_SECONDS=$RPO_SECONDS"
echo "RTO_TARGET_SECONDS=$RTO_MAX_SECONDS"
echo "RPO_TARGET_SECONDS=$RPO_MAX_SECONDS"

if [ "$RTO_SECONDS" -gt "$RTO_MAX_SECONDS" ]; then
  echo "ERROR: RTO $RTO_SECONDS melewati target $RTO_MAX_SECONDS detik" >&2
  exit 1
fi
if [ "$RPO_SECONDS" -gt "$RPO_MAX_SECONDS" ]; then
  echo "ERROR: RPO $RPO_SECONDS melewati target $RPO_MAX_SECONDS detik" >&2
  exit 1
fi
echo "RESTORE_DRILL_OK"
