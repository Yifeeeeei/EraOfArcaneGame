param([int]$ParentPid, [string]$AppDir, [string]$Stage, [string]$Archive, [string]$Digest)
$ErrorActionPreference = 'Stop'
$backup = Join-Path $Stage 'previous'
$next = Join-Path $Stage 'next'
$exe = Join-Path $AppDir 'EraOfArcane.exe'
$ready = Join-Path $Stage 'ready'
try {
  if ((Get-FileHash -LiteralPath $Archive -Algorithm SHA256).Hash -ne $Digest) { throw 'Checksum mismatch' }
  New-Item -ItemType Directory -Path $next | Out-Null
  & "$env:SystemRoot\System32\tar.exe" -xf $Archive -C $next
  if ($LASTEXITCODE -ne 0 -or !(Test-Path -LiteralPath (Join-Path $next 'EraOfArcane.exe')) -or
      !(Test-Path -LiteralPath (Join-Path $next 'resources\app.asar'))) { throw 'Invalid package' }
  New-Item -ItemType File -Path $ready | Out-Null
  Wait-Process -Id $ParentPid -Timeout 60 -ErrorAction SilentlyContinue
  if (Get-Process -Id $ParentPid -ErrorAction SilentlyContinue) { throw 'Client still running' }
  [IO.Directory]::Move($AppDir, $backup)
  [IO.Directory]::Move($next, $AppDir)
  $client = Start-Process -FilePath $exe -WorkingDirectory $AppDir -PassThru
  if ($client.WaitForExit(3500) -and $client.ExitCode -ne 0) { throw 'Startup failed' }
  Remove-Item -LiteralPath $backup -Recurse -Force -ErrorAction SilentlyContinue
  Remove-Item -LiteralPath $Archive -Force -ErrorAction SilentlyContinue
} catch {
  if (Test-Path -LiteralPath $backup) {
    if (Test-Path -LiteralPath $AppDir) { [IO.Directory]::Move($AppDir, (Join-Path $Stage 'failed')) }
    [IO.Directory]::Move($backup, $AppDir)
  }
  if ((Test-Path -LiteralPath $ready) -and !(Get-Process -Id $ParentPid -ErrorAction SilentlyContinue)) {
    Start-Process -FilePath $exe -WorkingDirectory $AppDir
  }
  throw
}
