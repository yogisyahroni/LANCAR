# Seeds the accept scenario of perf-2026-001.k6.js.
#
# Accept only transitions an order out of `searching`, and the async matcher
# moves a freshly created order to `no_courier_found` within a second, so a
# create-then-accept loop races the matcher instead of measuring accept.
#
# One order is created through the real API (so every column is populated by
# production code), then cloned N times in a single SQL statement with
# status='searching'. Cloning beats N API round trips: the accept path under
# test is identical, only the fixture creation is cheaper.
#
# Run before k6, same shell, from the repo root:
#   pwsh -NoProfile -File scripts/load/seed-accept-orders.ps1 -Count 600
# (pwsh, not powershell: Windows PowerShell 5.1 Invoke-RestMethod hangs on
#  proxy auto-detection in this environment.)
param(
  [string]$BaseUrl = 'http://127.0.0.1:18080',
  [string]$Model = 'tembus_instant',
  [int]$Count = 600,
  [string]$DbContainer = 'tembus-db',
  [string]$OutFile = 'scripts/load/accept-orders.txt'
)

$ErrorActionPreference = 'Stop'

$token = & pwsh -NoProfile -File scripts/load/perf-token.ps1 -Role customer
$headers = @{ Authorization = "Bearer $token"; 'Content-Type' = 'application/json' }
$estimateBody = @{
  pickup_lat = -6.2; pickup_lng = 106.8166
  dropoff_lat = -6.21; dropoff_lng = 106.83
  length = 10; width = 10; height = 10; weight = 1
  models = @($Model)
} | ConvertTo-Json -Compress

$estimate = Invoke-RestMethod -Uri "$BaseUrl/api/v1/pricing/estimate" -Method Post -Headers $headers -Body $estimateBody
$body = @{ estimate_id = $estimate.estimate_id; item_description = 'perf accept fixture' } | ConvertTo-Json -Compress
$template = Invoke-RestMethod -Uri "$BaseUrl/api/v1/orders" -Method Post -Headers ($headers + @{ 'Idempotency-Key' = "perf-accept-template-$(Get-Random)" }) -Body $body
Write-Host "template order $($template.id)"

$sql = @"
BEGIN;
DELETE FROM orders WHERE order_number LIKE 'PERF%';
CREATE TEMP TABLE perf_tpl ON COMMIT DROP AS SELECT * FROM orders WHERE id = '$($template.id)';
UPDATE perf_tpl SET status = 'searching';
INSERT INTO orders
SELECT (jsonb_populate_record(NULL::orders, to_jsonb(t) || jsonb_build_object(
  'id', gen_random_uuid(),
  'order_number', 'PERF' || upper(substr(md5(random()::text),1,10)),
  'status', 'searching',
  'created_at', now(),
  'updated_at', now()
))).* FROM perf_tpl t, generate_series(1,$Count) g
RETURNING id;
COMMIT;
"@

$ids = $sql | docker exec -i $DbContainer psql -U postgres -d tembus -v ON_ERROR_STOP=1 -q -t -A |
  Where-Object { $_ -match '^[0-9a-f-]{36}$' }
$ids | Set-Content -Encoding ascii $OutFile
Write-Host "seeded $($ids.Count) searching orders into $OutFile"
