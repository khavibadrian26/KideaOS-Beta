// SPDX-License-Identifier: Apache-2.0

package backup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"kidead/internal/storage"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

const manifestSuffix = ".recovery.json"
const restoreStagePrefix = storage.StagingPrefix + "restore-"

type recoveryManifest struct {
	Version   int    `json:"version"`
	FileCount int    `json:"fileCount"`
	SizeBytes int64  `json:"sizeBytes"`
	SHA256    string `json:"sha256"`
}

func writeRecoveryManifest(path string, s BackupSnapshot) error {
	meta := recoveryManifest{Version: 1, FileCount: s.FileCount, SizeBytes: s.SizeBytes, SHA256: s.SHA256}
	return stageBackupFile(path+manifestSuffix, func(out *os.File) error {
		return json.NewEncoder(out).Encode(meta)
	})
}

func removeNativeArchive(name string) error {
	for _, path := range []string{name, name + manifestSuffix} {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (m *Manager) newRestoreStage() (string, error) {
	parent := filepath.Join(m.nasRoot, "Backups")
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return "", err
	}
	info, err := os.Lstat(parent)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", errors.New("folder Backups harus berupa direktori lokal pada NAS")
	}
	return os.MkdirTemp(parent, restoreStagePrefix)
}

func publishRestore(stage string) (string, error) {
	name := "Pulih-" + time.Now().Format("20060102-150405") + "-" + strings.TrimPrefix(filepath.Base(stage), restoreStagePrefix)
	if err := os.Rename(stage, filepath.Join(filepath.Dir(stage), name)); err != nil {
		return "", err
	}
	return "/Backups/" + name, nil
}

type RecoveryArchive struct {
	Name        string `json:"name"`
	HasManifest bool   `json:"hasManifest"`
	SHA256      string `json:"sha256,omitempty"`
	SizeBytes   int64  `json:"sizeBytes"`
	FileCount   int    `json:"fileCount,omitempty"`
	Encrypted   bool   `json:"encrypted"`
	ModifiedAt  string `json:"modifiedAt"`
	Problem     string `json:"problem,omitempty"`
}

type ArchiveRestoreRequest struct {
	Folder         string `json:"folder"`
	Name           string `json:"name"`
	Passphrase     string `json:"passphrase"`
	AllowLegacy    bool   `json:"allowLegacy"`
	ExpectedSHA256 string `json:"expectedSha256,omitempty"`
}

type ArchiveRestoreResult struct {
	RestoredPath    string `json:"restoredPath"`
	FilesRestored   int    `json:"filesRestored"`
	ManifestMatched bool   `json:"manifestMatched"`
}

// NAS paths are virtual. Mounted Linux media are opened relative to their own root.
func (m *Manager) openRecoveryFolder(folder string) (*os.Root, error) {
	folder = strings.TrimSuffix(strings.TrimSpace(folder), "/")
	base := m.nasRoot
	rel, absolute := strings.CutPrefix(folder, "/")
	if !absolute {
		return nil, errors.New("masukkan jalur folder NAS atau media yang terpasang")
	}
	if runtime.GOOS == "linux" {
		for _, mount := range []string{"/mnt", "/media", "/run/media"} {
			if child, ok := strings.CutPrefix(folder, mount+"/"); ok {
				base, rel = mount, child
				break
			}
		}
	}
	if rel == "." || !fs.ValidPath(rel) || !filepath.IsLocal(rel) || strings.ContainsAny(rel, "\\:\x00") {
		return nil, errors.New("jalur folder cadangan tidak valid")
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return root.OpenRoot(filepath.FromSlash(rel))
}

func nativeArchiveName(name string) bool {
	return fs.ValidPath(name) && filepath.IsLocal(name) && !strings.ContainsAny(name, "/\\:") &&
		(strings.HasSuffix(name, ".tar.gz") || strings.HasSuffix(name, ".tar.gz.kidea.enc"))
}

func (m *Manager) ListRecoveryArchives(folder string) ([]RecoveryArchive, error) {
	root, err := m.openRecoveryFolder(folder)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, err
	}
	archives := []RecoveryArchive{}
	for _, e := range entries {
		if !e.Type().IsRegular() || !nativeArchiveName(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return nil, err
		}
		item := RecoveryArchive{
			Name: e.Name(), SizeBytes: info.Size(), ModifiedAt: info.ModTime().UTC().Format(time.RFC3339),
			Encrypted: strings.HasSuffix(e.Name(), ".kidea.enc"),
		}
		meta, err := readRecoveryManifest(root, item.Name)
		switch {
		case errors.Is(err, os.ErrNotExist):
			// Legacy archives require explicit confirmation before extraction.
		case err != nil:
			item.Problem = err.Error()
		default:
			item.HasManifest = true
			item.SHA256 = meta.SHA256
			item.FileCount = meta.FileCount
			if item.SizeBytes != meta.SizeBytes {
				item.Problem = "Ukuran arsip berbeda dari manifest pemulihan."
			}
		}
		archives = append(archives, item)
	}
	sort.SliceStable(archives, func(i, j int) bool {
		return archives[i].ModifiedAt > archives[j].ModifiedAt
	})
	return archives, nil
}

