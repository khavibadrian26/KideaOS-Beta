// SPDX-License-Identifier: Apache-2.0

package fleet

// InstallAgentScript returns a real, zero-cost Linux installer for the KIDEA Fleet Agent.
// If kidead is installed on the host it configures a hardened systemd unit running `kidead --fleet-agent`.
// On standard Linux servers without kidead it installs a lightweight POSIX/Bash heartbeat daemon using curl + /proc.
func InstallAgentScript() string {
	return `#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# KIDEA Fleet Agent Installer — Linux (100% Gratis, Multi-Server Tanpa Batas Node)
set -euo pipefail

HUB_URL=""
ENROLL_TOKEN=""
NODE_NAME="$(hostname 2>/dev/null || uname -n)"
CLIENT_ORG="KIDEA Fleet"
NODE_ROLE="Client Node"
NODE_REGION="LAN / Remote"
INTERVAL_SEC="15"
INSECURE_TLS="0"
CA_CERT=""

usage() {
  cat <<'EOF'
Penggunaan:
  install-agent.sh --hub <URL> --token <TOKEN> [opsi]

Opsi:
  --hub <URL>        Alamat KIDEA Hub (contoh: https://192.168.1.10:8088)
  --token <TOKEN>    Token pendaftaran dari KIDEA Hub (Servers & Fleet)
  --name <NAMA>      Nama node (default: hostname mesin ini)
  --org <ORG>        Organisasi / grup (default: KIDEA Fleet)
  --role <PERAN>     Peran node (default: Client Node)
  --region <WILAYAH> Wilayah / lokasi (default: LAN / Remote)
  --interval <DETIK> Interval heartbeat dalam detik (default: 15)
  --insecure         Izinkan sertifikat HTTPS self-signed LAN KideaOS
  --ca-cert <PATH>   Path berkas CA PEM untuk verifikasi TLS ketat
EOF
}

while [ "$#" -gt 0 ]; do
  case "$1" in
    --hub) HUB_URL="${2:-}"; shift 2 ;;
    --token) ENROLL_TOKEN="${2:-}"; shift 2 ;;
    --name) NODE_NAME="${2:-}"; shift 2 ;;
    --org) CLIENT_ORG="${2:-}"; shift 2 ;;
    --role) NODE_ROLE="${2:-}"; shift 2 ;;
    --region) NODE_REGION="${2:-}"; shift 2 ;;
    --interval) INTERVAL_SEC="${2:-15}"; shift 2 ;;
    --insecure) INSECURE_TLS="1"; shift 1 ;;
    --ca-cert) CA_CERT="${2:-}"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) echo "[KIDEA Fleet] Argumen tidak dikenal: $1" >&2; usage; exit 1 ;;
  esac
done

if [ -z "$HUB_URL" ] || [ -z "$ENROLL_TOKEN" ]; then
  echo "[KIDEA Fleet] Error: --hub dan --token wajib diisi." >&2
  usage
  exit 1
fi

if [ "$(id -u)" -ne 0 ]; then
  echo "[KIDEA Fleet] Error: jalankan installer ini sebagai root (sudo)." >&2
  exit 1
fi

HUB_URL="${HUB_URL%/}"
mkdir -p /etc/kidea /var/lib/kidea
chmod 700 /etc/kidea /var/lib/kidea

ENV_FILE="/etc/kidea/fleet-agent.env"
umask 077
cat > "$ENV_FILE" <<EOF
KIDEA_FLEET_HUB=${HUB_URL}
KIDEA_FLEET_TOKEN=${ENROLL_TOKEN}
KIDEA_FLEET_NAME=${NODE_NAME}
KIDEA_FLEET_ORG=${CLIENT_ORG}
KIDEA_FLEET_ROLE=${NODE_ROLE}
KIDEA_FLEET_REGION=${NODE_REGION}
KIDEA_FLEET_INTERVAL=${INTERVAL_SEC}
KIDEA_FLEET_INSECURE=${INSECURE_TLS}
KIDEA_FLEET_CA_CERT=${CA_CERT}
KIDEA_FLEET_STATE=/var/lib/kidea/fleet-agent.json
EOF
chmod 600 "$ENV_FILE"

KIDEAD_BIN=""
if [ -x /usr/local/bin/kidead ]; then
  KIDEAD_BIN="/usr/local/bin/kidead"
elif command -v kidead >/dev/null 2>&1; then
  KIDEAD_BIN="$(command -v kidead)"
fi

if [ -n "$KIDEAD_BIN" ]; then
  EXEC_START="${KIDEAD_BIN} --fleet-agent"
  echo "[KIDEA Fleet] Menggunakan agen bawaan ${KIDEAD_BIN} (--fleet-agent)."
else
  if ! command -v curl >/dev/null 2>&1; then
    echo "[KIDEA Fleet] Error: curl diperlukan untuk agen standalone Linux." >&2
    exit 1
  fi
  AGENT_SH="/usr/local/bin/kidea-fleet-agent.sh"
  cat > "$AGENT_SH" <<'AGENT_EOF'
#!/usr/bin/env bash
set -euo pipefail

[ -f /etc/kidea/fleet-agent.env ] && source /etc/kidea/fleet-agent.env
HUB="${KIDEA_FLEET_HUB:?KIDEA_FLEET_HUB missing}"
ENROLL_TOKEN="${KIDEA_FLEET_TOKEN:-}"
NODE_NAME="${KIDEA_FLEET_NAME:-$(hostname)}"
CLIENT_ORG="${KIDEA_FLEET_ORG:-KIDEA Fleet}"
NODE_ROLE="${KIDEA_FLEET_ROLE:-Client Node}"
NODE_REGION="${KIDEA_FLEET_REGION:-LAN / Remote}"
INTERVAL="${KIDEA_FLEET_INTERVAL:-15}"
STATE_FILE="/var/lib/kidea/fleet-agent.state"

CURL_TLS=()
if [ "${KIDEA_FLEET_INSECURE:-0}" = "1" ]; then
  CURL_TLS=(-k)
elif [ -n "${KIDEA_FLEET_CA_CERT:-}" ]; then
  CURL_TLS=(--cacert "${KIDEA_FLEET_CA_CERT}")
fi

json_escape() {
  printf '%s' "$1" | sed 's/\\/\\\\/g; s/"/\\"/g'
}

read_cpu_pct() {
  local c1 c2 d_idle d_total
  c1=($(awk '/^cpu / {print $2,$3,$4,$5,$6,$7,$8}' /proc/stat))
  sleep 0.5
  c2=($(awk '/^cpu / {print $2,$3,$4,$5,$6,$7,$8}' /proc/stat))
  local t1=$((c1[0]+c1[1]+c1[2]+c1[3]+c1[4]+c1[5]+c1[6]))
  local t2=$((c2[0]+c2[1]+c2[2]+c2[3]+c2[4]+c2[5]+c2[6]))
  d_idle=$(( (c2[3]+c2[4]) - (c1[3]+c1[4]) ))
  d_total=$(( t2 - t1 ))
  if [ "$d_total" -le 0 ]; then echo "0"; else awk -v i="$d_idle" -v t="$d_total" 'BEGIN{printf "%.1f", (1-(i/t))*100}'; fi
}

read_mem_pct() {
  awk '/MemTotal:/ {t=$2} /MemAvailable:/ {a=$2} END {if(t>0) printf "%.1f", ((t-a)/t)*100; else print "0"}' /proc/meminfo
}

read_disk_pct() {
  df -P / | awk 'NR==2 {gsub(/%/,"",$5); print $5+0}'
}

read_uptime_sec() {
  awk '{printf "%d", $1}' /proc/uptime 2>/dev/null || echo "0"
}

read_containers() {
  if command -v docker >/dev/null 2>&1; then
    docker ps -q 2>/dev/null | wc -l | tr -d ' '
  else
    echo "0"
  fi
}

read_lan_ip() {
  hostname -I 2>/dev/null | awk '{print $1}' || echo ""
}

NODE_ID=""
AGENT_TOKEN=""
if [ -f "$STATE_FILE" ]; then
  source "$STATE_FILE" || true
fi

enroll() {
  local os_info arch ip payload resp
  os_info="$(uname -sr)"
  arch="$(uname -m)"
  ip="$(read_lan_ip)"
  payload=$(printf '{"name":"%s","clientOrg":"%s","role":"%s","region":"%s","ipAddress":"%s","os":"%s","arch":"%s","agentVersion":"linux-shell-1.0"}' \
    "$(json_escape "$NODE_NAME")" "$(json_escape "$CLIENT_ORG")" "$(json_escape "$NODE_ROLE")" \
    "$(json_escape "$NODE_REGION")" "$(json_escape "$ip")" "$(json_escape "$os_info")" "$(json_escape "$arch")")
  resp=$(curl -fsS --max-time 12 "${CURL_TLS[@]}" -X POST "${HUB}/api/fleet/agent/enroll" \
    -H "Content-Type: application/json" \
    -H "Authorization: Bearer ${ENROLL_TOKEN}" \
    -d "$payload")
  NODE_ID=$(printf '%s' "$resp" | sed -n 's/.*"nodeId":"\([^"]*\)".*/\1/p')
  AGENT_TOKEN=$(printf '%s' "$resp" | sed -n 's/.*"agentToken":"\([^"]*\)".*/\1/p')
  if [ -n "$NODE_ID" ] && [ -n "$AGENT_TOKEN" ]; then
    umask 077
    printf 'NODE_ID="%s"\nAGENT_TOKEN="%s"\n' "$NODE_ID" "$AGENT_TOKEN" > "$STATE_FILE"
    chmod 600 "$STATE_FILE"
    echo "[KIDEA Fleet] Terdaftar sebagai ${NODE_NAME} (${NODE_ID})"
  fi
}

while true; do
  if [ -z "$AGENT_TOKEN" ] || [ -z "$NODE_ID" ]; then
    enroll || true
  fi
  if [ -n "$AGENT_TOKEN" ] && [ -n "$NODE_ID" ]; then
    CPU=$(read_cpu_pct)
    MEM=$(read_mem_pct)
    DISK=$(read_disk_pct)
    UPTIME=$(read_uptime_sec)
    CONTAINERS=$(read_containers)
    IP=$(read_lan_ip)
    OS_INFO="$(uname -sr)"
    ARCH="$(uname -m)"
    PAYLOAD=$(printf '{"nodeId":"%s","name":"%s","ipAddress":"%s","os":"%s","arch":"%s","agentVersion":"linux-shell-1.0","cpuPercent":%s,"memPercent":%s,"diskPercent":%s,"containers":%s,"uptimeSec":%s}' \
      "$(json_escape "$NODE_ID")" "$(json_escape "$NODE_NAME")" "$(json_escape "$IP")" \
      "$(json_escape "$OS_INFO")" "$(json_escape "$ARCH")" "$CPU" "$MEM" "$DISK" "$CONTAINERS" "$UPTIME")
    BODY=$(curl -sS -w "\n%{http_code}" --max-time 12 "${CURL_TLS[@]}" \
      -X POST "${HUB}/api/fleet/agent/heartbeat" \
      -H "Content-Type: application/json" \
      -H "Authorization: Bearer ${AGENT_TOKEN}" \
      -d "$PAYLOAD" || printf '\n000')
    HTTP_CODE=$(printf '%s' "$BODY" | tail -n1)
    NEXT_SEC=$(printf '%s' "$BODY" | sed -n 's/.*"nextHeartbeatSec":\([0-9][0-9]*\).*/\1/p')
    if [ -n "$NEXT_SEC" ] && [ "$NEXT_SEC" -ge 5 ] && [ "$NEXT_SEC" -le 300 ]; then
      INTERVAL="$NEXT_SEC"
    fi
    if [ "$HTTP_CODE" = "401" ] && [ -n "$ENROLL_TOKEN" ]; then
      AGENT_TOKEN=""
      rm -f "$STATE_FILE"
    fi
  fi
  sleep "$INTERVAL"
done
AGENT_EOF
  chmod 755 "$AGENT_SH"
  EXEC_START="$AGENT_SH"
  echo "[KIDEA Fleet] Agen standalone Linux dipasang di ${AGENT_SH}."
fi

if command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then
  cat > /etc/systemd/system/kidea-fleet-agent.service <<EOF
[Unit]
Description=KIDEA Fleet Agent (Heartbeat Multi-Server)
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
EnvironmentFile=${ENV_FILE}
ExecStart=${EXEC_START}
Restart=always
RestartSec=5
NoNewPrivileges=yes
PrivateTmp=yes

[Install]
WantedBy=multi-user.target
EOF
  systemctl daemon-reload
  systemctl enable --now kidea-fleet-agent.service
  echo "[KIDEA Fleet] Layanan kidea-fleet-agent.service aktif dan berjalan."
else
  echo "[KIDEA Fleet] systemd tidak terdeteksi; jalankan manual: ${EXEC_START}"
fi
`
}

