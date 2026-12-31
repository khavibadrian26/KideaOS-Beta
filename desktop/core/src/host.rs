// SPDX-License-Identifier: Apache-2.0

//! Real host OS probing, VM artifact preparation, and lifecycle execution for **Kidea Desktop**.

use crate::hyperv::{
    build_backup_vhdx_script, build_create_vm_script, build_stop_vm_script, HyperVConfig,
};
use crate::lima::{render_lima_yaml, LimaConfig};
use crate::platform::{select_backend, DesktopBackend, DesktopPlan, HostProbe};
use crate::state::{load_state, save_state_atomic, DesktopState, VmStatus};
use crate::wsl2::{build_wsl2_plan, Wsl2Config};
use serde::{Deserialize, Serialize};
use serde_json::Value;
use sha2::{Digest, Sha256};
use std::env;
use std::fs::{self, File};
use std::io::{BufReader, Read, Write};
use std::path::{Path, PathBuf};
use std::process::Command;
use std::time::{SystemTime, UNIX_EPOCH};

pub const DEFAULT_RELEASES_API_URL: &str =
    "https://api.github.com/repos/khavibadrian26/KideaOS-Beta/releases";
pub const FALLBACK_MANIFEST_URL: &str =
    "https://github.com/khavibadrian26/KideaOS-Beta/releases/download/v0.5.0-beta.1/images.json";

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub struct DesktopStatusView {
    pub probe: HostProbe,
    pub plan: DesktopPlan,
    pub state: DesktopState,
    pub data_dir: String,
    pub hyperv_switches: Vec<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct StartApplianceRequest {
    #[serde(default)]
    pub backend: Option<DesktopBackend>,
    #[serde(default)]
    pub vm_name: Option<String>,
    #[serde(default)]
    pub switch_name: Option<String>,
    #[serde(default)]
    pub memory_mb: Option<u32>,
    #[serde(default)]
    pub cpu_count: Option<u8>,
    #[serde(default)]
    pub disk_gb: Option<u16>,
    #[serde(default)]
    pub use_socket_vmnet: Option<bool>,
    #[serde(default)]
    pub web_port: Option<u16>,
    #[serde(default)]
    pub manifest_url: Option<String>,
    #[serde(default)]
    pub dry_run: bool,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct DesktopActionResult {
    pub ok: bool,
    pub dry_run: bool,
    pub action: String,
    pub backend: DesktopBackend,
    pub state: DesktopState,
    pub script_preview: String,
    pub message: String,
}

#[derive(Debug, Clone, Deserialize)]
#[serde(rename_all = "camelCase")]
struct RemoteImageEntry {
    id: String,
    url: String,
    size_bytes: u64,
    sha256: String,
    #[serde(default)]
    extract_size_bytes: Option<u64>,
    #[serde(default)]
    extract_sha256: Option<String>,
}

#[derive(Debug, Clone, Deserialize)]
#[serde(rename_all = "camelCase")]
struct RemoteManifest {
    schema_version: u32,
    product: String,
    images: Vec<RemoteImageEntry>,
}

fn env_override_bool(key: &str) -> Option<bool> {
    match env::var(key).ok()?.trim().to_ascii_lowercase().as_str() {
        "1" | "true" | "yes" => Some(true),
        "0" | "false" | "no" => Some(false),
        _ => None,
    }
}

/// Decodes `wsl.exe` stdout bytes which may be UTF-16LE (common on Windows) or UTF-8.
pub fn decode_wsl_output(bytes: &[u8]) -> String {
    if bytes.is_empty() {
        return String::new();
    }
    let looks_utf16le = (bytes.len() >= 2 && bytes[0] == 0xFF && bytes[1] == 0xFE)
        || (bytes.len() >= 4
            && bytes.len() % 2 == 0
            && bytes.iter().skip(1).step_by(2).filter(|&&b| b == 0).count() > bytes.len() / 4);
    if looks_utf16le {
        let slice = if bytes.len() >= 2 && bytes[0] == 0xFF && bytes[1] == 0xFE {
            &bytes[2..]
        } else {
            bytes
        };
        let u16s: Vec<u16> = slice
            .chunks_exact(2)
            .map(|c| u16::from_le_bytes([c[0], c[1]]))
            .collect();
        String::from_utf16_lossy(&u16s)
            .trim_start_matches('\u{feff}')
            .to_string()
    } else {
        String::from_utf8_lossy(bytes)
            .trim_start_matches('\u{feff}')
            .to_string()
    }
}

fn detect_windows_hyperv() -> bool {
    #[cfg(target_os = "windows")]
    {
        let ps = "$s = Get-Service -Name vmms -ErrorAction SilentlyContinue; $c = Get-Command Get-VM -ErrorAction SilentlyContinue; if ($s -and $c) { 'OK' }";
        if let Ok(out) = Command::new("powershell.exe")
            .args(["-NoProfile", "-NonInteractive", "-Command", ps])
            .output()
        {
            if out.status.success() && String::from_utf8_lossy(&out.stdout).contains("OK") {
                return true;
            }
        }
    }
    false
}

fn detect_windows_wsl2() -> bool {
    #[cfg(target_os = "windows")]
    {
        let wsl_bin = Path::new(r"C:\Windows\System32\wsl.exe");
        if wsl_bin.is_file() {
            if let Ok(out) = Command::new(wsl_bin).arg("--status").output() {
                if out.status.success() {
                    return true;
                }
            }
        }
    }
    false
}

fn detect_macos_lima() -> bool {
    #[cfg(target_os = "macos")]
    {
        for bin in [
            "limactl",
            "/opt/homebrew/bin/limactl",
            "/usr/local/bin/limactl",
        ] {
            if let Ok(out) = Command::new(bin).arg("--version").output() {
                if out.status.success() {
                    return true;
                }
            }
        }
    }
    false
}

fn detect_macos_socket_vmnet() -> bool {
    #[cfg(target_os = "macos")]
    {
        return Path::new("/opt/socket_vmnet/bin/socket_vmnet").is_file()
            || Path::new("/opt/homebrew/opt/socket_vmnet/bin/socket_vmnet").is_file()
            || Path::new("/usr/local/opt/socket_vmnet/bin/socket_vmnet").is_file();
    }
    #[cfg(not(target_os = "macos"))]
    {
        false
    }
}

/// Probes real OS hypervisor/containerization availability while honoring `KIDEA_TEST_*` overrides.
pub fn probe_live_host() -> HostProbe {
    let os = match env::consts::OS {
        "windows" => "windows",
        "macos" => "macos",
        other => other,
    }
    .to_string();
    let arch = match env::consts::ARCH {
        "x86_64" => "amd64",
        "aarch64" => "arm64",
        other => other,
    }
    .to_string();

    let hyperv_available = env_override_bool("KIDEA_TEST_HYPERV").unwrap_or_else(detect_windows_hyperv);
    let wsl2_available = env_override_bool("KIDEA_TEST_WSL2").unwrap_or_else(detect_windows_wsl2);
    let lima_available = env_override_bool("KIDEA_TEST_LIMA").unwrap_or_else(detect_macos_lima);
    let socket_vmnet_available =
        env_override_bool("KIDEA_TEST_VMNET").unwrap_or_else(detect_macos_socket_vmnet);

    HostProbe {
        os,
        arch,
        hyperv_available,
        wsl2_available,
        lima_available,
        socket_vmnet_available,
    }
}

pub fn default_data_dir() -> PathBuf {
    if let Ok(custom) = env::var("KIDEA_DESKTOP_DATA_DIR") {
        let trimmed = custom.trim();
        if !trimmed.is_empty() {
            return PathBuf::from(trimmed);
        }
    }
    if cfg!(target_os = "windows") {
        if let Ok(local) = env::var("LOCALAPPDATA") {
            return PathBuf::from(local).join("KideaDesktop");
        }
    } else if cfg!(target_os = "macos") {
        if let Ok(home) = env::var("HOME") {
            return PathBuf::from(home)
                .join("Library")
                .join("Application Support")
                .join("KideaDesktop");
        }
    } else if let Ok(home) = env::var("HOME") {
        return PathBuf::from(home).join(".local").join("share").join("kidea-desktop");
    }
    env::temp_dir().join("kidea-desktop")
}

/// Lists Hyper-V External Virtual Switches available on Windows hosts.
pub fn list_hyperv_external_switches() -> Vec<String> {
    #[cfg(target_os = "windows")]
    {
        let ps = "$sw = Get-VMSwitch -ErrorAction SilentlyContinue | Where-Object { $_.SwitchType -eq 'External' } | Select-Object -ExpandProperty Name; if ($sw) { $sw | ConvertTo-Json -Compress } else { '[]' }";
        if let Ok(out) = Command::new("powershell.exe")
            .args(["-NoProfile", "-NonInteractive", "-Command", ps])
            .output()
        {
            if out.status.success() {
                let raw = String::from_utf8_lossy(&out.stdout);
                if let Ok(val) = serde_json::from_str::<Value>(raw.trim()) {
                    return match val {
                        Value::Array(arr) => arr
                            .iter()
                            .filter_map(Value::as_str)
                            .map(ToOwned::to_owned)
                            .collect(),
                        Value::String(s) if !s.trim().is_empty() => vec![s],
                        _ => Vec::new(),
                    };
                }
            }
        }
    }
    Vec::new()
}

fn default_state_for(backend: DesktopBackend, data_dir: &Path) -> DesktopState {
    let (vm_name, disk_path, dashboard_url) = match backend {
        DesktopBackend::WindowsHyperV => (
            "KideaOS-VM".to_string(),
            data_dir.join("kideaos.vhdx").to_string_lossy().to_string(),
            "https://localhost:8088".to_string(),
        ),
        DesktopBackend::WindowsWsl2Lite => (
            "KideaOS".to_string(),
            data_dir.join("wsl").to_string_lossy().to_string(),
            "https://localhost:8088".to_string(),
        ),
        DesktopBackend::MacOsAppleSiliconVz | DesktopBackend::MacOsIntelLima => (
            "kidea-desktop".to_string(),
            data_dir
                .join("kidea-desktop.yaml")
                .to_string_lossy()
                .to_string(),
            "https://localhost:8088".to_string(),
        ),
        DesktopBackend::Unsupported => (
            "kidea-desktop".to_string(),
            String::new(),
            "https://localhost:8088".to_string(),
        ),
    };
    DesktopState {
        version: env!("CARGO_PKG_VERSION").to_string(),
        backend,
        status: VmStatus::NotInstalled,
        vm_name,
        disk_path,
        dashboard_url,
        last_backup_at: String::new(),
        last_backup_sha256: String::new(),
    }
}

fn refresh_live_vm_state(state: &mut DesktopState) {
    match state.backend {
        DesktopBackend::WindowsHyperV => {
            #[cfg(target_os = "windows")]
            {
                let safe_name = state.vm_name.replace('\'', "''");
                let ps = format!(
                    "$vm = Get-VM -Name '{safe_name}' -ErrorAction SilentlyContinue; \
                     if ($vm) {{ \
                       $ips = @(Get-VMNetworkAdapter -VMName '{safe_name}' -ErrorAction SilentlyContinue | ForEach-Object {{ $_.IPAddresses }} | Where-Object {{ $_ -match '^\\d+\\.\\d+\\.\\d+\\.\\d+$' }}); \
                       [PSCustomObject]@{{ State = [string]$vm.State; Ip = ($ips | Select-Object -First 1) }} | ConvertTo-Json -Compress \
                     }}"
                );
                if let Ok(out) = Command::new("powershell.exe")
                    .args(["-NoProfile", "-NonInteractive", "-Command", &ps])
                    .output()
                {
                    if out.status.success() {
                        let raw = String::from_utf8_lossy(&out.stdout);
                        if let Ok(val) = serde_json::from_str::<Value>(raw.trim()) {
                            let st = val.get("State").and_then(Value::as_str).unwrap_or("");
                            state.status = if st.eq_ignore_ascii_case("Running") {
                                VmStatus::Running
                            } else {
                                VmStatus::Stopped
                            };
                            if let Some(ip) = val
                                .get("Ip")
                                .and_then(Value::as_str)
                                .filter(|s| !s.trim().is_empty())
                            {
                                state.dashboard_url = format!("https://{ip}:8088");
                            }
                        }
                    }
                }
            }
        }
        DesktopBackend::WindowsWsl2Lite => {
            #[cfg(target_os = "windows")]
            {
                let wsl = Path::new(r"C:\Windows\System32\wsl.exe");
                if wsl.is_file() {
                    if let Ok(out) = Command::new(wsl).args(["--list", "--running", "--quiet"]).output() {
                        let text = decode_wsl_output(&out.stdout);
                        if text.lines().any(|l| l.trim().eq_ignore_ascii_case(&state.vm_name)) {
                            state.status = VmStatus::Running;
                            state.dashboard_url = "https://localhost:8088".to_string();
                        } else if state.status == VmStatus::Running {
                            state.status = VmStatus::Stopped;
                        }
                    }
                }
            }
        }
        DesktopBackend::MacOsAppleSiliconVz | DesktopBackend::MacOsIntelLima => {
            #[cfg(target_os = "macos")]
            {
                if let Ok(out) = Command::new("limactl").args(["list", "--json"]).output() {
                    if out.status.success() {
                        let text = String::from_utf8_lossy(&out.stdout);
                        for line in text.lines() {
                            if let Ok(val) = serde_json::from_str::<Value>(line.trim()) {
                                if val.get("name").and_then(Value::as_str) == Some(state.vm_name.as_str()) {
                                    let st = val.get("status").and_then(Value::as_str).unwrap_or("");
                                    state.status = if st.eq_ignore_ascii_case("Running") {
                                        VmStatus::Running
                                    } else {
                                        VmStatus::Stopped
                                    };
                                }
                            }
                        }
                    }
                }
            }
        }
        DesktopBackend::Unsupported => {}
    }
}

pub fn inspect_status(data_dir: &Path) -> DesktopStatusView {
    let probe = probe_live_host();
    let plan = select_backend(&probe);
    let state_path = data_dir.join("state.json");
    let mut state = load_state(&state_path).unwrap_or_else(|_| default_state_for(plan.backend, data_dir));
    refresh_live_vm_state(&mut state);
    let hyperv_switches = if probe.hyperv_available {
        list_hyperv_external_switches()
    } else {
        Vec::new()
    };
    DesktopStatusView {
        probe,
        plan,
        state,
        data_dir: data_dir.to_string_lossy().to_string(),
        hyperv_switches,
    }
}

fn curl_binary() -> &'static str {
    if cfg!(target_os = "windows") {
        r"C:\Windows\System32\curl.exe"
    } else {
        "curl"
    }
}

fn sha256_file(path: &Path) -> Result<(u64, String), String> {
    let mut file = File::open(path)
        .map_err(|e| format!("gagal membuka {} untuk SHA-256: {e}", path.display()))?;
    let mut hasher = Sha256::new();
    let mut buf = vec![0u8; 256 * 1024];
    let mut total = 0u64;
    loop {
        let n = file
            .read(&mut buf)
            .map_err(|e| format!("gagal membaca {}: {e}", path.display()))?;
        if n == 0 {
            break;
        }
        hasher.update(&buf[..n]);
        total += n as u64;
    }
    Ok((total, hex::encode(hasher.finalize())))
}

fn curl_get_text(url: &str, accept_github: bool) -> Result<String, String> {
    if !url.starts_with("https://") {
        return Err(format!("URL wajib HTTPS: {url:?}"));
    }
    let mut cmd = Command::new(curl_binary());
    cmd.args([
        "--proto",
        "=https",
        "--tlsv1.2",
        "--fail",
        "--silent",
        "--show-error",
        "--location",
        "--connect-timeout",
        "20",
        "--max-time",
        "45",
        "-H",
        "User-Agent: KideaDesktop/0.5.0",
    ]);
    if accept_github {
        cmd.args(["-H", "Accept: application/vnd.github+json"]);
    }
    cmd.arg(url);
    let out = cmd
        .output()
        .map_err(|e| format!("gagal menjalankan curl: {e}"))?;
    if !out.status.success() {
        return Err(format!(
            "unduhan HTTPS gagal: {}",
            String::from_utf8_lossy(&out.stderr).trim()
        ));
    }
    String::from_utf8(out.stdout).map_err(|e| format!("respons bukan UTF-8: {e}"))
}

fn fetch_manifest_entry(image_id: &str, override_url: Option<&str>) -> Result<RemoteImageEntry, String> {
    let manifest_url = if let Some(u) = override_url.map(str::trim).filter(|s| !s.is_empty()) {
        u.to_string()
    } else {
        curl_get_text(DEFAULT_RELEASES_API_URL, true)
            .ok()
            .and_then(|body| serde_json::from_str::<Value>(&body).ok())
            .and_then(|v| {
                v.as_array()?.iter().find_map(|rel| {
                    if rel.get("draft").and_then(Value::as_bool).unwrap_or(false) {
                        return None;
                    }
                    rel.get("assets")?.as_array()?.iter().find_map(|a| {
                        let name = a.get("name")?.as_str()?;
                        let url = a.get("browser_download_url")?.as_str()?;
                        if name == "images.json" && url.starts_with("https://") {
                            Some(url.to_string())
                        } else {
                            None
                        }
                    })
                })
            })
            .unwrap_or_else(|| FALLBACK_MANIFEST_URL.to_string())
    };

    let raw = match curl_get_text(&manifest_url, false) {
        Ok(r) => r,
        Err(_) if manifest_url != FALLBACK_MANIFEST_URL => {
            curl_get_text(FALLBACK_MANIFEST_URL, false)?
        }
        Err(e) => return Err(e),
    };
    let manifest: RemoteManifest =
        serde_json::from_str(&raw).map_err(|e| format!("gagal mengurai images.json: {e}"))?;
    if manifest.schema_version != 1 || manifest.product != "KIDEA OS" {
        return Err("schemaVersion atau produk images.json tidak valid".to_string());
    }
    manifest
        .images
        .into_iter()
        .find(|i| i.id == image_id)
        .ok_or_else(|| format!("entri image {image_id:?} tidak ditemukan pada images.json"))
}

fn ensure_downloaded_and_verified(entry: &RemoteImageEntry, cache_dir: &Path) -> Result<PathBuf, String> {
    fs::create_dir_all(cache_dir)
        .map_err(|e| format!("gagal membuat direktori cache {}: {e}", cache_dir.display()))?;
    let ext = if entry.url.ends_with(".vhdx.xz") {
        "vhdx.xz"
    } else if entry.url.ends_with(".img.xz") {
        "img.xz"
    } else if entry.url.ends_with(".tar.gz") {
        "tar.gz"
    } else {
        "bin"
    };
    let short_sha = &entry.sha256[..entry.sha256.len().min(12)];
    let dst = cache_dir.join(format!("{}-{short_sha}.{ext}", entry.id));

    if let Ok((sz, sha)) = sha256_file(&dst) {
        if sz == entry.size_bytes && sha == entry.sha256 {
            return Ok(dst);
        }
    }

    let part = cache_dir.join(format!("{}-{short_sha}.{ext}.part", entry.id));
    let _ = fs::remove_file(&part);
    let out = Command::new(curl_binary())
        .args([
            "--proto",
            "=https",
            "--tlsv1.2",
            "--fail",
            "--silent",
            "--show-error",
            "--location",
            "--connect-timeout",
            "20",
            "-H",
            "User-Agent: KideaDesktop/0.5.0",
            "-o",
        ])
        .arg(&part)
        .arg(&entry.url)
        .output()
        .map_err(|e| format!("gagal menjalankan curl unduh VM image: {e}"))?;
    if !out.status.success() {
        let _ = fs::remove_file(&part);
        return Err(format!(
            "gagal mengunduh {}: {}",
            entry.url,
            String::from_utf8_lossy(&out.stderr).trim()
        ));
    }

    let (sz, sha) = sha256_file(&part)?;
    if sz != entry.size_bytes || sha != entry.sha256 {
        let _ = fs::remove_file(&part);
        return Err(format!(
            "verifikasi unduhan {} gagal (size {}/{}, sha {}/{})",
            entry.id, sz, entry.size_bytes, sha, entry.sha256
        ));
    }
    if dst.exists() {
        let _ = fs::remove_file(&dst);
    }
    fs::rename(&part, &dst)
        .map_err(|e| format!("gagal memindahkan cache VM image: {e}"))?;
    Ok(dst)
}

fn decompress_xz_with_sha256(
    src_xz: &Path,
    dst_raw: &Path,
    expected_size: Option<u64>,
    expected_sha256: Option<&str>,
) -> Result<(), String> {
    if dst_raw.is_file() {
        return Ok(());
    }
    if let Some(parent) = dst_raw.parent() {
        fs::create_dir_all(parent)
            .map_err(|e| format!("gagal membuat folder VM {}: {e}", parent.display()))?;
    }
    let tmp = dst_raw.with_extension("vhdx.part");
    let _ = fs::remove_file(&tmp);

    let src = File::open(src_xz)
        .map_err(|e| format!("gagal membuka arsip {}: {e}", src_xz.display()))?;
    let mut reader = BufReader::with_capacity(256 * 1024, src);
    let mut out_file = File::create(&tmp)
        .map_err(|e| format!("gagal membuat {}: {e}", tmp.display()))?;

    struct HashWriter<'a> {
        file: &'a mut File,
        hasher: Sha256,
        written: u64,
    }
    impl<'a> Write for HashWriter<'a> {
        fn write(&mut self, buf: &[u8]) -> std::io::Result<usize> {
            self.file.write_all(buf)?;
            self.hasher.update(buf);
            self.written += buf.len() as u64;
            Ok(buf.len())
        }
        fn flush(&mut self) -> std::io::Result<()> {
            self.file.flush()
        }
    }

    let mut hw = HashWriter {
        file: &mut out_file,
        hasher: Sha256::new(),
        written: 0,
    };
    lzma_rs::xz_decompress(&mut reader, &mut hw)
        .map_err(|e| format!("gagal dekompresi .xz VM image: {e}"))?;
    hw.flush()
        .map_err(|e| format!("gagal flush disk VM: {e}"))?;
    let written = hw.written;
    let sha = hex::encode(hw.hasher.finalize());
    drop(out_file);

    if let Some(exp_sz) = expected_size {
        if written != exp_sz {
            let _ = fs::remove_file(&tmp);
            return Err(format!(
                "ukuran hasil dekompresi VHDX tidak cocok: {written} != {exp_sz}"
            ));
        }
    }
    if let Some(exp_sha) = expected_sha256 {
        if sha != exp_sha {
            let _ = fs::remove_file(&tmp);
            return Err(format!(
                "SHA-256 hasil dekompresi VHDX tidak cocok: {sha} != {exp_sha}"
            ));
        }
    }
    fs::rename(&tmp, dst_raw)
        .map_err(|e| format!("gagal memfinalisasi disk VM {}: {e}", dst_raw.display()))?;
    Ok(())
}

