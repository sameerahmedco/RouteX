param([string]$ArtifactDir = 'dist')
$ErrorActionPreference = 'Stop'
$exe = Join-Path (Resolve-Path $ArtifactDir) 'RouteX.exe'
$expected = ((Get-Content "$exe.sha256" -Raw).Trim() -split '\s+')[0]
if ((Get-FileHash $exe -Algorithm SHA256).Hash -ne $expected) { throw 'Release checksum mismatch' }
if (-not $env:RUNNER_TEMP) { throw 'RUNNER_TEMP not available' }
$clean = Join-Path $env:RUNNER_TEMP ('RouteX clean smoke ' + [guid]::NewGuid().ToString('N'))
$state = Join-Path $env:RUNNER_TEMP ('RouteX isolated state ' + [guid]::NewGuid().ToString('N'))
$oldAppData = $env:APPDATA
$ops = @('engine/info','profiles','games','pc/status','boost/status','relay/active','free/list','regional/catalog','history/status','maintenance/status','focus/session','adapters','pc/apps','dns/status','proxy/status','tune/list','clean/list','network/apps','adapter/rss-status','activity/status','compare/status','compare/after (reject without baseline)','compare/export (reject without pair)')
New-Item -ItemType Directory -Path $clean,$state | Out-Null
try {
  $env:APPDATA = $state
  Copy-Item $exe (Join-Path $clean 'RouteX.exe')
  $p = Start-Process -FilePath (Join-Path $clean 'RouteX.exe') -WorkingDirectory $env:RUNNER_TEMP -ArgumentList '--self-test' -PassThru
  if (-not $p.WaitForExit(420000)) { Stop-Process -Id $p.Id -Force; throw 'Embedded engine integration test timed out' }
  if ($p.ExitCode -ne 0) {
    $step = $p.ExitCode - 10
    if ($step -ge 0 -and $step -lt $ops.Count) { throw "Windows feature smoke failed: $($ops[$step]) (exit $($p.ExitCode))" }
    throw "Embedded engine startup failed: $($p.ExitCode)"
  }
  # Run the actual Win32 window/message-loop startup path as well as the pipe-only test.
  $ui = Start-Process -FilePath (Join-Path $clean 'RouteX.exe') -WorkingDirectory $env:RUNNER_TEMP -ArgumentList '--startup-test' -PassThru
  if (-not $ui.WaitForExit(210000)) { Stop-Process -Id $ui.Id -Force; throw 'Native window startup test timed out' }
  if ($ui.ExitCode -ne 0) {
    $reason = switch ($ui.ExitCode) { 4 { 'Engine startup failed' }; 5 { 'Persistent fatal startup error' }; 6 { 'Initial checks did not complete' }; default { 'Native window initialization failed' } }
    throw "Native UI startup test failed: $reason (exit $($ui.ExitCode))"
  }
  Write-Host 'Verified native window/message-loop startup completed without a fatal error.'
  if (@(Get-ChildItem -LiteralPath $clean -Force).Count -ne 1) { throw 'Unexpected desktop sidecar files' }
  Write-Host "Verified single-file startup and $($ops.Count) read-only and negative-path engine operations on Windows."
} finally {
  $env:APPDATA = $oldAppData
  Remove-Item -LiteralPath $clean,$state -Recurse -Force
}
