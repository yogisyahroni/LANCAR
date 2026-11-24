# REL-2026-005 restore drill: dump the live DB, restore it into a fresh
# container, measure RTO from "fresh instance created" to "data verified".
# Usage: pwsh -File scripts/chaos/restore-drill.ps1
#
# The source is live, so row counts are compared inside the dump window
# (before <= restored <= after) instead of for exact equality.
param(
  [string]$SourceContainer = "tembus-db",
  [string]$RestoreContainer = "tembus-db-restore",
  [int]$RestorePort = 55432,
  [string]$Image = "postgis/postgis:15-3.4-alpine",
  [string]$SourceDb = "tembus",
  [string]$TargetDb = "tembus_restore",
  [string]$OutFile = "docs/task-evidence/restore-drill-results.json",
  [switch]$Keep
)

$ErrorActionPreference = "Stop"
$failures = 0
function Check($cond, $msg) {
  if ($cond) { Write-Host "PASS $msg" }
  else { Write-Host "FAIL $msg"; $script:failures++ }
}
function Psql($container, $db, $sql) {
  $out = docker exec $container psql -U postgres -d $db -tAc $sql 2>&1
  return ($out | Out-String).Trim()
}
function Counts($container, $db, $tables) {
  $rows = @{}
  foreach ($t in $tables) { $rows[$t] = [long](Psql $container $db "select count(*) from $t") }
  return $rows
}

$tmp = Join-Path $env:TEMP "tembus-restore-drill"
New-Item -ItemType Directory -Force -Path $tmp | Out-Null
$dumpPath = Join-Path $tmp "tembus.dump"
$resultPath = Join-Path (Get-Location) $OutFile

# --- 0. clean slate
docker rm -f $RestoreContainer 2>$null | Out-Null
if (Test-Path $dumpPath) { Remove-Item $dumpPath -Force }

$tables = (Psql $SourceContainer $SourceDb "select relname from pg_stat_user_tables where n_live_tup > 0 order by relname") -split "`n" |
  Where-Object { $_.Trim() } | ForEach-Object { $_.Trim() }
$before = Counts $SourceContainer $SourceDb $tables

# --- 1. backup (excluded from RTO: RTO measures recovery, not backup)
$dumpSw = [System.Diagnostics.Stopwatch]::StartNew()
docker exec $SourceContainer pg_dump -U postgres -Fc -f /tmp/drill.dump $SourceDb 2>&1 | Out-Null
Check ($LASTEXITCODE -eq 0) "pg_dump exits 0"
docker cp "${SourceContainer}:/tmp/drill.dump" $dumpPath 2>&1 | Out-Null
docker exec $SourceContainer rm -f /tmp/drill.dump 2>&1 | Out-Null
$dumpSw.Stop()
$dumpBytes = (Get-Item $dumpPath).Length
Check ($dumpBytes -gt 1MB) "dump is non-empty ($([math]::Round($dumpBytes/1MB,1)) MB)"
$after = Counts $SourceContainer $SourceDb $tables