// InstallAgentMacOSScript returns a real macOS (Apple Silicon & Intel) Fleet Agent installer using launchd.
func InstallAgentMacOSScript() string {
	return `#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# KIDEA Fleet Agent Installer — macOS (Apple Silicon & Intel, 100% Gratis)
set -euo pipefail

HUB_URL=""
ENROLL_TOKEN=""
NODE_NAME="$(scutil --get LocalHostName 2>/dev/null || hostname -s)"
CLIENT_ORG="KIDEA Fleet"
NODE_ROLE="Client Node"
NODE_REGION="macOS LAN"
INTERVAL_SEC="15"
INSECURE_TLS="0"
CA_CERT=""

while [ "$#" -gt 0 ]; do
  case "$1" in
    --hub) HUB_URL="${2:-}"; shift 2 ;;
    --token) ENROLL_TOKEN="${2:-}"; shift 2 ;;
    --name) NODE_NAME="${2:-}"; shift 2 ;;
    --org) CLIENT_ORG="${2:-}"; shift 2 ;;
    --role) NODE_ROLE="${2:-}"; shift 2 ;;
    --region) NODE_REGION="${2:-}"; shift 2 ;;
    --interval) INTERVAL_SEC="${2:-15}"; shift 2 ;;
    --insecure) INSECURE_TLS="1"; shift 1 ;;
    --ca-cert) CA_CERT="${2:-}"; shift 2 ;;
    *) echo "[KIDEA Fleet macOS] Argumen tidak dikenal: $1" >&2; exit 1 ;;
  esac
done

if [ -z "$HUB_URL" ] || [ -z "$ENROLL_TOKEN" ]; then
  echo "[KIDEA Fleet macOS] Error: --hub dan --token wajib diisi." >&2
  exit 1
fi
if [ "$(id -u)" -ne 0 ]; then
  echo "[KIDEA Fleet macOS] Error: jalankan installer ini dengan sudo." >&2
  exit 1
fi

HUB_URL="${HUB_URL%/}"
mkdir -p /etc/kidea /var/lib/kidea /usr/local/bin
chmod 700 /etc/kidea /var/lib/kidea

ENV_FILE="/etc/kidea/fleet-agent.env"
umask 077
cat > "$ENV_FILE" <<EOF
KIDEA_FLEET_HUB=${HUB_URL}
KIDEA_FLEET_TOKEN=${ENROLL_TOKEN}
KIDEA_FLEET_NAME=${NODE_NAME}
KIDEA_FLEET_ORG=${CLIENT_ORG}
KIDEA_FLEET_ROLE=${NODE_ROLE}
KIDEA_FLEET_REGION=${NODE_REGION}
KIDEA_FLEET_INTERVAL=${INTERVAL_SEC}
KIDEA_FLEET_INSECURE=${INSECURE_TLS}
KIDEA_FLEET_CA_CERT=${CA_CERT}
KIDEA_FLEET_STATE=/var/lib/kidea/fleet-agent.json
EOF
chmod 600 "$ENV_FILE"

AGENT_BIN="/usr/local/bin/kidea-fleet-agent-macos.sh"
cat > "$AGENT_BIN" <<'MAC_AGENT_EOF'
#!/usr/bin/env bash
set -euo pipefail

[ -f /etc/kidea/fleet-agent.env ] && source /etc/kidea/fleet-agent.env
if [ -x /usr/local/bin/kidead ]; then
  exec /usr/local/bin/kidead --fleet-agent
fi

HUB="${KIDEA_FLEET_HUB:?KIDEA_FLEET_HUB missing}"
ENROLL_TOKEN="${KIDEA_FLEET_TOKEN:-}"
NODE_NAME="${KIDEA_FLEET_NAME:-$(hostname -s)}"
CLIENT_ORG="${KIDEA_FLEET_ORG:-KIDEA Fleet}"
NODE_ROLE="${KIDEA_FLEET_ROLE:-Client Node}"
NODE_REGION="${KIDEA_FLEET_REGION:-macOS LAN}"
INTERVAL="${KIDEA_FLEET_INTERVAL:-15}"
STATE_FILE="/var/lib/kidea/fleet-agent.state"

CURL_TLS=()
if [ "${KIDEA_FLEET_INSECURE:-0}" = "1" ]; then
  CURL_TLS=(-k)
elif [ -n "${KIDEA_FLEET_CA_CERT:-}" ]; then
  CURL_TLS=(--cacert "${KIDEA_FLEET_CA_CERT}")
fi

json_escape() {
  printf '%s' "$1" | sed 's/\\/\\\\/g; s/"/\\"/g'
}

read_cpu_pct() {
  top -l 1 -n 0 2>/dev/null | awk '/CPU usage:/ {gsub(/%/,"",$7); printf "%.1f", 100 - $7}' || echo "0"
}

read_mem_pct() {
  local total_bytes pagesize active wired compressed used_bytes
  total_bytes=$(sysctl -n hw.memsize 2>/dev/null || echo "0")
  pagesize=$(sysctl -n hw.pagesize 2>/dev/null || echo "4096")
  active=$(vm_stat | awk '/Pages active:/ {gsub(/\./,"",$3); print $3+0}')
  wired=$(vm_stat | awk '/Pages wired down:/ {gsub(/\./,"",$4); print $4+0}')
  compressed=$(vm_stat | awk '/Pages occupied by compressor:/ {gsub(/\./,"",$5); print $5+0}')
  used_bytes=$(( (active + wired + compressed) * pagesize ))
  if [ "$total_bytes" -gt 0 ]; then
    awk -v u="$used_bytes" -v t="$total_bytes" 'BEGIN{printf "%.1f", (u/t)*100}'
  else
    echo "0"
  fi
}

read_disk_pct() {
  df -P / | awk 'NR==2 {gsub(/%/,"",$5); print $5+0}'
}

read_uptime_sec() {
  local boot now
  boot=$(sysctl -n kern.boottime 2>/dev/null | sed -n 's/.*sec = \([0-9]*\).*/\1/p')
  now=$(date +%s)
  if [ -n "$boot" ] && [ "$now" -ge "$boot" ]; then echo $((now - boot)); else echo "0"; fi
}

read_lan_ip() {
  ipconfig getifaddr en0 2>/dev/null || ipconfig getifaddr en1 2>/dev/null || echo ""
}

read_containers() {
  if command -v docker >/dev/null 2>&1; then
    docker ps -q 2>/dev/null | wc -l | tr -d ' '
  else
    echo "0"
  fi
}

NODE_ID=""
AGENT_TOKEN=""
[ -f "$STATE_FILE" ] && source "$STATE_FILE" || true

OS_INFO="macOS $(sw_vers -productVersion 2>/dev/null || uname -r)"
ARCH="$(uname -m)"

enroll() {
  local ip payload resp
  ip="$(read_lan_ip)"
  payload=$(printf '{"name":"%s","clientOrg":"%s","role":"%s","region":"%s","ipAddress":"%s","os":"%s","arch":"%s","agentVersion":"macos-shell-1.0"}' \
    "$(json_escape "$NODE_NAME")" "$(json_escape "$CLIENT_ORG")" "$(json_escape "$NODE_ROLE")" \
    "$(json_escape "$NODE_REGION")" "$(json_escape "$ip")" "$(json_escape "$OS_INFO")" "$(json_escape "$ARCH")")
  resp=$(curl -fsS --max-time 12 "${CURL_TLS[@]}" -X POST "${HUB}/api/fleet/agent/enroll" \
    -H "Content-Type: application/json" \
    -H "Authorization: Bearer ${ENROLL_TOKEN}" \
    -d "$payload")
  NODE_ID=$(printf '%s' "$resp" | sed -n 's/.*"nodeId":"\([^"]*\)".*/\1/p')
  AGENT_TOKEN=$(printf '%s' "$resp" | sed -n 's/.*"agentToken":"\([^"]*\)".*/\1/p')
  if [ -n "$NODE_ID" ] && [ -n "$AGENT_TOKEN" ]; then
    umask 077
    printf 'NODE_ID="%s"\nAGENT_TOKEN="%s"\n' "$NODE_ID" "$AGENT_TOKEN" > "$STATE_FILE"
    chmod 600 "$STATE_FILE"
  fi
}

while true; do
  if [ -z "$AGENT_TOKEN" ] || [ -z "$NODE_ID" ]; then
    enroll || true
  fi
  if [ -n "$AGENT_TOKEN" ] && [ -n "$NODE_ID" ]; then
    CPU=$(read_cpu_pct)
    MEM=$(read_mem_pct)
    DISK=$(read_disk_pct)
    UPTIME=$(read_uptime_sec)
    CONTAINERS=$(read_containers)
    IP=$(read_lan_ip)
    PAYLOAD=$(printf '{"nodeId":"%s","name":"%s","ipAddress":"%s","os":"%s","arch":"%s","agentVersion":"macos-shell-1.0","cpuPercent":%s,"memPercent":%s,"diskPercent":%s,"containers":%s,"uptimeSec":%s}' \
      "$(json_escape "$NODE_ID")" "$(json_escape "$NODE_NAME")" "$(json_escape "$IP")" \
      "$(json_escape "$OS_INFO")" "$(json_escape "$ARCH")" "$CPU" "$MEM" "$DISK" "$CONTAINERS" "$UPTIME")
    BODY=$(curl -sS -w "\n%{http_code}" --max-time 12 "${CURL_TLS[@]}" \
      -X POST "${HUB}/api/fleet/agent/heartbeat" \
      -H "Content-Type: application/json" \
      -H "Authorization: Bearer ${AGENT_TOKEN}" \
      -d "$PAYLOAD" || printf '\n000')
    HTTP_CODE=$(printf '%s' "$BODY" | tail -n1)
    NEXT_SEC=$(printf '%s' "$BODY" | sed -n 's/.*"nextHeartbeatSec":\([0-9][0-9]*\).*/\1/p')
    if [ -n "$NEXT_SEC" ] && [ "$NEXT_SEC" -ge 5 ] && [ "$NEXT_SEC" -le 300 ]; then
      INTERVAL="$NEXT_SEC"
    fi
    if [ "$HTTP_CODE" = "401" ] && [ -n "$ENROLL_TOKEN" ]; then
      AGENT_TOKEN=""
      rm -f "$STATE_FILE"
    fi
  fi
  sleep "$INTERVAL"
done
MAC_AGENT_EOF
chmod 755 "$AGENT_BIN"

PLIST="/Library/LaunchDaemons/com.kidea.fleet-agent.plist"
cat > "$PLIST" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>com.kidea.fleet-agent</string>
  <key>ProgramArguments</key>
  <array>
    <string>${AGENT_BIN}</string>
  </array>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <true/>
  <key>StandardOutPath</key>
  <string>/var/log/kidea-fleet-agent.log</string>
  <key>StandardErrorPath</key>
  <string>/var/log/kidea-fleet-agent.log</string>
</dict>
</plist>
EOF
chmod 644 "$PLIST"
launchctl bootout system/com.kidea.fleet-agent 2>/dev/null || true
launchctl bootstrap system "$PLIST"
echo "[KIDEA Fleet macOS] LaunchDaemon com.kidea.fleet-agent aktif dan berjalan."
`
}

