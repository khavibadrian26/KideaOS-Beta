// SPDX-License-Identifier: Apache-2.0

//! `kidea-desktop-ctl` — CLI helper to inspect backend plans & emit safe Hyper-V / WSL2 / Lima configs.

use kidea_desktop_core::platform::{select_backend, HostProbe};
use std::env;
use std::process::ExitCode;

fn probe_current_host() -> HostProbe {
    let os = match env::consts::OS {
        "windows" => "windows",
        "macos" => "macos",
        other => other,
    }
    .to_string();
    let arch = match env::consts::ARCH {
        "x86_64" => "amd64",
        "aarch64" => "arm64",
        other => other,
    }
    .to_string();

    HostProbe {
        os,
        arch,
        hyperv_available: env::var("KIDEA_TEST_HYPERV").as_deref() == Ok("1"),
        wsl2_available: env::var("KIDEA_TEST_WSL2").as_deref() == Ok("1"),
        lima_available: env::var("KIDEA_TEST_LIMA").as_deref() == Ok("1"),
        socket_vmnet_available: env::var("KIDEA_TEST_VMNET").as_deref() == Ok("1"),
    }
}

fn main() -> ExitCode {
    let args: Vec<String> = env::args().collect();
    match args.get(1).map(String::as_str) {
        Some("--probe") | None => {
            let plan = select_backend(&probe_current_host());
            println!("{}", serde_json::to_string_pretty(&plan).unwrap());
            ExitCode::SUCCESS
        }
        Some(other) => {
            eprintln!("Usage: kidea-desktop-ctl [--probe] (unknown: {other})");
            ExitCode::from(2)
        }
    }
}
