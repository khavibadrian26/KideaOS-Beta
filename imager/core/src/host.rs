// SPDX-License-Identifier: Apache-2.0

//! Real host OS integration for **Kidea Imager**:
//! - Live removable block device enumeration across Windows, macOS, and Linux (strictly filtered by `DevicePolicy`).
//! - Official `images.json` discovery & HTTPS download with pure-Rust SHA-256 verification.
//! - Elevated sidecar (`kidea-imager-writer`) orchestration with `--result-out` IPC and zero-overwrite job scrubbing.

use crate::device_policy::{
    filter_flashable_devices, verify_target_identity, DeviceBus, DeviceCandidate, DeviceIdentity,
};
use crate::firstboot::{serialize_validated_firstboot, FirstbootConfig};
use crate::manifest::{parse_and_validate_manifest, ImageEntry, ImagesManifest};
use crate::verify::sha256_reader;
use serde::{Deserialize, Serialize};
use serde_json::Value;
use std::env;
use std::fs::{self, File, OpenOptions};
use std::io::Write;
use std::path::{Path, PathBuf};
use std::process::Command;
use std::time::{SystemTime, UNIX_EPOCH};

pub const DEFAULT_RELEASES_API_URL: &str =
    "https://api.github.com/repos/khavibadrian26/KideaOS-Beta/releases";
pub const FALLBACK_MANIFEST_URL: &str =
    "https://github.com/khavibadrian26/KideaOS-Beta/releases/download/v0.5.0-beta.1/images.json";

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct WriteJobRequest {
    pub source_path: PathBuf,
    pub is_xz: bool,
    pub expected_write_size: u64,
    pub expected_write_sha256: String,
    pub expected_identity: DeviceIdentity,
    pub live_device: DeviceCandidate,
    #[serde(default)]
    pub firstboot: Option<FirstbootConfig>,
    #[serde(default)]
    pub dry_run: bool,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct WriteJobResponse {
    pub ok: bool,
    pub dry_run: bool,
    pub bytes_written: u64,
    pub readback_sha256: String,
    pub firstboot_validated: bool,
    #[serde(default)]
    pub firstboot_written: bool,
    pub message: String,
}

fn curl_binary() -> &'static str {
    if cfg!(target_os = "windows") {
        r"C:\Windows\System32\curl.exe"
    } else {
        "curl"
    }
}

fn validate_https_url(url: &str) -> Result<(), String> {
    let trimmed = url.trim();
    if !trimmed.starts_with("https://") {
        return Err(format!("URL wajib menggunakan HTTPS: {trimmed:?}"));
    }
    if trimmed.chars().any(|c| c.is_whitespace() || c.is_control()) {
        return Err("URL mengandung karakter whitespace/kontrol tidak aman".to_string());
    }
    Ok(())
}

fn curl_get_text(url: &str, accept_github: bool) -> Result<String, String> {
    validate_https_url(url)?;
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
        "User-Agent: KideaImager/0.5.0",
    ]);
    if accept_github {
        cmd.args(["-H", "Accept: application/vnd.github+json"]);
    }
    cmd.arg(url);

    let out = cmd
        .output()
        .map_err(|e| format!("gagal menjalankan curl untuk {url}: {e}"))?;
    if !out.status.success() {
        let stderr = String::from_utf8_lossy(&out.stderr);
        return Err(format!(
            "unduhan HTTPS gagal (kode {:?}): {}",
            out.status.code(),
            stderr.trim()
        ));
    }
    String::from_utf8(out.stdout).map_err(|e| format!("respons bukan UTF-8 valid: {e}"))
}

fn curl_download_file(url: &str, dest: &Path) -> Result<(), String> {
    validate_https_url(url)?;
    if let Some(parent) = dest.parent() {
        fs::create_dir_all(parent)
            .map_err(|e| format!("gagal membuat direktori cache {}: {e}", parent.display()))?;
    }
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
            "User-Agent: KideaImager/0.5.0",
            "-o",
        ])
        .arg(dest)
        .arg(url)
        .output()
        .map_err(|e| format!("gagal menjalankan curl unduh image: {e}"))?;
    if !out.status.success() {
        let stderr = String::from_utf8_lossy(&out.stderr);
        return Err(format!(
            "gagal mengunduh image dari {url}: {}",
            stderr.trim()
        ));
    }
    Ok(())
}

/// Extracts the newest HTTPS `images.json` asset URL from GitHub Releases API JSON.
pub fn extract_manifest_url_from_releases_json(raw: &str) -> Option<String> {
    let parsed: Value = serde_json::from_str(raw).ok()?;
    let releases = parsed.as_array()?;
    for rel in releases {
        if rel.get("draft").and_then(Value::as_bool).unwrap_or(false) {
            continue;
        }
        if let Some(assets) = rel.get("assets").and_then(Value::as_array) {
            for asset in assets {
                let name = asset.get("name").and_then(Value::as_str).unwrap_or("");
                let url = asset
                    .get("browser_download_url")
                    .and_then(Value::as_str)
                    .unwrap_or("");
                if name == "images.json" && url.starts_with("https://") {
                    return Some(url.to_string());
                }
            }
        }
    }
    None
}

/// Fetches and strictly validates KideaOS `images.json` from an explicit URL,
/// the newest GitHub release (including prereleases), or the pinned fallback release.
pub fn fetch_official_manifest(override_url: Option<&str>) -> Result<ImagesManifest, String> {
    if let Some(custom) = override_url.map(str::trim).filter(|s| !s.is_empty()) {
        let raw = curl_get_text(custom, false)?;
        return parse_and_validate_manifest(&raw);
    }

    let resolved_url = curl_get_text(DEFAULT_RELEASES_API_URL, true)
        .ok()
        .and_then(|body| extract_manifest_url_from_releases_json(&body))
        .unwrap_or_else(|| FALLBACK_MANIFEST_URL.to_string());

    let raw = match curl_get_text(&resolved_url, false) {
        Ok(r) => r,
        Err(_) if resolved_url != FALLBACK_MANIFEST_URL => {
            curl_get_text(FALLBACK_MANIFEST_URL, false)?
        }
        Err(e) => return Err(e),
    };
    parse_and_validate_manifest(&raw)
}