// InstallAgentWindowsScript returns a real Windows PowerShell Fleet Agent installer (Scheduled Task + CIM telemetry).
func InstallAgentWindowsScript() string {
	return `# SPDX-License-Identifier: Apache-2.0
# KIDEA Fleet Agent Installer — Windows 10/11 & Windows Server (100% Gratis)
param(
  [Parameter(Mandatory=$true)][string]$Hub,
  [Parameter(Mandatory=$true)][string]$Token,
  [string]$Name = $env:COMPUTERNAME,
  [string]$Org = "KIDEA Fleet",
  [string]$Role = "Client Node",
  [string]$Region = "Windows LAN",
  [int]$Interval = 15,
  [switch]$Insecure
)

$ErrorActionPreference = "Stop"
$Hub = $Hub.TrimEnd("/")
$BaseDir = Join-Path $env:ProgramData "Kidea\fleet-agent"
New-Item -ItemType Directory -Force -Path $BaseDir | Out-Null

$CfgPath = Join-Path $BaseDir "config.json"
$StatePath = Join-Path $BaseDir "state.json"
$AgentPath = Join-Path $BaseDir "kidea-fleet-agent.ps1"

$cfg = @{
  hub = $Hub
  enrollToken = $Token
  name = $Name
  org = $Org
  role = $Role
  region = $Region
  interval = $Interval
  insecure = [bool]$Insecure
} | ConvertTo-Json
[System.IO.File]::WriteAllText($CfgPath, $cfg, (New-Object System.Text.UTF8Encoding($false)))

$agentCode = @'
$ErrorActionPreference = "SilentlyContinue"
$BaseDir = Join-Path $env:ProgramData "Kidea\fleet-agent"
$CfgPath = Join-Path $BaseDir "config.json"
$StatePath = Join-Path $BaseDir "state.json"
$cfg = Get-Content $CfgPath -Raw | ConvertFrom-Json

if ($cfg.insecure) {
  add-type @"
using System.Net;
using System.Security.Cryptography.X509Certificates;
public class KideaTrustAll : ICertificatePolicy {
  public bool CheckValidationResult(ServicePoint sp, X509Certificate cert, WebRequest req, int problem) { return true; }
}
"@
  [System.Net.ServicePointManager]::CertificatePolicy = New-Object KideaTrustAll
}
[System.Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

function Get-LanIP {
  $ip = Get-NetIPAddress -AddressFamily IPv4 -ErrorAction SilentlyContinue |
    Where-Object { $_.IPAddress -notlike "127.*" -and $_.IPAddress -notlike "169.254.*" -and $_.PrefixOrigin -ne "WellKnown" } |
    Select-Object -First 1 -ExpandProperty IPAddress
  if ($ip) { return $ip } else { return "" }
}

$state = $null
if (Test-Path $StatePath) {
  try { $state = Get-Content $StatePath -Raw | ConvertFrom-Json } catch {}
}

$osObj = Get-CimInstance Win32_OperatingSystem
$osLabel = if ($osObj) { "$($osObj.Caption) ($($osObj.Version))" } else { "Windows" }
$arch = $env:PROCESSOR_ARCHITECTURE
$intervalSec = [int]$cfg.interval
if ($intervalSec -lt 5) { $intervalSec = 15 }

while ($true) {
  if (-not $state -or -not $state.agentToken -or -not $state.nodeId) {
    $enrollBody = @{
      name = $cfg.name
      clientOrg = $cfg.org
      role = $cfg.role
      region = $cfg.region
      ipAddress = (Get-LanIP)
      os = $osLabel
      arch = $arch
      agentVersion = "win-ps-1.0"
    } | ConvertTo-Json
    try {
      $resp = Invoke-RestMethod -Method Post -Uri "$($cfg.hub)/api/fleet/agent/enroll" -Headers @{ Authorization = "Bearer $($cfg.enrollToken)" } -ContentType "application/json" -Body $enrollBody -TimeoutSec 12
      $state = @{ nodeId = $resp.nodeId; agentToken = $resp.agentToken }
      ($state | ConvertTo-Json) | Set-Content -Path $StatePath -Encoding UTF8
    } catch {}
  }

  if ($state -and $state.agentToken -and $state.nodeId) {
    $cpu = [math]::Round(((Get-CimInstance Win32_Processor | Measure-Object -Property LoadPercentage -Average).Average), 1)
    $osNow = Get-CimInstance Win32_OperatingSystem
    $mem = 0
    $uptime = 0
    if ($osNow -and $osNow.TotalVisibleMemorySize -gt 0) {
      $mem = [math]::Round((($osNow.TotalVisibleMemorySize - $osNow.FreePhysicalMemory) / $osNow.TotalVisibleMemorySize) * 100, 1)
      $uptime = [int]((Get-Date) - $osNow.LastBootUpTime).TotalSeconds
    }
    $sysDrive = Get-CimInstance Win32_LogicalDisk -Filter "DeviceID='$($env:SystemDrive)'"
    $disk = 0
    if ($sysDrive -and $sysDrive.Size -gt 0) {
      $disk = [math]::Round((($sysDrive.Size - $sysDrive.FreeSpace) / $sysDrive.Size) * 100, 1)
    }
    $containers = 0
    if (Get-Command docker -ErrorAction SilentlyContinue) {
      $containers = @(docker ps -q 2>$null).Count
    }
    $hbBody = @{
      nodeId = $state.nodeId
      name = $cfg.name
      ipAddress = (Get-LanIP)
      os = $osLabel
      arch = $arch
      agentVersion = "win-ps-1.0"
      cpuPercent = $cpu
      memPercent = $mem
      diskPercent = $disk
      containers = $containers
      uptimeSec = $uptime
    } | ConvertTo-Json
    try {
      $hb = Invoke-RestMethod -Method Post -Uri "$($cfg.hub)/api/fleet/agent/heartbeat" -Headers @{ Authorization = "Bearer $($state.agentToken)" } -ContentType "application/json" -Body $hbBody -TimeoutSec 12
      if ($hb.nextHeartbeatSec -ge 5 -and $hb.nextHeartbeatSec -le 300) {
        $intervalSec = [int]$hb.nextHeartbeatSec
      }
    } catch {
      if ($_.Exception.Response -and $_.Exception.Response.StatusCode.value__ -eq 401) {
        $state = $null
        Remove-Item -Force -ErrorAction SilentlyContinue $StatePath
      }
    }
  }
  Start-Sleep -Seconds $intervalSec
}
'@
[System.IO.File]::WriteAllText($AgentPath, $agentCode, (New-Object System.Text.UTF8Encoding($false)))

$argList = '-NoProfile -WindowStyle Hidden -ExecutionPolicy Bypass -File "' + $AgentPath + '"'
$action = New-ScheduledTaskAction -Execute "powershell.exe" -Argument $argList
$trigger = New-ScheduledTaskTrigger -AtStartup
$settings = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -RestartCount 999 -RestartInterval (New-TimeSpan -Minutes 1)
Register-ScheduledTask -TaskName "KideaFleetAgent" -Action $action -Trigger $trigger -Settings $settings -User "SYSTEM" -Force | Out-Null
Start-ScheduledTask -TaskName "KideaFleetAgent"
Write-Host "[KIDEA Fleet Windows] Tugas terjadwal KideaFleetAgent aktif dan berjalan."
`
}