fn run_powershell_script(script: &str, elevate_if_needed: bool) -> Result<String, String> {
    #[cfg(target_os = "windows")]
    {
        let stamp = SystemTime::now()
            .duration_since(UNIX_EPOCH)
            .map(|d| d.as_nanos())
            .unwrap_or(0);
        let script_path = env::temp_dir().join(format!(
            "kidea-desktop-ps-{}-{stamp}.ps1",
            std::process::id()
        ));
        fs::write(&script_path, script)
            .map_err(|e| format!("gagal menulis skrip PowerShell sementara: {e}"))?;

        let result = if elevate_if_needed {
            let escaped = script_path.to_string_lossy().replace('\'', "''");
            let launcher = format!(
                "$p = Start-Process -FilePath 'powershell.exe' -ArgumentList @('-NoProfile','-ExecutionPolicy','Bypass','-File','{escaped}') -Verb RunAs -Wait -PassThru; exit $p.ExitCode"
            );
            Command::new("powershell.exe")
                .args(["-NoProfile", "-NonInteractive", "-Command", &launcher])
                .output()
        } else {
            Command::new("powershell.exe")
                .args([
                    "-NoProfile",
                    "-NonInteractive",
                    "-ExecutionPolicy",
                    "Bypass",
                    "-File",
                ])
                .arg(&script_path)
                .output()
        };
        let _ = fs::remove_file(&script_path);

        let out = result.map_err(|e| format!("gagal menjalankan PowerShell: {e}"))?;
        if !out.status.success() {
            let stderr = String::from_utf8_lossy(&out.stderr);
            return Err(format!(
                "eksekusi PowerShell gagal (kode {:?}): {}",
                out.status.code(),
                stderr.trim()
            ));
        }
        return Ok(String::from_utf8_lossy(&out.stdout).trim().to_string());
    }
    #[cfg(not(target_os = "windows"))]
    {
        let _ = (script, elevate_if_needed);
        Err("Hyper-V PowerShell hanya tersedia di Windows".to_string())
    }
}

