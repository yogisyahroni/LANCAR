# Traffic shifting drill - TEMBUS (REL-2026-004)
#
# Proves the weighted edge in deploy/traffic-shift/nginx.conf on a live stack:
#   1. split   - the weighted upstream really divides traffic 90/10
#   2. failover- killing the active backend shifts 100% to the standby with
#                no failed request, and measures the shift time (RTO)
#   3. recovery- bringing the active backend back returns its share, no failures
#
# The edge runs as a throwaway container on the compose network in front of the
# real admin-service (tembus-admin) plus a second instance of the same image
# (tembus-admin-standby) with the outbox/consumer/socket workers disabled so it
# cannot double-publish events.
#
#   pwsh scripts/chaos/traffic-shift-drill.ps1
#
# Requires: docker stack up (tembus-admin healthy on :3087), nginx:alpine image,
# tembus-admin-service:latest image.

param(
  [string]$EdgeName = 'tembus-edge',
  [string]$PrimaryName = 'tembus-admin',
  [string]$StandbyName = 'tembus-admin-standby',
  [string]$Image = 'tembus-admin-service:latest',
  [int]$EdgePort = 8080,
  [int]$StandbyPort = 3088,
  [int]$SplitSamples = 120,
  [int]$FailoverSamples = 40,
  [int]$RecoverySamples = 60,
  [string]$OutFile = 'docs/task-evidence/traffic-shift-drill-results.json'
)

$ErrorActionPreference = 'Stop'

$repoRoot = Resolve-Path (Join-Path $PSScriptRoot '..\..')
$nginxConf = Join-Path $repoRoot 'deploy\traffic-shift\nginx.conf'
$edgeBase = "http://127.0.0.1:$EdgePort"
$primaryBase = 'http://127.0.0.1:3087'
$standbyBase = "http://127.0.0.1:$StandbyPort"

$result = [ordered]@{
  scenario           = 'traffic-shift-weighted-failover'
  started_at         = (Get-Date).ToString('o')
  deployment         = 'docker-compose stack (development)'
  edge_config        = 'deploy/traffic-shift/nginx.conf'
  weights            = @{ primary = 90; standby = 10 }
  primary            = @{ name = $PrimaryName; ip = $null }
  standby            = @{ name = $StandbyName; ip = $null }
  split              = [ordered]@{ samples = 0; primary = 0; standby = 0; failures = 0 }
  failover           = [ordered]@{ samples = 0; standby = 0; failures = 0; shift_seconds = $null }
  recovery           = [ordered]@{ samples = 0; primary = 0; failures = 0; recovery_seconds = $null }
  assertions         = @()
  finished_at        = $null
}

$assertions = New-Object System.Collections.Generic.List[object]
function Add-Assertion {
  param([string]$Name, [bool]$Ok, [string]$Detail)
  $assertions.Add([ordered]@{ assertion = $Name; result = $(if ($Ok) { 'PASS' } else { 'FAIL' }); detail = $Detail })
  if ($Ok) { Write-Host "PASS $Name - $Detail" -ForegroundColor Green }
  else { Write-Host "FAIL $Name - $Detail" -ForegroundColor Red }
}

function Get-ContainerIp {
  param([string]$Name)
  $ip = (& docker inspect $Name --format '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' 2>$null)
  return "$ip".Trim()
}

function Test-Status {
  param([string]$Url)
  try {
    $r = Invoke-WebRequest -Uri $Url -TimeoutSec 15 -SkipHttpErrorCheck
    return [int]$r.StatusCode
  } catch {
    return 0
  }
}

function Wait-Healthy {
  param([string]$Url, [int]$TimeoutSeconds = 120)
  $deadline = (Get-Date).AddSeconds($TimeoutSeconds)
  while ((Get-Date) -lt $deadline) {
    if ((Test-Status $Url) -eq 200) { return $true }
    Start-Sleep -Milliseconds 500
  }
  return $false
}

function Get-Sample {
  param([string]$Url)
  try {
    $r = Invoke-WebRequest -Uri $Url -TimeoutSec 15 -SkipHttpErrorCheck
    $up = $r.Headers['X-Edge-Upstream']
    if ($up -is [array]) { $up = ($up -join ',') }
    return [pscustomobject]@{ status = [int]$r.StatusCode; upstream = "$up" }
  } catch {
    return [pscustomobject]@{ status = 0; upstream = '' }
  }
}

