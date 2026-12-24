param(
  [Parameter(Mandatory=$true)][string]$Url,
  [Parameter(Mandatory=$true)][long]$Version
)
$ErrorActionPreference='Stop'
$keyPath=Join-Path $env:LOCALAPPDATA 'EraOfArcaneSigning\key.dpapi'
$publicPath=Join-Path $PSScriptRoot 'endpoint-public.pem'
if (!(Test-Path -LiteralPath $keyPath)) {
  if (Test-Path -LiteralPath $publicPath) {throw 'Signing key unavailable'}
  New-Item -ItemType Directory -Path (Split-Path $keyPath) -Force | Out-Null
  $key = node -e "const k=require('node:crypto').generateKeyPairSync('ed25519');require('fs').writeFileSync(process.argv[1],k.publicKey.export({type:'spki',format:'pem'}));process.stdout.write(k.privateKey.export({type:'pkcs8',format:'der'}).toString('base64'))" $publicPath
  if ($LASTEXITCODE -ne 0) {throw 'Key creation failed'}
  $key | ConvertTo-SecureString -AsPlainText -Force | ConvertFrom-SecureString | Set-Content -LiteralPath $keyPath
}
$secret=(Get-Content -LiteralPath $keyPath -Raw).Trim() | ConvertTo-SecureString
$private=[System.Net.NetworkCredential]::new('', $secret).Password
$private | node (Join-Path $PSScriptRoot 'sign.cjs') $Url $Version
if ($LASTEXITCODE -ne 0) {throw 'Signing failed'}