pub fn default_imager_cache_dir() -> PathBuf {
    if let Ok(custom) = env::var("KIDEA_IMAGER_CACHE_DIR") {
        let trimmed = custom.trim();
        if !trimmed.is_empty() {
            return PathBuf::from(trimmed);
        }
    }
    if cfg!(target_os = "windows") {
        if let Ok(local) = env::var("LOCALAPPDATA") {
            return PathBuf::from(local).join("KideaImager").join("cache");
        }
    } else if cfg!(target_os = "macos") {
        if let Ok(home) = env::var("HOME") {
            return PathBuf::from(home)
                .join("Library")
                .join("Caches")
                .join("KideaImager");
        }
    } else if let Ok(home) = env::var("HOME") {
        return PathBuf::from(home).join(".cache").join("kidea-imager");
    }
    env::temp_dir().join("kidea-imager-cache")
}

fn sanitize_cache_filename(entry: &ImageEntry) -> String {
    let safe_id: String = entry
        .id
        .chars()
        .map(|c| {
            if c.is_ascii_alphanumeric() || matches!(c, '-' | '_') {
                c
            } else {
                '-'
            }
        })
        .collect();
    let short_sha = &entry.sha256[..entry.sha256.len().min(12)];
    let ext = if entry.url.ends_with(".img.xz") {
        "img.xz"
    } else if entry.url.ends_with(".iso") {
        "iso"
    } else if entry.url.ends_with(".vhdx.xz") {
        "vhdx.xz"
    } else {
        "img"
    };
    format!("{safe_id}-{short_sha}.{ext}")
}

/// Downloads an image from `images.json` into `cache_dir` (or reuses an already verified cache)
/// and verifies exact byte length + SHA-256 in pure Rust before returning its path.
pub fn download_and_verify_image(entry: &ImageEntry, cache_dir: &Path) -> Result<PathBuf, String> {
    validate_https_url(&entry.url)?;
    fs::create_dir_all(cache_dir)
        .map_err(|e| format!("gagal membuat folder cache {}: {e}", cache_dir.display()))?;

    let final_path = cache_dir.join(sanitize_cache_filename(entry));
    if let Ok(meta) = fs::metadata(&final_path) {
        if meta.len() == entry.size_bytes {
            if let Ok(mut f) = File::open(&final_path) {
                if let Ok((sz, sha)) = sha256_reader(&mut f) {
                    if sz == entry.size_bytes && sha == entry.sha256 {
                        return Ok(final_path);
                    }
                }
            }
        }
    }

    let part_path = cache_dir.join(format!("{}.part", sanitize_cache_filename(entry)));
    let _ = fs::remove_file(&part_path);
    curl_download_file(&entry.url, &part_path)?;

    let mut f = File::open(&part_path)
        .map_err(|e| format!("gagal membuka hasil unduhan {}: {e}", part_path.display()))?;
    let (sz, sha) = sha256_reader(&mut f)?;
    drop(f);

    if sz != entry.size_bytes {
        let _ = fs::remove_file(&part_path);
        return Err(format!(
            "ukuran berkas unduhan tidak cocok: diharapkan {} byte, diterima {} byte",
            entry.size_bytes, sz
        ));
    }
    if sha != entry.sha256 {
        let _ = fs::remove_file(&part_path);
        return Err(format!(
            "SHA-256 berkas unduhan tidak cocok: diharapkan {}, dihitung {}",
            entry.sha256, sha
        ));
    }

    if final_path.exists() {
        let _ = fs::remove_file(&final_path);
    }
    fs::rename(&part_path, &final_path)
        .map_err(|e| format!("gagal memindahkan cache ke {}: {e}", final_path.display()))?;
    Ok(final_path)
}

fn parse_bus_str(raw: &str, name_hint: &str) -> DeviceBus {
    let low = raw.trim().to_ascii_lowercase();
    if low.contains("usb") {
        return DeviceBus::Usb;
    }
    if low.contains("sd") || low.contains("mmc") || low.contains("secure digital") {
        return DeviceBus::Sd;
    }
    if low.contains("nvme") || low.contains("pci") || low.contains("apple fabric") {
        return DeviceBus::Nvme;
    }
    if low.contains("sata") || low.contains("ata") {
        return DeviceBus::Sata;
    }
    if low.contains("scsi") || low.contains("sas") {
        return DeviceBus::Scsi;
    }
    if low.contains("virtual") || low.contains("spaces") || low.contains("file backed") {
        return DeviceBus::Virtual;
    }
    if name_hint.starts_with("mmcblk") {
        return DeviceBus::Sd;
    }
    DeviceBus::Unknown
}

fn collect_string_array(val: Option<&Value>) -> Vec<String> {
    match val {
        Some(Value::Array(items)) => items
            .iter()
            .filter_map(Value::as_str)
            .map(str::trim)
            .filter(|s| !s.is_empty())
            .map(ToOwned::to_owned)
            .collect(),
        Some(Value::String(s)) if !s.trim().is_empty() => vec![s.trim().to_string()],
        _ => Vec::new(),
    }
}

