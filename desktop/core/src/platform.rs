// SPDX-License-Identifier: Apache-2.0

//! Host OS detection, backend selection, and honest capability reporting for Kidea Desktop.

use serde::{Deserialize, Serialize};

#[derive(Debug, Clone, Copy, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "kebab-case")]
pub enum DesktopBackend {
    WindowsHyperV,
    WindowsWsl2Lite,
    MacOsAppleSiliconVz,
    MacOsIntelLima,
    Unsupported,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub struct HostProbe {
    pub os: String,           // "windows" | "macos" | "linux"
    pub arch: String,         // "amd64" | "arm64"
    pub hyperv_available: bool,
    pub wsl2_available: bool,
    pub lima_available: bool,
    pub socket_vmnet_available: bool,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub struct DesktopPlan {
    pub backend: DesktopBackend,
    pub image_id: String,
    pub host_mode: String,
    pub smb_port_445_available: bool,
    pub smart_raid_available: bool,
    pub bridged_lan_available: bool,
    pub product_notice: String,
    pub limitations: Vec<String>,
}

const VM_PRODUCT_NOTICE: &str =
    "Mode VM diposisikan sebagai server pribadi di PC/Mac, bukan pengganti NAS 24/7. Saat komputer tidur atau mati, layanan KideaOS ikut berhenti.";

/// Deterministically chooses the appropriate VM/appliance backend and honest limitations.
pub fn select_backend(probe: &HostProbe) -> DesktopPlan {
    let os = probe.os.to_ascii_lowercase();
    let arch = probe.arch.to_ascii_lowercase();

    if os == "windows" {
        if probe.hyperv_available {
            let image_id = if arch == "arm64" {
                "vm-hyperv-arm64"
            } else {
                "vm-hyperv-amd64"
            };
            return DesktopPlan {
                backend: DesktopBackend::WindowsHyperV,
                image_id: image_id.to_string(),
                host_mode: "vm-desktop".to_string(),
                smb_port_445_available: true,
                smart_raid_available: false,
                bridged_lan_available: true,
                product_notice: VM_PRODUCT_NOTICE.to_string(),
                limitations: vec![
                    "S.M.A.R.T., RAID, dan passthrough disk fisik tidak tersedia di mode VM; data disimpan pada disk virtual VHDX.".to_string(),
                    "SMB port 445 diakses melalui alamat IP LAN VM (External Virtual Switch) agar tidak bentrok dengan SMB Windows host.".to_string(),
                ],
            };
        }
        if probe.wsl2_available {
            let image_id = if arch == "arm64" {
                "linux-package-arm64"
            } else {
                "linux-package-amd64"
            };
            return DesktopPlan {
                backend: DesktopBackend::WindowsWsl2Lite,
                image_id: image_id.to_string(),
                host_mode: "vm-desktop".to_string(),
                smb_port_445_available: false,
                smart_raid_available: false,
                bridged_lan_available: false,
                product_notice: VM_PRODUCT_NOTICE.to_string(),
                limitations: vec![
                    "Mode ringan WSL2 (Windows Home): SMB pada port 445 TIDAK tersedia karena dipakai Windows; gunakan akses browser/WebDAV.".to_string(),
                    "S.M.A.R.T., RAID, dan passthrough USB fisik tidak tersedia di lingkungan WSL2.".to_string(),
                ],
            };
        }
    }

    if os == "macos" {
        if arch == "arm64" {
            let mut limitations = vec![
                "S.M.A.R.T., RAID, dan passthrough disk fisik tidak tersedia pada Apple Virtualization.framework.".to_string(),
            ];
            if !probe.socket_vmnet_available {
                limitations.push(
                    "socket_vmnet belum aktif: akses LAN langsung dan SMB port 445 memerlukan jaringan bridged/socket_vmnet; mode NAT hanya meneruskan dashboard web.".to_string(),
                );
            }
            return DesktopPlan {
                backend: DesktopBackend::MacOsAppleSiliconVz,
                image_id: "vm-vz-arm64".to_string(),
                host_mode: "vm-desktop".to_string(),
                smb_port_445_available: probe.socket_vmnet_available,
                smart_raid_available: false,
                bridged_lan_available: probe.socket_vmnet_available,
                product_notice: VM_PRODUCT_NOTICE.to_string(),
                limitations,
            };
        }
        if arch == "amd64" {
            let mut limitations = vec![
                "Mac Intel (x86_64) menggunakan backend Lima/QEMU (HVF); kinerja lebih berat dibanding Apple Silicon VZ.".to_string(),
                "S.M.A.R.T., RAID, dan passthrough disk fisik tidak tersedia di mode VM.".to_string(),
            ];
            if !probe.socket_vmnet_available {
                limitations.push(
                    "socket_vmnet belum aktif: akses SMB port 445 dari perangkat LAN lain memerlukan jaringan bridged/socket_vmnet.".to_string(),
                );
            }
            return DesktopPlan {
                backend: DesktopBackend::MacOsIntelLima,
                image_id: "vm-hyperv-amd64".to_string(),
                host_mode: "vm-desktop".to_string(),
                smb_port_445_available: probe.socket_vmnet_available,
                smart_raid_available: false,
                bridged_lan_available: probe.socket_vmnet_available,
                product_notice: VM_PRODUCT_NOTICE.to_string(),
                limitations,
            };
        }
    }

    DesktopPlan {
        backend: DesktopBackend::Unsupported,
        image_id: String::new(),
        host_mode: "linux-package".to_string(),
        smb_port_445_available: false,
        smart_raid_available: false,
        bridged_lan_available: false,
        product_notice: "Untuk host Linux, pasang KideaOS langsung menggunakan scripts/install-kidea.sh tanpa VM.".to_string(),
        limitations: vec![
            "Hyper-V/WSL2 (Windows) atau macOS 13+ tidak terdeteksi.".to_string(),
        ],
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn selects_hyperv_on_windows_pro_and_wsl2_lite_on_windows_home() {
        let win_pro = select_backend(&HostProbe {
            os: "windows".into(),
            arch: "amd64".into(),
            hyperv_available: true,
            wsl2_available: true,
            lima_available: false,
            socket_vmnet_available: false,
        });
        assert_eq!(win_pro.backend, DesktopBackend::WindowsHyperV);
        assert_eq!(win_pro.image_id, "vm-hyperv-amd64");
        assert!(win_pro.smb_port_445_available);
        assert!(!win_pro.smart_raid_available);

        let win_home = select_backend(&HostProbe {
            os: "windows".into(),
            arch: "amd64".into(),
            hyperv_available: false,
            wsl2_available: true,
            lima_available: false,
            socket_vmnet_available: false,
        });
        assert_eq!(win_home.backend, DesktopBackend::WindowsWsl2Lite);
        assert!(!win_home.smb_port_445_available);
        assert!(win_home.limitations.iter().any(|l| l.contains("445")));
    }

    #[test]
    fn selects_vz_on_apple_silicon_and_lima_on_mac_intel() {
        let m_series = select_backend(&HostProbe {
            os: "macos".into(),
            arch: "arm64".into(),
            hyperv_available: false,
            wsl2_available: false,
            lima_available: true,
            socket_vmnet_available: true,
        });
        assert_eq!(m_series.backend, DesktopBackend::MacOsAppleSiliconVz);
        assert_eq!(m_series.image_id, "vm-vz-arm64");
        assert!(m_series.smb_port_445_available);

        let intel_mac = select_backend(&HostProbe {
            os: "macos".into(),
            arch: "amd64".into(),
            hyperv_available: false,
            wsl2_available: false,
            lima_available: true,
            socket_vmnet_available: false,
        });
        assert_eq!(intel_mac.backend, DesktopBackend::MacOsIntelLima);
        assert!(!intel_mac.smb_port_445_available);
    }
}