fn unix_timestamp_iso_like() -> String {
    let secs = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|d| d.as_secs())
        .unwrap_or(0);
    format!("unix-{secs}")
}

/// Validates and starts (or dry-run previews) the KideaOS VM appliance on the selected backend.
pub fn start_appliance(
    data_dir: &Path,
    req: &StartApplianceRequest,
) -> Result<DesktopActionResult, String> {
    let probe = probe_live_host();
    let plan = select_backend(&probe);
    let backend = req.backend.unwrap_or(plan.backend);
    let web_port = req.web_port.unwrap_or(8088);
    let state_path = data_dir.join("state.json");
    let mut state = load_state(&state_path).unwrap_or_else(|_| default_state_for(backend, data_dir));
    state.backend = backend;

    match backend {
        DesktopBackend::WindowsHyperV => {
            let vm_name = req
                .vm_name
                .clone()
                .filter(|s| !s.trim().is_empty())
                .unwrap_or_else(|| "KideaOS-VM".to_string());
            let switch_name = req
                .switch_name
                .clone()
                .filter(|s| !s.trim().is_empty())
                .unwrap_or_else(|| "External LAN".to_string());
            let vhdx_path = data_dir.join("kideaos.vhdx");
            let cfg = HyperVConfig {
                vm_name: vm_name.clone(),
                switch_name,
                vhdx_path: vhdx_path.to_string_lossy().to_string(),
                memory_mb: req.memory_mb.unwrap_or(2048),
                cpu_count: req.cpu_count.unwrap_or(2),
            };
            let script = build_create_vm_script(&cfg)?;
            state.vm_name = vm_name;
            state.disk_path = cfg.vhdx_path;
            if req.dry_run {
                return Ok(DesktopActionResult {
                    ok: true,
                    dry_run: true,
                    action: "start".to_string(),
                    backend,
                    state,
                    script_preview: script,
                    message: "DRY_RUN_OK: skrip Hyper-V Gen-2 External Switch tervalidasi".to_string(),
                });
            }

            let image_id = if probe.arch == "arm64" {
                "vm-hyperv-arm64"
            } else {
                "vm-hyperv-amd64"
            };
            let entry = fetch_manifest_entry(image_id, req.manifest_url.as_deref())?;
            let xz_path = ensure_downloaded_and_verified(&entry, &data_dir.join("cache"))?;
            decompress_xz_with_sha256(
                &xz_path,
                &vhdx_path,
                entry.extract_size_bytes,
                entry.extract_sha256.as_deref(),
            )?;
            run_powershell_script(&script, true)?;
            state.status = VmStatus::Running;
            refresh_live_vm_state(&mut state);
            save_state_atomic(&state_path, &state)?;
            Ok(DesktopActionResult {
                ok: true,
                dry_run: false,
                action: "start".to_string(),
                backend,
                state,
                script_preview: script,
                message: "VM Hyper-V KideaOS berhasil dinyalakan".to_string(),
            })
        }
        DesktopBackend::WindowsWsl2Lite => {
            let distro = req
                .vm_name
                .clone()
                .filter(|s| !s.trim().is_empty())
                .unwrap_or_else(|| "KideaOS".to_string());
            let install_dir = data_dir.join("wsl");
            let rootfs_tar = data_dir.join("cache").join("kidea-wsl-rootfs.tar.gz");
            let backup_tar = data_dir.join("backups").join("kidea-wsl.tar");
            let cfg = Wsl2Config {
                distro_name: distro.clone(),
                install_dir: install_dir.to_string_lossy().to_string(),
                rootfs_tarball: rootfs_tar.to_string_lossy().to_string(),
                web_port,
            };
            let wsl_plan = build_wsl2_plan(&cfg, &backup_tar.to_string_lossy())?;
            let preview = format!(
                "wsl {}\nwsl {}\n\n# /etc/wsl.conf\n{}\n# %USERPROFILE%\\.wslconfig\n{}",
                wsl_plan.import_args.join(" "),
                wsl_plan.start_args.join(" "),
                wsl_plan.wsl_conf,
                wsl_plan.host_wslconfig_snippet
            );
            state.vm_name = distro;
            state.disk_path = cfg.install_dir;
            state.dashboard_url = wsl_plan.dashboard_url;
            if req.dry_run {
                return Ok(DesktopActionResult {
                    ok: true,
                    dry_run: true,
                    action: "start".to_string(),
                    backend,
                    state,
                    script_preview: preview,
                    message: "DRY_RUN_OK: rencana WSL2 Mode Ringan (tanpa SMB 445) tervalidasi".to_string(),
                });
            }

            let out = Command::new("wsl.exe")
                .args(&wsl_plan.start_args)
                .output()
                .map_err(|e| format!("gagal menjalankan wsl.exe: {e}"))?;
            if !out.status.success() {
                return Err(format!(
                    "gagal menyalakan distro WSL2 '{}': {}",
                    state.vm_name,
                    decode_wsl_output(&out.stderr).trim()
                ));
            }
            state.status = VmStatus::Running;
            save_state_atomic(&state_path, &state)?;
            Ok(DesktopActionResult {
                ok: true,
                dry_run: false,
                action: "start".to_string(),
                backend,
                state,
                script_preview: preview,
                message: "Distro WSL2 Mode Ringan KideaOS berhasil dijalankan (akses Web/WebDAV, tanpa SMB 445)".to_string(),
            })
        }
        DesktopBackend::MacOsAppleSiliconVz | DesktopBackend::MacOsIntelLima => {
            let instance_name = req
                .vm_name
                .clone()
                .filter(|s| !s.trim().is_empty())
                .unwrap_or_else(|| "kidea-desktop".to_string());
            let arch = if backend == DesktopBackend::MacOsAppleSiliconVz {
                "arm64"
            } else {
                "amd64"
            };
            let image_id = if arch == "arm64" {
                "vm-vz-arm64"
            } else {
                "vm-hyperv-amd64"
            };
            let (image_url, image_sha) = if req.dry_run {
                (
                    format!(
                        "https://github.com/khavibadrian26/KideaOS-Beta/releases/download/v0.5.0-beta.1/{image_id}.img.xz"
                    ),
                    "a".repeat(64),
                )
            } else {
                let entry = fetch_manifest_entry(image_id, req.manifest_url.as_deref())?;
                (entry.url, entry.sha256)
            };
            let mem_gb = ((req.memory_mb.unwrap_or(2048) + 1023) / 1024).clamp(2, 64) as u8;
            let cfg = LimaConfig {
                instance_name: instance_name.clone(),
                arch: arch.to_string(),
                image_url,
                image_sha256: image_sha,
                cpus: req.cpu_count.unwrap_or(2).clamp(1, 16),
                memory_gb: mem_gb,
                disk_gb: req.disk_gb.unwrap_or(32).clamp(16, 2048),
                use_socket_vmnet: req.use_socket_vmnet.unwrap_or(probe.socket_vmnet_available),
                web_port,
            };
            let yaml = render_lima_yaml(&cfg)?;
            let yaml_path = data_dir.join(format!("{instance_name}.yaml"));
            state.vm_name = instance_name.clone();
            state.disk_path = yaml_path.to_string_lossy().to_string();
            state.dashboard_url = format!("https://localhost:{web_port}");
            if req.dry_run {
                return Ok(DesktopActionResult {
                    ok: true,
                    dry_run: true,
                    action: "start".to_string(),
                    backend,
                    state,
                    script_preview: yaml,
                    message: "DRY_RUN_OK: konfigurasi Lima macOS tervalidasi".to_string(),
                });
            }

            fs::create_dir_all(data_dir)
                .map_err(|e| format!("gagal membuat direktori data: {e}"))?;
            fs::write(&yaml_path, &yaml)
                .map_err(|e| format!("gagal menulis {}: {e}", yaml_path.display()))?;
            let out = Command::new("limactl")
                .args(["start", "--tty=false", "--name", &instance_name])
                .arg(&yaml_path)
                .output()
                .map_err(|e| format!("gagal menjalankan limactl start: {e}"))?;
            if !out.status.success() {
                return Err(format!(
                    "limactl start gagal: {}",
                    String::from_utf8_lossy(&out.stderr).trim()
                ));
            }
            state.status = VmStatus::Running;
            save_state_atomic(&state_path, &state)?;
            Ok(DesktopActionResult {
                ok: true,
                dry_run: false,
                action: "start".to_string(),
                backend,
                state,
                script_preview: yaml,
                message: "VM Lima macOS KideaOS berhasil dinyalakan".to_string(),
            })
        }
        DesktopBackend::Unsupported => Err(
            "Host Linux bare-metal/server tidak memerlukan Kidea Desktop VM; pasang langsung lewat scripts/install-kidea.sh"
                .to_string(),
        ),
    }
}

