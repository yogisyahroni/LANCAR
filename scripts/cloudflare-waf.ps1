<#
.SYNOPSIS
  Validate, inspect, apply and roll back the TEMBUS edge WAF ruleset on Cloudflare.

.DESCRIPTION
  Reads docs/cloudflare-waf-rules.json and maps it onto the two Cloudflare ruleset
  phases used today:
    http_request_firewall_custom : SQLi, XSS, geo-block rules
    http_ratelimit               : the per-IP request rate rule

  -Action validate is offline and needs no credentials. It checks the JSON shape,
  the expression fields, the operators and the rate limit bounds.

  -Action status, apply and rollback call the Cloudflare API and need
  CLOUDFLARE_API_TOKEN with "Zone:Firewall Services:Edit" on the zone.

.EXAMPLE
  pwsh -File scripts/cloudflare-waf.ps1 -Action validate

.EXAMPLE
  $env:CLOUDFLARE_API_TOKEN = '<token>'
  pwsh -File scripts/cloudflare-waf.ps1 -Action apply -SecurityLevel under_attack
#>
[CmdletBinding()]
param(
  [ValidateSet('validate', 'status', 'apply', 'rollback')]
  [string]$Action = 'validate',
  [string]$ZoneName = 'bawain.my.id',
  [string]$RulesFile = 'docs/cloudflare-waf-rules.json',
  [ValidateSet('', 'off', 'essentially_off', 'low', 'medium', 'high', 'under_attack')]
  [string]$SecurityLevel = ''
)

$ErrorActionPreference = 'Stop'
$script:failures = New-Object System.Collections.Generic.List[string]
$fail = { param($msg) $script:failures.Add($msg); Write-Output "FAIL  $msg" }

if (-not (Test-Path $RulesFile)) { Write-Output "MISSING  $RulesFile"; exit 1 }
$doc = Get-Content $RulesFile -Raw | ConvertFrom-Json

# Cloudflare Rules language surface this file is allowed to use. Anything else is
# either a typo or a field the target phase does not expose, and the API would
# reject it at apply time.
$allowedFields = @(
  'http.request.uri.path',
  'http.request.uri.query',
  'http.request.body.raw',
  'http.host',
  'ip.geoip.country'
)
$allowedOperators = @('contains', 'eq', 'ne', 'and', 'or', 'not', 'matches', 'in')
$allowedActions = @('block', 'challenge', 'managed_challenge', 'js_challenge', 'log')
$allowedPeriods = @(10, 60, 120, 300, 600, 3600)

function Test-Expression {
  param([string]$Expression)

  if ([string]::IsNullOrWhiteSpace($Expression)) { return 'expression is empty' }

  $open = ([regex]::Matches($Expression, '\(')).Count
  $close = ([regex]::Matches($Expression, '\)')).Count
  if ($open -ne $close) { return "unbalanced parentheses ($open open, $close close)" }

  if (([regex]::Matches($Expression, '"')).Count % 2 -ne 0) { return 'unbalanced double quotes' }

  # Quoted literals are payload text, not identifiers. Strip them before the
  # field and operator scan so "union select" cannot be read as a field path.
  $bare = [regex]::Replace($Expression, '"[^"]*"', '""')

  foreach ($field in [regex]::Matches($bare, '[A-Za-z_]+(\.[A-Za-z_]+)+') | ForEach-Object { $_.Value } | Select-Object -Unique) {
    if ($allowedFields -notcontains $field) { return "unknown field '$field'" }
  }

  foreach ($operator in [regex]::Matches($bare, '\b(contains|eq|ne|and|or|not|matches|in)\b') | ForEach-Object { $_.Value } | Select-Object -Unique) {
    if ($allowedOperators -notcontains $operator) { return "unknown operator '$operator'" }
  }

  return $null
}

Write-Output "Zone: $ZoneName"
Write-Output "Rules file: $RulesFile"
Write-Output ''

if ($doc.zone -ne $ZoneName) {
  & $fail "rules file zone '$($doc.zone)' does not match -ZoneName '$ZoneName'"
}

$index = 0
foreach ($rule in $doc.rules) {
  $index++
  $label = "rule $index ($($rule.description))"

  if ([string]::IsNullOrWhiteSpace($rule.description)) { & $fail "$label has no description" }
  if ($allowedActions -notcontains $rule.action) { & $fail "$label has unsupported action '$($rule.action)'" }

  $expressionError = Test-Expression -Expression $rule.expression
  if ($expressionError) { & $fail "$label $expressionError" }

  if ($rule.ratelimit) {
    $rl = $rule.ratelimit
    if ($allowedPeriods -notcontains [int]$rl.period) { & $fail "$label period $($rl.period) is not one of $($allowedPeriods -join ',')" }
    if ([int]$rl.requests_per_period -lt 1 -or [int]$rl.requests_per_period -gt 100000) { & $fail "$label requests_per_period out of range" }
    if ([int]$rl.mitigation_timeout -lt 1 -or [int]$rl.mitigation_timeout -gt 86400) { & $fail "$label mitigation_timeout out of range" }
    if (-not $rl.characteristics -or $rl.characteristics.Count -eq 0) { & $fail "$label has no ratelimit characteristics" }
    if ($script:failures.Count -eq 0) { Write-Output "OK    $label -> http_ratelimit" }
  } elseif ($script:failures.Count -eq 0) {
    Write-Output "OK    $label -> http_request_firewall_custom"
  }
}

