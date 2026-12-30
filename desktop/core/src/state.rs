// SPDX-License-Identifier: Apache-2.0

//! Atomic persistent state tracking for Kidea Desktop VM instances & backups.

use crate::platform::DesktopBackend;
use serde::{Deserialize, Serialize};
use std::fs;
use std::path::Path;

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "kebab-case")]
pub enum VmStatus {
    NotInstalled,
    Stopped,
    Running,
    Updating,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub struct DesktopState {
    pub version: String,
    pub backend: DesktopBackend,
    pub status: VmStatus,
    pub vm_name: String,
    pub disk_path: String,
    pub dashboard_url: String,
    #[serde(default)]
    pub last_backup_at: String,
    #[serde(default)]
    pub last_backup_sha256: String,
}

pub fn save_state_atomic(path: &Path, state: &DesktopState) -> Result<(), String> {
    if let Some(parent) = path.parent() {
        fs::create_dir_all(parent).map_err(|e| format!("gagal membuat direktori state: {e}"))?;
    }
    let mut rendered =
        serde_json::to_string_pretty(state).map_err(|e| format!("gagal serialisasi state: {e}"))?;
    rendered.push('\n');
    let tmp = path.with_extension("json.tmp");
    fs::write(&tmp, rendered).map_err(|e| format!("gagal menulis state sementara: {e}"))?;
    fs::rename(&tmp, path).map_err(|e| format!("gagal menyimpan state secara atomik: {e}"))?;
    Ok(())
}

pub fn load_state(path: &Path) -> Result<DesktopState, String> {
    let raw = fs::read_to_string(path).map_err(|e| format!("gagal membaca state: {e}"))?;
    serde_json::from_str(&raw).map_err(|e| format!("state JSON rusak: {e}"))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn saves_and_reloads_state_atomically() {
        let dir = std::env::temp_dir().join(format!("kidea-desktop-state-{}", std::process::id()));
        let path = dir.join("state.json");
        let st = DesktopState {
            version: "0.6.0-dev".into(),
            backend: DesktopBackend::WindowsHyperV,
            status: VmStatus::Running,
            vm_name: "KideaOS-VM".into(),
            disk_path: r"C:\KideaDesktop\kideaos.vhdx".into(),
            dashboard_url: "https://192.168.1.55:8088".into(),
            last_backup_at: "2026-12-29T06:00:00Z".into(),
            last_backup_sha256: "c".repeat(64),
        };
        save_state_atomic(&path, &st).expect("save");
        let loaded = load_state(&path).expect("load");
        assert_eq!(loaded, st);
        let _ = fs::remove_dir_all(&dir);
    }
}
