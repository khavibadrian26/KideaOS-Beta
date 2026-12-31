// SPDX-License-Identifier: Apache-2.0

#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

use kidea_desktop_core::host::{
    backup_appliance as host_backup_appliance, default_data_dir, inspect_status,
    list_hyperv_external_switches, open_dashboard_url, start_appliance as host_start_appliance,
    stop_appliance as host_stop_appliance, DesktopActionResult, DesktopStatusView,
    StartApplianceRequest,
};
use kidea_desktop_core::hyperv::{build_create_vm_script, HyperVConfig};
use kidea_desktop_core::lima::{render_lima_yaml, LimaConfig};
use kidea_desktop_core::platform::{select_backend, DesktopPlan, HostProbe};
use kidea_desktop_core::wsl2::{build_wsl2_plan, Wsl2CommandPlan, Wsl2Config};

#[tauri::command]
async fn probe_host_and_status() -> Result<DesktopStatusView, String> {
    tauri::async_runtime::spawn_blocking(|| {
        let dir = default_data_dir();
        inspect_status(&dir)
    })
    .await
    .map_err(|e| format!("gagal menjalankan probe_host_and_status: {e}"))
}

#[tauri::command]
fn detect_desktop_backend(probe: HostProbe) -> DesktopPlan {
    select_backend(&probe)
}

#[tauri::command]
async fn list_hyperv_switches() -> Result<Vec<String>, String> {
    tauri::async_runtime::spawn_blocking(list_hyperv_external_switches)
        .await
        .map_err(|e| format!("gagal menjalankan list_hyperv_switches: {e}"))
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

#[tauri::command]
async fn start_appliance(req: StartApplianceRequest) -> Result<DesktopActionResult, String> {
    tauri::async_runtime::spawn_blocking(move || {
        let dir = default_data_dir();
        host_start_appliance(&dir, &req)
    })
    .await
    .map_err(|e| format!("gagal menjalankan start_appliance: {e}"))?
}

#[tauri::command]
async fn stop_appliance(dry_run: bool) -> Result<DesktopActionResult, String> {
    tauri::async_runtime::spawn_blocking(move || {
        let dir = default_data_dir();
        host_stop_appliance(&dir, dry_run)
    })
    .await
    .map_err(|e| format!("gagal menjalankan stop_appliance: {e}"))?
}

#[tauri::command]
async fn backup_appliance(dry_run: bool) -> Result<DesktopActionResult, String> {
    tauri::async_runtime::spawn_blocking(move || {
        let dir = default_data_dir();
        host_backup_appliance(&dir, dry_run)
    })
    .await
    .map_err(|e| format!("gagal menjalankan backup_appliance: {e}"))?
}

#[tauri::command]
fn open_dashboard(url: String) -> Result<(), String> {
    open_dashboard_url(&url)
}

fn main() {
    tauri::Builder::default()
        .invoke_handler(tauri::generate_handler![
            probe_host_and_status,
            detect_desktop_backend,
            list_hyperv_switches,
            generate_hyperv_create_script,
            generate_lima_yaml,
            generate_wsl2_plan,
            start_appliance,
            stop_appliance,
            backup_appliance,
            open_dashboard,
        ])
        .run(tauri::generate_context!())
        .expect("gagal menjalankan Kidea Desktop");
}
