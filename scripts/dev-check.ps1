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

Invoke-CheckedStep '1/5 go vet ./...' $kideadDir { go vet ./... }
Invoke-CheckedStep '2/5 go test -count=1 ./...' $kideadDir { go test -count=1 ./... }
Invoke-CheckedStep '3/5 tsc --noEmit' $webDir { node node_modules/typescript/bin/tsc --noEmit }
Invoke-CheckedStep '4/5 vite build' $webDir { node node_modules/vite/bin/vite.js build }
Invoke-CheckedStep '5/5 preview-transfer.mjs' $Root { node tests/preview-transfer.mjs }

Write-Host 'ALL DEV CHECKS PASSED' -ForegroundColor Green