pub fn stop_appliance(data_dir: &Path, dry_run: bool) -> Result<DesktopActionResult, String> {
    let status = inspect_status(data_dir);
    let mut state = status.state;
    let state_path = data_dir.join("state.json");

    match state.backend {
        DesktopBackend::WindowsHyperV => {
            let script = build_stop_vm_script(&state.vm_name)?;
            if dry_run {
                return Ok(DesktopActionResult {
                    ok: true,
                    dry_run: true,
                    action: "stop".to_string(),
                    backend: state.backend,
                    state,
                    script_preview: script,
                    message: "DRY_RUN_OK: skrip hentikan VM Hyper-V tervalidasi".to_string(),
                });
            }
            run_powershell_script(&script, true)?;
            state.status = VmStatus::Stopped;
            save_state_atomic(&state_path, &state)?;
            Ok(DesktopActionResult {
                ok: true,
                dry_run: false,
                action: "stop".to_string(),
                backend: state.backend,
                state,
                script_preview: script,
                message: "VM Hyper-V dihentikan dengan aman".to_string(),
            })
        }
        DesktopBackend::WindowsWsl2Lite => {
            let preview = format!("wsl --terminate {}", state.vm_name);
            if dry_run {
                return Ok(DesktopActionResult {
                    ok: true,
                    dry_run: true,
                    action: "stop".to_string(),
                    backend: state.backend,
                    state,
                    script_preview: preview,
                    message: "DRY_RUN_OK: perintah hentikan WSL2 tervalidasi".to_string(),
                });
            }
            let out = Command::new("wsl.exe")
                .args(["--terminate", &state.vm_name])
                .output()
                .map_err(|e| format!("gagal menjalankan wsl --terminate: {e}"))?;
            if !out.status.success() {
                return Err(format!(
                    "wsl --terminate gagal: {}",
                    decode_wsl_output(&out.stderr).trim()
                ));
            }
            state.status = VmStatus::Stopped;
            save_state_atomic(&state_path, &state)?;
            Ok(DesktopActionResult {
                ok: true,
                dry_run: false,
                action: "stop".to_string(),
                backend: state.backend,
                state,
                script_preview: preview,
                message: "Distro WSL2 dihentikan dengan aman".to_string(),
            })
        }
        DesktopBackend::MacOsAppleSiliconVz | DesktopBackend::MacOsIntelLima => {
            let preview = format!("limactl stop {}", state.vm_name);
            if dry_run {
                return Ok(DesktopActionResult {
                    ok: true,
                    dry_run: true,
                    action: "stop".to_string(),
                    backend: state.backend,
                    state,
                    script_preview: preview,
                    message: "DRY_RUN_OK: perintah limactl stop tervalidasi".to_string(),
                });
            }
            let out = Command::new("limactl")
                .args(["stop", &state.vm_name])
                .output()
                .map_err(|e| format!("gagal menjalankan limactl stop: {e}"))?;
            if !out.status.success() {
                return Err(format!(
                    "limactl stop gagal: {}",
                    String::from_utf8_lossy(&out.stderr).trim()
                ));
            }
            state.status = VmStatus::Stopped;
            save_state_atomic(&state_path, &state)?;
            Ok(DesktopActionResult {
                ok: true,
                dry_run: false,
                action: "stop".to_string(),
                backend: state.backend,
                state,
                script_preview: preview,
                message: "VM Lima macOS dihentikan dengan aman".to_string(),
            })
        }
        DesktopBackend::Unsupported => Err("Backend VM tidak tersedia pada host ini".to_string()),
    }
}

