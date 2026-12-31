// SPDX-License-Identifier: Apache-2.0

#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

use kidea_imager_core::device_policy::{
    filter_flashable_devices, DeviceCandidate, DeviceIdentity,
};
use kidea_imager_core::firstboot::{serialize_validated_firstboot, FirstbootConfig};
use kidea_imager_core::host::{
    fetch_official_manifest, flash_manifest_image, list_safe_removable_devices, WriteJobResponse,
};
use kidea_imager_core::manifest::{parse_and_validate_manifest, ImageEntry, ImagesManifest};

#[tauri::command]
async fn fetch_manifest(url: Option<String>) -> Result<ImagesManifest, String> {
    tauri::async_runtime::spawn_blocking(move || fetch_official_manifest(url.as_deref()))
        .await
        .map_err(|e| format!("gagal menjalankan task fetch_manifest: {e}"))?
}

#[tauri::command]
async fn list_removable_devices(required_bytes: Option<u64>) -> Result<Vec<DeviceCandidate>, String> {
    tauri::async_runtime::spawn_blocking(move || list_safe_removable_devices(required_bytes))
        .await
        .map_err(|e| format!("gagal menjalankan task list_removable_devices: {e}"))?
}

#[tauri::command]
fn validate_images_manifest(raw_json: String) -> Result<ImagesManifest, String> {
    parse_and_validate_manifest(&raw_json)
}

#[tauri::command]
fn filter_safe_removable_devices(
    candidates: Vec<DeviceCandidate>,
    required_bytes: Option<u64>,
) -> Vec<DeviceCandidate> {
    filter_flashable_devices(&candidates, required_bytes)
}

#[tauri::command]
fn build_firstboot_json(cfg: FirstbootConfig) -> Result<String, String> {
    serialize_validated_firstboot(&cfg)
}

#[tauri::command]
async fn flash_image(
    entry: ImageEntry,
    target: DeviceIdentity,
    firstboot: Option<FirstbootConfig>,
    dry_run: bool,
) -> Result<WriteJobResponse, String> {
    tauri::async_runtime::spawn_blocking(move || {
        flash_manifest_image(&entry, &target, firstboot, dry_run)
    })
    .await
    .map_err(|e| format!("gagal menjalankan task flash_image: {e}"))?
}

fn main() {
    tauri::Builder::default()
        .invoke_handler(tauri::generate_handler![
            fetch_manifest,
            list_removable_devices,
            validate_images_manifest,
            filter_safe_removable_devices,
            build_firstboot_json,
            flash_image,
        ])
        .run(tauri::generate_context!())
        .expect("gagal menjalankan Kidea Imager");
}
