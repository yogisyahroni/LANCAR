# Game Day measured drill — TEMBUS (REL-2026-003)
#
# Runs one scenario end to end and records real numbers: baseline, impact,
# and RTO (time from fault removal until the service reports healthy again).
#
#   pwsh scripts/chaos/game-day-drill.ps1 -Scenario GD-01
#   pwsh scripts/chaos/game-day-drill.ps1 -Scenario GD-02
#   pwsh scripts/chaos/game-day-drill.ps1 -Scenario GD-03
#   pwsh scripts/chaos/game-day-drill.ps1 -Scenario GD-07
#
# GD-01/GD-02 run against a throwaway admin-service instance whose DATABASE_URL
# points at a toxiproxy proxy in front of pgbouncer, so the fault reaches real
# service code without disturbing the shared stack.
#
# Requires: docker stack up, toxiproxy container on the compose network:
#   docker run -d --name tembus-toxiproxy --network tembus-net -p 8474:8474 ghcr.io/shopify/toxiproxy:2.9.0

param(
  [ValidateSet('GD-01','GD-02','GD-03','GD-07')]
  [string]$Scenario = 'GD-01',
  [string]$OutFile = 'docs/task-evidence/chaos-drill-results.json',
  [int]$Samples = 5,
  [string]$ToxiproxyUrl = 'http://127.0.0.1:8474'
)

$ErrorActionPreference = 'Stop'

$TOXIPROXY = $ToxiproxyUrl
$HEADERS = @{ 'User-Agent' = 'toxiproxy-cli/2.9.0' }
$PROXY = 'pgbouncer-chaos'
$CHAOS_CONTAINER = 'tembus-admin-chaos'
$CHAOS_PORT = 3099
$CHAOS_BASE = "http://127.0.0.1:$CHAOS_PORT"
$DB_URL = 'postgresql://postgres:1234@tembus-toxiproxy:16432/tembus?sslmode=disable&search_path=public'

$result = [ordered]@{
  scenario       = $Scenario
  started_at     = (Get-Date).ToString('o')
  toxiproxy      = $TOXIPROXY
  deployment     = 'docker-compose stack (development)'
  baseline       = @()
  impact         = @()
  recovery       = @()
  rto_seconds    = $null
  rpo_note       = $null
  assertions     = @()
  finished_at    = $null
}

function Invoke-Toxiproxy {
  param([string]$Method, [string]$Path, $Body)
  $args = @{
    Uri         = "$TOXIPROXY$Path"
    Method      = $Method
    Headers     = $HEADERS
    ContentType = 'application/json'
  }
  if ($null -ne $Body) { $args.Body = ($Body | ConvertTo-Json -Depth 5) }
  Invoke-RestMethod @args
}

function Assert-That {
  param([string]$Label, [bool]$Condition, [string]$Detail)
  $entry = [ordered]@{ label = $Label; pass = $Condition; detail = $Detail }
  $script:result.assertions += $entry
  Write-Host ("{0} {1} - {2}" -f $(if ($Condition) { 'PASS' } else { 'FAIL' }), $Label, $Detail)
}

# Probes GET /health and returns the wall-clock latency plus the database and
# redis component states the handler reports.
function Get-HealthProbe {
  param([string]$Base)
  $sw = [System.Diagnostics.Stopwatch]::StartNew()
  $status = $null
  $db = $null
  $redis = $null
  $errorText = $null
  try {
    $resp = Invoke-WebRequest -Uri "$Base/health" -TimeoutSec 20 -UseBasicParsing -SkipHttpErrorCheck
    $status = [int]$resp.StatusCode
    $body = $resp.Content | ConvertFrom-Json
    # State lives in the top-level map; components strip key/state and keep only label/metrics.
    $dbComp = $body.components | Where-Object { $_.label -eq 'PostgreSQL' } | Select-Object -First 1
    $redisComp = $body.components | Where-Object { $_.label -eq 'Redis Cache' } | Select-Object -First 1
    if ($body.database) { $db = [ordered]@{ state = $body.database; status = $dbComp.status; metrics = $dbComp.metrics } }
    if ($body.redis) { $redis = [ordered]@{ state = $body.redis; status = $redisComp.status; metrics = $redisComp.metrics } }
  } catch {
    $errorText = $_.Exception.Message
  }
  $sw.Stop()
  return [ordered]@{
    at       = (Get-Date).ToString('o')
    http     = $status
    ms       = [int]$sw.ElapsedMilliseconds
    database = $db
    redis    = $redis
    error    = $errorText
  }
}

