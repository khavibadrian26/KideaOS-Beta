// SPDX-License-Identifier: Apache-2.0

//! Parser and strict validator for KideaOS `images.json`.

use serde::{Deserialize, Serialize};

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub struct ImagesManifest {
    pub schema_version: u32,
    pub product: String,
    pub version: String,
    pub commit: String,
    pub built_at: String,
    pub images: Vec<ImageEntry>,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub struct ImageEntry {
    pub id: String,
    pub name: String,
    pub board: String,
    pub arch: String,
    pub kind: String,
    pub format: String,
    pub tier: String,
    pub url: String,
    pub size_bytes: u64,
    pub sha256: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub extract_size_bytes: Option<u64>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub extract_sha256: Option<String>,
    pub version: String,
    pub commit: String,
    #[serde(default)]
    pub recommended_media: String,
    #[serde(default)]
    pub notes: String,
}

impl ImageEntry {
    /// Returns true if this artifact can be written raw to a removable USB/SD/SSD drive.
    pub fn is_flashable(&self) -> bool {
        matches!(self.kind.as_str(), "iso" | "disk-image")
    }

    /// Expected byte size written to the target block device (decompressed size when `.xz`).
    pub fn target_write_size(&self) -> u64 {
        self.extract_size_bytes.unwrap_or(self.size_bytes)
    }

    /// Expected SHA-256 of the raw bytes written to the target block device.
    pub fn target_write_sha256(&self) -> &str {
        self.extract_sha256.as_deref().unwrap_or(&self.sha256)
    }
}

pub fn is_valid_sha256_hex(s: &str) -> bool {
    s.len() == 64 && s.bytes().all(|b| matches!(b, b'0'..=b'9' | b'a'..=b'f'))
}

pub fn parse_and_validate_manifest(raw: &str) -> Result<ImagesManifest, String> {
    let manifest: ImagesManifest =
        serde_json::from_str(raw).map_err(|e| format!("gagal mengurai images.json: {e}"))?;
    validate_manifest(&manifest)?;
    Ok(manifest)
}

pub fn validate_manifest(m: &ImagesManifest) -> Result<(), String> {
    if m.schema_version != 1 {
        return Err(format!("schemaVersion images.json tidak didukung: {}", m.schema_version));
    }
    if m.product != "KIDEA OS" {
        return Err(format!("produk manifest tidak valid: {:?}", m.product));
    }
    if m.version.trim().is_empty() || m.commit.trim().is_empty() || m.built_at.trim().is_empty() {
        return Err("metadata version/commit/builtAt pada images.json wajib diisi".to_string());
    }
    if m.images.is_empty() {
        return Err("daftar images pada images.json kosong".to_string());
    }
    for (idx, item) in m.images.iter().enumerate() {
        if item.id.trim().is_empty() || item.name.trim().is_empty() || item.board.trim().is_empty() {
            return Err(format!("images[{idx}] kehilangan id/name/board"));
        }
        if !matches!(item.arch.as_str(), "amd64" | "arm64") {
            return Err(format!("images[{idx}] arsitektur tidak didukung: {:?}", item.arch));
        }
        if !item.url.starts_with("https://") {
            return Err(format!("images[{idx}] wajib menggunakan HTTPS: {:?}", item.url));
        }
        if item.size_bytes == 0 {
            return Err(format!("images[{idx}] sizeBytes harus > 0"));
        }
        if !is_valid_sha256_hex(&item.sha256) {
            return Err(format!("images[{idx}] sha256 tidak valid"));
        }
        if let Some(ex_sha) = &item.extract_sha256 {
            if !is_valid_sha256_hex(ex_sha) {
                return Err(format!("images[{idx}] extractSha256 tidak valid"));
            }
            if item.extract_size_bytes.unwrap_or(0) == 0 {
                return Err(format!("images[{idx}] extractSizeBytes harus > 0"));
            }
        }
    }
    Ok(())
}

pub fn flashable_images(m: &ImagesManifest) -> Vec<&ImageEntry> {
    m.images.iter().filter(|e| e.is_flashable()).collect()
}

#[cfg(test)]
mod tests {
    use super::*;

    fn sample_manifest_json() -> String {
        let sha = "a".repeat(64);
        let ex_sha = "b".repeat(64);
        format!(
            r#"{{
  "schemaVersion": 1,
  "product": "KIDEA OS",
  "version": "0.4.0-beta.1",
  "commit": "abc123456789",
  "builtAt": "2026-12-29T00:00:00Z",
  "images": [
    {{
      "id": "x86_64-hybrid-iso",
      "name": "KideaOS ISO",
      "board": "x86_64-generic",
      "arch": "amd64",
      "kind": "iso",
      "format": "iso-hybrid",
      "tier": "tier-1",
      "url": "https://github.com/khavibadrian26/KideaOS-Beta/releases/download/v0.4.0-beta.1/kidea.iso",
      "sizeBytes": 804585472,
      "sha256": "{sha}",
      "version": "0.4.0-beta.1",
      "commit": "abc123456789"
    }},
    {{
      "id": "rpi4-rpi5-arm64",
      "name": "KideaOS RPi 4/5",
      "board": "rpi4-rpi5",
      "arch": "arm64",
      "kind": "disk-image",
      "format": "img.xz",
      "tier": "tier-1",
      "url": "https://github.com/khavibadrian26/KideaOS-Beta/releases/download/v0.4.0-beta.1/rpi.img.xz",
      "sizeBytes": 500000000,
      "sha256": "{sha}",
      "extractSizeBytes": 2147483648,
      "extractSha256": "{ex_sha}",
      "version": "0.4.0-beta.1",
      "commit": "abc123456789"
    }},
    {{
      "id": "linux-package-amd64",
      "name": "KideaOS Paket Linux",
      "board": "linux-amd64",
      "arch": "amd64",
      "kind": "linux-package",
      "format": "tar.gz",
      "tier": "tier-1",
      "url": "https://github.com/khavibadrian26/KideaOS-Beta/releases/download/v0.4.0-beta.1/pkg.tar.gz",
      "sizeBytes": 10000000,
      "sha256": "{sha}",
      "version": "0.4.0-beta.1",
      "commit": "abc123456789"
    }}
  ]
}}"#
        )
    }

    #[test]
    fn parses_valid_manifest_and_filters_flashable() {
        let m = parse_and_validate_manifest(&sample_manifest_json()).expect("manifest valid");
        let flashable = flashable_images(&m);
        assert_eq!(flashable.len(), 2);
        assert_eq!(flashable[0].id, "x86_64-hybrid-iso");
        assert_eq!(flashable[1].target_write_size(), 2147483648);
        assert_eq!(flashable[1].target_write_sha256(), "b".repeat(64));
    }

    #[test]
    fn rejects_non_https_and_bad_sha() {
        let bad_url = sample_manifest_json().replace("https://", "http://");
        assert!(parse_and_validate_manifest(&bad_url).is_err());

        let bad_sha = sample_manifest_json().replace(&"a".repeat(64), "not-hex");
        assert!(parse_and_validate_manifest(&bad_sha).is_err());
    }
}
