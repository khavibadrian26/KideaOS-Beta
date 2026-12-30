// SPDX-License-Identifier: Apache-2.0

//! Strict `kidea-firstboot.json` validator and serializer matching `kidead/firstboot.go`.

use base64::Engine;
use serde::{Deserialize, Serialize};

pub const MAX_FIRSTBOOT_FILE_BYTES: usize = 16384;
pub const MAX_FIRSTBOOT_SSH_KEYS: usize = 16;
pub const MAX_FIRSTBOOT_SSH_KEY_BYTES: usize = 2048;

const ALLOWED_SSH_KEY_TYPES: &[&str] = &[
    "ssh-ed25519",
    "ssh-rsa",
    "ecdsa-sha2-nistp256",
    "ecdsa-sha2-nistp384",
    "ecdsa-sha2-nistp521",
    "sk-ssh-ed25519@openssh.com",
    "sk-ecdsa-sha2-nistp256@openssh.com",
];

#[derive(Debug, Clone, Default, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
pub struct FirstbootConfig {
    #[serde(default, skip_serializing_if = "is_zero")]
    pub schema_version: u32,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub hostname: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub server_name: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub timezone: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub ssh_authorized_keys: Vec<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub wifi: Option<FirstbootWiFi>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
pub struct FirstbootWiFi {
    pub ssid: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub password: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub country: String,
    #[serde(default)]
    pub hidden: bool,
}

fn is_zero(v: &u32) -> bool {
    *v == 0
}

fn has_control_char(s: &str) -> bool {
    s.bytes().any(|b| b < 0x20 || b == 0x7f)
}

fn is_printable_ascii(s: &str) -> bool {
    s.bytes().all(|b| (0x20..=0x7e).contains(&b))
}

fn is_valid_hostname(h: &str) -> bool {
    if h.is_empty() || h.len() > 63 || h.eq_ignore_ascii_case("localhost") {
        return false;
    }
    let bytes = h.as_bytes();
    if !bytes[0].is_ascii_alphanumeric() || !bytes[bytes.len() - 1].is_ascii_alphanumeric() {
        return false;
    }
    bytes.iter().all(|b| b.is_ascii_alphanumeric() || *b == b'-')
}

fn is_valid_timezone(tz: &str) -> bool {
    if tz.is_empty() || tz.contains("..") || tz.starts_with('/') || tz.ends_with('/') {
        return false;
    }
    if tz == "UTC" || tz == "Etc/UTC" {
        return true;
    }
    if let Some(rest) = tz.strip_prefix("Etc/GMT") {
        if rest.is_empty() {
            return true;
        }
        let mut chars = rest.chars();
        let sign = chars.next();
        if !matches!(sign, Some('+') | Some('-')) {
            return false;
        }
        let digits: String = chars.collect();
        return matches!(digits.parse::<u8>(), Ok(n) if n <= 14);
    }
    let parts: Vec<&str> = tz.split('/').collect();
    if !(2..=3).contains(&parts.len()) {
        return false;
    }
    let first = parts[0];
    if first.is_empty() || first.len() > 24 || !first.as_bytes()[0].is_ascii_uppercase() {
        return false;
    }
    if !first
        .bytes()
        .all(|b| b.is_ascii_alphanumeric() || matches!(b, b'_' | b'+' | b'-'))
    {
        return false;
    }
    parts[1..].iter().all(|seg| {
        !seg.is_empty()
            && seg.len() <= 32
            && seg
                .bytes()
                .all(|b| b.is_ascii_alphanumeric() || matches!(b, b'_' | b'+' | b'-'))
    })
}

fn validate_ssh_key(key: &str) -> Result<(), String> {
    if key.is_empty() || key.len() > MAX_FIRSTBOOT_SSH_KEY_BYTES {
        return Err(format!("panjang kunci SSH harus 1–{MAX_FIRSTBOOT_SSH_KEY_BYTES} byte"));
    }
    if key.contains('\r') || key.contains('\n') || has_control_char(key) {
        return Err("kunci SSH tidak boleh mengandung karakter kontrol atau baris baru".to_string());
    }
    let parts: Vec<&str> = key.splitn(3, ' ').collect();
    if parts.len() < 2 {
        return Err("format kunci SSH harus '<tipe> <base64> [komentar]'".to_string());
    }
    if !ALLOWED_SSH_KEY_TYPES.contains(&parts[0]) {
        return Err(format!("tipe kunci SSH tidak diizinkan: {:?}", parts[0]));
    }
    let decoded = base64::engine::general_purpose::STANDARD
        .decode(parts[1])
        .map_err(|_| "payload base64 kunci SSH tidak valid".to_string())?;
    if decoded.len() < 32 {
        return Err("payload kunci SSH terlalu pendek".to_string());
    }
    if parts.len() == 3 && (parts[2].len() > 128 || !is_printable_ascii(parts[2])) {
        return Err("komentar kunci SSH maksimal 128 karakter ASCII tercetak".to_string());
    }
    Ok(())
}

pub fn validate_firstboot_config(cfg: &FirstbootConfig) -> Result<(), String> {
    if cfg.schema_version != 0 && cfg.schema_version != 1 {
        return Err(format!("schemaVersion tidak didukung: {}", cfg.schema_version));
    }
    if cfg.hostname.is_empty()
        && cfg.server_name.is_empty()
        && cfg.timezone.is_empty()
        && cfg.ssh_authorized_keys.is_empty()
        && cfg.wifi.is_none()
    {
        return Err("konfigurasi kidea-firstboot.json kosong".to_string());
    }
    if !cfg.hostname.is_empty() && !is_valid_hostname(&cfg.hostname) {
        return Err(format!("hostname tidak valid: {:?}", cfg.hostname));
    }
    if !cfg.server_name.is_empty() {
        if cfg.server_name != cfg.server_name.trim() || has_control_char(&cfg.server_name) {
            return Err("serverName tidak boleh berisi spasi tepi atau karakter kontrol".to_string());
        }
        let n = cfg.server_name.chars().count();
        if !(1..=64).contains(&n) {
            return Err("panjang serverName harus 1–64 karakter".to_string());
        }
    }
    if !cfg.timezone.is_empty() && !is_valid_timezone(&cfg.timezone) {
        return Err(format!("zona waktu IANA tidak valid: {:?}", cfg.timezone));
    }
    if cfg.ssh_authorized_keys.len() > MAX_FIRSTBOOT_SSH_KEYS {
        return Err(format!("jumlah kunci SSH maksimal {MAX_FIRSTBOOT_SSH_KEYS}"));
    }
    for (i, k) in cfg.ssh_authorized_keys.iter().enumerate() {
        validate_ssh_key(k).map_err(|e| format!("sshAuthorizedKeys[{i}]: {e}"))?;
    }
    if let Some(wifi) = &cfg.wifi {
        if wifi.ssid.is_empty() || wifi.ssid.len() > 32 || has_control_char(&wifi.ssid) {
            return Err("SSID Wi-Fi harus 1–32 byte tanpa karakter kontrol".to_string());
        }
        if !wifi.password.is_empty()
            && (!(8..=63).contains(&wifi.password.len()) || !is_printable_ascii(&wifi.password))
        {
            return Err("kata sandi Wi-Fi harus 8–63 karakter ASCII tercetak".to_string());
        }
        if !wifi.country.is_empty()
            && (wifi.country.len() != 2 || !wifi.country.bytes().all(|b| b.is_ascii_uppercase()))
        {
            return Err(format!("kode negara Wi-Fi tidak valid: {:?}", wifi.country));
        }
    }
    Ok(())
}

pub fn serialize_validated_firstboot(cfg: &FirstbootConfig) -> Result<String, String> {
    validate_firstboot_config(cfg)?;
    let mut rendered =
        serde_json::to_string_pretty(cfg).map_err(|e| format!("gagal serialisasi JSON: {e}"))?;
    rendered.push('\n');
    if rendered.len() > MAX_FIRSTBOOT_FILE_BYTES {
        return Err(format!("ukuran JSON melebihi batas {MAX_FIRSTBOOT_FILE_BYTES} byte"));
    }
    Ok(rendered)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn matches_kidead_rpi_firstboot_example() {
        let example = include_str!("../../../images/arm64/rpi/kidea-firstboot.example.json");
        let cfg: FirstbootConfig = serde_json::from_str(example).expect("parse example");
        validate_firstboot_config(&cfg).expect("example must pass Rust validator too");
        let out = serialize_validated_firstboot(&cfg).expect("serialize");
        assert!(out.len() <= MAX_FIRSTBOOT_FILE_BYTES);
    }

    #[test]
    fn rejects_invalid_fields() {
        let base_key = format!(
            "ssh-ed25519 {} owner@kidea",
            base64::engine::general_purpose::STANDARD.encode(vec![0x42u8; 51])
        );
        let bad_cases = [
            FirstbootConfig::default(),
            FirstbootConfig { hostname: "localhost".into(), ..Default::default() },
            FirstbootConfig { hostname: "bad;cmd".into(), ..Default::default() },
            FirstbootConfig { timezone: "../etc/passwd".into(), ..Default::default() },
            FirstbootConfig {
                ssh_authorized_keys: vec![format!("command=\"id\" {base_key}")],
                ..Default::default()
            },
            FirstbootConfig {
                wifi: Some(FirstbootWiFi {
                    ssid: "Rumah".into(),
                    password: "short".into(),
                    country: "ID".into(),
                    hidden: false,
                }),
                ..Default::default()
            },
            FirstbootConfig {
                wifi: Some(FirstbootWiFi {
                    ssid: "Rumah".into(),
                    password: "ValidPass123".into(),
                    country: "id".into(),
                    hidden: false,
                }),
                ..Default::default()
            },
        ];
        for cfg in bad_cases {
            assert!(validate_firstboot_config(&cfg).is_err(), "should fail: {cfg:?}");
        }
    }
}
