<#
.SYNOPSIS
Runs all local verification checks for KIDEA OS fail-fast and stops immediately on first error.
#>
[CmdletBinding()]
param()

$ErrorActionPreference = 'Stop'
$Root = Split-Path -Parent $PSScriptRoot

function Invoke-CheckedStep {
    param(
        [string]$Label,
        [string]$WorkDir,
        [scriptblock]$Command
    )
    Write-Host "==> $Label" -ForegroundColor Cyan
    Push-Location $WorkDir
    try {
        & $Command
        if ($LASTEXITCODE -ne 0) {
            throw "$Label failed with exit code $LASTEXITCODE"
        }
    } finally {
        Pop-Location
    }
}

$kideadDir = Join-Path $Root 'kidead'
$webDir = Join-Path $Root 'web'

Invoke-CheckedStep '1/7 go vet ./...' $kideadDir { go vet ./... }
Invoke-CheckedStep '2/7 linux/amd64 go vet & kidea-helper compile check' $kideadDir {
    $prevCgo = $env:CGO_ENABLED
    $prevOs = $env:GOOS
    $prevArch = $env:GOARCH
    $tmpHelper = Join-Path ([System.IO.Path]::GetTempPath()) ("kidea-helper-check-" + $PID)
    try {
        $env:CGO_ENABLED = '0'
        $env:GOOS = 'linux'
        $env:GOARCH = 'amd64'
        go vet ./...
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
        go build -o $tmpHelper ./cmd/kidea-helper
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    } finally {
        $env:CGO_ENABLED = $prevCgo
        $env:GOOS = $prevOs
        $env:GOARCH = $prevArch
        if (Test-Path $tmpHelper) { Remove-Item -Force $tmpHelper }
    }
}
Invoke-CheckedStep '3/7 go test -count=1 ./...' $kideadDir { go test -count=1 ./... }
Invoke-CheckedStep '4/7 SPDX header check' $Root { python scripts/add-spdx.py --check }
Invoke-CheckedStep '5/7 tsc --noEmit' $webDir { node node_modules/typescript/bin/tsc --noEmit }
Invoke-CheckedStep '6/7 vite build' $webDir { node node_modules/vite/bin/vite.js build }
Invoke-CheckedStep '7/7 preview-transfer.mjs' $Root { node tests/preview-transfer.mjs }

Write-Host 'ALL DEV CHECKS PASSED' -ForegroundColor Green
