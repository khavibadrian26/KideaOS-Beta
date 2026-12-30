// SPDX-License-Identifier: Apache-2.0

#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

use kidea_imager_core::device_policy::{filter_flashable_devices, DeviceCandidate};
use kidea_imager_core::firstboot::{serialize_validated_firstboot, FirstbootConfig};
use kidea_imager_core::manifest::{parse_and_validate_manifest, ImagesManifest};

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

fn main() {
    tauri::Builder::default()
        .invoke_handler(tauri::generate_handler![
            validate_images_manifest,
            filter_safe_removable_devices,
            build_firstboot_json,
        ])
        .run(tauri::generate_context!())
        .expect("gagal menjalankan Kidea Imager");
}
