// SPDX-License-Identifier: Apache-2.0

//! WSL2 "mode ringan" orchestration helpers for Windows Home (`MP-12`).
//! Explicitly operates without SMB port 445 (web/WebDAV access only).

use serde::{Deserialize, Serialize};

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub struct Wsl2Config {
    pub distro_name: String,
    pub install_dir: String,
    pub rootfs_tarball: String,
    pub web_port: u16,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub struct Wsl2CommandPlan {
    pub import_args: Vec<String>,
    pub start_args: Vec<String>,
    pub stop_args: Vec<String>,
    pub export_backup_args: Vec<String>,
    pub wsl_conf: String,
    pub host_wslconfig_snippet: String,
    pub dashboard_url: String,
    pub smb_port_445_disabled_reason: String,
}

fn is_safe_distro_name(name: &str) -> bool {
    !name.is_empty()
        && name.len() <= 32
        && name
            .bytes()
            .all(|b| b.is_ascii_alphanumeric() || matches!(b, b'-' | b'_'))
}

pub fn build_wsl2_plan(cfg: &Wsl2Config, backup_tar_path: &str) -> Result<Wsl2CommandPlan, String> {
    if !is_safe_distro_name(&cfg.distro_name) {
        return Err(format!("nama distro WSL2 tidak valid: {:?}", cfg.distro_name));
    }
    if cfg.install_dir.trim().is_empty() || cfg.rootfs_tarball.trim().is_empty() || backup_tar_path.trim().is_empty() {
        return Err("installDir, rootfsTarball, dan backupTarPath wajib diisi".to_string());
    }
    if cfg.web_port < 1024 {
        return Err("port web WSL2 harus >= 1024".to_string());
    }

    Ok(Wsl2CommandPlan {
        import_args: vec![
            "--import".into(),
            cfg.distro_name.clone(),
            cfg.install_dir.clone(),
            cfg.rootfs_tarball.clone(),
            "--version".into(),
            "2".into(),
        ],
        start_args: vec![
            "-d".into(),
            cfg.distro_name.clone(),
            "--exec".into(),
            "/usr/bin/systemctl".into(),
            "is-system-running".into(),
            "--wait".into(),
        ],
        stop_args: vec!["--terminate".into(), cfg.distro_name.clone()],
        export_backup_args: vec![
            "--export".into(),
            cfg.distro_name.clone(),
            backup_tar_path.to_string(),
        ],
        wsl_conf: "[boot]\nsystemd=true\n\n[network]\ngenerateHosts=true\n".to_string(),
        host_wslconfig_snippet: "[wsl2]\nnetworkingMode=mirrored\n".to_string(),
        dashboard_url: format!("https://localhost:{}", cfg.web_port),
        smb_port_445_disabled_reason:
            "Windows Home memesan port 445 untuk layanan SMB bawaan Windows. Gunakan akses browser/WebDAV pada mode ringan WSL2.".to_string(),
    })
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn generates_wsl2_lite_plan_without_smb_445() {
        let plan = build_wsl2_plan(
            &Wsl2Config {
                distro_name: "KideaOS".into(),
                install_dir: r"C:\KideaDesktop\wsl".into(),
                rootfs_tarball: r"C:\KideaDesktop\kidea-rootfs.tar.gz".into(),
                web_port: 8088,
            },
            r"C:\KideaDesktop\backups\kidea-wsl.tar",
        )
        .expect("valid wsl2 plan");

        assert!(plan.import_args.contains(&"--version".to_string()));
        assert!(plan.wsl_conf.contains("systemd=true"));
        assert!(plan.host_wslconfig_snippet.contains("networkingMode=mirrored"));
        assert!(plan.smb_port_445_disabled_reason.contains("445"));

        assert!(build_wsl2_plan(
            &Wsl2Config {
                distro_name: "bad;name".into(),
                install_dir: "a".into(),
                rootfs_tarball: "b".into(),
                web_port: 8088,
            },
            "c"
        )
        .is_err());
    }
}