pub fn backup_appliance(data_dir: &Path, dry_run: bool) -> Result<DesktopActionResult, String> {
    let status = inspect_status(data_dir);
    let mut state = status.state;
    let state_path = data_dir.join("state.json");
    let backups_dir = data_dir.join("backups");
    let stamp = unix_timestamp_iso_like();

    match state.backend {
        DesktopBackend::WindowsHyperV => {
            let src = if state.disk_path.to_ascii_lowercase().ends_with(".vhdx") {
                state.disk_path.clone()
            } else {
                data_dir.join("kideaos.vhdx").to_string_lossy().to_string()
            };
            let dst = backups_dir.join(format!("kideaos-backup-{stamp}.vhdx"));
            let script = build_backup_vhdx_script(&state.vm_name, &src, &dst.to_string_lossy())?;
            if dry_run {
                return Ok(DesktopActionResult {
                    ok: true,
                    dry_run: true,
                    action: "backup".to_string(),
                    backend: state.backend,
                    state,
                    script_preview: script,
                    message: "DRY_RUN_OK: skrip cadangan VHDX + SHA-256 tervalidasi".to_string(),
                });
            }
            fs::create_dir_all(&backups_dir)
                .map_err(|e| format!("gagal membuat direktori backup: {e}"))?;
            run_powershell_script(&script, true)?;
            let (_, sha) = sha256_file(&dst)?;
            state.last_backup_at = stamp;
            state.last_backup_sha256 = sha.clone();
            save_state_atomic(&state_path, &state)?;
            Ok(DesktopActionResult {
                ok: true,
                dry_run: false,
                action: "backup".to_string(),
                backend: state.backend,
                state,
                script_preview: script,
                message: format!("Cadangan VHDX berhasil (SHA-256: {sha})"),
            })
        }
        DesktopBackend::WindowsWsl2Lite => {
            let dst = backups_dir.join(format!("kideaos-wsl-{stamp}.tar"));
            let preview = format!("wsl --export {} {}", state.vm_name, dst.display());
            if dry_run {
                return Ok(DesktopActionResult {
                    ok: true,
                    dry_run: true,
                    action: "backup".to_string(),
                    backend: state.backend,
                    state,
                    script_preview: preview,
                    message: "DRY_RUN_OK: perintah ekspor cadangan WSL2 tervalidasi".to_string(),
                });
            }
            fs::create_dir_all(&backups_dir)
                .map_err(|e| format!("gagal membuat direktori backup: {e}"))?;
            let out = Command::new("wsl.exe")
                .args(["--export", &state.vm_name])
                .arg(&dst)
                .output()
                .map_err(|e| format!("gagal menjalankan wsl --export: {e}"))?;
            if !out.status.success() {
                return Err(format!(
                    "wsl --export gagal: {}",
                    decode_wsl_output(&out.stderr).trim()
                ));
            }
            let (_, sha) = sha256_file(&dst)?;
            state.last_backup_at = stamp;
            state.last_backup_sha256 = sha.clone();
            save_state_atomic(&state_path, &state)?;
            Ok(DesktopActionResult {
                ok: true,
                dry_run: false,
                action: "backup".to_string(),
                backend: state.backend,
                state,
                script_preview: preview,
                message: format!("Ekspor cadangan WSL2 berhasil (SHA-256: {sha})"),
            })
        }
        DesktopBackend::MacOsAppleSiliconVz | DesktopBackend::MacOsIntelLima => {
            let home = env::var("HOME").unwrap_or_default();
            let lima_disk = PathBuf::from(&home)
                .join(".lima")
                .join(&state.vm_name)
                .join("diffdisk");
            let dst = backups_dir.join(format!("kideaos-lima-{stamp}.img"));
            let preview = format!(
                "limactl stop {} && cp {} {} && shasum -a 256 {}",
                state.vm_name,
                lima_disk.display(),
                dst.display(),
                dst.display()
            );
            if dry_run {
                return Ok(DesktopActionResult {
                    ok: true,
                    dry_run: true,
                    action: "backup".to_string(),
                    backend: state.backend,
                    state,
                    script_preview: preview,
                    message: "DRY_RUN_OK: rencana cadangan disk Lima macOS tervalidasi".to_string(),
                });
            }
            fs::create_dir_all(&backups_dir)
                .map_err(|e| format!("gagal membuat direktori backup: {e}"))?;
            let _ = Command::new("limactl").args(["stop", &state.vm_name]).output();
            fs::copy(&lima_disk, &dst).map_err(|e| {
                format!(
                    "gagal menyalin disk Lima {} ke {}: {e}",
                    lima_disk.display(),
                    dst.display()
                )
            })?;
            let (_, sha) = sha256_file(&dst)?;
            state.last_backup_at = stamp;
            state.last_backup_sha256 = sha.clone();
            save_state_atomic(&state_path, &state)?;
            Ok(DesktopActionResult {
                ok: true,
                dry_run: false,
                action: "backup".to_string(),
                backend: state.backend,
                state,
                script_preview: preview,
                message: format!("Cadangan disk Lima berhasil (SHA-256: {sha})"),
            })
        }
        DesktopBackend::Unsupported => Err("Backend VM tidak tersedia pada host ini".to_string()),
    }
}