func openRegular(root *os.Root, name string) (*os.File, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("pilih berkas biasa pada media cadangan")
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	actual, err := file.Stat()
	if err != nil || !os.SameFile(info, actual) {
		file.Close()
		return nil, errors.New("berkas cadangan berubah saat dibuka")
	}
	return file, nil
}

func readRecoveryManifest(root *os.Root, name string) (*recoveryManifest, error) {
	f, err := openRegular(root, name+manifestSuffix)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	const maxSize = 4096
	body, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil {
		return nil, err
	}
	var meta recoveryManifest
	if len(body) > maxSize || json.Unmarshal(body, &meta) != nil || meta.Version != 1 ||
		meta.FileCount <= 0 || meta.SizeBytes <= 0 || len(meta.SHA256) != sha256.Size*2 {
		return nil, errors.New("manifest pemulihan rusak atau versinya belum didukung")
	}
	if _, err := hex.DecodeString(meta.SHA256); err != nil {
		return nil, errors.New("checksum pada manifest pemulihan tidak valid")
	}
	return &meta, nil
}

type recoveryReader struct {
	ctx context.Context
	r   io.Reader
}

func (r recoveryReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}

// Decryption must reach its authenticated end even when restoring just one file.
func restoreStream(input io.Reader, stage string, encrypted bool, passphrase string, sampleOnly bool) (int, string, error) {
	if !encrypted {
		return extractTarGz(input, stage, sampleOnly)
	}
	var count int
	var sample string
	err := throughPipe(func(w io.Writer) error {
		return decryptArchive(input, w, passphrase)
	}, func(r io.Reader) error {
		var err error
		count, sample, err = extractTarGz(r, stage, sampleOnly)
		if err == nil && sampleOnly {
			_, err = io.Copy(io.Discard, r)
		}
		return err
	})
	return count, sample, err
}

func (m *Manager) RestoreArchive(ctx context.Context, req ArchiveRestoreRequest) (ArchiveRestoreResult, error) {
	var result ArchiveRestoreResult
	if !nativeArchiveName(req.Name) {
		return result, errors.New("pilih arsip .tar.gz atau .tar.gz.kidea.enc")
	}
	root, err := m.openRecoveryFolder(req.Folder)
	if err != nil {
		return result, err
	}
	defer root.Close()
	meta, err := readRecoveryManifest(root, req.Name)
	if errors.Is(err, os.ErrNotExist) {
		if !req.AllowLegacy {
			return result, errors.New("manifest tidak ditemukan. Konfirmasikan pemulihan arsip lama")
		}
	} else if err != nil {
		return result, err
	}
	if req.ExpectedSHA256 != "" && (meta == nil || !strings.EqualFold(meta.SHA256, req.ExpectedSHA256)) {
		return result, errors.New("arsip berubah sejak dipilih. Pindai ulang folder cadangan")
	}
	f, err := openRegular(root, req.Name)
	if err != nil {
		return result, err
	}
	defer f.Close()
	if meta != nil {
		stat, err := f.Stat()
		if err != nil || stat.Size() != meta.SizeBytes {
			return result, errors.New("ukuran arsip berbeda dari manifest pemulihan")
		}
	}
	stage, err := m.newRestoreStage()
	if err != nil {
		return result, err
	}
	defer os.RemoveAll(stage)
	digest := sha256.New()
	var input io.Reader = recoveryReader{ctx, f}
	if meta != nil {
		input = io.TeeReader(input, digest)
	}
	count, _, err := restoreStream(input, stage, strings.HasSuffix(req.Name, ".kidea.enc"), req.Passphrase, false)
	if err != nil {
		return result, err
	}
	if count == 0 {
		return result, errors.New("arsip tidak berisi berkas yang dapat dipulihkan")
	}
	if meta != nil && (count != meta.FileCount || !strings.EqualFold(hex.EncodeToString(digest.Sum(nil)), meta.SHA256)) {
		return result, errors.New("jumlah berkas atau checksum arsip berbeda dari manifest")
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	path, err := publishRestore(stage)
	if err != nil {
		return result, err
	}
	m.logFn("INFO", "backup", fmt.Sprintf("Pemulihan arsip selesai di %s (%d berkas)", path, count))
	return ArchiveRestoreResult{RestoredPath: path, FilesRestored: count, ManifestMatched: meta != nil}, nil
}
