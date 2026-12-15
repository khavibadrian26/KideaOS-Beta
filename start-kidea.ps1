# KideaOS pada Ubuntu WSL2 dengan unit systemd yang sudah terpasang.
[CmdletBinding()]
param([switch]$Preview)

$ErrorActionPreference = "Stop"
if ($Preview) {
    & node.exe (Join-Path $PSScriptRoot 'kidea-preview-server.mjs')
    exit $LASTEXITCODE
}

# WSL can stop idle distributions even with systemd units running. Keep one
# unprivileged WSL session open until Ubuntu shuts down, without a console.
Start-Process -FilePath wsl.exe -WindowStyle Hidden -ArgumentList @(
    '-d', 'Ubuntu', '--exec', 'flock', '-n', '/tmp/kidea-wsl-session.lock', 'sleep', 'infinity'
)

# systemctl start aman dipanggil kembali saat layanan sudah aktif.
& wsl.exe -d Ubuntu -u root -- systemctl start docker.service kidead.service
if ($LASTEXITCODE -ne 0) { throw "Gagal memulai Docker atau kidead di Ubuntu." }
& wsl.exe -d Ubuntu -u root -- docker info --format '{{.ServerVersion}}'
if ($LASTEXITCODE -ne 0) { throw "Docker Engine tidak merespons." }

$url = 'http://localhost:8088'
for ($attempt = 0; $attempt -lt 15; $attempt++) {
    $listener = & wsl.exe -d Ubuntu -u root -- ss -H -ltnp 'sport = :8088'
    if ($listener -match '"kidead"') {
        try {
            $status = Invoke-RestMethod "$url/api/auth/status" -TimeoutSec 2
            if ($null -ne $status.setupRequired) {
                Write-Host "KideaOS siap di $url" -ForegroundColor Green
                return
            }
        } catch { $lastError = $_.Exception.Message }
    }
    Start-Sleep -Seconds 1
}
throw "KideaOS belum siap di $url. Periksa port 8088 dan jurnal kidead. $lastError"
