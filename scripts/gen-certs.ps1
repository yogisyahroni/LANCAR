# Generate internal CA + service certs for mTLS (SEC-2026-103)
# Usage: .\gen-certs.ps1 -OutDir .\certs
param([string]$OutDir = ".\certs")
$ErrorActionPreference = "Stop"
$env:PATH = "C:\Program Files\Git\usr\bin;" + $env:PATH
New-Item -ItemType Directory -Force -Path $OutDir | Out-Null
Push-Location $OutDir
try {

# Root CA
openssl genrsa -out ca.key 4096
openssl req -new -x509 -days 3650 -key ca.key -out ca.crt -subj "/CN=TEMBUS Internal CA/O=TEMBUS"

# Service cert helper. SAN + EKU are required: Go and Node both reject a
# certificate with no subjectAltName or no serverAuth/clientAuth usage.
function New-ServiceCert($name) {
  $ext = Join-Path $PWD "$name.ext"
  @"
basicConstraints=CA:FALSE
keyUsage=digitalSignature,keyEncipherment
extendedKeyUsage=serverAuth,clientAuth
subjectAltName=DNS:$name,DNS:localhost,IP:127.0.0.1
"@ | Set-Content -Path $ext -Encoding ascii
  openssl genrsa -out "$name.key" 2048
  openssl req -new -key "$name.key" -out "$name.csr" -subj "/CN=$name/O=TEMBUS"
  openssl x509 -req -days 825 -in "$name.csr" -CA ca.crt -CAkey ca.key -CAcreateserial -out "$name.crt" -extfile $ext
  Remove-Item "$name.csr", $ext
}

foreach ($svc in @("admin-service","auth-service","order-service","routing-service","payment-service")) {
  New-ServiceCert $svc
  Write-Host "generated $svc cert"
}
Write-Host "Certs generated in $OutDir"
} finally { Pop-Location }