if ($doc.ddos) {
  if ($doc.ddos.action -notin @('challenge', 'block', 'managed_challenge', 'js_challenge')) {
    & $fail "ddos.action '$($doc.ddos.action)' is not a security level response"
  }
}

if ($Action -eq 'validate') {
  Write-Output ''
  if ($script:failures.Count -gt 0) {
    Write-Output "VALIDATION FAILED: $($script:failures.Count) problem(s)"
    exit 1
  }
  Write-Output "VALIDATION PASSED: $($doc.rules.Count) rule(s) ready for apply"
  exit 0
}

if ($script:failures.Count -gt 0) {
  Write-Output ''
  Write-Output "ABORTED: fix validation failures before touching the live zone"
  exit 1
}

$token = $env:CLOUDFLARE_API_TOKEN
if ([string]::IsNullOrWhiteSpace($token)) {
  Write-Output ''
  Write-Output 'CLOUDFLARE_API_TOKEN is not set.'
  Write-Output 'Create a token with Zone:Firewall Services:Edit (plus Zone Settings:Edit for -SecurityLevel) and re-run.'
  exit 2
}

function Invoke-CfApi {
  param([string]$Method, [string]$Path, $Body)

  $params = @{
    Method     = $Method
    Uri        = "https://api.cloudflare.com/client/v4$Path"
    Headers    = @{ Authorization = "Bearer $token"; 'Content-Type' = 'application/json' }
    TimeoutSec = 30
  }
  if ($null -ne $Body) { $params.Body = ($Body | ConvertTo-Json -Depth 12 -Compress) }

  try {
    $response = Invoke-RestMethod @params
  } catch {
    $detail = $_.ErrorDetails.Message
    if (-not $detail) { $detail = $_.Exception.Message }
    throw "Cloudflare API $Method $Path failed: $detail"
  }

  if ($response.success -eq $false) {
    throw "Cloudflare API $Method $Path returned success=false: $($response.errors | ConvertTo-Json -Compress)"
  }
  return $response
}

$zoneResponse = Invoke-CfApi -Method GET -Path "/zones?name=$ZoneName"
$zone = $zoneResponse.result | Select-Object -First 1
if (-not $zone) { Write-Output "Zone '$ZoneName' not visible to this token"; exit 1 }
$zoneId = $zone.id
Write-Output ''
Write-Output "Zone id: $zoneId"

$customRules = @()
$rateRules = @()
foreach ($rule in $doc.rules) {
  $entry = [ordered]@{
    action      = $rule.action
    expression  = $rule.expression
    description = $rule.description
    enabled     = $true
  }
  if ($rule.ratelimit) {
    $entry.ratelimit = [ordered]@{
      characteristics     = @($rule.ratelimit.characteristics)
      period              = [int]$rule.ratelimit.period
      requests_per_period = [int]$rule.ratelimit.requests_per_period
      mitigation_timeout  = [int]$rule.ratelimit.mitigation_timeout
    }
    $rateRules += $entry
  } else {
    $customRules += $entry
  }
}

$phases = [ordered]@{
  http_request_firewall_custom = $customRules
  http_ratelimit               = $rateRules
}

switch ($Action) {
  'status' {
    foreach ($phase in $phases.Keys) {
      $current = Invoke-CfApi -Method GET -Path "/zones/$zoneId/rulesets/phases/$phase/entrypoint"
      $live = @($current.result.rules)
      Write-Output "$phase : $($live.Count) rule(s) live"
      foreach ($rule in $live) { Write-Output "    - $($rule.description) [$($rule.action)]" }
    }
    $level = Invoke-CfApi -Method GET -Path "/zones/$zoneId/settings/security_level"
    Write-Output "security_level : $($level.result.value)"
  }
  'apply' {
    foreach ($phase in $phases.Keys) {
      $rules = @($phases[$phase])
      Invoke-CfApi -Method PUT -Path "/zones/$zoneId/rulesets/phases/$phase/entrypoint" -Body ([ordered]@{ rules = $rules }) | Out-Null
      Write-Output "APPLIED  $phase : $($rules.Count) rule(s)"
    }
    if ($SecurityLevel) {
      Invoke-CfApi -Method PATCH -Path "/zones/$zoneId/settings/security_level" -Body ([ordered]@{ value = $SecurityLevel }) | Out-Null
      Write-Output "APPLIED  security_level : $SecurityLevel"
    }
  }
  'rollback' {
    foreach ($phase in $phases.Keys) {
      Invoke-CfApi -Method PUT -Path "/zones/$zoneId/rulesets/phases/$phase/entrypoint" -Body ([ordered]@{ rules = @() }) | Out-Null
      Write-Output "ROLLED BACK  $phase : 0 rule(s)"
    }
    if ($SecurityLevel) {
      Invoke-CfApi -Method PATCH -Path "/zones/$zoneId/settings/security_level" -Body ([ordered]@{ value = $SecurityLevel }) | Out-Null
      Write-Output "APPLIED  security_level : $SecurityLevel"
    }
  }
}
