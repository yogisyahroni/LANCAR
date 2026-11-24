# Chaos Game Day Script — TEMBUS (REL-2026-003)
# Requires: toxiproxy-server + toxiproxy-cli installed, Docker stack running.
# Usage: .\chaos-drill.ps1 -Scenario GD-01
#
# Every toxiproxy call sends User-Agent: toxiproxy-cli/2.9.0. Toxiproxy 2.9.0
# rejects the default PowerShell/undici user agent with "User agent not allowed".

param(
  [ValidateSet('GD-01','GD-02','GD-03','GD-04','GD-05','GD-06','GD-07','cleanup')]
  [string]$Scenario = 'GD-01',
  [string]$ToxiproxyUrl = 'http://127.0.0.1:8474'
)

$ErrorActionPreference = 'Stop'
$TOXIPROXY = $ToxiproxyUrl
$HEADERS = @{ 'User-Agent' = 'toxiproxy-cli/2.9.0' }

function Add-Proxy($name, $listen, $upstream) {
  $body = @{ name = $name; listen = $listen; upstream = $upstream } | ConvertTo-Json
  Invoke-RestMethod -Uri "$TOXIPROXY/proxies" -Method POST -Headers $HEADERS -Body $body -ContentType 'application/json' | Out-Null
}

function Add-Toxic($proxy, $type, $attr) {
  $body = @{ type = $type; attributes = $attr } | ConvertTo-Json
  Invoke-RestMethod -Uri "$TOXIPROXY/proxies/$proxy/toxics" -Method POST -Headers $HEADERS -Body $body -ContentType 'application/json' | Out-Null
}

function Remove-Toxic($proxy, $toxic) {
  Invoke-RestMethod -Uri "$TOXIPROXY/proxies/$proxy/toxics/$toxic" -Method DELETE -Headers $HEADERS | Out-Null
}

function Remove-Proxy($name) {
  try { Invoke-RestMethod -Uri "$TOXIPROXY/proxies/$name" -Method DELETE -Headers $HEADERS | Out-Null } catch {}
}

switch ($Scenario) {
  'GD-01' {
    Write-Host "GD-01: DB writer latency 200ms for 10 min"
    Add-Proxy 'postgres' '0.0.0.0:15432' 'pgbouncer:6432'
    Add-Toxic 'postgres' 'latency' @{ latency = 200; jitter = 50 }
    Write-Host "Proxy ready on :15432. Run scripts/chaos/game-day-drill.ps1 -Scenario GD-01 for the measured drill."
  }
  'GD-02' {
    Write-Host "GD-02: DB writer timeout for 5 min"
    Add-Proxy 'postgres' '0.0.0.0:15432' 'pgbouncer:6432'
    Add-Toxic 'postgres' 'timeout' @{ timeout = 0 }
    Write-Host "Proxy ready. Run scripts/chaos/game-day-drill.ps1 -Scenario GD-02 for the measured drill."
  }
  'GD-03' {
    Write-Host "GD-03: Redis down"
    docker stop tembus-redis | Out-Null
    Write-Host "tembus-redis stopped. Run scripts/chaos/game-day-drill.ps1 -Scenario GD-03 for the measured drill."
  }
  'GD-04' {
    Write-Host "GD-04: Maps (TomTom) timeout"
    Add-Proxy 'maps' '0.0.0.0:18099' 'api.tomtom.com:443'
    Add-Toxic 'maps' 'timeout' @{ timeout = 0 }
    Write-Host "Proxy ready. Point TOMTOM_SERVER_API_KEY base URL to localhost:18099 (if configurable)."
  }
  'GD-05' {
    Write-Host "GD-05: Payment webhook delay 60s"
    Add-Proxy 'payment' '0.0.0.0:18096' 'payment-service:8080'
    Add-Toxic 'payment' 'latency' @{ latency = 60000; jitter = 0 }
    Write-Host "Proxy ready on :18096. Point the provider callback URL at this proxy to exercise delayed delivery."
  }
  'GD-06' {
    Write-Host "GD-06: FCM down - block FCM endpoint via proxy"
    Add-Proxy 'fcm' '0.0.0.0:18098' 'fcm.googleapis.com:443'
    Add-Toxic 'fcm' 'timeout' @{ timeout = 0 }
  }
  'GD-07' {
    Write-Host "GD-07: Full region restart"
    docker restart tembus-admin tembus-order tembus-gateway tembus-payment tembus-auth tembus-routing tembus-merchant tembus-search tembus-ads tembus-developer-platform tembus-datalake-worker tembus-integration-gateway-1 tembus-integration-gateway-2 | Out-Null
    Write-Host "Restart issued. Run scripts/chaos/game-day-drill.ps1 -Scenario GD-07 for the measured RTO."
  }
  'cleanup' {
    foreach ($p in @('postgres','maps','fcm','payment')) {
      Remove-Proxy $p
      Write-Host "removed $p"
    }
  }
}