/// Parses PowerShell `Get-Disk` JSON output (both single-object `{}` and array `[{}]`).
pub fn parse_windows_disks_json(raw: &str) -> Result<Vec<DeviceCandidate>, String> {
    let trimmed = raw.trim();
    if trimmed.is_empty() {
        return Ok(Vec::new());
    }
    let parsed: Value = serde_json::from_str(trimmed)
        .map_err(|e| format!("gagal mengurai JSON disk Windows: {e}"))?;
    let items: Vec<&Value> = match &parsed {
        Value::Array(arr) => arr.iter().collect(),
        Value::Object(_) => vec![&parsed],
        _ => return Err("format JSON disk Windows tidak dikenal".to_string()),
    };

    let mut out = Vec::with_capacity(items.len());
    for item in items {
        let Some(number) = item.get("Number").and_then(Value::as_u64) else {
            continue;
        };
        let bus_raw = item
            .get("BusType")
            .and_then(Value::as_str)
            .unwrap_or("Unknown");
        let bus = parse_bus_str(bus_raw, "");
        let model = item
            .get("FriendlyName")
            .and_then(Value::as_str)
            .unwrap_or("Disk Windows")
            .trim()
            .to_string();
        let serial = item
            .get("SerialNumber")
            .and_then(Value::as_str)
            .unwrap_or("")
            .trim()
            .to_string();
        let size_bytes = item.get("Size").and_then(Value::as_u64).unwrap_or(0);
        let is_system = item
            .get("IsSystem")
            .and_then(Value::as_bool)
            .unwrap_or(false);
        let is_boot = item
            .get("IsBoot")
            .and_then(Value::as_bool)
            .unwrap_or(false);
        let read_only = item
            .get("IsReadOnly")
            .and_then(Value::as_bool)
            .unwrap_or(false);
        let has_pagefile = item
            .get("HasPagefile")
            .and_then(Value::as_bool)
            .unwrap_or(false);
        let removable = item
            .get("Removable")
            .and_then(Value::as_bool)
            .unwrap_or(matches!(bus, DeviceBus::Usb | DeviceBus::Sd));
        let mount_points = collect_string_array(item.get("MountPoints"));

        out.push(DeviceCandidate {
            path: format!(r"\\.\PhysicalDrive{number}"),
            model,
            serial,
            size_bytes,
            bus,
            removable,
            read_only,
            is_system_disk: is_system,
            is_boot_disk: is_boot,
            has_swap_or_pagefile: has_pagefile,
            mount_points,
        });
    }
    Ok(out)
}

fn collect_lsblk_mounts_and_swap(node: &Value, mounts: &mut Vec<String>, has_swap: &mut bool) {
    if let Some(fstype) = node.get("fstype").and_then(Value::as_str) {
        if fstype.eq_ignore_ascii_case("swap") {
            *has_swap = true;
        }
    }
    for key in ["mountpoints", "mountpoint"] {
        for mp in collect_string_array(node.get(key)) {
            if mp.eq_ignore_ascii_case("[SWAP]") {
                *has_swap = true;
            } else if !mounts.contains(&mp) {
                mounts.push(mp);
            }
        }
    }
    if let Some(children) = node.get("children").and_then(Value::as_array) {
        for child in children {
            collect_lsblk_mounts_and_swap(child, mounts, has_swap);
        }
    }
}

/// Parses `lsblk -J -b -o PATH,NAME,MODEL,SERIAL,SIZE,TRAN,RM,RO,TYPE,MOUNTPOINTS,FSTYPE` JSON output.
pub fn parse_linux_lsblk_json(raw: &str) -> Result<Vec<DeviceCandidate>, String> {
    let parsed: Value = serde_json::from_str(raw.trim())
        .map_err(|e| format!("gagal mengurai JSON lsblk Linux: {e}"))?;
    let Some(devs) = parsed.get("blockdevices").and_then(Value::as_array) else {
        return Ok(Vec::new());
    };
    let mut out = Vec::new();
    for dev in devs {
        let dev_type = dev.get("type").and_then(Value::as_str).unwrap_or("");
        if dev_type != "disk" {
            continue;
        }
        let name = dev.get("name").and_then(Value::as_str).unwrap_or("");
        if name.starts_with("loop") || name.starts_with("ram") || name.starts_with("zram") {
            continue;
        }
        let path = dev
            .get("path")
            .and_then(Value::as_str)
            .map(ToOwned::to_owned)
            .unwrap_or_else(|| format!("/dev/{name}"));
        let tran = dev.get("tran").and_then(Value::as_str).unwrap_or("");
        let bus = parse_bus_str(tran, name);
        let model = dev
            .get("model")
            .and_then(Value::as_str)
            .unwrap_or(name)
            .trim()
            .to_string();
        let serial = dev
            .get("serial")
            .and_then(Value::as_str)
            .unwrap_or("")
            .trim()
            .to_string();
        let size_bytes = dev
            .get("size")
            .and_then(|v| {
                v.as_u64()
                    .or_else(|| v.as_str().and_then(|s| s.parse::<u64>().ok()))
            })
            .unwrap_or(0);
        let removable = dev
            .get("rm")
            .and_then(|v| v.as_bool().or_else(|| v.as_u64().map(|n| n != 0)))
            .unwrap_or(false);
        let read_only = dev
            .get("ro")
            .and_then(|v| v.as_bool().or_else(|| v.as_u64().map(|n| n != 0)))
            .unwrap_or(false);

        let mut mount_points = Vec::new();
        let mut has_swap = false;
        collect_lsblk_mounts_and_swap(dev, &mut mount_points, &mut has_swap);

        let is_system_disk = mount_points
            .iter()
            .any(|mp| matches!(mp.as_str(), "/" | "/usr" | "/var"));
        let is_boot_disk = mount_points
            .iter()
            .any(|mp| matches!(mp.as_str(), "/boot" | "/boot/efi"));

        out.push(DeviceCandidate {
            path,
            model,
            serial,
            size_bytes,
            bus,
            removable,
            read_only,
            is_system_disk,
            is_boot_disk,
            has_swap_or_pagefile: has_swap,
            mount_points,
        });
    }
    Ok(out)
}

