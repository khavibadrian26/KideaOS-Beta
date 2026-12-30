// SPDX-License-Identifier: Apache-2.0

//! macOS Apple Silicon (`vz`) & Mac Intel (`qemu`) Lima configuration generator (`MP-10`, `MP-12`).
//! Lima is Apache-2.0 licensed and integrates cleanly with Apple Virtualization.framework & `socket_vmnet`.

use serde::{Deserialize, Serialize};

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub struct LimaConfig {
    pub instance_name: String,
    pub arch: String, // "arm64" | "amd64"
    pub image_url: String,
    pub image_sha256: String,
    pub cpus: u8,
    pub memory_gb: u8,
    pub disk_gb: u16,
    pub use_socket_vmnet: bool,
    pub web_port: u16,
}

fn is_valid_instance_name(name: &str) -> bool {
    !name.is_empty()
        && name.len() <= 32
        && name
            .bytes()
            .all(|b| b.is_ascii_lowercase() || b.is_ascii_digit() || b == b'-')
}

pub fn render_lima_yaml(cfg: &LimaConfig) -> Result<String, String> {
    if !is_valid_instance_name(&cfg.instance_name) {
        return Err(format!("instanceName Lima harus huruf kecil/angka/strip: {:?}", cfg.instance_name));
    }
    if !matches!(cfg.arch.as_str(), "arm64" | "amd64") {
        return Err(format!("arsitektur Lima tidak didukung: {:?}", cfg.arch));
    }
    if !cfg.image_url.starts_with("https://") && !cfg.image_url.starts_with("file://") {
        return Err("imageUrl Lima harus diawali https:// atau file://".to_string());
    }
    if cfg.image_sha256.len() != 64 || !cfg.image_sha256.bytes().all(|b| matches!(b, b'0'..=b'9' | b'a'..=b'f')) {
        return Err("imageSha256 Lima tidak valid (harus 64-hex)".to_string());
    }
    if !(1..=16).contains(&cfg.cpus) || !(2..=64).contains(&cfg.memory_gb) || !(16..=2048).contains(&cfg.disk_gb) {
        return Err("alokasi CPU/RAM/disk VM di luar batas aman".to_string());
    }

    let (vm_type, lima_arch) = if cfg.arch == "arm64" {
        ("vz", "aarch64")
    } else {
        ("qemu", "x86_64")
    };

    let network_block = if cfg.use_socket_vmnet {
        "networks:\n  - lima: shared\n"
    } else {
        "networks: []\n"
    };

    Ok(format!(
        "# SPDX-License-Identifier: Apache-2.0\n\
         # Konfigurasi Kidea Desktop untuk macOS ({vm_type} / {lima_arch})\n\
         vmType: \"{vm_type}\"\n\
         arch: \"{lima_arch}\"\n\
         cpus: {cpus}\n\
         memory: \"{mem}GiB\"\n\
         disk: \"{disk}GiB\"\n\
         images:\n\
           - location: \"{url}\"\n\
             arch: \"{lima_arch}\"\n\
             digest: \"sha256:{sha}\"\n\
         {network_block}\
         portForwards:\n\
           - guestPort: 8088\n\
             hostPort: {port}\n\
         env:\n\
           KIDEA_HOST_MODE: \"vm-desktop\"\n",
        cpus = cfg.cpus,
        mem = cfg.memory_gb,
        disk = cfg.disk_gb,
        url = cfg.image_url,
        sha = cfg.image_sha256,
        port = cfg.web_port
    ))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn renders_vz_for_apple_silicon_and_qemu_for_intel() {
        let m_yaml = render_lima_yaml(&LimaConfig {
            instance_name: "kidea-desktop".into(),
            arch: "arm64".into(),
            image_url: "https://github.com/khavibadrian26/KideaOS-Beta/releases/download/v0.6.0/kidea-vz-arm64.img.xz".into(),
            image_sha256: "a".repeat(64),
            cpus: 2,
            memory_gb: 2,
            disk_gb: 32,
            use_socket_vmnet: true,
            web_port: 8088,
        })
        .expect("arm64 vz yaml");
        assert!(m_yaml.contains("vmType: \"vz\""));
        assert!(m_yaml.contains("arch: \"aarch64\""));
        assert!(m_yaml.contains("lima: shared"));
        assert!(m_yaml.contains("KIDEA_HOST_MODE: \"vm-desktop\""));

        let intel_yaml = render_lima_yaml(&LimaConfig {
            instance_name: "kidea-intel".into(),
            arch: "amd64".into(),
            image_url: "https://github.com/khavibadrian26/KideaOS-Beta/releases/download/v0.6.0/kidea-amd64.img.xz".into(),
            image_sha256: "b".repeat(64),
            cpus: 2,
            memory_gb: 2,
            disk_gb: 32,
            use_socket_vmnet: false,
            web_port: 8088,
        })
        .expect("intel qemu yaml");
        assert!(intel_yaml.contains("vmType: \"qemu\""));
        assert!(intel_yaml.contains("arch: \"x86_64\""));
        assert!(intel_yaml.contains("networks: []"));
    }
}
