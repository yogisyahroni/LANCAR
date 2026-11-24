# Cert rotation automation (SEC-2026-103)
# Regenerates service certs and prints reload instruction.
param([string]$OutDir = ".\certs")
$ErrorActionPreference = "Stop"
$env:PATH = "C:\Program Files\Git\usr\bin;" + $env:PATH
Write-Host "Rotating certs in $OutDir..."
& "$PSScriptRoot/gen-certs.ps1" -OutDir $OutDir
Write-Host "Certs regenerated. Reload services (restart containers or send SIGHUP) to pick up new certs."
Write-Host "Monitor expiry: alert 30 days before expiry."