/// Parses JSON dictionaries converted from `diskutil info -plist /dev/diskN | plutil -convert json -o - -`.
pub fn parse_macos_diskutil_infos(infos: &[Value]) -> Result<Vec<DeviceCandidate>, String> {
    let mut out = Vec::new();
    for info in infos {
        let Some(dev_node) = info.get("DeviceNode").and_then(Value::as_str) else {
            continue;
        };
        let is_whole = info
            .get("WholeDisk")
            .and_then(Value::as_bool)
            .unwrap_or(true);
        if !is_whole {
            continue;
        }
        let raw_path = if dev_node.starts_with("/dev/disk") {
            dev_node.replacen("/dev/disk", "/dev/rdisk", 1)
        } else {
            dev_node.to_string()
        };
        let bus_proto = info
            .get("BusProtocol")
            .and_then(Value::as_str)
            .unwrap_or("");
        let bus = parse_bus_str(bus_proto, "");
        let internal = info
            .get("Internal")
            .and_then(Value::as_bool)
            .unwrap_or(true);
        let removable_flag = info
            .get("RemovableMedia")
            .and_then(Value::as_bool)
            .or_else(|| {
                info.get("RemovableMediaOrExternalDevice")
                    .and_then(Value::as_bool)
            })
            .unwrap_or(false);
        let removable = !internal && (removable_flag || matches!(bus, DeviceBus::Usb | DeviceBus::Sd));
        let writable = info
            .get("WritableMedia")
            .and_then(Value::as_bool)
            .or_else(|| info.get("Writable").and_then(Value::as_bool))
            .unwrap_or(true);
        let size_bytes = info
            .get("TotalSize")
            .and_then(Value::as_u64)
            .or_else(|| info.get("Size").and_then(Value::as_u64))
            .unwrap_or(0);
        let model = info
            .get("MediaName")
            .and_then(Value::as_str)
            .or_else(|| info.get("IORegistryEntryName").and_then(Value::as_str))
            .unwrap_or(dev_node)
            .trim()
            .to_string();
        let serial = info
            .get("DeviceSerialNumber")
            .and_then(Value::as_str)
            .unwrap_or("")
            .trim()
            .to_string();
        let mut mount_points = collect_string_array(info.get("MountPoints"));
        if let Some(mp) = info
            .get("MountPoint")
            .and_then(Value::as_str)
            .filter(|s| !s.is_empty())
        {
            if !mount_points.iter().any(|m| m == mp) {
                mount_points.push(mp.to_string());
            }
        }
        let is_system_disk = internal
            || mount_points.iter().any(|mp| {
                mp == "/" || mp == "/System" || mp.starts_with("/System/Volumes/")
            });
        let is_boot_disk = internal
            || mount_points
                .iter()
                .any(|mp| mp.contains("Preboot") || mp.contains("EFI"));
        let has_swap = mount_points.iter().any(|mp| mp.contains("/System/Volumes/VM"));

        out.push(DeviceCandidate {
            path: raw_path,
            model,
            serial,
            size_bytes,
            bus,
            removable,
            read_only: !writable,
            is_system_disk,
            is_boot_disk,
            has_swap_or_pagefile: has_swap,
            mount_points,
        });
    }
    Ok(out)
}

