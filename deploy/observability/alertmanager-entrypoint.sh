#!/bin/sh
# Renders deploy/observability/alertmanager.yml.tmpl from the environment, then
# starts Alertmanager. Alertmanager itself cannot expand environment variables
# in its config, so this is the only place secrets enter the file.
#
# A missing secret is a hard failure, not a silent one: Alertmanager rejects a
# PagerDuty receiver without a routing key, and a Slack receiver without a
# webhook would drop every page while looking healthy.
set -eu

: "${PAGERDUTY_SERVICE_KEY:?PAGERDUTY_SERVICE_KEY is required (PagerDuty Events API v2 routing key)}"
: "${SLACK_WEBHOOK_URL:?SLACK_WEBHOOK_URL is required (Slack incoming webhook)}"

esc() {
  printf '%s' "${1:-}" | sed -e 's/[&|\\]/\\&/g'
}

TEMPLATE="${ALERTMANAGER_TEMPLATE:-/etc/alertmanager/alertmanager.yml.tmpl}"
RENDERED="${ALERTMANAGER_RENDERED:-/tmp/alertmanager.yml}"

sed \
  -e "s|__PAGERDUTY_SERVICE_KEY__|$(esc "${PAGERDUTY_SERVICE_KEY:-}")|g" \
  -e "s|__PAGERDUTY_EVENTS_URL__|$(esc "${PAGERDUTY_EVENTS_URL:-https://events.pagerduty.com/v2/enqueue}")|g" \
  -e "s|__SLACK_WEBHOOK_URL__|$(esc "${SLACK_WEBHOOK_URL:-}")|g" \
  -e "s|__SLACK_CHANNEL_CRITICAL__|$(esc "${SLACK_CHANNEL_CRITICAL:-}")|g" \
  "$TEMPLATE" > "$RENDERED"

if [ "${1:-}" = "amtool" ]; then
  shift
  exec /bin/amtool "$@" "$RENDERED"
fi

exec /bin/alertmanager \
  --config.file="$RENDERED" \
  --storage.path="${ALERTMANAGER_STORAGE_PATH:-/alertmanager}" \
  --web.external-url="${ALERTMANAGER_EXTERNAL_URL:-http://localhost:9093}" \
  --cluster.listen-address="${ALERTMANAGER_CLUSTER_LISTEN:-}"
