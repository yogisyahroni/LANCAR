# Chaos Game Day Script — TEMBUS (REL-2026-003)
# Requires: toxiproxy-server + toxiproxy-cli installed, Docker stack running.
# Usage: .\chaos-drill.ps1 -Scenario GD-01

param(
  [ValidateSet('GD-01','GD-02','GD-03','GD-04','GD-05','GD-06','GD-07','cleanup')]
  [string]$Scenario = 'GD-01'
)

$ErrorActionPreference = 'Stop'
$TOXIPROXY = 'http://localhost:8474'

function Add-Proxy($name, $listen, $upstream) {
  $body = @{ name = $name; listen = $listen; upstream = $upstream } | ConvertTo-Json
  Invoke-RestMethod -Uri "$TOXIPROXY/proxies" -Method POST -Body $body -ContentType 'application/json' | Out-Null
}

function Add-Toxic($proxy, $type, $attr) {
  $body = @{ type = $type; attributes = $attr } | ConvertTo-Json
  Invoke-RestMethod -Uri "$TOXIPROXY/proxies/$proxy/toxics" -Method POST -Body $body -ContentType 'application/json' | Out-Null
}

function Remove-Toxic($proxy, $toxic) {
  Invoke-RestMethod -Uri "$TOXIPROXY/proxies/$proxy/toxics/$toxic" -Method DELETE | Out-Null
}

switch ($Scenario) {
  'GD-01' {
    Write-Host "GD-01: DB writer latency 200ms for 10 min"
    Add-Proxy 'postgres' '0.0.0.0:15432' 'tembus-db:5432'
    Add-Toxic 'postgres' 'latency' @{ latency = 200; jitter = 50 }
    Write-Host "Proxy ready on :15432. Point DB_HOST to localhost:15432. Remove with: .\chaos-drill.ps1 cleanup"
  }
  'GD-02' {
    Write-Host "GD-02: DB writer timeout for 5 min"
    Add-Proxy 'postgres' '0.0.0.0:15432' 'tembus-db:5432'
    Add-Toxic 'postgres' 'timeout' @{ timeout = 0 }
    Write-Host "Proxy ready. Remove with cleanup."
  }
  'GD-03' {
    Write-Host "GD-03: Redis down - stop container manually: docker stop tembus-redis"
  }
  'GD-04' {
    Write-Host "GD-04: Maps (TomTom) timeout"
    Add-Proxy 'maps' '0.0.0.0:18099' 'api.tomtom.com:443'
    Add-Toxic 'maps' 'timeout' @{ timeout = 0 }
    Write-Host "Proxy ready. Point TOMTOM_SERVER_API_KEY base URL to localhost:18099 (if configurable)."
  }
  'GD-05' {
    Write-Host "GD-05: Payment webhook delay 60s - delay callback delivery externally (queue)."
  }
  'GD-06' {
    Write-Host "GD-06: FCM down - block FCM endpoint via proxy"
    Add-Proxy 'fcm' '0.0.0.0:18098' 'fcm.googleapis.com:443'
    Add-Toxic 'fcm' 'timeout' @{ timeout = 0 }
  }
  'GD-07' {
    Write-Host "GD-07: Full region restart - docker compose restart"
  }
  'cleanup' {
    foreach ($p in @('postgres','maps','fcm')) {
      try { Invoke-RestMethod -Uri "$TOXIPROXY/proxies/$p" -Method DELETE | Out-Null; Write-Host "removed $p" } catch {}
    }
  }
}