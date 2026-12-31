// SPDX-License-Identifier: Apache-2.0

//! `kidea-desktop-ctl` — CLI helper to probe host capabilities, inspect status, and run VM lifecycle actions.

use kidea_desktop_core::host::{
    backup_appliance, default_data_dir, inspect_status, list_hyperv_external_switches,
    probe_live_host, start_appliance, stop_appliance, StartApplianceRequest,
};
use kidea_desktop_core::platform::select_backend;
use std::env;
use std::process::ExitCode;

fn has_flag(args: &[String], flag: &str) -> bool {
    args.iter().any(|a| a == flag)
}

fn flag_value(args: &[String], flag: &str) -> Option<String> {
    args.windows(2)
        .find(|w| w[0] == flag)
        .map(|w| w[1].clone())
}

fn main() -> ExitCode {
    let args: Vec<String> = env::args().collect();
    let data_dir = default_data_dir();
    let dry_run = has_flag(&args, "--dry-run");

    match args.get(1).map(String::as_str) {
        Some("--probe") | None => {
            let plan = select_backend(&probe_live_host());
            println!("{}", serde_json::to_string_pretty(&plan).unwrap());
            ExitCode::SUCCESS
        }
        Some("--status") => {
            let view = inspect_status(&data_dir);
            println!("{}", serde_json::to_string_pretty(&view).unwrap());
            ExitCode::SUCCESS
        }
        Some("--switches") => {
            let switches = list_hyperv_external_switches();
            println!("{}", serde_json::to_string_pretty(&switches).unwrap());
            ExitCode::SUCCESS
        }
        Some("--start") => {
            let req = StartApplianceRequest {
                backend: None,
                vm_name: flag_value(&args, "--name"),
                switch_name: flag_value(&args, "--switch"),
                memory_mb: flag_value(&args, "--memory-mb").and_then(|v| v.parse().ok()),
                cpu_count: flag_value(&args, "--cpus").and_then(|v| v.parse().ok()),
                disk_gb: flag_value(&args, "--disk-gb").and_then(|v| v.parse().ok()),
                use_socket_vmnet: if has_flag(&args, "--socket-vmnet") {
                    Some(true)
                } else {
                    None
                },
                web_port: flag_value(&args, "--port").and_then(|v| v.parse().ok()),
                manifest_url: flag_value(&args, "--manifest-url"),
                dry_run,
            };
            match start_appliance(&data_dir, &req) {
                Ok(res) => {
                    println!("{}", serde_json::to_string_pretty(&res).unwrap());
                    ExitCode::SUCCESS
                }
                Err(err) => {
                    eprintln!("START_ERROR: {err}");
                    ExitCode::FAILURE
                }
            }
        }
        Some("--stop") => match stop_appliance(&data_dir, dry_run) {
            Ok(res) => {
                println!("{}", serde_json::to_string_pretty(&res).unwrap());
                ExitCode::SUCCESS
            }
            Err(err) => {
                eprintln!("STOP_ERROR: {err}");
                ExitCode::FAILURE
            }
        },
        Some("--backup") => match backup_appliance(&data_dir, dry_run) {
            Ok(res) => {
                println!("{}", serde_json::to_string_pretty(&res).unwrap());
                ExitCode::SUCCESS
            }
            Err(err) => {
                eprintln!("BACKUP_ERROR: {err}");
                ExitCode::FAILURE
            }
        },
        Some(other) => {
            eprintln!(
                "Usage: kidea-desktop-ctl <--probe | --status | --switches | --start [--dry-run] [--switch <name>] | --stop [--dry-run] | --backup [--dry-run]> (unknown: {other})"
            );
            ExitCode::from(2)
        }
    }
}
