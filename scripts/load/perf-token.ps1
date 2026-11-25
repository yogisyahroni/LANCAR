# Mints an HS256 JWT accepted by the gateway and the order service.
# The gateway rejects tokens without the tembus-auth-service issuer.
param(
  [string]$UserId = '11111111-1111-4111-8111-111111111111',
  [string]$Role = 'customer',
  [string]$Permissions = '',
  [int]$TtlSeconds = 3600
)

$ErrorActionPreference = 'Stop'
$secret = $env:JWT_SECRET
if (-not $secret) { $secret = 'changeme_in_production_min32chars' }

function ConvertTo-Base64Url([byte[]]$bytes) {
  [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
}

$now = [DateTimeOffset]::UtcNow.ToUnixTimeSeconds()
$header = '{"alg":"HS256","typ":"JWT"}'
$payload = (@{
    user_id     = $UserId
    role        = $Role
    permissions = @($Permissions -split ',' | Where-Object { $_ })
    iss         = 'tembus-auth-service'
    iat         = $now
    exp         = $now + $TtlSeconds
  } | ConvertTo-Json -Compress)

$headerPart = ConvertTo-Base64Url ([Text.Encoding]::UTF8.GetBytes($header))
$payloadPart = ConvertTo-Base64Url ([Text.Encoding]::UTF8.GetBytes($payload))
$signingInput = "$headerPart.$payloadPart"

$hmac = [System.Security.Cryptography.HMACSHA256]::new([Text.Encoding]::UTF8.GetBytes($secret))
$signature = ConvertTo-Base64Url ($hmac.ComputeHash([Text.Encoding]::UTF8.GetBytes($signingInput)))

"$signingInput.$signature"
