// SPDX-License-Identifier: Apache-2.0

package sysupdate

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	MaxArchiveBytes       int64 = 128 * 1024 * 1024 // 128 MiB compressed bundle cap
	MaxExtractedBytes     int64 = 256 * 1024 * 1024 // 256 MiB decompressed cap
	MaxArchiveFileEntries       = 2048
)

// BundleManifest describes verified metadata extracted from a KideaOS Linux release tarball.
type BundleManifest struct {
	Version     string `json:"version"`
	Commit      string `json:"commit"`
	BuiltAt     string `json:"builtAt"`
	Arch        string `json:"arch"`
	OuterSHA256 string `json:"outerSha256"`
	SizeBytes   int64  `json:"sizeBytes"`
}

type rawBundleManifestJSON struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
	BuiltAt string `json:"builtAt"`
	Arch    string `json:"arch"`
}

// IsValidSHA256Hex returns true if s is exactly 64 lowercase hexadecimal characters.
func IsValidSHA256Hex(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// ValidateELFBytes checks that data starts with a valid 64-bit little-endian Linux ELF
// header matching expectedArch ("amd64" -> EM_X86_64=62, "arm64" -> EM_AARCH64=183).
func ValidateELFBytes(data []byte, expectedArch, label string) error {
	if len(data) < 20 || !bytes.Equal(data[:4], []byte{0x7f, 'E', 'L', 'F'}) {
		return fmt.Errorf("%s bukan binary Linux ELF yang valid", label)
	}
	if data[4] != 2 || data[5] != 1 {
		return fmt.Errorf("%s harus berupa ELF 64-bit little-endian", label)
	}
	machine := binary.LittleEndian.Uint16(data[18:20])
	var want uint16
	switch expectedArch {
	case "amd64":
		want = 62 // EM_X86_64
	case "arm64":
		want = 183 // EM_AARCH64
	default:
		return fmt.Errorf("arsitektur target tidak didukung: %q", expectedArch)
	}
	if machine != want {
		return fmt.Errorf("%s tidak cocok dengan arsitektur linux/%s (e_machine=%d, diharapkan %d)", label, expectedArch, machine, want)
	}
	return nil
}

// ValidateELFFile validates an ELF binary stored on disk.
func ValidateELFFile(filePath, expectedArch, label string) error {
	f, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("gagal membuka %s: %w", label, err)
	}
	defer f.Close()
	header := make([]byte, 20)
	if _, err := io.ReadFull(f, header); err != nil {
		return fmt.Errorf("gagal membaca header ELF %s: %w", label, err)
	}
	return ValidateELFBytes(header, expectedArch, label)
}

