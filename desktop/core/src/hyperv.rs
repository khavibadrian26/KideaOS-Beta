// SPDX-License-Identifier: Apache-2.0

//! Safe PowerShell Hyper-V command generator for Windows 10/11 Pro/Enterprise/Education (`MP-09`).

use serde::{Deserialize, Serialize};

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub struct HyperVConfig {
    pub vm_name: String,
    pub switch_name: String,
    pub vhdx_path: String,
    pub memory_mb: u32,
    pub cpu_count: u8,
}

fn validate_identifier(label: &str, val: &str, max_len: usize) -> Result<(), String> {
    if val.is_empty() || val.len() > max_len {
        return Err(format!("{label} harus 1–{max_len} karakter"));
    }
    if !val
        .bytes()
        .all(|b| b.is_ascii_alphanumeric() || matches!(b, b'-' | b'_' | b'.' | b' '))
    {
        return Err(format!("{label} mengandung karakter tidak aman: {val:?}"));
    }
    if val.trim() != val {
        return Err(format!("{label} tidak boleh diawali/diakhiri spasi"));
    }
    Ok(())
}

fn validate_windows_vhdx_path(path: &str) -> Result<(), String> {
    if path.is_empty() || path.len() > 260 {
        return Err("path VHDX tidak valid".to_string());
    }
    if !path.to_ascii_lowercase().ends_with(".vhdx") {
        return Err("berkas disk Hyper-V harus berekstensi .vhdx".to_string());
    }
    if path.contains('\'')
        || path.contains('"')
        || path.contains('`')
        || path.contains(';')
        || path.contains('$')
        || path.contains('|')
        || path.contains('\n')
        || path.contains('\r')
    {
        return Err("path VHDX mengandung karakter berbahaya".to_string());
    }
    Ok(())
}

pub fn validate_hyperv_config(cfg: &HyperVConfig) -> Result<(), String> {
    validate_identifier("vmName", &cfg.vm_name, 48)?;
    validate_identifier("switchName", &cfg.switch_name, 64)?;
    validate_windows_vhdx_path(&cfg.vhdx_path)?;
    if !(1024..=65536).contains(&cfg.memory_mb) {
        return Err("memoryMb harus antara 1024 dan 65536 MiB".to_string());
    }
    if !(1..=32).contains(&cfg.cpu_count) {
        return Err("cpuCount harus antara 1 dan 32 vCPU".to_string());
    }
    Ok(())
}

/// Builds an idempotent, single-quoted PowerShell script to create a Gen-2 Hyper-V VM
/// attached to an External Virtual Switch so the VM receives a real LAN IP for SMB port 445.
pub fn build_create_vm_script(cfg: &HyperVConfig) -> Result<String, String> {
    validate_hyperv_config(cfg)?;
    let mem_bytes = u64::from(cfg.memory_mb) * 1024 * 1024;
    Ok(format!(
        "$ErrorActionPreference = 'Stop'\n\
         $sw = Get-VMSwitch -Name '{sw}' -ErrorAction Stop\n\
         if ($sw.SwitchType -ne 'External') {{ throw 'Switch Hyper-V harus bertipe External agar VM memperoleh IP LAN dan SMB port 445.' }}\n\
         if (-not (Get-VM -Name '{vm}' -ErrorAction SilentlyContinue)) {{\n\
           New-VM -Name '{vm}' -Generation 2 -MemoryStartupBytes {mem} -VHDPath '{vhdx}' -SwitchName '{sw}' | Out-Null\n\
         }}\n\
         Set-VMProcessor -VMName '{vm}' -Count {cpu}\n\
         Set-VMMemory -VMName '{vm}' -DynamicMemoryEnabled $false -StartupBytes {mem}\n\
         Set-VMFirmware -VMName '{vm}' -EnableSecureBoot Off\n\
         Start-VM -Name '{vm}'\n",
        sw = cfg.switch_name,
        vm = cfg.vm_name,
        mem = mem_bytes,
        vhdx = cfg.vhdx_path,
        cpu = cfg.cpu_count
    ))
}

pub fn build_stop_vm_script(vm_name: &str) -> Result<String, String> {
    validate_identifier("vmName", vm_name, 48)?;
    Ok(format!(
        "$ErrorActionPreference = 'Stop'\nStop-VM -Name '{vm_name}' -ErrorAction Stop\n"
    ))
}

pub fn build_backup_vhdx_script(vm_name: &str, vhdx_path: &str, backup_path: &str) -> Result<String, String> {
    validate_identifier("vmName", vm_name, 48)?;
    validate_windows_vhdx_path(vhdx_path)?;
    validate_windows_vhdx_path(backup_path)?;
    Ok(format!(
        "$ErrorActionPreference = 'Stop'\n\
         $state = (Get-VM -Name '{vm_name}').State\n\
         if ($state -ne 'Off') {{ Stop-VM -Name '{vm_name}' -ErrorAction Stop }}\n\
         Copy-Item -LiteralPath '{vhdx_path}' -Destination '{backup_path}' -Force\n\
         (Get-FileHash -LiteralPath '{backup_path}' -Algorithm SHA256).Hash\n\
         if ($state -eq 'Running') {{ Start-VM -Name '{vm_name}' }}\n"
    ))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn generates_safe_hyperv_script_and_blocks_injection() {
        let cfg = HyperVConfig {
            vm_name: "KideaOS-VM".into(),
            switch_name: "External LAN".into(),
            vhdx_path: r"C:\KideaDesktop\kideaos.vhdx".into(),
            memory_mb: 2048,
            cpu_count: 2,
        };
        let script = build_create_vm_script(&cfg).expect("valid config");
        assert!(script.contains("SwitchType -ne 'External'"));
        assert!(script.contains("-Generation 2"));
        assert!(script.contains("-EnableSecureBoot Off"));

        let bad_vm = HyperVConfig {
            vm_name: "Kidea'; Remove-Item C:\\".into(),
            ..cfg.clone()
        };
        assert!(build_create_vm_script(&bad_vm).is_err());

        let bad_path = HyperVConfig {
            vhdx_path: r"C:\KideaDesktop\kideaos.raw".into(),
            ..cfg
        };
        assert!(build_create_vm_script(&bad_path).is_err());
    }
}
