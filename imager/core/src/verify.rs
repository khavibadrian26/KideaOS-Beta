// SPDX-License-Identifier: Apache-2.0

//! Streaming SHA-256 verification, optional `.xz` decompression, raw write, and read-back verification.

use sha2::{Digest, Sha256};
use std::fs::{File, OpenOptions};
use std::io::{BufReader, Read, Seek, SeekFrom, Write};
use std::path::Path;

const IO_BUF_SIZE: usize = 256 * 1024;

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct WriteVerifyReport {
    pub bytes_written: u64,
    pub write_sha256: String,
    pub readback_sha256: String,
    pub verified: bool,
}

/// Computes SHA-256 of any `Read` stream using a 256 KiB stack/heap buffer.
pub fn sha256_reader<R: Read>(reader: &mut R) -> Result<(u64, String), String> {
    let mut hasher = Sha256::new();
    let mut buf = vec![0u8; IO_BUF_SIZE];
    let mut total = 0u64;
    loop {
        let n = reader
            .read(&mut buf)
            .map_err(|e| format!("gagal membaca stream: {e}"))?;
        if n == 0 {
            break;
        }
        hasher.update(&buf[..n]);
        total += n as u64;
    }
    Ok((total, hex::encode(hasher.finalize())))
}

/// Writes raw bytes (or decompressed `.xz` stream) from `source_path` to `target_path`,
/// flushes + syncs, then reads back exact written bytes from `target_path` to verify SHA-256.
pub fn write_and_verify_image(
    source_path: &Path,
    target_path: &Path,
    is_xz: bool,
    expected_write_size: u64,
    expected_write_sha256: &str,
) -> Result<WriteVerifyReport, String> {
    let src_file = File::open(source_path)
        .map_err(|e| format!("gagal membuka berkas sumber {}: {e}", source_path.display()))?;
    let mut dst_file = OpenOptions::new()
        .read(true)
        .write(true)
        .open(target_path)
        .map_err(|e| format!("gagal membuka target {}: {e}", target_path.display()))?;

    dst_file
        .seek(SeekFrom::Start(0))
        .map_err(|e| format!("gagal seek awal target: {e}"))?;

    let mut write_hasher = Sha256::new();
    let mut bytes_written = 0u64;

    if is_xz {
        let mut br = BufReader::with_capacity(IO_BUF_SIZE, src_file);
        struct HashingWriter<'a> {
            file: &'a mut File,
            hasher: &'a mut Sha256,
            written: &'a mut u64,
        }
        impl<'a> Write for HashingWriter<'a> {
            fn write(&mut self, buf: &[u8]) -> std::io::Result<usize> {
                self.file.write_all(buf)?;
                self.hasher.update(buf);
                *self.written += buf.len() as u64;
                Ok(buf.len())
            }
            fn flush(&mut self) -> std::io::Result<()> {
                self.file.flush()
            }
        }
        let mut hw = HashingWriter {
            file: &mut dst_file,
            hasher: &mut write_hasher,
            written: &mut bytes_written,
        };
        lzma_rs::xz_decompress(&mut br, &mut hw)
            .map_err(|e| format!("gagal dekompresi .xz: {e}"))?;
        hw.flush().map_err(|e| format!("gagal flush target: {e}"))?;
    } else {
        let mut reader = BufReader::with_capacity(IO_BUF_SIZE, src_file);
        let mut buf = vec![0u8; IO_BUF_SIZE];
        loop {
            let n = reader
                .read(&mut buf)
                .map_err(|e| format!("gagal membaca sumber: {e}"))?;
            if n == 0 {
                break;
            }
            dst_file
                .write_all(&buf[..n])
                .map_err(|e| format!("gagal menulis ke target: {e}"))?;
            write_hasher.update(&buf[..n]);
            bytes_written += n as u64;
        }
        dst_file
            .flush()
            .map_err(|e| format!("gagal flush target: {e}"))?;
    }

    dst_file
        .sync_all()
        .map_err(|e| format!("gagal sync_all target: {e}"))?;

    let write_sha256 = hex::encode(write_hasher.finalize());
    if expected_write_size > 0 && bytes_written != expected_write_size {
        return Err(format!(
            "ukuran hasil tulis tidak cocok: diharapkan {} byte, tertulis {} byte",
            expected_write_size, bytes_written
        ));
    }
    if !expected_write_sha256.is_empty() && write_sha256 != expected_write_sha256 {
        return Err(format!(
            "SHA-256 sumber tidak cocok: diharapkan {}, dihitung {}",
            expected_write_sha256, write_sha256
        ));
    }

    // Mandatory read-back verification directly from target media.
    dst_file
        .seek(SeekFrom::Start(0))
        .map_err(|e| format!("gagal seek untuk baca ulang: {e}"))?;
    let mut limited = dst_file.take(bytes_written);
    let (read_bytes, readback_sha256) = sha256_reader(&mut limited)?;
    if read_bytes != bytes_written {
        return Err(format!(
            "verifikasi baca ulang terpotong: terbaca {} dari {} byte",
            read_bytes, bytes_written
        ));
    }
    if readback_sha256 != write_sha256 {
        return Err(format!(
            "verifikasi baca ulang GAGAL (korupsi media): tulis={}, baca={}",
            write_sha256, readback_sha256
        ));
    }

    Ok(WriteVerifyReport {
        bytes_written,
        write_sha256,
        readback_sha256,
        verified: true,
    })
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::io::Cursor;

    #[test]
    fn writes_and_verifies_raw_and_xz_with_readback() {
        let tmp = std::env::temp_dir().join(format!("kidea-imager-verify-{}", std::process::id()));
        let _ = std::fs::remove_dir_all(&tmp);
        std::fs::create_dir_all(&tmp).unwrap();

        let payload: Vec<u8> = (0..(128 * 1024)).map(|i| ((i * 31) % 251) as u8).collect();
        let expected_sha = hex::encode(Sha256::digest(&payload));

        // 1. Raw write + readback
        let raw_src = tmp.join("source.img");
        let target = tmp.join("target.disk");
        std::fs::write(&raw_src, &payload).unwrap();
        std::fs::write(&target, vec![0u8; payload.len() + 4096]).unwrap();

        let rep = write_and_verify_image(&raw_src, &target, false, payload.len() as u64, &expected_sha)
            .expect("raw write + verify");
        assert!(rep.verified);
        assert_eq!(rep.bytes_written, payload.len() as u64);
        assert_eq!(rep.readback_sha256, expected_sha);

        // 2. XZ compressed write + readback
        let xz_src = tmp.join("source.img.xz");
        let mut xz_bytes = Vec::new();
        lzma_rs::xz_compress(&mut Cursor::new(&payload), &mut xz_bytes).unwrap();
        std::fs::write(&xz_src, &xz_bytes).unwrap();
        std::fs::write(&target, vec![0u8; payload.len() + 4096]).unwrap();

        let rep_xz = write_and_verify_image(&xz_src, &target, true, payload.len() as u64, &expected_sha)
            .expect("xz write + verify");
        assert!(rep_xz.verified);
        assert_eq!(rep_xz.readback_sha256, expected_sha);

        // 3. Wrong expected SHA must fail cleanly
        let bad = write_and_verify_image(&raw_src, &target, false, payload.len() as u64, &"0".repeat(64));
        assert!(bad.is_err());

        let _ = std::fs::remove_dir_all(&tmp);
    }
}