func computeFileSHA256(filePath string) (string, int64, error) {
	info, err := os.Lstat(filePath)
	if err != nil {
		return "", 0, fmt.Errorf("gagal memeriksa berkas arsip: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return "", 0, fmt.Errorf("arsip pembaruan tidak boleh berupa symlink")
	}
	if !info.Mode().IsRegular() {
		return "", 0, fmt.Errorf("arsip pembaruan harus berupa berkas reguler")
	}
	if info.Size() <= 0 || info.Size() > MaxArchiveBytes {
		return "", 0, fmt.Errorf("ukuran arsip di luar batas aman (%d byte)", info.Size())
	}

	f, err := os.Open(filePath)
	if err != nil {
		return "", 0, fmt.Errorf("gagal membuka arsip: %w", err)
	}
	defer f.Close()

	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, MaxArchiveBytes+1))
	if err != nil {
		return "", 0, fmt.Errorf("gagal menghitung SHA-256 arsip: %w", err)
	}
	if n > MaxArchiveBytes {
		return "", 0, fmt.Errorf("ukuran arsip melebihi batas %d byte", MaxArchiveBytes)
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func cleanArchiveMemberPath(raw string) (string, error) {
	if strings.ContainsRune(raw, 0) || strings.ContainsRune(raw, '\\') {
		return "", fmt.Errorf("nama entri arsip tidak aman: %q", raw)
	}
	trimmed := strings.TrimPrefix(raw, "./")
	trimmed = strings.TrimSuffix(trimmed, "/")
	cleaned := path.Clean(trimmed)
	if cleaned == "." || cleaned == "" || strings.HasPrefix(cleaned, "/") || strings.HasPrefix(cleaned, "..") {
		return "", fmt.Errorf("path traversal dalam arsip ditolak: %q", raw)
	}
	if cleaned != "kidea-os" && !strings.HasPrefix(cleaned, "kidea-os/") {
		return "", fmt.Errorf("entri di luar prefix kidea-os/ ditolak: %q", raw)
	}
	for _, seg := range strings.Split(cleaned, "/") {
		if seg == ".." {
			return "", fmt.Errorf("segmen '..' dalam arsip ditolak: %q", raw)
		}
	}
	return cleaned, nil
}

// InspectAndVerifyBundle verifies an archive's outer SHA-256, internal SHA256SUMS,
// required layout, safety invariants, and ELF64 target architecture without leaving files on disk.
func InspectAndVerifyBundle(archivePath, expectedOuterSHA256, expectedArch string) (BundleManifest, error) {
	return processBundle(archivePath, expectedOuterSHA256, expectedArch, "")
}

// ExtractVerifiedBundle verifies an archive and extracts its validated `kidea-os/` contents into destDir.
func ExtractVerifiedBundle(archivePath, expectedOuterSHA256, expectedArch, destDir string) (BundleManifest, error) {
	if strings.TrimSpace(destDir) == "" {
		return BundleManifest{}, fmt.Errorf("destDir wajib diisi")
	}
	return processBundle(archivePath, expectedOuterSHA256, expectedArch, destDir)
}

func processBundle(archivePath, expectedOuterSHA256, expectedArch, destDir string) (BundleManifest, error) {
	outerSHA, outerSize, err := computeFileSHA256(archivePath)
	if err != nil {
		return BundleManifest{}, err
	}
	wantOuter := strings.ToLower(strings.TrimSpace(expectedOuterSHA256))
	if wantOuter != "" {
		if !IsValidSHA256Hex(wantOuter) {
			return BundleManifest{}, fmt.Errorf("expectedOuterSHA256 tidak valid (harus 64-hex)")
		}
		if outerSHA != wantOuter {
			return BundleManifest{}, fmt.Errorf("SHA-256 paket tidak cocok: diharapkan %s, dihitung %s", wantOuter, outerSHA)
		}
	}

	f, err := os.Open(archivePath)
	if err != nil {
		return BundleManifest{}, fmt.Errorf("gagal membuka arsip: %w", err)
	}
	defer f.Close()

	gzr, err := gzip.NewReader(f)
	if err != nil {
		return BundleManifest{}, fmt.Errorf("arsip bukan gzip yang valid: %w", err)
	}
	defer gzr.Close()

	tr := tar.NewReader(gzr)
	actualHashes := make(map[string]string)
	var (
		totalExtracted int64
		fileCount      int
		versionBytes   []byte
		manifestBytes  []byte
		checksumsBytes []byte
		kideadHeader   []byte
		helperHeader   []byte
	)

	if destDir != "" {
		if err := os.MkdirAll(destDir, 0o755); err != nil {
			return BundleManifest{}, fmt.Errorf("gagal membuat direktori ekstraksi: %w", err)
		}
	}

	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return BundleManifest{}, fmt.Errorf("gagal membaca entri tar: %w", err)
		}
		fileCount++
		if fileCount > MaxArchiveFileEntries {
			return BundleManifest{}, fmt.Errorf("jumlah entri arsip melebihi batas %d", MaxArchiveFileEntries)
		}

		cleanName, err := cleanArchiveMemberPath(hdr.Name)
		if err != nil {
			return BundleManifest{}, err
		}

		switch hdr.Typeflag {
		case tar.TypeDir:
			if destDir != "" {
				dstPath := filepath.Join(destDir, filepath.FromSlash(cleanName))
				if err := os.MkdirAll(dstPath, 0o755); err != nil {
					return BundleManifest{}, err
				}
			}
		case tar.TypeReg, tar.TypeRegA:
			if hdr.Size < 0 || totalExtracted+hdr.Size > MaxExtractedBytes {
				return BundleManifest{}, fmt.Errorf("total ukuran ekstraksi melebihi batas %d byte", MaxExtractedBytes)
			}
			if _, dup := actualHashes[cleanName]; dup {
				return BundleManifest{}, fmt.Errorf("entri duplikat dalam arsip ditolak: %s", cleanName)
			}

			h := sha256.New()
			var dstFile *os.File
			if destDir != "" {
				dstPath := filepath.Join(destDir, filepath.FromSlash(cleanName))
				if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
					return BundleManifest{}, err
				}
				perm := os.FileMode(hdr.Mode) & 0o777
				if perm == 0 {
					perm = 0o644
				}
				dstFile, err = os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
				if err != nil {
					return BundleManifest{}, fmt.Errorf("gagal mengekstrak %s: %w", cleanName, err)
				}
			}

			needMemCopy := cleanName == "kidea-os/VERSION" ||
				cleanName == "kidea-os/manifest.json" ||
				cleanName == "kidea-os/SHA256SUMS"
			needELFHead := cleanName == "kidea-os/kidead" || cleanName == "kidea-os/kidea-helper"

			var memBuf bytes.Buffer
			var headBuf bytes.Buffer
			writers := []io.Writer{h}
			if dstFile != nil {
				writers = append(writers, dstFile)
			}
			if needMemCopy {
				writers = append(writers, &memBuf)
			}
			mw := io.MultiWriter(writers...)

			buf := make([]byte, 64*1024)
			var written int64
			for {
				n, rerr := tr.Read(buf)
				if n > 0 {
					written += int64(n)
					totalExtracted += int64(n)
					if totalExtracted > MaxExtractedBytes {
						if dstFile != nil {
							_ = dstFile.Close()
						}
						return BundleManifest{}, fmt.Errorf("total ukuran ekstraksi melebihi batas %d byte", MaxExtractedBytes)
					}
					if needELFHead && headBuf.Len() < 20 {
						take := 20 - headBuf.Len()
						if n < take {
							take = n
						}
						headBuf.Write(buf[:take])
					}
					if _, werr := mw.Write(buf[:n]); werr != nil {
						if dstFile != nil {
							_ = dstFile.Close()
						}
						return BundleManifest{}, werr
					}
				}
				if rerr == io.EOF {
					break
				}
				if rerr != nil {
					if dstFile != nil {
						_ = dstFile.Close()
					}
					return BundleManifest{}, fmt.Errorf("gagal membaca isi %s: %w", cleanName, rerr)
				}
			}
			if dstFile != nil {
				if err := dstFile.Close(); err != nil {
					return BundleManifest{}, err
				}
			}
			if written != hdr.Size {
				return BundleManifest{}, fmt.Errorf("ukuran baca %s tidak cocok (%d != %d)", cleanName, written, hdr.Size)
			}

			actualHashes[cleanName] = hex.EncodeToString(h.Sum(nil))
			switch cleanName {
			case "kidea-os/VERSION":
				versionBytes = memBuf.Bytes()
			case "kidea-os/manifest.json":
				manifestBytes = memBuf.Bytes()
			case "kidea-os/SHA256SUMS":
				checksumsBytes = memBuf.Bytes()
			case "kidea-os/kidead":
				kideadHeader = headBuf.Bytes()
			case "kidea-os/kidea-helper":
				helperHeader = headBuf.Bytes()
			}
		default:
			return BundleManifest{}, fmt.Errorf("tipe entri arsip tidak diizinkan (%d) pada %s (symlink/hardlink/device ditolak)", hdr.Typeflag, cleanName)
		}
	}

	required := []string{
		"kidea-os/kidead",
		"kidea-os/kidea-helper",
		"kidea-os/VERSION",
		"kidea-os/web/index.html",
		"kidea-os/manifest.json",
		"kidea-os/SHA256SUMS",
	}
	for _, req := range required {
		if _, ok := actualHashes[req]; !ok {
			return BundleManifest{}, fmt.Errorf("berkas wajib hilang dari arsip pembaruan: %s", req)
		}
	}

	if err := verifyInternalSHA256SUMS(checksumsBytes, actualHashes); err != nil {
		return BundleManifest{}, err
	}

	if expectedArch != "" {
		if err := ValidateELFBytes(kideadHeader, expectedArch, "kidea-os/kidead"); err != nil {
			return BundleManifest{}, err
		}
		if err := ValidateELFBytes(helperHeader, expectedArch, "kidea-os/kidea-helper"); err != nil {
			return BundleManifest{}, err
		}
	}

	var parsedMeta rawBundleManifestJSON
	if err := json.Unmarshal(manifestBytes, &parsedMeta); err != nil {
		return BundleManifest{}, fmt.Errorf("kidea-os/manifest.json tidak valid: %w", err)
	}
	ver := strings.TrimSpace(parsedMeta.Version)
	if ver == "" {
		ver = strings.TrimSpace(string(versionBytes))
	}
	if ver == "" {
		return BundleManifest{}, fmt.Errorf("versi paket kosong di manifest.json maupun VERSION")
	}
	arch := strings.TrimSpace(parsedMeta.Arch)
	if arch == "" {
		arch = expectedArch
	}
	if expectedArch != "" && arch != expectedArch {
		return BundleManifest{}, fmt.Errorf("arsitektur manifest (%s) tidak cocok dengan host (%s)", arch, expectedArch)
	}

	return BundleManifest{
		Version:     ver,
		Commit:      strings.TrimSpace(parsedMeta.Commit),
		BuiltAt:     strings.TrimSpace(parsedMeta.BuiltAt),
		Arch:        arch,
		OuterSHA256: outerSHA,
		SizeBytes:   outerSize,
	}, nil
}

func verifyInternalSHA256SUMS(raw []byte, actualHashes map[string]string) error {
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	verified := 0
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return fmt.Errorf("baris SHA256SUMS internal tidak valid: %q", line)
		}
		wantHex := strings.ToLower(fields[0])
		if !IsValidSHA256Hex(wantHex) {
			return fmt.Errorf("hash SHA256SUMS internal tidak valid: %q", wantHex)
		}
		rel := strings.TrimPrefix(fields[1], "./")
		full := "kidea-os/" + rel
		gotHex, ok := actualHashes[full]
		if !ok {
			return fmt.Errorf("berkas %s terdaftar di SHA256SUMS tetapi tidak ada dalam arsip", full)
		}
		if gotHex != wantHex {
			return fmt.Errorf("hash internal %s tidak cocok (diharapkan %s, dihitung %s)", full, wantHex, gotHex)
		}
		verified++
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("gagal membaca SHA256SUMS internal: %w", err)
	}
	if verified < 3 {
		return fmt.Errorf("SHA256SUMS internal terlalu sedikit (%d entri)", verified)
	}
	return nil
}
