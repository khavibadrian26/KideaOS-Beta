// SPDX-License-Identifier: Apache-2.0

//! `kidea-imager-writer` — minimal privileged CLI helper invoked only during flashing.
//!
//! Security guarantees:
//! - Re-validates `DevicePolicy` and exact device identity before opening any write handle.
//! - On real writes (`!dry_run`), independently re-enumerates OS disks inside the privileged process
//!   so an unprivileged caller can never spoof a system disk as removable.
//! - Streams optional `.xz` decompression, flushes/syncs, and runs mandatory read-back SHA-256 verification.

use kidea_imager_core::device_policy::{
    filter_flashable_devices, verify_target_identity, DeviceCandidate,
};
use kidea_imager_core::firstboot::serialize_validated_firstboot;
use kidea_imager_core::host::{
    enumerate_host_devices, list_safe_removable_devices, prepare_target_for_raw_write,
    try_write_firstboot_to_mounted_boot, WriteJobRequest, WriteJobResponse,
};
use kidea_imager_core::verify::write_and_verify_image;
use std::env;
use std::fs;
use std::path::{Path, PathBuf};
use std::process::ExitCode;

fn execute_job_with_live(
    req: &WriteJobRequest,
    authoritative_live: &DeviceCandidate,
) -> Result<WriteJobResponse, String> {
    verify_target_identity(
        &req.expected_identity,
        authoritative_live,
        req.expected_write_size,
    )?;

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
            firstboot_written: false,
            message: format!(
                "DRY_RUN_OK: target {} lolos seluruh 5 pagar pengaman disk sistem",
                authoritative_live.path
            ),
        });
    }

    prepare_target_for_raw_write(authoritative_live)?;

    let report = write_and_verify_image(
        &req.source_path,
        &PathBuf::from(&authoritative_live.path),
        req.is_xz,
        req.expected_write_size,
        &req.expected_write_sha256,
    )?;

    let mut firstboot_written = false;
    let mut note = "Penulisan dan verifikasi baca ulang SHA-256 berhasil".to_string();
    if let Some(fb) = &req.firstboot {
        match try_write_firstboot_to_mounted_boot(fb) {
            Ok(true) => {
                firstboot_written = true;
                note.push_str("; kidea-firstboot.json ditulis ke partisi KIDEA-BOOT");
            }
            Ok(false) => {
                note.push_str("; partisi FAT KIDEA-BOOT belum ter-mount otomatis (ekspor kidea-firstboot.json secara manual bila diperlukan)");
            }
            Err(err) => {
                note.push_str(&format!(
                    "; penulisan image lulus, namun kidea-firstboot.json gagal disalin otomatis ({err})"
                ));
            }
        }
    }

    Ok(WriteJobResponse {
        ok: true,
        dry_run: false,
        bytes_written: report.bytes_written,
        readback_sha256: report.readback_sha256,
        firstboot_validated,
        firstboot_written,
        message: note,
    })
}

fn execute_job(req: &WriteJobRequest) -> Result<WriteJobResponse, String> {
    if req.dry_run {
        return execute_job_with_live(req, &req.live_device);
    }
    let live_list = enumerate_host_devices()?;
    let authoritative = live_list
        .into_iter()
        .find(|d| d.path == req.expected_identity.path)
        .ok_or_else(|| {
            format!(
                "perangkat target {} tidak ditemukan saat verifikasi ulang ber-elevasi",
                req.expected_identity.path
            )
        })?;
    execute_job_with_live(req, &authoritative)
}

fn write_result_file(path: &Path, resp: &WriteJobResponse) {
    if let Ok(json) = serde_json::to_string_pretty(resp) {
        let tmp = path.with_extension("json.tmp");
        if fs::write(&tmp, &json).is_ok() {
            let _ = fs::rename(&tmp, path);
        } else {
            let _ = fs::write(path, &json);
        }
    }
}

fn main() -> ExitCode {
    let args: Vec<String> = env::args().collect();
    if args.len() < 2 {
        eprintln!(
            "Usage: kidea-imager-writer <--probe-devices | --filter-devices <json> | --run-job <job.json> [--result-out <result.json>]>"
        );
        return ExitCode::from(2);
    }

    match args[1].as_str() {
        "--probe-devices" => match list_safe_removable_devices(None) {
            Ok(safe) => {
                println!("{}", serde_json::to_string_pretty(&safe).unwrap());
                ExitCode::SUCCESS
            }
            Err(err) => {
                eprintln!("PROBE_ERROR: {err}");
                ExitCode::FAILURE
            }
        },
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
            let job_path = &args[2];
            let mut result_out: Option<PathBuf> = None;
            let mut i = 3;
            while i < args.len() {
                if args[i] == "--result-out" && i + 1 < args.len() {
                    result_out = Some(PathBuf::from(&args[i + 1]));
                    i += 2;
                } else {
                    eprintln!("Argumen tidak dikenal: {}", args[i]);
                    return ExitCode::from(2);
                }
            }

            let raw = match fs::read_to_string(job_path) {
                Ok(r) => r,
                Err(e) => {
                    let msg = format!("Gagal membaca berkas job: {e}");
                    if let Some(ref out_p) = result_out {
                        write_result_file(
                            out_p,
                            &WriteJobResponse {
                                ok: false,
                                dry_run: false,
                                bytes_written: 0,
                                readback_sha256: String::new(),
                                firstboot_validated: false,
                                firstboot_written: false,
                                message: msg.clone(),
                            },
                        );
                    }
                    eprintln!("{msg}");
                    return ExitCode::FAILURE;
                }
            };
            let req: WriteJobRequest = match serde_json::from_str(&raw) {
                Ok(r) => r,
                Err(e) => {
                    let msg = format!("JSON job tidak valid: {e}");
                    if let Some(ref out_p) = result_out {
                        write_result_file(
                            out_p,
                            &WriteJobResponse {
                                ok: false,
                                dry_run: false,
                                bytes_written: 0,
                                readback_sha256: String::new(),
                                firstboot_validated: false,
                                firstboot_written: false,
                                message: msg.clone(),
                            },
                        );
                    }
                    eprintln!("{msg}");
                    return ExitCode::FAILURE;
                }
            };
            match execute_job(&req) {
                Ok(resp) => {
                    if let Some(ref out_p) = result_out {
                        write_result_file(out_p, &resp);
                    }
                    println!("{}", serde_json::to_string_pretty(&resp).unwrap());
                    ExitCode::SUCCESS
                }
                Err(err) => {
                    let fail_resp = WriteJobResponse {
                        ok: false,
                        dry_run: req.dry_run,
                        bytes_written: 0,
                        readback_sha256: String::new(),
                        firstboot_validated: false,
                        firstboot_written: false,
                        message: err.clone(),
                    };
                    if let Some(ref out_p) = result_out {
                        write_result_file(out_p, &fail_resp);
                    }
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
    use kidea_imager_core::device_policy::{DeviceBus, DeviceIdentity, MIN_FLASHABLE_BYTES};
    use kidea_imager_core::firstboot::FirstbootConfig;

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
