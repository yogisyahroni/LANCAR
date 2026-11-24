# Generate internal CA + service certs for mTLS (SEC-2026-103)
# Usage: .\gen-certs.ps1 -OutDir .\certs
param([string]$OutDir = ".\certs")
$ErrorActionPreference = "Stop"
New-Item -ItemType Directory -Force -Path $OutDir | Out-Null
Set-Location $OutDir

# Root CA
openssl genrsa -out ca.key 4096
openssl req -new -x509 -days 3650 -key ca.key -out ca.crt -subj "/CN=TEMBUS Internal CA/O=TEMBUS"

# Service cert helper
function New-ServiceCert($name) {
  openssl genrsa -out "$name.key" 2048
  openssl req -new -key "$name.key" -out "$name.csr" -subj "/CN=$name/O=TEMBUS"
  openssl x509 -req -days 825 -in "$name.csr" -CA ca.crt -CAkey ca.key -CAcreateserial -out "$name.crt"
  Remove-Item "$name.csr"
}

foreach ($svc in @("admin-service","auth-service","order-service","routing-service","payment-service")) {
  New-ServiceCert $svc
  Write-Host "generated $svc cert"
}
Write-Host "Certs generated in $OutDir"