/// Strictly validates a dashboard HTTP(S) URL against shell metacharacters.
pub fn validate_dashboard_url(url: &str) -> Result<String, String> {
    let trimmed = url.trim();
    if !(trimmed.starts_with("https://") || trimmed.starts_with("http://")) {
        return Err("URL dashboard wajib diawali https:// atau http://".to_string());
    }
    if trimmed.len() > 256
        || trimmed.chars().any(|c| {
            c.is_whitespace()
                || c.is_control()
                || matches!(c, '\'' | '"' | '`' | ';' | '|' | '&' | '$' | '<' | '>' | '\\')
        })
    {
        return Err(format!("URL dashboard mengandung karakter tidak aman: {trimmed:?}"));
    }
    Ok(trimmed.to_string())
}

pub fn open_dashboard_url(url: &str) -> Result<(), String> {
    let clean = validate_dashboard_url(url)?;
    #[cfg(target_os = "windows")]
    {
        let ps = format!("Start-Process -FilePath '{clean}'");
        let out = Command::new("powershell.exe")
            .args(["-NoProfile", "-NonInteractive", "-Command", &ps])
            .output()
            .map_err(|e| format!("gagal membuka browser Windows: {e}"))?;
        if !out.status.success() {
            return Err("gagal membuka URL dashboard di browser Windows".to_string());
        }
        return Ok(());
    }
    #[cfg(target_os = "macos")]
    {
        let out = Command::new("open")
            .arg(&clean)
            .output()
            .map_err(|e| format!("gagal menjalankan open macOS: {e}"))?;
        if !out.status.success() {
            return Err("gagal membuka URL dashboard di macOS".to_string());
        }
        return Ok(());
    }
    #[cfg(target_os = "linux")]
    {
        let out = Command::new("xdg-open")
            .arg(&clean)
            .output()
            .map_err(|e| format!("gagal menjalankan xdg-open: {e}"))?;
        if !out.status.success() {
            return Err("gagal membuka URL dashboard di Linux".to_string());
        }
        return Ok(());
    }
    #[cfg(not(any(target_os = "windows", target_os = "linux", target_os = "macos")))]
    {
        let _ = clean;
        Err("pembukaan browser tidak didukung di OS ini".to_string())
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn decodes_utf16le_and_utf8_wsl_outputs() {
        let mut utf16 = vec![0xFF, 0xFE];
        for ch in "KideaOS\r\nUbuntu\r\n".encode_utf16() {
            utf16.extend_from_slice(&ch.to_le_bytes());
        }
        let decoded = decode_wsl_output(&utf16);
        assert!(decoded.contains("KideaOS"));
        assert!(decoded.contains("Ubuntu"));

        assert_eq!(decode_wsl_output(b"KideaOS\n"), "KideaOS\n");
    }

    #[test]
    fn rejects_unsafe_dashboard_urls() {
        assert!(validate_dashboard_url("https://192.168.1.50:8088").is_ok());
        assert!(validate_dashboard_url("https://localhost:8088/settings").is_ok());
        assert!(validate_dashboard_url("file:///C:/Windows/win.ini").is_err());
        assert!(validate_dashboard_url("https://localhost:8088'; calc.exe").is_err());
        assert!(validate_dashboard_url("https://localhost:8088 && whoami").is_err());
    }

    #[test]
    fn dry_run_start_stop_backup_work_for_hyperv_wsl2_and_lima() {
        let dir = env::temp_dir().join(format!("kidea-desktop-host-test-{}", std::process::id()));
        let _ = fs::remove_dir_all(&dir);
        fs::create_dir_all(&dir).unwrap();

        let hv = start_appliance(
            &dir,
            &StartApplianceRequest {
                backend: Some(DesktopBackend::WindowsHyperV),
                vm_name: Some("KideaOS-VM".into()),
                switch_name: Some("External LAN".into()),
                memory_mb: Some(2048),
                cpu_count: Some(2),
                disk_gb: None,
                use_socket_vmnet: None,
                web_port: Some(8088),
                manifest_url: None,
                dry_run: true,
            },
        )
        .expect("hyperv dry-run");
        assert!(hv.ok && hv.dry_run && hv.script_preview.contains("New-VM"));

        let wsl = start_appliance(
            &dir,
            &StartApplianceRequest {
                backend: Some(DesktopBackend::WindowsWsl2Lite),
                vm_name: Some("KideaOS".into()),
                switch_name: None,
                memory_mb: None,
                cpu_count: None,
                disk_gb: None,
                use_socket_vmnet: None,
                web_port: Some(8088),
                manifest_url: None,
                dry_run: true,
            },
        )
        .expect("wsl2 dry-run");
        assert!(wsl.ok && wsl.dry_run && wsl.script_preview.contains("systemd=true"));

        let lima = start_appliance(
            &dir,
            &StartApplianceRequest {
                backend: Some(DesktopBackend::MacOsAppleSiliconVz),
                vm_name: Some("kidea-desktop".into()),
                switch_name: None,
                memory_mb: Some(4096),
                cpu_count: Some(4),
                disk_gb: Some(64),
                use_socket_vmnet: Some(true),
                web_port: Some(8088),
                manifest_url: None,
                dry_run: true,
            },
        )
        .expect("lima dry-run");
        assert!(lima.ok && lima.dry_run && lima.script_preview.contains("vmType: \"vz\""));

        // Persist a Hyper-V state so stop/backup dry-run work regardless of runner OS
        save_state_atomic(&dir.join("state.json"), &hv.state).expect("save state");
        let stopped = stop_appliance(&dir, true).expect("stop dry-run");
        assert!(stopped.ok && stopped.script_preview.contains("Stop-VM"));
        let backed = backup_appliance(&dir, true).expect("backup dry-run");
        assert!(backed.ok && backed.script_preview.contains("Get-FileHash"));

        let _ = fs::remove_dir_all(&dir);
    }
}
