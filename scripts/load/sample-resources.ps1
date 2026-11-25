# Samples the resource utilisation PERF-2026-001 asks for while k6 runs:
# container CPU, Postgres lock waiters / connections, Redis ops, RabbitMQ depth.
#
# Run in a second shell for the length of the k6 run:
#   pwsh -NoProfile -File scripts/load/sample-resources.ps1 -DurationSeconds 140 -OutFile perf-resources.csv
param(
  [int]$DurationSeconds = 140,
  [int]$IntervalSeconds = 5,
  [string]$OutFile = 'perf-resources.csv',
  [string]$DbContainer = 'tembus-db',
  [string]$RedisContainer = 'tembus-redis'
)

$ErrorActionPreference = 'Stop'
$rabbitAuth = 'Basic ' + [Convert]::ToBase64String([Text.Encoding]::ASCII.GetBytes('tembus_mq:T3mbus_MQ_St4ging_2026!'))
$containers = 'tembus-db', 'tembus-gateway', 'tembus-order', 'tembus-payment', 'tembus-redis', 'tembus-rabbitmq', 'tembus-pgbouncer'

$rows = [System.Collections.Generic.List[object]]::new()
$deadline = (Get-Date).AddSeconds($DurationSeconds)

while ((Get-Date) -lt $deadline) {
  $cpu = @{}
  docker stats --no-stream --format '{{.Name}} {{.CPUPerc}}' @containers 2>$null |
    ForEach-Object {
      $parts = $_ -split ' '
      $cpu[$parts[0]] = [double]($parts[1].TrimEnd('%'))
    }

  $db = (docker exec $DbContainer psql -U postgres -d tembus -q -t -A -F',' -c "SELECT count(*) FILTER (WHERE wait_event_type='Lock'), count(*) FROM pg_stat_activity WHERE datname='tembus';") -split ','

  $redisOps = docker exec $RedisContainer redis-cli info stats 2>$null |
    Select-String '^instantaneous_ops_per_sec:' |
    ForEach-Object { [int](($_ -split ':')[1].Trim()) }

  $rabbit = 0
  try {
    $queues = Invoke-RestMethod -Uri 'http://127.0.0.1:15672/api/queues?columns=messages' -Headers @{ Authorization = $rabbitAuth } -TimeoutSec 5
    $rabbit = ($queues | Measure-Object -Property messages -Sum).Sum
  } catch { $rabbit = -1 }

  $rows.Add([pscustomobject]@{
      ts           = (Get-Date).ToString('s')
      db_cpu_pct   = $cpu['tembus-db']
      gw_cpu_pct   = $cpu['tembus-gateway']
      order_cpu_pct = $cpu['tembus-order']
      pay_cpu_pct  = $cpu['tembus-payment']
      redis_cpu_pct = $cpu['tembus-redis']
      rabbit_cpu_pct = $cpu['tembus-rabbitmq']
      pgbouncer_cpu_pct = $cpu['tembus-pgbouncer']
      db_lock_waiters = [int]$db[0]
      db_conns     = [int]$db[1]
      redis_ops_s  = $redisOps
      rabbit_depth = $rabbit
    })
  Write-Host ("{0} db_cpu={1}% lock={2} conns={3} redis_ops={4} rabbit={5}" -f `
      (Get-Date).ToString('HH:mm:ss'), $cpu['tembus-db'], $db[0], $db[1], $redisOps, $rabbit)
  Start-Sleep -Seconds $IntervalSeconds
}

$rows | Export-Csv -NoTypeInformation -Encoding ascii $OutFile
Write-Host "wrote $($rows.Count) samples to $OutFile"
