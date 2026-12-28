// SPDX-License-Identifier: Apache-2.0

//! `kidea-imager-writer` — minimal privileged CLI helper invoked only during flashing.
//!
//! Security guarantees:
//! - Re-validates `DevicePolicy` and exact device identity before opening any write handle.
//! - Rejects host system/boot/swap/internal non-removable disks unconditionally.
//! - Streams optional `.xz` decompression, flushes/syncs, and runs mandatory read-back SHA-256 verification.

use kidea_imager_core::device_policy::{
    filter_flashable_devices, verify_target_identity, DeviceCandidate, DeviceIdentity,
};
use kidea_imager_core::firstboot::{serialize_validated_firstboot, FirstbootConfig};
use kidea_imager_core::verify::write_and_verify_image;
use serde::{Deserialize, Serialize};
use std::env;
use std::fs;
use std::path::PathBuf;
use std::process::ExitCode;

#[derive(Debug, Deserialize)]
#[serde(rename_all = "camelCase")]
struct WriteJobRequest {
    source_path: PathBuf,
    is_xz: bool,
    expected_write_size: u64,
    expected_write_sha256: String,
    expected_identity: DeviceIdentity,
    live_device: DeviceCandidate,
    #[serde(default)]
    firstboot: Option<FirstbootConfig>,
    #[serde(default)]
    dry_run: bool,
}

#[derive(Debug, Serialize)]
#[serde(rename_all = "camelCase")]
struct WriteJobResponse {
    ok: bool,
    dry_run: bool,
    bytes_written: u64,
    readback_sha256: String,
    firstboot_validated: bool,
    message: String,
}

fn execute_job(req: &WriteJobRequest) -> Result<WriteJobResponse, String> {
    verify_target_identity(&req.expected_identity, &req.live_device, req.expected_write_size)?;

    let mut firstboot_validated = false;
    if let Some(fb) = &req.firstboot {
        let _ = serialize_validated_firstboot(fb)?;
        firstboot_validated = true;
    }

    if req.dry_run {
        return Ok(WriteJobResponse {
            ok: true,
            dry_run: true,
            bytes_written: 0,
            readback_sha256: req.expected_write_sha256.clone(),
            firstboot_validated,
            message: format!(
                "DRY_RUN_OK: target {} lolos seluruh 5 pagar pengaman disk sistem",
                req.live_device.path
            ),
        });
    }

    let report = write_and_verify_image(
        &req.source_path,
        &PathBuf::from(&req.live_device.path),
        req.is_xz,
        req.expected_write_size,
        &req.expected_write_sha256,
    )?;

    Ok(WriteJobResponse {
        ok: true,
        dry_run: false,
        bytes_written: report.bytes_written,
        readback_sha256: report.readback_sha256,
        firstboot_validated,
        message: "Penulisan dan verifikasi baca ulang SHA-256 berhasil".to_string(),
    })
}

fn main() -> ExitCode {
    let args: Vec<String> = env::args().collect();
    if args.len() < 2 {
        eprintln!("Usage: kidea-imager-writer <--filter-devices <json> | --run-job <job.json>>");
        return ExitCode::from(2);
    }

    match args[1].as_str() {
        "--filter-devices" => {
            if args.len() < 3 {
                eprintln!("Missing candidate JSON path");
                return ExitCode::from(2);
            }
            let raw = match fs::read_to_string(&args[2]) {
                Ok(r) => r,
                Err(e) => {
                    eprintln!("Gagal membaca daftar perangkat: {e}");
                    return ExitCode::FAILURE;
                }
            };
            let candidates: Vec<DeviceCandidate> = match serde_json::from_str(&raw) {
                Ok(c) => c,
                Err(e) => {
                    eprintln!("JSON perangkat tidak valid: {e}");
                    return ExitCode::FAILURE;
                }
            };
            let safe = filter_flashable_devices(&candidates, None);
            println!("{}", serde_json::to_string_pretty(&safe).unwrap());
            ExitCode::SUCCESS
        }
        "--run-job" => {
            if args.len() < 3 {
                eprintln!("Missing job JSON path");
                return ExitCode::from(2);
            }
            let raw = match fs::read_to_string(&args[2]) {
                Ok(r) => r,
                Err(e) => {
                    eprintln!("Gagal membaca berkas job: {e}");
                    return ExitCode::FAILURE;
                }
            };
            let req: WriteJobRequest = match serde_json::from_str(&raw) {
                Ok(r) => r,
                Err(e) => {
                    eprintln!("JSON job tidak valid: {e}");
                    return ExitCode::FAILURE;
                }
            };
            match execute_job(&req) {
                Ok(resp) => {
                    println!("{}", serde_json::to_string_pretty(&resp).unwrap());
                    ExitCode::SUCCESS
                }
                Err(err) => {
                    eprintln!("WRITER_REJECTED: {err}");
                    ExitCode::FAILURE
                }
            }
        }
        other => {
            eprintln!("Argumen tidak dikenal: {other}");
            ExitCode::from(2)
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use kidea_imager_core::device_policy::{DeviceBus, MIN_FLASHABLE_BYTES};

    #[test]
    fn writer_rejects_system_disk_even_in_dry_run() {
        let sys_disk = DeviceCandidate {
            path: r"\\.\PhysicalDrive0".to_string(),
            model: "Host System NVMe".to_string(),
            serial: "SYS-0".to_string(),
            size_bytes: 512 * 1024 * 1024 * 1024,
            bus: DeviceBus::Nvme,
            removable: false,
            read_only: false,
            is_system_disk: true,
            is_boot_disk: true,
            has_swap_or_pagefile: true,
            mount_points: vec!["C:\\".to_string()],
        };
        let req = WriteJobRequest {
            source_path: PathBuf::from("dummy.iso"),
            is_xz: false,
            expected_write_size: 1024,
            expected_write_sha256: "a".repeat(64),
            expected_identity: DeviceIdentity::from(&sys_disk),
            live_device: sys_disk,
            firstboot: None,
            dry_run: true,
        };
        assert!(execute_job(&req).is_err());
    }

    #[test]
    fn writer_accepts_safe_removable_usb_in_dry_run_with_firstboot() {
        let usb = DeviceCandidate {
            path: "/dev/sdb".to_string(),
            model: "SanDisk Extreme".to_string(),
            serial: "USB-SAFE".to_string(),
            size_bytes: MIN_FLASHABLE_BYTES * 64,
            bus: DeviceBus::Usb,
            removable: true,
            read_only: false,
            is_system_disk: false,
            is_boot_disk: false,
            has_swap_or_pagefile: false,
            mount_points: vec![],
        };
        let req = WriteJobRequest {
            source_path: PathBuf::from("dummy.iso"),
            is_xz: false,
            expected_write_size: MIN_FLASHABLE_BYTES,
            expected_write_sha256: "a".repeat(64),
            expected_identity: DeviceIdentity::from(&usb),
            live_device: usb,
            firstboot: Some(FirstbootConfig {
                schema_version: 1,
                hostname: "kidea-nas".to_string(),
                timezone: "Asia/Jakarta".to_string(),
                ..Default::default()
            }),
            dry_run: true,
        };
        let resp = execute_job(&req).expect("safe USB dry-run should pass");
        assert!(resp.ok && resp.dry_run && resp.firstboot_validated);
    }
}
