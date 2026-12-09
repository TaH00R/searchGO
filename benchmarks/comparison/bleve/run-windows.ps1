param([switch]$Quick,[switch]$SkipRelevance)
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
$root = (Resolve-Path '../../..').Path
$out = Join-Path $root ('benchmarks/results/day-10/windows-' + (Get-Date -Format 'yyyyMMdd-HHmmss'))
New-Item -ItemType Directory -Force $out | Out-Null
$env:SEARCH_BENCH_CORPUS = Join-Path $root 'data/ag-news.jsonl'
$env:SEARCH_BENCH_ENGINE = ''
$env:SEARCH_BENCH_BEIR = ''
$env:GOWORK = 'off'
$env:CGO_ENABLED = '1'
$duration = '2s'; $count = '5'
if ($Quick) { $duration = '500ms'; $count = '1' }
function Run-Go([string]$Name,[string[]]$Arguments) {
    Write-Host "`n=== $Name ===" -ForegroundColor Cyan
    $old = $ErrorActionPreference
    $ErrorActionPreference = 'Continue'
    & go @Arguments 2>&1 | Tee-Object (Join-Path $out "$Name.txt") | Out-Host
    $code = $LASTEXITCODE
    $ErrorActionPreference = $old
    if ($code -ne 0) { throw "$Name failed with exit code $code; logs: $out" }
}
& { go version; go env GOOS GOARCH GOMAXPROCS CGO_ENABLED; git rev-parse HEAD; git status --short; go list -m all; Get-FileHash $env:SEARCH_BENCH_CORPUS; Get-CimInstance Win32_Processor | Select-Object Name,NumberOfCores,NumberOfLogicalProcessors; Get-CimInstance Win32_ComputerSystem | Select-Object TotalPhysicalMemory; powercfg /getactivescheme } | Out-File (Join-Path $out 'environment.txt')
Run-Go 'compile' @('test','-run=^$')
Run-Go 'correctness' @('test','-run=^TestComparisonCorrectness$','-v','-count=1')
Run-Go 'ranking' @('test','-run=^TestWindowsRanking$','-v','-count=1')
Run-Go 'parallel-race' @('test','-race','-run=^$','-bench=^BenchmarkWindowsParallel$','-benchtime=100x','-cpu=12','-count=1')
Run-Go 'parallel' @('test','-run=^$','-bench=^BenchmarkWindowsParallel$','-cpu=1,2,4,8,12','-benchmem',"-benchtime=$duration","-count=$count",'-timeout=60m')
Run-Go 'lifecycle' @('test','-run=^TestWindowsLifecycle$','-v','-count=1','-timeout=30m')
Run-Go 'latency' @('test','-run=^TestWindowsLatency$','-v','-count=1','-cpu=12','-timeout=30m')
$mem = Join-Path $out 'memory-indexes'
New-Item -ItemType Directory -Force $mem | Out-Null
$env:SEARCH_BENCH_MEMORY_DIR = $mem
foreach ($engine in @('SearchGO','Bleve')) {
    $env:SEARCH_BENCH_ENGINE = $engine
    Run-Go "memory-build-$engine" @('test','-run=^TestWindowsMemoryBuild$','-v','-count=1')
    foreach ($round in 1..3) { Run-Go "memory-$engine-$round" @('test','-run=^TestWindowsMemory$','-v','-count=1') }
}
$env:SEARCH_BENCH_ENGINE = ''
if (-not $SkipRelevance) {
    $datasets = Join-Path $root 'data/benchmarks'
    New-Item -ItemType Directory -Force $datasets | Out-Null
    $archive = Join-Path $datasets 'scifact.zip'
    if (-not (Test-Path $archive)) { Invoke-WebRequest -UseBasicParsing 'https://public.ukp.informatik.tu-darmstadt.de/thakur/BEIR/datasets/scifact.zip' -OutFile $archive }
    if ((Get-FileHash $archive -Algorithm MD5).Hash -ne '5F7D1DE60B170FC8027BB7898E2EFCA1') { throw 'SciFact archive checksum mismatch' }
    Expand-Archive -Path $archive -DestinationPath $datasets -Force
    $env:SEARCH_BENCH_BEIR = Join-Path $datasets 'scifact'
    Run-Go 'relevance-scifact' @('test','-run=^TestWindowsRelevance$','-v','-count=1','-timeout=30m')
}
$previous = Join-Path $root 'benchmarks/results/day-10/bleve-comparison.txt'
if (Test-Path $previous) { Copy-Item $previous (Join-Path $out 'sequential.txt') }
$zip = "$out.zip"
Compress-Archive -Path (Join-Path $out '*.txt') -DestinationPath $zip -Force
Write-Host "Results: $zip" -ForegroundColor Green
