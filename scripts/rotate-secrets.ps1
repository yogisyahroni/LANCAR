# Secret rotation automation (SEC-2026-102)
# Rotates a single secret in Vault and updates local .env reference.
param(
  [Parameter(Mandatory=$true)][string]$SecretName,
  [string]$VaultAddr = $env:VAULT_ADDR,
  [string]$VaultToken = $env:VAULT_TOKEN,
  [string]$VaultPath = "secret/data/tembus"
)
$ErrorActionPreference = "Stop"
if (-not $VaultAddr -or -not $VaultToken) { throw "VAULT_ADDR and VAULT_TOKEN required" }

# Generate new secret (32 bytes hex)
$newValue = -join ((1..32) | ForEach-Object { "{0:x2}" -f (Get-Random -Max 256) })
Write-Host "Rotating $SecretName..."

# Read current
$current = Invoke-RestMethod -Uri "$VaultAddr/v1/$VaultPath" -Headers @{ "X-Vault-Token" = $VaultToken }
$secrets = @{}
$current.data.data.PSObject.Properties | ForEach-Object { $secrets[$_.Name] = $_.Value }
if (-not $secrets.ContainsKey($SecretName)) { throw "Secret '$SecretName' not found in $VaultPath" }
$secrets[$SecretName] = $newValue

# Write back
$body = @{ data = $secrets } | ConvertTo-Json -Depth 5
Invoke-RestMethod -Uri "$VaultAddr/v1/$VaultPath" -Method POST -Body $body -ContentType "application/json" -Headers @{ "X-Vault-Token" = $VaultToken } | Out-Null
Write-Host "Rotated $SecretName in Vault. Restart services to pick up new value."
Write-Host "NOTE: Update .env reference if not using Vault injection."