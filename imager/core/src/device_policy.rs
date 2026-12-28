// SPDX-License-Identifier: Apache-2.0

//! Hard backend safety policy guaranteeing host system disks are NEVER offered or written.

use serde::{Deserialize, Serialize};

/// Minimum target media size (512 MiB) allowed for flashing KideaOS images.
pub const MIN_FLASHABLE_BYTES: u64 = 512 * 1024 * 1024;

#[derive(Debug, Clone, Copy, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "kebab-case")]
pub enum DeviceBus {
    Usb,
    Sd,
    Sata,
    Nvme,
    Scsi,
    Virtual,
    Unknown,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub struct DeviceCandidate {
    /// OS raw block device path (e.g. `\\.\PhysicalDrive1`, `/dev/rdisk2`, `/dev/sdb`).
    pub path: String,
    pub model: String,
    #[serde(default)]
    pub serial: String,
    pub size_bytes: u64,
    pub bus: DeviceBus,
    pub removable: bool,
    pub read_only: bool,
    /// True if OS reports this disk holds the active OS/system volume.
    pub is_system_disk: bool,
    /// True if OS reports this disk holds EFI/boot/recovery partitions for the host OS.
    pub is_boot_disk: bool,
    /// True if OS reports this disk holds host swap or pagefile.
    pub has_swap_or_pagefile: bool,
    /// Active mount points belonging to partitions on this disk.
    #[serde(default)]
    pub mount_points: Vec<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub struct DeviceIdentity {
    pub path: String,
    pub model: String,
    pub serial: String,
    pub size_bytes: u64,
}

impl From<&DeviceCandidate> for DeviceIdentity {
    fn from(d: &DeviceCandidate) -> Self {
        Self {
            path: d.path.clone(),
            model: d.model.clone(),
            serial: d.serial.clone(),
            size_bytes: d.size_bytes,
        }
    }
}

fn is_host_system_mount(mp: &str) -> bool {
    let trimmed = mp.trim();
    if trimmed.is_empty() {
        return false;
    }
    let lower = trimmed.to_ascii_lowercase();
    // Linux/Unix system roots & critical mounts
    if matches!(
        trimmed,
        "/" | "/boot" | "/boot/efi" | "/home" | "/usr" | "/var" | "/etc" | "/opt" | "/nix"
    ) {
        return true;
    }
    // macOS system volumes
    if trimmed == "/System"
        || trimmed.starts_with("/System/")
        || trimmed == "/Library"
        || trimmed == "/Applications"
        || trimmed == "/Users"
    {
        return true;
    }
    // Windows system drive roots (C:, C:\, or any Windows directory path)
    if lower == "c:" || lower == "c:\\" || lower == "c:/" || lower.starts_with("c:\\windows") {
        return true;
    }
    false
}

/// Evaluates all mandatory safety rules for a single candidate block device.
/// Returns `Ok(())` only if the device is provably a removable external flash target
/// and NOT a host system disk.
pub fn evaluate_device_safety(dev: &DeviceCandidate, required_write_bytes: Option<u64>) -> Result<(), String> {
    if dev.path.trim().is_empty() {
        return Err("path perangkat kosong".to_string());
    }
    if dev.is_system_disk {
        return Err(format!("ditolak: {} adalah disk sistem host", dev.path));
    }
    if dev.is_boot_disk {
        return Err(format!("ditolak: {} adalah disk boot/EFI host", dev.path));
    }
    if dev.has_swap_or_pagefile {
        return Err(format!("ditolak: {} memuat swap/pagefile host", dev.path));
    }
    if dev.read_only {
        return Err(format!("ditolak: {} bersifat hanya-baca (read-only)", dev.path));
    }
    for mp in &dev.mount_points {
        if is_host_system_mount(mp) {
            return Err(format!(
                "ditolak: {} memuat mount sistem host ({})",
                dev.path, mp
            ));
        }
    }
    // Only allow removable media OR external USB/SD enclosures (never internal SATA/NVMe/Virtual disks).
    let bus_allowed = matches!(dev.bus, DeviceBus::Usb | DeviceBus::Sd);
    if !dev.removable && !bus_allowed {
        return Err(format!(
            "ditolak: {} bukan media removable/USB/SD (bus={:?})",
            dev.path, dev.bus
        ));
    }
    if matches!(dev.bus, DeviceBus::Nvme | DeviceBus::Sata | DeviceBus::Virtual) && !dev.removable {
        return Err(format!(
            "ditolak: disk internal {:?} ({}) tidak diizinkan sebagai target flash",
            dev.bus, dev.path
        ));
    }
    if dev.size_bytes < MIN_FLASHABLE_BYTES {
        return Err(format!(
            "ditolak: kapasitas {} terlalu kecil ({} byte < 512 MiB)",
            dev.path, dev.size_bytes
        ));
    }
    if let Some(need) = required_write_bytes {
        if dev.size_bytes < need {
            return Err(format!(
                "ditolak: kapasitas {} ({} byte) lebih kecil dari ukuran image ({} byte)",
                dev.path, dev.size_bytes, need
            ));
        }
    }
    Ok(())
}

/// Filters enumerated host disks to ONLY safe removable targets.
pub fn filter_flashable_devices(
    candidates: &[DeviceCandidate],
    required_write_bytes: Option<u64>,
) -> Vec<DeviceCandidate> {
    candidates
        .iter()
        .filter(|d| evaluate_device_safety(d, required_write_bytes).is_ok())
        .cloned()
        .collect()
}

/// Verifies TOCTOU identity match right before the elevated writer opens the device handle.
pub fn verify_target_identity(
    expected: &DeviceIdentity,
    live: &DeviceCandidate,
    required_write_bytes: u64,
) -> Result<(), String> {
    evaluate_device_safety(live, Some(required_write_bytes))?;
    if live.path != expected.path {
        return Err(format!(
            "identitas path berubah: diharapkan {}, ditemukan {}",
            expected.path, live.path
        ));
    }
    if live.size_bytes != expected.size_bytes {
        return Err(format!(
            "kapasitas disk berubah (kemungkinan USB dicabut/ditukar): diharapkan {} byte, ditemukan {} byte",
            expected.size_bytes, live.size_bytes
        ));
    }
    if !expected.model.is_empty() && live.model != expected.model {
        return Err(format!(
            "model disk berubah: diharapkan {:?}, ditemukan {:?}",
            expected.model, live.model
        ));
    }
    if !expected.serial.is_empty() && live.serial != expected.serial {
        return Err("nomor seri disk berubah sebelum penulisan dimulai".to_string());
    }
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;

    fn usb_drive(path: &str, gb: u64) -> DeviceCandidate {
        DeviceCandidate {
            path: path.to_string(),
            model: "SanDisk Ultra USB 3.0".to_string(),
            serial: "USB-12345".to_string(),
            size_bytes: gb * 1024 * 1024 * 1024,
            bus: DeviceBus::Usb,
            removable: true,
            read_only: false,
            is_system_disk: false,
            is_boot_disk: false,
            has_swap_or_pagefile: false,
            mount_points: vec!["E:\\".to_string()],
        }
    }

    #[test]
    fn blocks_windows_macos_linux_system_disks_always() {
        let win_sys = DeviceCandidate {
            path: r"\\.\PhysicalDrive0".to_string(),
            model: "Samsung NVMe SSD 980".to_string(),
            serial: "SYS-WIN".to_string(),
            size_bytes: 512 * 1024 * 1024 * 1024,
            bus: DeviceBus::Nvme,
            removable: false,
            read_only: false,
            is_system_disk: true,
            is_boot_disk: true,
            has_swap_or_pagefile: true,
            mount_points: vec!["C:\\".to_string()],
        };
        let mac_sys = DeviceCandidate {
            path: "/dev/disk0".to_string(),
            model: "APPLE SSD AP0512Z".to_string(),
            serial: "SYS-MAC".to_string(),
            size_bytes: 512 * 1024 * 1024 * 1024,
            bus: DeviceBus::Nvme,
            removable: false,
            read_only: false,
            is_system_disk: false, // Even if OS flag missed, mountpoint + bus must block it!
            is_boot_disk: false,
            has_swap_or_pagefile: false,
            mount_points: vec!["/System/Volumes/Data".to_string()],
        };
        let linux_sys = DeviceCandidate {
            path: "/dev/nvme0n1".to_string(),
            model: "WD Black SN770".to_string(),
            serial: "SYS-LIN".to_string(),
            size_bytes: 1000 * 1024 * 1024 * 1024,
            bus: DeviceBus::Nvme,
            removable: false,
            read_only: false,
            is_system_disk: false,
            is_boot_disk: false,
            has_swap_or_pagefile: false,
            mount_points: vec!["/".to_string(), "/boot/efi".to_string()],
        };
        // Even a USB drive that happens to host `/` (live USB or USB-booted OS) MUST be blocked!
        let usb_booted_os = DeviceCandidate {
            mount_points: vec!["/".to_string()],
            ..usb_drive("/dev/sda", 64)
        };
        let safe_usb = usb_drive(r"\\.\PhysicalDrive1", 32);

        let all = vec![win_sys, mac_sys, linux_sys, usb_booted_os, safe_usb.clone()];
        let filtered = filter_flashable_devices(&all, Some(4 * 1024 * 1024 * 1024));
        assert_eq!(filtered.len(), 1);
        assert_eq!(filtered[0].path, safe_usb.path);
    }

    #[test]
    fn allows_external_usb_ssd_enclosure_even_when_removable_bit_false() {
        // Many USB-to-NVMe/SATA enclosures report removable=false on Windows/Linux despite bus=Usb.
        let usb_ssd = DeviceCandidate {
            path: "/dev/sdb".to_string(),
            model: "UGREEN NVMe USB Enclosure".to_string(),
            serial: "ENC-999".to_string(),
            size_bytes: 256 * 1024 * 1024 * 1024,
            bus: DeviceBus::Usb,
            removable: false,
            read_only: false,
            is_system_disk: false,
            is_boot_disk: false,
            has_swap_or_pagefile: false,
            mount_points: vec![],
        };
        assert!(evaluate_device_safety(&usb_ssd, Some(2 * 1024 * 1024 * 1024)).is_ok());
    }

    #[test]
    fn rejects_too_small_or_readonly_or_toctou_swap() {
        let mut dev = usb_drive("/dev/sdb", 8);
        assert!(evaluate_device_safety(&dev, Some(16 * 1024 * 1024 * 1024)).is_err());

        dev.read_only = true;
        assert!(evaluate_device_safety(&dev, Some(1024 * 1024 * 1024)).is_err());

        let clean = usb_drive("/dev/sdb", 32);
        let expected = DeviceIdentity::from(&clean);
        let mut swapped = clean.clone();
        swapped.serial = "DIFFERENT-STICK".to_string();
        assert!(verify_target_identity(&expected, &swapped, 1024 * 1024 * 1024).is_err());
        assert!(verify_target_identity(&expected, &clean, 1024 * 1024 * 1024).is_ok());
    }
}
