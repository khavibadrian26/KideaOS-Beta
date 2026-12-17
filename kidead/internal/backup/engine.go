// SPDX-License-Identifier: Apache-2.0

package backup

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"
)

func DetectTools(ctx context.Context) BackupToolStatus {
	st := BackupToolStatus{NativeAvailable: true}
	if p, err := exec.LookPath("restic"); err == nil && p != "" {
		cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		out, vErr := exec.CommandContext(cctx, p, "version").CombinedOutput()
		cancel()
		if vErr == nil {
			st.ResticAvailable = true
			line := strings.Split(strings.TrimSpace(string(out)), "\n")[0]
			st.ResticVersion = strings.TrimSpace(line)
		}
	}
	if p, err := exec.LookPath("rclone"); err == nil && p != "" {
		cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		out, vErr := exec.CommandContext(cctx, p, "version").CombinedOutput()
		cancel()
		if vErr == nil {
			st.RcloneAvailable = true
			line := strings.Split(strings.TrimSpace(string(out)), "\n")[0]
			st.RcloneVersion = strings.TrimSpace(line)
		}
	}
	return st
}

func HasPathTraversal(p string) bool {
	cleaned := strings.ReplaceAll(strings.TrimSpace(p), "\\", "/")
	for _, seg := range strings.Split(cleaned, "/") {
		if seg == ".." {
			return true
		}
	}
	return false
}

func fileSHA256AndSize(pathStr string) (string, int64, error) {
	f, err := os.Open(pathStr)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func sanitizeArchiveRelPath(rel string) string {
	slash := filepath.ToSlash(rel)
	slash = strings.TrimPrefix(slash, "./")
	slash = strings.TrimPrefix(slash, "/")
	return slash
}

// createTarGzArchive packs srcDirs (mapping folder label -> host path) into dstTarGz while skipping targetDir & temp files.
func createTarGzArchive(dstTarGz string, srcDirs []namedDir, excludePrefix string) (int, error) {
	if len(srcDirs) == 0 {
		return 0, errors.New("tidak ada folder sumber yang dipilih untuk backup")
	}
	outFile, err := os.OpenFile(dstTarGz, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return 0, err
	}
	defer func() {
		_ = outFile.Close()
	}()

	gw := gzip.NewWriter(outFile)
	tw := tar.NewWriter(gw)
	fileCount := 0

	absExclude := ""
	if excludePrefix != "" {
		absExclude, _ = filepath.Abs(excludePrefix)
	}

	for _, sd := range srcDirs {
		absSrc, err := filepath.Abs(sd.HostPath)
		if err != nil {
			_ = tw.Close()
			_ = gw.Close()
			return 0, err
		}
		if _, err := os.Stat(absSrc); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			_ = tw.Close()
			_ = gw.Close()
			return 0, err
		}

		walkErr := filepath.WalkDir(absSrc, func(cur string, d os.DirEntry, werr error) error {
			if werr != nil {
				return werr
			}
			absCur, err := filepath.Abs(cur)
			if err != nil {
				return err
			}
			if absExclude != "" && (absCur == absExclude || strings.HasPrefix(absCur, absExclude+string(os.PathSeparator))) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			name := d.Name()
			if strings.HasPrefix(name, ".kidea-upload-") {
				return nil
			}
			// Do not follow symlinks during backup archiving
			if d.Type()&os.ModeSymlink != 0 {
				return nil
			}

			rel, err := filepath.Rel(absSrc, absCur)
			if err != nil {
				return err
			}
			archiveName := sd.Label
			if rel != "." && rel != "" {
				archiveName = path.Join(sd.Label, sanitizeArchiveRelPath(rel))
			}

			info, err := d.Info()
			if err != nil {
				return err
			}
			if d.IsDir() {
				hdr, err := tar.FileInfoHeader(info, "")
				if err != nil {
					return err
				}
				hdr.Name = strings.TrimSuffix(archiveName, "/") + "/"
				return tw.WriteHeader(hdr)
			}
			if !info.Mode().IsRegular() {
				return nil
			}

			hdr, err := tar.FileInfoHeader(info, "")
			if err != nil {
				return err
			}
			hdr.Name = archiveName
			if err := tw.WriteHeader(hdr); err != nil {
				return err
			}
			f, err := os.Open(absCur)
			if err != nil {
				return err
			}
			_, copyErr := io.Copy(tw, io.LimitReader(f, info.Size()))
			_ = f.Close()
			if copyErr != nil {
				return copyErr
			}
			fileCount++
			return nil
		})
		if walkErr != nil {
			_ = tw.Close()
			_ = gw.Close()
			return 0, walkErr
		}
	}

	if err := tw.Close(); err != nil {
		_ = gw.Close()
		return 0, err
	}
	if err := gw.Close(); err != nil {
		return 0, err
	}
	if err := outFile.Close(); err != nil {
		return 0, err
	}
	return fileCount, nil
}