#[cfg(target_os = "windows")]
pub fn enumerate_host_devices() -> Result<Vec<DeviceCandidate>, String> {
    let ps_script = r#"
$ErrorActionPreference = 'Stop'
$sysDrive = ($env:SystemDrive).TrimEnd('\')
$pageDrives = @()
try {
  $pageDrives = @(Get-CimInstance Win32_PageFileUsage -ErrorAction SilentlyContinue | ForEach-Object { $_.Name.Substring(0,2) })
} catch {}
$disks = Get-Disk | Sort-Object Number | ForEach-Object {
  $d = $_
  $mounts = @()
  try {
    $parts = Get-Partition -DiskNumber $d.Number -ErrorAction SilentlyContinue
    foreach ($p in $parts) {
      if ($p.DriveLetter) { $mounts += ($p.DriveLetter.ToString() + ':\') }
    }
  } catch {}
  $hasSysMount = $false
  $hasPage = $false
  foreach ($m in $mounts) {
    if ($m.TrimEnd('\').ToUpperInvariant() -eq $sysDrive.ToUpperInvariant()) { $hasSysMount = $true }
    if ($pageDrives -contains $m.TrimEnd('\')) { $hasPage = $true }
  }
  $bus = [string]$d.BusType
  $isRemovable = ($bus -in @('USB','SD','MMC'))
  [PSCustomObject]@{
    Number       = [uint64]$d.Number
    FriendlyName = [string]$d.FriendlyName
    SerialNumber = [string]$d.SerialNumber
    Size         = [uint64]$d.Size
    BusType      = $bus
    IsSystem     = [bool]($d.IsSystem -or $hasSysMount)
    IsBoot       = [bool]$d.IsBoot
    IsReadOnly   = [bool]$d.IsReadOnly
    HasPagefile  = [bool]$hasPage
    Removable    = [bool]$isRemovable
    MountPoints  = @($mounts)
  }
}
if ($null -eq $disks) { '[]' } else { $disks | ConvertTo-Json -Depth 4 -Compress }
"#;
    let out = Command::new("powershell.exe")
        .args(["-NoProfile", "-NonInteractive", "-Command", ps_script])
        .output()
        .map_err(|e| format!("gagal menjalankan PowerShell Get-Disk: {e}"))?;
    if !out.status.success() {
        let stderr = String::from_utf8_lossy(&out.stderr);
        return Err(format!("Get-Disk gagal: {}", stderr.trim()));
    }
    let stdout = String::from_utf8_lossy(&out.stdout);
    parse_windows_disks_json(&stdout)
}

#[cfg(target_os = "linux")]
pub fn enumerate_host_devices() -> Result<Vec<DeviceCandidate>, String> {
    let out = Command::new("lsblk")
        .args([
            "-J",
            "-b",
            "-o",
            "PATH,NAME,MODEL,SERIAL,SIZE,TRAN,RM,RO,TYPE,MOUNTPOINTS,FSTYPE",
        ])
        .output()
        .map_err(|e| format!("gagal menjalankan lsblk: {e}"))?;
    if !out.status.success() {
        let stderr = String::from_utf8_lossy(&out.stderr);
        return Err(format!("lsblk gagal: {}", stderr.trim()));
    }
    let stdout = String::from_utf8_lossy(&out.stdout);
    parse_linux_lsblk_json(&stdout)
}

#[cfg(target_os = "macos")]
pub fn enumerate_host_devices() -> Result<Vec<DeviceCandidate>, String> {
    let list_out = Command::new("diskutil")
        .args(["list", "-plist", "physical"])
        .output()
        .map_err(|e| format!("gagal menjalankan diskutil list: {e}"))?;
    if !list_out.status.success() {
        return Err("diskutil list gagal".to_string());
    }
    let json_list = plist_bytes_to_json(&list_out.stdout)?;
    let whole_disks = json_list
        .get("WholeDisks")
        .and_then(Value::as_array)
        .cloned()
        .unwrap_or_default();

    let mut infos = Vec::new();
    for disk_id in whole_disks.iter().filter_map(Value::as_str) {
        let dev_path = format!("/dev/{disk_id}");
        if let Ok(info_out) = Command::new("diskutil")
            .args(["info", "-plist", &dev_path])
            .output()
        {
            if info_out.status.success() {
                if let Ok(val) = plist_bytes_to_json(&info_out.stdout) {
                    infos.push(val);
                }
            }
        }
    }
    parse_macos_diskutil_infos(&infos)
}

#[cfg(target_os = "macos")]
fn plist_bytes_to_json(plist_bytes: &[u8]) -> Result<Value, String> {
    use std::process::Stdio;
    let mut child = Command::new("/usr/bin/plutil")
        .args(["-convert", "json", "-o", "-", "-"])
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .map_err(|e| format!("gagal menjalankan plutil: {e}"))?;
    if let Some(mut stdin) = child.stdin.take() {
        stdin
            .write_all(plist_bytes)
            .map_err(|e| format!("gagal mengirim plist ke plutil: {e}"))?;
    }
    let out = child
        .wait_with_output()
        .map_err(|e| format!("gagal menunggu plutil: {e}"))?;
    if !out.status.success() {
        return Err("plutil gagal mengonversi plist ke JSON".to_string());
    }
    serde_json::from_slice(&out.stdout).map_err(|e| format!("JSON plutil tidak valid: {e}"))
}

#[cfg(not(any(target_os = "windows", target_os = "linux", target_os = "macos")))]
pub fn enumerate_host_devices() -> Result<Vec<DeviceCandidate>, String> {
    Err("enumerasi disk belum didukung pada sistem operasi ini".to_string())
}

/// Returns ONLY provably safe removable/external flash targets (host system disks are ALWAYS excluded).
pub fn list_safe_removable_devices(
    required_bytes: Option<u64>,
) -> Result<Vec<DeviceCandidate>, String> {
    let all = enumerate_host_devices()?;
    Ok(filter_flashable_devices(&all, required_bytes))
}

/// Overwrites a sensitive file with zero bytes, syncs, and removes it unconditionally.
pub fn scrub_and_remove_file(path: &Path) {
    if !path.exists() {
        return;
    }
    if let Ok(meta) = fs::metadata(path) {
        let len = meta.len() as usize;
        if len > 0 {
            if let Ok(mut f) = OpenOptions::new().write(true).open(path) {
                let zeros = vec![0u8; len.min(1024 * 1024)];
                let mut remaining = len;
                while remaining > 0 {
                    let chunk = remaining.min(zeros.len());
                    if f.write_all(&zeros[..chunk]).is_err() {
                        break;
                    }
                    remaining -= chunk;
                }
                let _ = f.sync_all();
            }
        }
    }
    let _ = fs::remove_file(path);
}

/// Locates the bundled `kidea-imager-writer` sidecar binary.
pub fn locate_writer_binary() -> Result<PathBuf, String> {
    if let Ok(custom) = env::var("KIDEA_IMAGER_WRITER_BIN") {
        let p = PathBuf::from(custom.trim());
        if p.is_file() {
            return Ok(p);
        }
    }

    let ext = if cfg!(target_os = "windows") {
        ".exe"
    } else {
        ""
    };
    let exact_name = format!("kidea-imager-writer{ext}");

    if let Ok(exe) = env::current_exe() {
        if let Some(dir) = exe.parent() {
            let direct = dir.join(&exact_name);
            if direct.is_file() {
                return Ok(direct);
            }
            if let Ok(entries) = fs::read_dir(dir) {
                for ent in entries.flatten() {
                    let fname = ent.file_name();
                    let s = fname.to_string_lossy();
                    if s.starts_with("kidea-imager-writer-")
                        && s.ends_with(ext)
                        && ent.path().is_file()
                    {
                        return Ok(ent.path());
                    }
                }
            }
            // Dev fallback: imager/src-tauri/target/... -> imager/target/{release,debug}
            for ancestor in dir.ancestors().take(5) {
                for profile in ["release", "debug"] {
                    let cand = ancestor.join("target").join(profile).join(&exact_name);
                    if cand.is_file() {
                        return Ok(cand);
                    }
                }
            }
        }
    }

    Err(format!(
        "binary helper {exact_name} tidak ditemukan; jalankan scripts/stage-tauri-sidecar.py atau set KIDEA_IMAGER_WRITER_BIN"
    ))
}

/// Prepares an already-validated removable block device for raw writing by unmounting partitions.
/// MUST ONLY be called AFTER `verify_target_identity` passes inside the elevated writer helper.
pub fn prepare_target_for_raw_write(dev: &DeviceCandidate) -> Result<(), String> {
    #[cfg(target_os = "macos")]
    {
        let bsd_disk = dev.path.replacen("/dev/rdisk", "/dev/disk", 1);
        let out = Command::new("diskutil")
            .args(["unmountDisk", &bsd_disk])
            .output()
            .map_err(|e| format!("gagal menjalankan diskutil unmountDisk: {e}"))?;
        if !out.status.success() {
            let stderr = String::from_utf8_lossy(&out.stderr);
            return Err(format!("diskutil unmountDisk gagal: {}", stderr.trim()));
        }
    }

    #[cfg(target_os = "linux")]
    {
        for mp in &dev.mount_points {
            let _ = Command::new("umount").arg(mp).output();
        }
    }

    #[cfg(target_os = "windows")]
    {
        if let Some(num_str) = dev.path.strip_prefix(r"\\.\PhysicalDrive") {
            if let Ok(disk_num) = num_str.parse::<u32>() {
                let ps = format!(
                    "$ErrorActionPreference='SilentlyContinue'; \
                     Get-Partition -DiskNumber {disk_num} | Where-Object {{ $_.DriveLetter }} | ForEach-Object {{ \
                       $dl = $_.DriveLetter; \
                       Remove-PartitionAccessPath -DiskNumber {disk_num} -PartitionNumber $_.PartitionNumber -AccessPath ($dl + ':\\') -ErrorAction SilentlyContinue \
                     }}; \
                     Clear-Disk -Number {disk_num} -RemoveData -RemoveOEM -Confirm:$false -ErrorAction SilentlyContinue"
                );
                let _ = Command::new("powershell.exe")
                    .args(["-NoProfile", "-NonInteractive", "-Command", &ps])
                    .output();
            }
        }
    }

    #[cfg(not(any(target_os = "windows", target_os = "linux", target_os = "macos")))]
    let _ = dev;

    Ok(())
}

/// Best-effort write of validated `kidea-firstboot.json` onto an already-mounted `KIDEA-BOOT` volume.
pub fn try_write_firstboot_to_mounted_boot(cfg: &FirstbootConfig) -> Result<bool, String> {
    let payload = serialize_validated_firstboot(cfg)?;

    #[cfg(target_os = "macos")]
    {
        let boot_dir = Path::new("/Volumes/KIDEA-BOOT");
        if boot_dir.is_dir() {
            let dst = boot_dir.join("kidea-firstboot.json");
            fs::write(&dst, payload)
                .map_err(|e| format!("gagal menulis {}: {e}", dst.display()))?;
            return Ok(true);
        }
    }

    #[cfg(target_os = "linux")]
    {
        let user = env::var("SUDO_USER")
            .or_else(|_| env::var("USER"))
            .unwrap_or_default();
        let candidates = [
            PathBuf::from("/media/KIDEA-BOOT"),
            PathBuf::from(format!("/media/{user}/KIDEA-BOOT")),
            PathBuf::from(format!("/run/media/{user}/KIDEA-BOOT")),
        ];
        for dir in candidates {
            if dir.is_dir() {
                let dst = dir.join("kidea-firstboot.json");
                fs::write(&dst, payload)
                    .map_err(|e| format!("gagal menulis {}: {e}", dst.display()))?;
                return Ok(true);
            }
        }
    }

    #[cfg(target_os = "windows")]
    {
        let ps = "$v = Get-Volume -FileSystemLabel 'KIDEA-BOOT' -ErrorAction SilentlyContinue | Select-Object -First 1; if ($v -and $v.DriveLetter) { $v.DriveLetter }";
        if let Ok(out) = Command::new("powershell.exe")
            .args(["-NoProfile", "-NonInteractive", "-Command", ps])
            .output()
        {
            let letter = String::from_utf8_lossy(&out.stdout).trim().to_string();
            if letter.len() == 1 && letter.chars().all(|c| c.is_ascii_alphabetic()) {
                let dst = PathBuf::from(format!("{letter}:\\kidea-firstboot.json"));
                fs::write(&dst, payload)
                    .map_err(|e| format!("gagal menulis {}: {e}", dst.display()))?;
                return Ok(true);
            }
        }
    }

    #[cfg(not(any(target_os = "windows", target_os = "linux", target_os = "macos")))]
    let _ = payload;

    Ok(false)
}

#[cfg(target_os = "macos")]
fn posix_shell_quote(s: &str) -> String {
    format!("'{}'", s.replace('\'', "'\\''"))
}

#[cfg(target_os = "windows")]
fn ps_single_quote(s: &str) -> String {
    format!("'{}'", s.replace('\'', "''"))
}

fn spawn_writer_process(
    writer_bin: &Path,
    job_path: &Path,
    result_path: &Path,
    elevate: bool,
) -> Result<(), String> {
    if !elevate {
        let out = Command::new(writer_bin)
            .args(["--run-job"])
            .arg(job_path)
            .arg("--result-out")
            .arg(result_path)
            .output()
            .map_err(|e| format!("gagal menjalankan kidea-imager-writer: {e}"))?;
        if !out.status.success() && !result_path.is_file() {
            let stderr = String::from_utf8_lossy(&out.stderr);
            return Err(format!("kidea-imager-writer gagal: {}", stderr.trim()));
        }
        return Ok(());
    }

    #[cfg(target_os = "windows")]
    {
        let script = format!(
            "$p = Start-Process -FilePath {bin} -ArgumentList @('--run-job', {job}, '--result-out', {res}) -Verb RunAs -Wait -PassThru; exit $p.ExitCode",
            bin = ps_single_quote(&writer_bin.to_string_lossy()),
            job = ps_single_quote(&job_path.to_string_lossy()),
            res = ps_single_quote(&result_path.to_string_lossy()),
        );
        let out = Command::new("powershell.exe")
            .args(["-NoProfile", "-NonInteractive", "-Command", &script])
            .output()
            .map_err(|e| format!("gagal meminta elevasi UAC Windows: {e}"))?;
        if !out.status.success() && !result_path.is_file() {
            let stderr = String::from_utf8_lossy(&out.stderr);
            return Err(format!(
                "elevasi administrator dibatalkan atau gagal: {}",
                stderr.trim()
            ));
        }
        Ok(())
    }

    #[cfg(target_os = "macos")]
    {
        let shell_cmd = format!(
            "{} --run-job {} --result-out {}",
            posix_shell_quote(&writer_bin.to_string_lossy()),
            posix_shell_quote(&job_path.to_string_lossy()),
            posix_shell_quote(&result_path.to_string_lossy()),
        );
        let apple_escaped = shell_cmd.replace('\\', "\\\\").replace('"', "\\\"");
        let osa = format!("do shell script \"{apple_escaped}\" with administrator privileges");
        let out = Command::new("/usr/bin/osascript")
            .args(["-e", &osa])
            .output()
            .map_err(|e| format!("gagal meminta elevasi administrator macOS: {e}"))?;
        if !out.status.success() && !result_path.is_file() {
            let stderr = String::from_utf8_lossy(&out.stderr);
            return Err(format!(
                "elevasi macOS dibatalkan atau gagal: {}",
                stderr.trim()
            ));
        }
        Ok(())
    }

    #[cfg(target_os = "linux")]
    {
        let out = Command::new("pkexec")
            .arg(writer_bin)
            .arg("--run-job")
            .arg(job_path)
            .arg("--result-out")
            .arg(result_path)
            .output()
            .map_err(|e| format!("gagal menjalankan pkexec: {e}"))?;
        if !out.status.success() && !result_path.is_file() {
            let stderr = String::from_utf8_lossy(&out.stderr);
            return Err(format!(
                "elevasi pkexec dibatalkan atau gagal: {}",
                stderr.trim()
            ));
        }
        Ok(())
    }

    #[cfg(not(any(target_os = "windows", target_os = "linux", target_os = "macos")))]
    {
        let _ = (writer_bin, job_path, result_path);
        Err("elevasi tidak didukung pada sistem operasi ini".to_string())
    }
}

/// End-to-end orchestrator called by the unprivileged Tauri UI:
/// re-probes removable devices, validates target identity & firstboot config,
/// downloads + SHA-256-verifies the image (when `!dry_run`), invokes `kidea-imager-writer`
/// with OS elevation, scrubs temporary `job.json`, and returns `WriteJobResponse`.
pub fn flash_manifest_image(
    entry: &ImageEntry,
    target: &DeviceIdentity,
    firstboot: Option<FirstbootConfig>,
    dry_run: bool,
) -> Result<WriteJobResponse, String> {
    if !entry.is_flashable() {
        return Err(format!(
            "artefak {} ({}) bukan image boot yang dapat ditulis ke media USB/SD",
            entry.id, entry.kind
        ));
    }

    let live_devices = enumerate_host_devices()?;
    let live_device = live_devices
        .into_iter()
        .find(|d| d.path == target.path)
        .ok_or_else(|| {
            format!(
                "perangkat {} tidak lagi terdeteksi (kemungkinan USB dicabut)",
                target.path
            )
        })?;
    verify_target_identity(target, &live_device, entry.target_write_size())?;

    if let Some(fb) = &firstboot {
        let _ = serialize_validated_firstboot(fb)?;
    }

    let source_path = if dry_run {
        PathBuf::from("dry-run-simulated.img")
    } else {
        download_and_verify_image(entry, &default_imager_cache_dir())?
    };

    let writer_bin = locate_writer_binary()?;
    let stamp = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|d| d.as_nanos())
        .unwrap_or(0);
    let work_dir = env::temp_dir().join(format!("kidea-imager-job-{}-{stamp}", std::process::id()));
    fs::create_dir_all(&work_dir)
        .map_err(|e| format!("gagal membuat direktori kerja sementara: {e}"))?;
    let job_path = work_dir.join("job.json");
    let result_path = work_dir.join("result.json");

    let req = WriteJobRequest {
        source_path,
        is_xz: entry.format.ends_with(".xz") || entry.url.ends_with(".xz"),
        expected_write_size: entry.target_write_size(),
        expected_write_sha256: entry.target_write_sha256().to_string(),
        expected_identity: target.clone(),
        live_device,
        firstboot,
        dry_run,
    };

    let serialized = serde_json::to_string_pretty(&req)
        .map_err(|e| format!("gagal serialisasi job.json: {e}"))?;
    fs::write(&job_path, serialized)
        .map_err(|e| format!("gagal menulis job.json sementara: {e}"))?;
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        let _ = fs::set_permissions(&job_path, fs::Permissions::from_mode(0o600));
    }

    let spawn_res = spawn_writer_process(&writer_bin, &job_path, &result_path, !dry_run);
    // Unconditionally scrub job.json (may contain Wi-Fi passphrase in firstboot)
    scrub_and_remove_file(&job_path);

    let outcome = match spawn_res {
        Ok(()) => {
            let raw = fs::read_to_string(&result_path).map_err(|e| {
                format!("gagal membaca respons helper {}: {e}", result_path.display())
            })?;
            let resp: WriteJobResponse = serde_json::from_str(&raw)
                .map_err(|e| format!("respons JSON helper tidak valid: {e}"))?;
            if resp.ok {
                Ok(resp)
            } else {
                Err(resp.message)
            }
        }
        Err(err) => Err(err),
    };

    let _ = fs::remove_file(&result_path);
    let _ = fs::remove_dir(&work_dir);
    outcome
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn parses_windows_single_and_array_json_and_blocks_system_disk() {
        let single_sys = r#"{
            "Number": 0,
            "FriendlyName": "Samsung NVMe SSD 990",
            "SerialNumber": "WIN-SYS-0",
            "Size": 512110190592,
            "BusType": "NVMe",
            "IsSystem": true,
            "IsBoot": true,
            "IsReadOnly": false,
            "HasPagefile": true,
            "Removable": false,
            "MountPoints": ["C:\\"]
        }"#;
        let parsed_single = parse_windows_disks_json(single_sys).expect("single disk object");
        assert_eq!(parsed_single.len(), 1);
        assert_eq!(parsed_single[0].path, r"\\.\PhysicalDrive0");
        assert!(filter_flashable_devices(&parsed_single, None).is_empty());

        let multi = r#"[
            {
                "Number": 0,
                "FriendlyName": "Samsung NVMe",
                "SerialNumber": "SYS0",
                "Size": 512110190592,
                "BusType": "NVMe",
                "IsSystem": true,
                "IsBoot": true,
                "IsReadOnly": false,
                "HasPagefile": true,
                "Removable": false,
                "MountPoints": ["C:\\"]
            },
            {
                "Number": 1,
                "FriendlyName": "SanDisk Extreme USB 3.2",
                "SerialNumber": "USB-001",
                "Size": 64000000000,
                "BusType": "USB",
                "IsSystem": false,
                "IsBoot": false,
                "IsReadOnly": false,
                "HasPagefile": false,
                "Removable": true,
                "MountPoints": ["E:\\"]
            }
        ]"#;
        let parsed_multi = parse_windows_disks_json(multi).expect("multi disk array");
        let safe = filter_flashable_devices(&parsed_multi, Some(2 * 1024 * 1024 * 1024));
        assert_eq!(safe.len(), 1);
        assert_eq!(safe[0].path, r"\\.\PhysicalDrive1");
        assert_eq!(safe[0].bus, DeviceBus::Usb);
    }

    #[test]
    fn parses_linux_lsblk_nested_children_and_blocks_root_and_swap() {
        let lsblk = r#"{
            "blockdevices": [
                {
                    "path": "/dev/nvme0n1",
                    "name": "nvme0n1",
                    "model": "WD_BLACK SN770",
                    "serial": "LNX-SYS",
                    "size": 1000204886016,
                    "tran": "nvme",
                    "rm": false,
                    "ro": false,
                    "type": "disk",
                    "children": [
                        { "name": "nvme0n1p1", "fstype": "vfat", "mountpoints": ["/boot/efi"] },
                        { "name": "nvme0n1p2", "fstype": "ext4", "mountpoints": ["/"] },
                        { "name": "nvme0n1p3", "fstype": "swap", "mountpoints": ["[SWAP]"] }
                    ]
                },
                {
                    "path": "/dev/sdb",
                    "name": "sdb",
                    "model": "UGREEN USB SSD",
                    "serial": "LNX-USB-1",
                    "size": 256060514304,
                    "tran": "usb",
                    "rm": false,
                    "ro": false,
                    "type": "disk",
                    "children": [
                        { "name": "sdb1", "fstype": "vfat", "mountpoints": ["/media/user/USB"] }
                    ]
                }
            ]
        }"#;
        let parsed = parse_linux_lsblk_json(lsblk).expect("lsblk json");
        assert_eq!(parsed.len(), 2);
        assert!(parsed[0].is_system_disk && parsed[0].is_boot_disk && parsed[0].has_swap_or_pagefile);

        let safe = filter_flashable_devices(&parsed, Some(4 * 1024 * 1024 * 1024));
        assert_eq!(safe.len(), 1);
        assert_eq!(safe[0].path, "/dev/sdb");
    }

    #[test]
    fn parses_macos_diskutil_and_blocks_internal_apple_ssd() {
        let infos = vec![
            serde_json::json!({
                "DeviceNode": "/dev/disk0",
                "WholeDisk": true,
                "BusProtocol": "Apple Fabric",
                "Internal": true,
                "RemovableMedia": false,
                "WritableMedia": true,
                "TotalSize": 500277792768u64,
                "MediaName": "APPLE SSD AP0512Z",
                "MountPoints": ["/System/Volumes/Data"]
            }),
            serde_json::json!({
                "DeviceNode": "/dev/disk2",
                "WholeDisk": true,
                "BusProtocol": "USB",
                "Internal": false,
                "RemovableMedia": true,
                "WritableMedia": true,
                "TotalSize": 64000000000u64,
                "MediaName": "Kingston DataTraveler",
                "DeviceSerialNumber": "MAC-USB-2",
                "MountPoints": ["/Volumes/UNTITLED"]
            }),
        ];
        let parsed = parse_macos_diskutil_infos(&infos).expect("macos diskutil");
        let safe = filter_flashable_devices(&parsed, Some(2 * 1024 * 1024 * 1024));
        assert_eq!(safe.len(), 1);
        assert_eq!(safe[0].path, "/dev/rdisk2");
        assert_eq!(safe[0].bus, DeviceBus::Usb);
    }

    #[test]
    fn extracts_images_json_from_github_releases_and_scrubs_temp_file() {
        let releases = r#"[
            {"draft": true, "assets": [{"name": "images.json", "browser_download_url": "https://example.com/draft.json"}]},
            {"draft": false, "prerelease": true, "assets": [
                {"name": "SHA256SUMS", "browser_download_url": "https://github.com/a/b/SHA256SUMS"},
                {"name": "images.json", "browser_download_url": "https://github.com/khavibadrian26/KideaOS-Beta/releases/download/v0.5.0-beta.1/images.json"}
            ]}
        ]"#;
        let url = extract_manifest_url_from_releases_json(releases).expect("manifest url");
        assert!(url.ends_with("/v0.5.0-beta.1/images.json"));

        let tmp = env::temp_dir().join(format!("kidea-imager-scrub-{}.json", std::process::id()));
        fs::write(&tmp, b"{\"wifiPassword\":\"super-secret-123\"}").unwrap();
        assert!(tmp.exists());
        scrub_and_remove_file(&tmp);
        assert!(!tmp.exists());
    }
}
