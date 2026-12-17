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

Invoke-CheckedStep '1/8 go vet ./...' $kideadDir { go vet ./... }
Invoke-CheckedStep '2/8 linux/amd64 & linux/arm64 go vet + compile check' $kideadDir {
    $prevCgo = $env:CGO_ENABLED
    $prevOs = $env:GOOS
    $prevArch = $env:GOARCH
    $tmpFiles = @()
    try {
        foreach ($targetArch in @('amd64', 'arm64')) {
            $tmpDaemon = Join-Path ([System.IO.Path]::GetTempPath()) ("kidead-$targetArch-check-" + $PID)
            $tmpHelper = Join-Path ([System.IO.Path]::GetTempPath()) ("kidea-helper-$targetArch-check-" + $PID)
            $tmpFiles += @($tmpDaemon, $tmpHelper)

            $env:CGO_ENABLED = '0'
            $env:GOOS = 'linux'
            $env:GOARCH = $targetArch
            go vet ./...
            if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
            go build -o $tmpDaemon .
            if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
            go build -o $tmpHelper ./cmd/kidea-helper
            if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
        }
    } finally {
        $env:CGO_ENABLED = $prevCgo
        $env:GOOS = $prevOs
        $env:GOARCH = $prevArch
        foreach ($f in $tmpFiles) {
            if (Test-Path $f) { Remove-Item -Force $f }
        }
    }
}
Invoke-CheckedStep '3/8 go test -count=1 ./...' $kideadDir { go test -count=1 ./... }
Invoke-CheckedStep '4/8 SPDX header check' $Root { python scripts/add-spdx.py --check }
Invoke-CheckedStep '5/8 tsc --noEmit' $webDir { node node_modules/typescript/bin/tsc --noEmit }
Invoke-CheckedStep '6/8 vite build' $webDir { node node_modules/vite/bin/vite.js build }
Invoke-CheckedStep '7/8 preview-transfer.mjs' $Root { node tests/preview-transfer.mjs }
Invoke-CheckedStep '8/8 test-installer.py' $Root { python scripts/test-installer.py }

Write-Host 'ALL DEV CHECKS PASSED' -ForegroundColor Green
