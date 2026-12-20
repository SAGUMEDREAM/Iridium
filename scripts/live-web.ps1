# Run a single local watcher for the Windows live build, with no listening port.
[CmdletBinding()]
param([switch]$Stop)

$ErrorActionPreference = 'Stop'
$web = (Resolve-Path (Join-Path $PSScriptRoot '..\web')).Path
$vite = Join-Path $web 'node_modules\vite\bin\vite.js'
$dir = Join-Path $env:LOCALAPPDATA 'Iridium-live'
$pidFile = Join-Path $dir 'watcher.json'
$node = (Get-Command node.exe).Source
if (Test-Path -LiteralPath $pidFile) {
    $saved = Get-Content -LiteralPath $pidFile -Raw | ConvertFrom-Json
    $old = Get-Process -Id $saved.processId -ErrorAction SilentlyContinue
    if ($old -and $old.Path -eq $node -and $old.StartTime.ToFileTimeUtc().ToString() -eq $saved.started) {
        if ($saved.web -ne $web) { throw "Another checkout is publishing the live UI: $($saved.web)" }
        if ($Stop) {
            Stop-Process -InputObject $old
            Remove-Item -LiteralPath $pidFile
            Write-Output 'Watcher stopped. The last good build is still available.'
        } else {
            Write-Output "Already watching $web (PID $($old.Id))"
        }
        return
    }
}
if ($Stop) { return }
if (!(Test-Path -LiteralPath $vite)) { throw 'Install dependencies with npm ci in web first.' }
New-Item -ItemType Directory -Force -Path $dir | Out-Null
$previous = $env:IRIDIUM_WEB_LIVE
try {
    $env:IRIDIUM_WEB_LIVE = Join-Path $dir 'ui.zip'
    $job = Start-Process -FilePath $node -ArgumentList ('"' + $vite + '" build --mode live --watch') -WorkingDirectory $web -WindowStyle Hidden -RedirectStandardOutput (Join-Path $dir 'watch.log') -RedirectStandardError (Join-Path $dir 'error.log') -PassThru
    @{ processId=$job.Id; started=$job.StartTime.ToFileTimeUtc().ToString(); web=$web } | ConvertTo-Json | Set-Content -LiteralPath $pidFile -Encoding UTF8
    Write-Output "Watching $web (PID $($job.Id)), logs in $dir"
} finally {
    $env:IRIDIUM_WEB_LIVE = $previous
}
