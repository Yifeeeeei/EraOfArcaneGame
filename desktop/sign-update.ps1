param(
  [Parameter(Mandatory=$true)][ValidateSet('win32-x64','darwin-arm64')][string]$Platform,
  [Parameter(Mandatory=$true)][string]$Version,
  [Parameter(Mandatory=$true)][string]$Archive
)
$ErrorActionPreference='Stop'
$keyPath=Join-Path $env:LOCALAPPDATA 'EraOfArcaneSigning\key.dpapi'
$secret=(Get-Content -LiteralPath $keyPath -Raw).Trim() | ConvertTo-SecureString
$private=[System.Net.NetworkCredential]::new('', $secret).Password
$private | node (Join-Path $PSScriptRoot 'sign-update.cjs') $Platform $Version (Resolve-Path -LiteralPath $Archive).Path
if ($LASTEXITCODE -ne 0) {throw 'Signing failed'}