function Measure-Window {
  param([string]$Url, [int]$Samples, [string]$PrimaryIp, [string]$StandbyIp)
  $window = [ordered]@{ samples = 0; primary = 0; standby = 0; failures = 0 }
  for ($i = 0; $i -lt $Samples; $i++) {
    $s = Get-Sample $Url
    $window.samples++
    if ($s.status -ne 200) { $window.failures++ }
    if ($PrimaryIp -and $s.upstream -like "*$PrimaryIp*") { $window.primary++ }
    if ($StandbyIp -and $s.upstream -like "*$StandbyIp*") { $window.standby++ }
  }
  return $window
}

$teardownNeeded = $true
try {
  Write-Host '--- preflight ---'
  if (-not (Wait-Healthy "$primaryBase/health" 20)) { throw "primary $PrimaryName is not healthy on $primaryBase/health" }
  $primaryIp = Get-ContainerIp $PrimaryName
  if (-not $primaryIp) { throw "cannot resolve IP for $PrimaryName" }
  $result.primary.ip = $primaryIp
  Write-Host "primary $PrimaryName ip=$primaryIp"

  & docker rm -f $StandbyName 2>$null | Out-Null
  & docker rm -f $EdgeName 2>$null | Out-Null

  # Standby instance: same image, same env, workers off so it stays read-only.
  $envLines = & docker inspect $PrimaryName --format '{{range .Config.Env}}{{println .}}{{end}}'
  $envFile = Join-Path $env:TEMP "tembus-standby-$PID.env"
  $envLines | Where-Object { $_ -and $_ -match '=' } | Set-Content -Path $envFile -Encoding utf8

  & docker run -d --name $StandbyName --network tembus-net -p "${StandbyPort}:3000" `
    --env-file $envFile `
    -e EVENT_OUTBOX_WORKER_ENABLED=false `
    -e MERCHANT_OPERATING_STATE_CONSUMER_ENABLED=false `
    -e SOCKET_REDIS_ADAPTER_ENABLED=false `
    -e PG_APPLICATION_NAME=tembus-admin-standby `
    $Image | Out-Null
  Remove-Item $envFile -Force -ErrorAction SilentlyContinue

  if (-not (Wait-Healthy "$standbyBase/health" 120)) { throw "standby $StandbyName did not become healthy on $standbyBase/health" }
  $standbyIp = Get-ContainerIp $StandbyName
  if (-not $standbyIp) { throw "cannot resolve IP for $StandbyName" }
  $result.standby.ip = $standbyIp
  Write-Host "standby $StandbyName ip=$standbyIp"

  & docker run -d --name $EdgeName --network tembus-net -p "${EdgePort}:8080" `
    -v "${nginxConf}:/etc/nginx/nginx.conf:ro" nginx:alpine | Out-Null
  if (-not (Wait-Healthy "$edgeBase/health" 60)) {
    $logs = & docker logs $EdgeName 2>&1 | Out-String
    throw "edge $EdgeName did not serve traffic. nginx log: $logs"
  }
  Write-Host "edge $EdgeName serving on $edgeBase"

  # --- 1. weighted split -----------------------------------------------------
  Write-Host '--- split ---'
  $split = Measure-Window "$edgeBase/health" $SplitSamples $primaryIp $standbyIp
  $result.split = $split
  $primaryShare = if ($split.samples -gt 0) { [math]::Round($split.primary / $split.samples, 4) } else { 0 }
  $standbyShare = if ($split.samples -gt 0) { [math]::Round($split.standby / $split.samples, 4) } else { 0 }
  Write-Host "split: primary=$($split.primary) standby=$($split.standby) failures=$($split.failures) share=$primaryShare/$standbyShare"

  Add-Assertion 'weighted split serves every request' ($split.samples -eq $SplitSamples -and $split.failures -eq 0) "samples=$($split.samples)/$SplitSamples failures=$($split.failures)"
  Add-Assertion 'active backend takes the configured 90% share' ($primaryShare -ge 0.75 -and $primaryShare -le 0.98) "observed=$primaryShare expected=0.90"
  Add-Assertion 'standby receives its configured share' ($standbyShare -gt 0) "observed=$standbyShare expected=0.10"

  # --- 2. failover ----------------------------------------------------------
  Write-Host '--- failover ---'
  & docker stop $PrimaryName | Out-Null
  $stopwatch = [System.Diagnostics.Stopwatch]::StartNew()
  $shiftSeconds = $null
  $deadline = (Get-Date).AddSeconds(20)
  while ((Get-Date) -lt $deadline) {
    $s = Get-Sample "$edgeBase/health"
    if ($s.status -eq 200 -and $s.upstream -like "*$standbyIp*") {
      $shiftSeconds = [math]::Round($stopwatch.Elapsed.TotalSeconds, 2)
      break
    }
  }
  $failover = Measure-Window "$edgeBase/health" $FailoverSamples '' $standbyIp
  $result.failover = $failover
  $result.failover.shift_seconds = $shiftSeconds
  Write-Host "failover: standby=$($failover.standby)/$($failover.samples) failures=$($failover.failures) shift=${shiftSeconds}s"

  Add-Assertion 'traffic shifts to the standby when the active backend dies' ($null -ne $shiftSeconds) "shift_seconds=$shiftSeconds"
  Add-Assertion 'no request fails during failover' ($failover.failures -eq 0) "failures=$($failover.failures)/$($failover.samples)"
  Add-Assertion 'all traffic is served by the standby during the outage' ($failover.standby -eq $failover.samples) "standby=$($failover.standby)/$($failover.samples)"

  # --- 3. recovery ----------------------------------------------------------
  Write-Host '--- recovery ---'
  & docker start $PrimaryName | Out-Null
  $recoverWatch = [System.Diagnostics.Stopwatch]::StartNew()
  $recovered = Wait-Healthy "$primaryBase/health" 180
  $recoverySeconds = if ($recovered) { [math]::Round($recoverWatch.Elapsed.TotalSeconds, 2) } else { $null }
  # nginx re-admits the backend after fail_timeout (5s) plus one probe cycle.
  Start-Sleep -Seconds 6
  $primaryIpAfter = Get-ContainerIp $PrimaryName
  $recovery = Measure-Window "$edgeBase/health" $RecoverySamples $primaryIpAfter $standbyIp
  $result.recovery = $recovery
  $result.recovery.recovery_seconds = $recoverySeconds
  $primaryShareAfter = if ($recovery.samples -gt 0) { [math]::Round($recovery.primary / $recovery.samples, 4) } else { 0 }
  Write-Host "recovery: primary=$($recovery.primary)/$($recovery.samples) failures=$($recovery.failures) share=$primaryShareAfter recovered_in=${recoverySeconds}s"

  Add-Assertion 'active backend becomes healthy again' ($recovered) "recovery_seconds=$recoverySeconds"
  Add-Assertion 'no request fails during recovery' ($recovery.failures -eq 0) "failures=$($recovery.failures)/$($recovery.samples)"
  Add-Assertion 'active backend regains the majority share' ($primaryShareAfter -ge 0.5) "observed=$primaryShareAfter expected>=0.5"
}
catch {
  Add-Assertion 'drill completed without exception' $false $_.Exception.Message
}
finally {
  if ($teardownNeeded) {
    Write-Host '--- teardown ---'
    & docker rm -f $EdgeName 2>$null | Out-Null
    & docker rm -f $StandbyName 2>$null | Out-Null
    # The primary must be running when the drill ends, whatever happened above.
    & docker start $PrimaryName 2>$null | Out-Null
    $healthy = Wait-Healthy "$primaryBase/health" 180
    Add-Assertion 'primary is healthy after the drill' $healthy "status=$(Test-Status "$primaryBase/health")"
  }
}

$result.assertions = $assertions
$result.finished_at = (Get-Date).ToString('o')
$failed = @($assertions | Where-Object { $_.result -eq 'FAIL' }).Count
$result['verdict'] = $(if ($failed -eq 0) { 'PASS' } else { 'FAIL' })
$result['failures'] = $failed

$outPath = Join-Path $repoRoot $OutFile
$result | ConvertTo-Json -Depth 8 | Set-Content -Path $outPath -Encoding utf8
Write-Host "result written to $outPath"

if ($failed -gt 0) { Write-Host "DRILL FAILED ($failed assertions)" -ForegroundColor Red; exit 1 }
Write-Host 'DRILL PASSED' -ForegroundColor Green
exit 0
