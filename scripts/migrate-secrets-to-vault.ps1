# Migrate secrets from .env to HashiCorp Vault (SEC-2026-102)
# Requires: Vault running and VAULT_TOKEN set.
param(
  [string]$EnvFile = ".env",
  [string]$VaultAddr = $env:VAULT_ADDR,
  [string]$VaultToken = $env:VAULT_TOKEN,
  [string]$VaultPath = "secret/data/tembus"
)

$ErrorActionPreference = "Stop"
if (-not $VaultAddr) { throw "VAULT_ADDR not set" }
if (-not $VaultToken) { throw "VAULT_TOKEN not set" }

$secrets = @{}
Get-Content $EnvFile | ForEach-Object {
  $line = $_.Trim()
  if ($line -eq "" -or $line.StartsWith("#")) { return }
  if ($line -match "^([A-Za-z_][A-Za-z0-9_]*)=(.*)$") {
    $key = $Matches[1]
    $val = $Matches[2].Trim('"').Trim("'")
    # Only migrate known secret keys
    if ($key -match "SECRET|KEY|TOKEN|PASSWORD|PRIVATE") {
      $secrets[$key] = $val
    }
  }
}

Write-Host "Migrating $($secrets.Count) secrets to Vault..."
$body = @{ data = $secrets } | ConvertTo-Json -Depth 5
Invoke-RestMethod -Uri "$VaultAddr/v1/$VaultPath" -Method POST -Body $body -ContentType "application/json" -Headers @{ "X-Vault-Token" = $VaultToken } | Out-Null
Write-Host "Done. Secrets pushed to $VaultPath"