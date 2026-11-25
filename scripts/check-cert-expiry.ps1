# Cert expiry monitor (SEC-2026-103). Exits 1 when any cert expires within -WarnDays.
# Usage: .\check-cert-expiry.ps1 [-CertDir .\certs] [-WarnDays 30]
param([string]$CertDir = ".\certs", [int]$WarnDays = 30)
$ErrorActionPreference = "Stop"
$env:PATH = "C:\Program Files\Git\usr\bin;" + $env:PATH
$threshold = $WarnDays * 86400
$expiring = 0

Get-ChildItem -Path $CertDir -Filter *.crt | ForEach-Object {
  $end = (& openssl x509 -in $_.FullName -noout -enddate) -join ''
  & openssl x509 -in $_.FullName -noout -checkend $threshold | Out-Null
  if ($LASTEXITCODE -ne 0) {
    Write-Host "EXPIRING $($_.Name): $end (within $WarnDays days)"
    $expiring++
  } else {
    Write-Host "ok $($_.Name): $end"
  }
}

if ($expiring -gt 0) {
  Write-Host "$expiring certificate(s) expire within $WarnDays days"
  exit 1
}
Write-Host "all certificates valid for more than $WarnDays days"
exit 0
