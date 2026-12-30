// SPDX-License-Identifier: Apache-2.0

#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

use kidea_desktop_core::hyperv::{build_create_vm_script, HyperVConfig};
use kidea_desktop_core::lima::{render_lima_yaml, LimaConfig};
use kidea_desktop_core::platform::{select_backend, DesktopPlan, HostProbe};
use kidea_desktop_core::wsl2::{build_wsl2_plan, Wsl2CommandPlan, Wsl2Config};

#[tauri::command]
fn detect_desktop_backend(probe: HostProbe) -> DesktopPlan {
    select_backend(&probe)
}

#[tauri::command]
fn generate_hyperv_create_script(cfg: HyperVConfig) -> Result<String, String> {
    build_create_vm_script(&cfg)
}

#[tauri::command]
fn generate_lima_yaml(cfg: LimaConfig) -> Result<String, String> {
    render_lima_yaml(&cfg)
}

#[tauri::command]
fn generate_wsl2_plan(cfg: Wsl2Config, backup_tar_path: String) -> Result<Wsl2CommandPlan, String> {
    build_wsl2_plan(&cfg, &backup_tar_path)
}

fn main() {
    tauri::Builder::default()
        .invoke_handler(tauri::generate_handler![
            detect_desktop_backend,
            generate_hyperv_create_script,
            generate_lima_yaml,
            generate_wsl2_plan,
        ])
        .run(tauri::generate_context!())
        .expect("gagal menjalankan Kidea Desktop");
}
