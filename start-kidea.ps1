# KideaOS pada Ubuntu WSL2 dengan unit systemd yang sudah terpasang.
[CmdletBinding()]
param([switch]$Preview)

$ErrorActionPreference = "Stop"
if ($Preview) {
    & node.exe (Join-Path $PSScriptRoot 'kidea-preview-server.mjs')
    exit $LASTEXITCODE
}

$unit = (& wsl.exe -d Ubuntu -- systemctl show kidead.service -p ExecStart --value) -join ' '
if ($LASTEXITCODE -ne 0 -or $unit -notmatch 'argv\[\]=') {
    throw 'Layanan KideaOS belum tersedia. Pasang paket Linux di Ubuntu WSL2 dengan systemd terlebih dahulu. Panduan ada di docs/install-linux.md.'
}
$port = 8088
if ($unit -match '(?:^|\s)--port(?:=|\s+)(\d+)\b') { $port = [int]$Matches[1] }
$secure = $unit -match '(?:^|\s)--https(?:=true)?(?:\s|$)'
$scheme = if ($secure) { 'https' } else { 'http' }
$data = '/var/lib/kidea'
if ($unit -match '(?:^|\s)--data-dir(?:=|\s+)(/[^\s;]+)') { $data = $Matches[1] }

# WSL can stop idle distributions even with systemd units running. Keep one
# unprivileged WSL session open until Ubuntu shuts down, without a console.
Start-Process -FilePath wsl.exe -WindowStyle Hidden -ArgumentList @(
    '-d', 'Ubuntu', '--exec', 'flock', '-n', '/tmp/kidea-wsl-session.lock', 'sleep', 'infinity'
)

# An installation without Docker can still serve files and the dashboard.
$dockerUnit = & wsl.exe -d Ubuntu -- systemctl show docker.service -p LoadState --value
if ($dockerUnit -eq 'loaded') {
    & wsl.exe -d Ubuntu -u root -- systemctl start docker.service
    if ($LASTEXITCODE -ne 0) { Write-Warning 'Docker belum aktif. App Store mungkin tidak tersedia.' }
}
& wsl.exe -d Ubuntu -u root -- systemctl start kidead.service
if ($LASTEXITCODE -ne 0) { throw 'Gagal memulai kidead di Ubuntu.' }

$url = "${scheme}://localhost:$port"
$lastError = ''
for ($attempt = 0; $attempt -lt 15; $attempt++) {
    $listener = & wsl.exe -d Ubuntu -u root -- ss -H -ltnp "sport = :$port"
    if ($listener -match '"kidead"') {
        try {
            if ($secure) {
                # Trust only the per-server certificate inside Ubuntu for this check.
                $result = & wsl.exe -d Ubuntu -u root -- curl --noproxy '*' --cacert "$data/server.pem" -fsS --max-time 2 "https://127.0.0.1:$port/api/auth/status"
                if ($LASTEXITCODE -ne 0) { throw 'Sertifikat atau layanan HTTPS belum siap.' }
                $status = $result | ConvertFrom-Json
                $client = [Net.Sockets.TcpClient]::new()
                try {
                    if (-not $client.ConnectAsync('127.0.0.1', $port).Wait(2000)) { throw 'Port WSL belum tersedia di Windows.' }
                } finally { $client.Dispose() }
            } else {
                $status = Invoke-RestMethod "$url/api/auth/status" -TimeoutSec 2
            }
            if ($null -ne $status.setupRequired) {
                Write-Host "KideaOS siap di $url pada PC ini." -ForegroundColor Green
                if ($secure) { Write-Host 'Periksa sidik jari sertifikat server sebelum masuk.' }
                else { Write-Warning 'HTTP tanpa enkripsi. Gunakan hanya untuk uji lokal.' }
                return
            }
        } catch { $lastError = $_.Exception.Message }
    }
    Start-Sleep -Seconds 1
}
throw "KideaOS belum siap di $url. Periksa port $port dan jurnal kidead. $lastError"