# --- 2. recovery starts here: fresh instance, empty volume
$rto = [System.Diagnostics.Stopwatch]::StartNew()
docker run -d --name $RestoreContainer -e POSTGRES_PASSWORD=1234 -p "${RestorePort}:5432" `
  $Image postgres -c shared_preload_libraries=pg_stat_statements 2>&1 | Out-Null
Check ($LASTEXITCODE -eq 0) "fresh container $RestoreContainer started"

# The image starts a temporary server for init scripts, then restarts it.
# Restoring during that window gets killed, so wait for the real start.
$ready = $false
for ($i = 0; $i -lt 90; $i++) {
  docker exec $RestoreContainer pg_isready -U postgres 2>$null | Out-Null
  if ($LASTEXITCODE -eq 0) {
    $logs = (docker logs $RestoreContainer 2>&1 | Out-String)
    if ($logs -match "PostgreSQL init process complete") { $ready = $true; break }
  }
  Start-Sleep -Seconds 1
}
$containerReady = [math]::Round($rto.Elapsed.TotalSeconds, 2)
Check $ready "fresh instance past initdb and accepting connections (${containerReady}s)"

# --- 3. restore into a new database on the fresh instance
$restoreSw = [System.Diagnostics.Stopwatch]::StartNew()
Psql $RestoreContainer postgres "create database $TargetDb" | Out-Null
docker cp $dumpPath "${RestoreContainer}:/tmp/restore.dump" 2>&1 | Out-Null
$restoreOut = (docker exec $RestoreContainer pg_restore -U postgres -d $TargetDb --no-owner --no-acl --exit-on-error /tmp/restore.dump 2>&1 | Out-String).Trim()
$restoreCode = $LASTEXITCODE
$restoreSw.Stop()
Check ($restoreCode -eq 0) "pg_restore --exit-on-error exits 0"
if ($restoreCode -ne 0) {
  Write-Host $restoreOut
  Write-Host (docker logs $RestoreContainer 2>&1 | Select-Object -Last 20)
}

# --- 4. verify restored data against the source
$restored = Counts $RestoreContainer $TargetDb $tables
$rowReport = @()
foreach ($t in $tables) {
  $b = $before[$t]; $a = $after[$t]; $r = $restored[$t]
  $rowReport += [pscustomobject]@{ table = $t; before = $b; restored = $r; after = $a }
  Check ($r -ge $b -and $r -le $a) "row count $t in dump window before=$b restored=$r after=$a"
}

$objectSql = "select (select count(*) from pg_class c join pg_namespace n on n.oid=c.relnamespace where n.nspname='public' and c.relkind='r') || '|' || (select count(*) from pg_class c join pg_namespace n on n.oid=c.relnamespace where n.nspname='public' and c.relkind='v') || '|' || (select count(*) from pg_proc p join pg_namespace n on n.oid=p.pronamespace where n.nspname='public') || '|' || (select count(*) from pg_indexes where schemaname='public')"
$srcObjects = Psql $SourceContainer $SourceDb $objectSql
$dstObjects = Psql $RestoreContainer $TargetDb $objectSql
Check ($srcObjects -eq $dstObjects) "object counts (tables|views|functions|indexes) source=$srcObjects restored=$dstObjects"

$srcExt = Psql $SourceContainer $SourceDb "select string_agg(extname, ',' order by extname) from pg_extension"
$dstExt = Psql $RestoreContainer $TargetDb "select string_agg(extname, ',' order by extname) from pg_extension"
Check ($srcExt -eq $dstExt) "extensions source=$srcExt restored=$dstExt"

$postgis = Psql $RestoreContainer $TargetDb "select postgis_version()"
Check ($postgis -ne "") "postgis usable in restored DB ($postgis)"

$rto.Stop()
$rtoSeconds = [math]::Round($rto.Elapsed.TotalSeconds, 2)

# --- 5. record + cleanup
$result = [pscustomobject]@{
  drill = "REL-2026-005 restore drill"
  timestamp = (Get-Date).ToString("o")
  source = [pscustomobject]@{ container = $SourceContainer; database = $SourceDb }
  restore = [pscustomobject]@{ container = $RestoreContainer; database = $TargetDb; image = $Image; port = $RestorePort }
  dump = [pscustomobject]@{ bytes = $dumpBytes; duration_s = [math]::Round($dumpSw.Elapsed.TotalSeconds, 2) }
  rto_s = $rtoSeconds
  container_ready_s = $containerReady
  pg_restore_s = [math]::Round($restoreSw.Elapsed.TotalSeconds, 2)
  row_counts = $rowReport
  objects = [pscustomobject]@{ source = $srcObjects; restored = $dstObjects }
  extensions = [pscustomobject]@{ source = $srcExt; restored = $dstExt }
  postgis_version = $postgis
  failures = $failures
  verdict = if ($failures -eq 0) { "PASS" } else { "FAIL" }
}
New-Item -ItemType Directory -Force -Path (Split-Path $resultPath) | Out-Null
$result | ConvertTo-Json -Depth 6 | Set-Content -Path $resultPath -Encoding utf8
Write-Host "RESULT $($result.verdict) rto=$rtoSeconds s restore=$($result.pg_restore_s) s -> $resultPath"

if (-not $Keep) {
  docker rm -f $RestoreContainer 2>$null | Out-Null
  Write-Host "restore container removed (use -Keep to inspect)"
}
exit $(if ($failures -eq 0) { 0 } else { 1 })