function Get-SampleSet {
  param([string]$Base, [int]$Count)
  $rows = @()
  for ($i = 1; $i -le $Count; $i++) {
    $rows += Get-HealthProbe -Base $Base
    Start-Sleep -Milliseconds 400
  }
  return $rows
}

function Wait-Healthy {
  param([string]$Base, [int]$TimeoutSeconds = 180, [string]$Component = 'database')
  $sw = [System.Diagnostics.Stopwatch]::StartNew()
  while ($sw.Elapsed.TotalSeconds -lt $TimeoutSeconds) {
    $probe = Get-HealthProbe -Base $Base
    $comp = $probe[$Component]
    if ($probe.http -eq 200 -and $comp -and $comp.state -eq 'UP') {
      $sw.Stop()
      return [ordered]@{ recovered = $true; seconds = [math]::Round($sw.Elapsed.TotalSeconds, 2); last = $probe }
    }
    Start-Sleep -Milliseconds 500
  }
  $sw.Stop()
  return [ordered]@{ recovered = $false; seconds = [math]::Round($sw.Elapsed.TotalSeconds, 2); last = (Get-HealthProbe -Base $Base) }
}

function Remove-ChaosStack {
  try { Invoke-Toxiproxy -Method DELETE -Path "/proxies/$PROXY" | Out-Null } catch {}
  docker rm -f $CHAOS_CONTAINER 2>$null | Out-Null
}

# Throwaway admin-service bound to the toxiproxy proxy. Same image and env as
# tembus-admin except the two database URLs.
function Start-ChaosAdmin {
  Remove-ChaosStack
  Invoke-Toxiproxy -Method POST -Path '/proxies' -Body @{
    name = $PROXY; listen = '0.0.0.0:16432'; upstream = 'pgbouncer:6432'; enabled = $true
  } | Out-Null

  $envLines = & docker inspect tembus-admin --format '{{range .Config.Env}}{{println .}}{{end}}'
  $envArgs = @()
  foreach ($line in $envLines) {
    if (-not $line) { continue }
    if ($line -match '^(DATABASE_URL|READ_DATABASE_URL|OTEL_SDK_DISABLED)=') { continue }
    $envArgs += @('-e', $line)
  }
  $envArgs += @('-e', "DATABASE_URL=$DB_URL")
  $envArgs += @('-e', "READ_DATABASE_URL=$DB_URL")
  $envArgs += @('-e', 'OTEL_SDK_DISABLED=true')

  & docker run -d --name $CHAOS_CONTAINER --network tembus-net -p "$($CHAOS_PORT):3000" @envArgs tembus-admin-service | Out-Null
  $up = Wait-Healthy -Base $CHAOS_BASE -TimeoutSeconds 120
  if (-not $up.recovered) { throw "chaos admin-service did not become healthy: $($up.last | ConvertTo-Json -Compress)" }
  return $up
}

$summary = @()