type namedDir struct {
	Label    string
	HostPath string
}

// extractTarGzSafely extracts regular files and directories into restoreDir with zip-slip & symlink guards.
func extractTarGzSafely(tarGzPath, restoreDir string, sampleOnly bool) (filesRestored int, sampleFile string, err error) {
	if err := os.MkdirAll(restoreDir, 0o755); err != nil {
		return 0, "", err
	}
	absRoot, err := filepath.Abs(restoreDir)
	if err != nil {
		return 0, "", err
	}

	f, err := os.Open(tarGzPath)
	if err != nil {
		return 0, "", err
	}
	defer f.Close()

	gr, err := gzip.NewReader(f)
	if err != nil {
		return 0, "", fmt.Errorf("arsip gzip backup rusak: %w", err)
	}
	defer gr.Close()

	tr := tar.NewReader(gr)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return 0, "", fmt.Errorf("arsip tar backup tidak valid: %w", err)
		}

		// Reject path traversal & absolute/volume escapes
		if HasPathTraversal(hdr.Name) {
			return 0, "", fmt.Errorf("arsip mengandung jalur traversal berbahaya: %q", hdr.Name)
		}
		rawSlash := strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(hdr.Name, "\\", "/")), "/")
		if rawSlash == "" || rawSlash == "." {
			continue
		}
		target := filepath.Join(absRoot, filepath.FromSlash(rawSlash))
		if target != absRoot && !strings.HasPrefix(target, absRoot+string(os.PathSeparator)) {
			return 0, "", fmt.Errorf("target ekstraksi berada di luar folder pemulihan: %q", hdr.Name)
		}

		switch hdr.Typeflag {
		case tar.TypeDir:
			if !sampleOnly {
				if err := os.MkdirAll(target, 0o755); err != nil {
					return 0, "", err
				}
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return 0, "", err
			}
			const maxEntryBytes = 8 * 1024 * 1024 * 1024 // 8 GiB safety ceiling per entry
			if hdr.Size < 0 || hdr.Size > maxEntryBytes {
				return 0, "", fmt.Errorf("ukuran berkas dalam arsip tidak wajar: %s", hdr.Name)
			}
			outF, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
			if err != nil {
				return 0, "", err
			}
			_, copyErr := io.CopyN(outF, tr, hdr.Size)
			closeErr := outF.Close()
			if copyErr != nil {
				return 0, "", copyErr
			}
			if closeErr != nil {
				return 0, "", closeErr
			}
			filesRestored++
			if sampleFile == "" {
				sampleFile = rawSlash
			}
			if sampleOnly {
				return filesRestored, sampleFile, nil
			}
		case tar.TypeSymlink, tar.TypeLink:
			return 0, "", fmt.Errorf("arsip mengandung symlink/hardlink yang ditolak demi keamanan: %q", hdr.Name)
		default:
			// Ignore PAX extended headers or unsupported non-regular entries
		}
	}
	return filesRestored, sampleFile, nil
}

func runResticCommand(ctx context.Context, passphrase string, args ...string) ([]byte, error) {
	bin, err := exec.LookPath("restic")
	if err != nil {
		return nil, errors.New("utilitas restic belum terpasang di server ini")
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	env := append([]string{}, os.Environ()...)
	if passphrase != "" {
		env = append(env, "RESTIC_PASSWORD="+passphrase)
	}
	cmd.Env = env
	return cmd.CombinedOutput()
}

func runRcloneCommand(ctx context.Context, args ...string) ([]byte, error) {
	bin, err := exec.LookPath("rclone")
	if err != nil {
		return nil, errors.New("utilitas rclone belum terpasang di server ini")
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	return cmd.CombinedOutput()
}
