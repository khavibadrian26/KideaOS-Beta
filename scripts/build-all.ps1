<#
.SYNOPSIS
Unified reproducible build for KIDEA OS (web/dist, linux/amd64 + linux/arm64 binaries,
release tarballs, dist-linux/SHA256SUMS, and dist-linux/manifest.json) from the current Git commit and VERSION.
#>
[CmdletBinding()]
param(
    [switch]$SkipWebInstall,
    [ValidateSet('all', 'amd64', 'arm64')]
    [string]$Arch = 'all'
)

$ErrorActionPreference = 'Stop'
$Root = Split-Path -Parent $PSScriptRoot
Push-Location $Root
try {
    $versionFile = Join-Path $Root 'VERSION'
    if (-not (Test-Path $versionFile)) {
        throw "VERSION file not found at $versionFile"
    }
    $version = (Get-Content -Raw -Encoding UTF8 $versionFile).Trim()
    if (-not $version) {
        throw 'VERSION file is empty'
    }

    $commitShort = (git rev-parse --short=12 HEAD).Trim()
    if ($LASTEXITCODE -ne 0 -or -not $commitShort) { throw 'Failed to resolve Git commit' }
    $commitFull = (git rev-parse HEAD).Trim()
    if ($LASTEXITCODE -ne 0 -or -not $commitFull) { throw 'Failed to resolve full Git commit' }
    $dirty = [bool]((git status --porcelain) -join "`n").Trim()
    $builtAt = (Get-Date).ToUniversalTime().ToString('yyyy-MM-ddTHH:mm:ssZ')

    Write-Host "==> Building KIDEA OS v$version ($commitShort, dirty=$dirty)" -ForegroundColor Cyan

    # 1. Frontend typecheck + production bundle
    $webDir = Join-Path $Root 'web'
    if (-not $SkipWebInstall -and -not (Test-Path (Join-Path $webDir 'node_modules'))) {
        Write-Host '==> Installing frontend dependencies (npm ci)...'
        Push-Location $webDir
        try {
            & npm.cmd ci
            if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
        } finally {
            Pop-Location
        }
    }

    Write-Host '==> Typechecking and building web UI...'
    Push-Location $webDir
    try {
        & node node_modules/typescript/bin/tsc --noEmit
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
        & node node_modules/vite/bin/vite.js build
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    } finally {
        Pop-Location
    }

    # 2. Cross-compile kidead and kidea-helper for linux/amd64 and linux/arm64 with embedded VERSION + Commit + BuildTime
    $distDir = Join-Path $Root 'dist-linux'
    New-Item -ItemType Directory -Force -Path $distDir | Out-Null
    $ldflags = "-s -w -X kidead/internal/buildinfo.Version=$version -X kidead/internal/buildinfo.Commit=$commitShort -X kidead/internal/buildinfo.BuildTime=$builtAt"
    $targetArches = if ($Arch -eq 'all') { @('amd64', 'arm64') } else { @($Arch) }

    # 3. Sync web/dist into dist-linux/web/dist cleanly before packaging
    $distWeb = Join-Path $distDir 'web'
    $distWebDist = Join-Path $distWeb 'dist'
    if (Test-Path $distWebDist) {
        Remove-Item -Recurse -Force $distWebDist
    }
    New-Item -ItemType Directory -Force -Path $distWeb | Out-Null
    Copy-Item -Recurse -Force (Join-Path $webDir 'dist') $distWebDist

    $kideadDir = Join-Path $Root 'kidead'
    $systemdDir = Join-Path $Root 'iso'
    $installerScript = Join-Path $Root 'scripts\install-kidea.sh'
    $packagerScript = Join-Path $Root 'scripts\package-release.py'

    $archArtifactPaths = @()
    foreach ($targetArch in $targetArches) {
        $archDir = Join-Path $distDir "linux-$targetArch"
        New-Item -ItemType Directory -Force -Path $archDir | Out-Null
        $archKidead = Join-Path $archDir 'kidead'
        $archHelper = Join-Path $archDir 'kidea-helper'

        Write-Host "==> Building linux/$targetArch binaries (CGO_ENABLED=0)..."
        Push-Location $kideadDir
        $prevCgo = $env:CGO_ENABLED
        $prevOs = $env:GOOS
        $prevArch = $env:GOARCH
        try {
            $env:CGO_ENABLED = '0'
            $env:GOOS = 'linux'
            $env:GOARCH = $targetArch
            & go build -trimpath -ldflags $ldflags -o $archKidead .
            if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
            & go build -trimpath -ldflags $ldflags -o $archHelper ./cmd/kidea-helper
            if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
        } finally {
            $env:CGO_ENABLED = $prevCgo
            $env:GOOS = $prevOs
            $env:GOARCH = $prevArch
            Pop-Location
        }

        $tarOut = Join-Path $distDir "kidea-os-linux-$targetArch.tar.gz"
        $dirtyStr = if ($dirty) { 'true' } else { 'false' }
        & python $packagerScript `
            --arch $targetArch `
            --version $version `
            --commit $commitShort `
            --commit-full $commitFull `
            --dirty $dirtyStr `
            --built-at $builtAt `
            --kidead $archKidead `
            --helper $archHelper `
            --web-dist $distWebDist `
            --systemd-dir $systemdDir `
            --installer $installerScript `
            --output $tarOut
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

        $archArtifactPaths += $archKidead
        $archArtifactPaths += $archHelper
        $archArtifactPaths += $tarOut
        $archArtifactPaths += "$tarOut.sha256"

        if ($targetArch -eq 'amd64') {
            # Preserve flat WSL2/legacy bundle paths for backward compatibility
            Copy-Item -Force $archKidead (Join-Path $distDir 'kidead')
            Copy-Item -Force $archHelper (Join-Path $distDir 'kidea-helper')
        }
    }

    # 4. Generate deterministic SHA256SUMS + manifest.json
    $targets = @()
    $fixedNames = @('README.md', 'test-kidea-linux.sh')
    if ($targetArches -contains 'amd64') {
        $fixedNames += @('kidead', 'kidea-helper')
    }
    foreach ($fixed in $fixedNames) {
        $p = Join-Path $distDir $fixed
        if (Test-Path $p) {
            $targets += Get-Item $p
        }
    }
    foreach ($ap in $archArtifactPaths) {
        if (Test-Path $ap) {
            $targets += Get-Item $ap
        }
    }
    $targets += Get-ChildItem -Recurse -File $distWebDist

    $distPrefix = ([System.IO.Path]::GetFullPath($distDir)).TrimEnd('\', '/') + [System.IO.Path]::DirectorySeparatorChar
    $records = foreach ($item in $targets) {
        $rel = $item.FullName.Substring($distPrefix.Length).Replace('\', '/')
        $sha = (Get-FileHash -Algorithm SHA256 -Path $item.FullName).Hash.ToLowerInvariant()
        [PSCustomObject]@{
            path      = $rel
            sizeBytes = [int64]$item.Length
            sha256    = $sha
        }
    }
    $records = @($records | Sort-Object path)

    $utf8NoBom = New-Object System.Text.UTF8Encoding($false)
    $sumLines = ($records | ForEach-Object { "$($_.sha256)  $($_.path)" }) -join "`n"
    [System.IO.File]::WriteAllText((Join-Path $distDir 'SHA256SUMS'), "$sumLines`n", $utf8NoBom)

    $targetLabels = @($targetArches | ForEach-Object { "linux/$_" })
    $manifestObj = [ordered]@{
        product    = 'KIDEA OS'
        version    = $version
        commit     = $commitShort
        commitFull = $commitFull
        dirty      = $dirty
        builtAt    = $builtAt
        target     = ($targetLabels -join ',')
        targets    = $targetLabels
        artifacts  = $records
    }
    $manifestJson = $manifestObj | ConvertTo-Json -Depth 5
    [System.IO.File]::WriteAllText((Join-Path $distDir 'manifest.json'), ($manifestJson -replace "`r`n", "`n") + "`n", $utf8NoBom)

    Write-Host "==> Done: built [$($targetLabels -join ', ')] + $($records.Count) checksummed artifacts written to dist-linux/manifest.json & SHA256SUMS" -ForegroundColor Green
} finally {
    Pop-Location
}