switch ($Scenario) {
  'GD-01' {
    Write-Host 'GD-01: DB read latency 200ms (+/-50ms jitter)'
    Start-ChaosAdmin | Out-Null
    $result.baseline = Get-SampleSet -Base $CHAOS_BASE -Count $Samples

    Invoke-Toxiproxy -Method POST -Path "/proxies/$PROXY/toxics" -Body @{
      type = 'latency'; attributes = @{ latency = 200; jitter = 50 }
    } | Out-Null
    $result.impact = Get-SampleSet -Base $CHAOS_BASE -Count $Samples

    Invoke-Toxiproxy -Method DELETE -Path "/proxies/$PROXY/toxics/latency_downstream" | Out-Null
    $result.recovery = Get-SampleSet -Base $CHAOS_BASE -Count $Samples

    $baseAvg = ($result.baseline | ForEach-Object { $_.ms } | Measure-Object -Average).Average
    $impactAvg = ($result.impact | ForEach-Object { $_.ms } | Measure-Object -Average).Average
    $recoverAvg = ($result.recovery | ForEach-Object { $_.ms } | Measure-Object -Average).Average
    $dbImpact = $result.impact | Where-Object { $_.database -and $_.database.state -eq 'DEGRADED' }

    Assert-That 'baseline database healthy' (($result.baseline | Where-Object { $_.database.state -eq 'UP' }).Count -eq $Samples) "$($result.baseline[0].database.state) / $($result.baseline[0].database.metrics)"
    Assert-That 'injected latency observed' ($impactAvg -ge ($baseAvg + 150)) ("baseline avg {0}ms -> impact avg {1}ms" -f [int]$baseAvg, [int]$impactAvg)
    Assert-That 'database reported DEGRADED, not DOWN' ($dbImpact.Count -ge [math]::Ceiling($Samples / 2)) ("$($dbImpact.Count)/$Samples samples DEGRADED")
    Assert-That 'no 5xx under read latency' (($result.impact | Where-Object { $_.http -ge 500 }).Count -eq 0) 'all probes HTTP 200'
    Assert-That 'latency returns to baseline after toxic removal' ($recoverAvg -lt ($baseAvg + 100)) ("recovery avg {0}ms" -f [int]$recoverAvg)

    $result.rto_seconds = 0
    $result.rpo_note = 'No writes lost: latency toxic delays reads, the connection stays up.'
    $summary = @(
      "baseline avg $([int]$baseAvg) ms",
      "impact avg $([int]$impactAvg) ms (database DEGRADED, HTTP 200)",
      "recovery avg $([int]$recoverAvg) ms",
      'RTO 0 s (no outage: degradation only, no restart needed)'
    )
  }

  'GD-02' {
    Write-Host 'GD-02: DB connection blackhole (timeout toxic)'
    Start-ChaosAdmin | Out-Null
    $result.baseline = Get-SampleSet -Base $CHAOS_BASE -Count 2

    Invoke-Toxiproxy -Method POST -Path "/proxies/$PROXY/toxics" -Body @{
      type = 'timeout'; attributes = @{ timeout = 0 }
    } | Out-Null
    $result.impact = Get-SampleSet -Base $CHAOS_BASE -Count $Samples

    Invoke-Toxiproxy -Method DELETE -Path "/proxies/$PROXY/toxics/timeout_downstream" | Out-Null
    $recovery = Wait-Healthy -Base $CHAOS_BASE -TimeoutSeconds 180 -Component 'database'
    $result.rto_seconds = $recovery.seconds
    $result.recovery = Get-SampleSet -Base $CHAOS_BASE -Count 2

    $down = $result.impact | Where-Object { $_.database -and $_.database.state -eq 'DOWN' }
    Assert-That 'baseline database healthy' ($result.baseline[0].database.state -eq 'UP') $result.baseline[0].database.state
    Assert-That 'database reported DOWN during blackhole' ($down.Count -ge 1) "$($down.Count)/$Samples samples DOWN"
    Assert-That 'service returns 503, not a crash' (($result.impact | Where-Object { $_.http -eq 503 }).Count -ge 1) (($result.impact | ForEach-Object { $_.http }) -join ',')
    Assert-That 'service recovers without restart' $recovery.recovered ("RTO {0}s" -f $recovery.seconds)
    Assert-That 'recovered service is healthy' ($result.recovery[0].database.state -eq 'UP') $result.recovery[0].database.state

    $result.rpo_note = 'No writes lost: the connection was blackholed, not the database. Writes that never reached the DB are rejected by the client, not silently dropped.'
    $summary = @(
      "baseline $($result.baseline[0].http) / database $($result.baseline[0].database.state)",
      "impact: $($down.Count)/$Samples probes database DOWN, HTTP $(($result.impact | ForEach-Object { $_.http }) -join '/')",
      "RTO $($recovery.seconds) s (recovered on the same process, no restart)"
    )
  }

  'GD-03' {
    Write-Host 'GD-03: Redis stopped'
    $result.baseline = Get-SampleSet -Base 'http://127.0.0.1:3087' -Count 2

    & docker stop tembus-redis | Out-Null
    Start-Sleep -Seconds 2
    $result.impact = Get-SampleSet -Base 'http://127.0.0.1:3087' -Count $Samples

    $restartAt = Get-Date
    & docker start tembus-redis | Out-Null
    $recovery = Wait-Healthy -Base 'http://127.0.0.1:3087' -TimeoutSeconds 180 -Component 'redis'
    $result.rto_seconds = $recovery.seconds
    $result.recovery = Get-SampleSet -Base 'http://127.0.0.1:3087' -Count 2

    $down = $result.impact | Where-Object { $_.redis -and $_.redis.state -eq 'DOWN' }
    Assert-That 'baseline redis healthy' ($result.baseline[0].redis.state -eq 'UP') $result.baseline[0].redis.metrics
    Assert-That 'redis reported DOWN while stopped' ($down.Count -ge 1) "$($down.Count)/$Samples samples DOWN"
    Assert-That 'process stays up while redis is down' (($result.impact | Where-Object { $_.http -eq 503 }).Count -ge 1) (($result.impact | ForEach-Object { $_.http }) -join ',')
    Assert-That 'redis recovers after restart' $recovery.recovered ("RTO {0}s from docker start" -f $recovery.seconds)
    Assert-That 'recovered service is healthy' ($result.recovery[0].redis.state -eq 'UP') $result.recovery[0].redis.metrics

    $result.rpo_note = 'No data loss: Redis is a cache and a socket adapter. Authoritative state stays in Postgres, so a Redis restart loses no order, payment or tracking record.'
    $summary = @(
      "baseline redis $($result.baseline[0].redis.state) $($result.baseline[0].redis.metrics)",
      "impact: $($down.Count)/$Samples probes redis DOWN, HTTP $(($result.impact | ForEach-Object { $_.http }) -join '/')",
      "RTO $($recovery.seconds) s (docker start -> redis UP)"
    )
  }

  'GD-07' {
    Write-Host 'GD-07: full application restart'
    $services = @(
      'tembus-admin', 'tembus-order', 'tembus-gateway', 'tembus-payment', 'tembus-auth',
      'tembus-routing', 'tembus-merchant', 'tembus-search', 'tembus-ads',
      'tembus-developer-platform', 'tembus-datalake-worker',
      'tembus-integration-gateway-1', 'tembus-integration-gateway-2'
    )
    $rowCountsBefore = & docker exec tembus-db psql -U postgres -d tembus -tAc "select (select count(*) from orders), (select count(*) from payments)" 2>$null

    $start = Get-Date
    & docker restart @services | Out-Null

    $sw = [System.Diagnostics.Stopwatch]::StartNew()
    $pending = [System.Collections.Generic.List[string]]::new()
    foreach ($s in $services) { $pending.Add($s) }
    while ($pending.Count -gt 0 -and $sw.Elapsed.TotalSeconds -lt 300) {
      foreach ($s in @($pending)) {
        $health = & docker inspect $s --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' 2>$null
        if ($health -eq 'healthy' -or $health -eq 'running') { $pending.Remove($s) | Out-Null }
      }
      if ($pending.Count -gt 0) { Start-Sleep -Milliseconds 500 }
    }
    $sw.Stop()
    $result.rto_seconds = [math]::Round($sw.Elapsed.TotalSeconds, 2)
    $result.recovery = Get-SampleSet -Base 'http://127.0.0.1:3087' -Count 2
    $rowCountsAfter = & docker exec tembus-db psql -U postgres -d tembus -tAc "select (select count(*) from orders), (select count(*) from payments)" 2>$null

    Assert-That 'all application containers running again' ($pending.Count -eq 0) ("pending: {0}" -f ($pending -join ', '))
    Assert-That 'admin-service healthy after restart' ($result.recovery[0].http -eq 200) "HTTP $($result.recovery[0].http)"
    Assert-That 'row counts unchanged across restart' ("$rowCountsBefore".Trim() -eq "$rowCountsAfter".Trim()) ("before [$($rowCountsBefore.Trim())] after [$($rowCountsAfter.Trim())]")

    $result.rpo_note = "RPO 0 for a restart: orders/payments row counts identical before and after ([$($rowCountsBefore.Trim())]). A disk-loss RPO depends on the backup drill in REL-2026-005."
    $summary = @(
      "restart of $($services.Count) containers",
      "RTO $($result.rto_seconds) s (restart issued -> all healthy)",
      "row counts before/after: [$($rowCountsBefore.Trim())] / [$($rowCountsAfter.Trim())]"
    )
  }
}

$result.finished_at = (Get-Date).ToString('o')
$result.summary = $summary

$dir = Split-Path -Parent $OutFile
if ($dir -and -not (Test-Path $dir)) { New-Item -ItemType Directory -Path $dir -Force | Out-Null }
$existing = @()
if (Test-Path $OutFile) {
  try { $existing = @(Get-Content $OutFile -Raw | ConvertFrom-Json) } catch { $existing = @() }
}
$all = @($existing | Where-Object { $_.scenario -ne $Scenario }) + @($result)
$all | ConvertTo-Json -Depth 10 | Set-Content -Path $OutFile -Encoding utf8

Write-Host ''
Write-Host "=== $Scenario summary ==="
$summary | ForEach-Object { Write-Host "  $_" }
Write-Host "written: $OutFile"

if ($Scenario -in @('GD-01', 'GD-02')) { Remove-ChaosStack }
$failed = ($result.assertions | Where-Object { -not $_.pass }).Count
if ($failed -gt 0) { exit 1 }
exit 0
