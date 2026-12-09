$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
$root = (Resolve-Path '../../..').Path
$out = Join-Path $root ('benchmarks/results/day-10/windows-fixes-' + (Get-Date -Format 'yyyyMMdd-HHmmss'))
New-Item -ItemType Directory -Force $out | Out-Null
$env:SEARCH_BENCH_CORPUS = Join-Path $root 'data/ag-news.jsonl'
$env:GOWORK = 'off'
function Run-Go([string]$Name,[string[]]$Arguments) {
    $ErrorActionPreference = 'Continue'
    & go @Arguments 2>&1 | Tee-Object (Join-Path $out "$Name.txt") | Out-Host
    if ($LASTEXITCODE -ne 0) { throw "$Name failed; see $out" }
}
& { go version; git rev-parse HEAD; git status --short; git diff -- go.mod; git -C $root diff -- go.mod; go list -m all; Get-FileHash $env:SEARCH_BENCH_CORPUS; powercfg /getactivescheme; Get-ChildItem *.go,go.mod,go.sum | Get-FileHash -Algorithm SHA256 } | Out-File (Join-Path $out 'environment.txt')
try {
 Run-Go 'compile' @('test','-run=^$')
 Run-Go 'clock' @('test','-run=^TestWindowsClockResolution$','-v','-count=1')
 Run-Go 'scoring' @('test','-run=^TestWindowsScoringAudit$','-v','-count=1')
 Run-Go 'latency-qpc' @('test','-run=^TestWindowsLatencyQPC$','-v','-count=1','-cpu=12','-timeout=30m')
} finally {
 Compress-Archive -Path (Join-Path $out '*.txt') -DestinationPath "$out.zip" -Force
 Write-Host "Results: $out.zip"
}
