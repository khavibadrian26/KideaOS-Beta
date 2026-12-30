// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const uploadCopyBufSize = 512 << 10

var uploadBufPool = sync.Pool{
	New: func() any {
		buf := make([]byte, uploadCopyBufSize)
		return &buf
	},
}

const (
	MaxUploadBytes int64 = 8 << 30
	// StagingPrefix is reserved for unfinished uploads, backups and restores.
	StagingPrefix = ".kidea-upload-"
)

var (
	ErrInvalidPath = errors.New("jalur NAS tidak valid")
	ErrTooLarge    = errors.New("ukuran berkas melebihi batas 8 GiB")
)

type UploadResult struct {
	Path      string `json:"path"`
	SizeBytes int64  `json:"sizeBytes"`
	SHA256    string `json:"sha256"`
}

func isStaging(name string) bool {
	return strings.HasPrefix(strings.ToLower(name), StagingPrefix)
}

// OpenFile hanya mengembalikan berkas biasa yang berada di dalam NAS.
func (m *Manager) OpenFile(rel string) (*os.File, os.FileInfo, error) {
	_, norm, err := m.safePath(rel)
	if err != nil {
		return nil, nil, err
	}
	if norm == "/" || strings.HasSuffix(rel, "/") {
		return nil, nil, ErrInvalidPath
	}
	f, err := os.OpenInRoot(m.rootDir, filepath.FromSlash(norm[1:]))
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		f.Close()
		if err != nil {
			return nil, nil, err
		}
		return nil, nil, ErrInvalidPath
	}
	return f, info, nil
}

// Upload menulis satu kali, lalu menerbitkan hasil lengkap tanpa menimpa nama lama.
// Batas juga diterapkan pada pengiriman tanpa Content-Length.
func (m *Manager) Upload(ctx context.Context, rel string, src io.Reader, size int64) (UploadResult, error) {
	var result UploadResult
	if size > MaxUploadBytes {
		return result, ErrTooLarge
	}
	_, norm, err := m.safePath(rel)
	if err != nil {
		return result, err
	}
	if norm == "/" || strings.HasSuffix(rel, "/") {
		return result, ErrInvalidPath
	}
	root, err := os.OpenRoot(m.rootDir)
	if err != nil {
		return result, err
	}
	defer root.Close()
	target := filepath.FromSlash(norm[1:])
	dir, err := root.OpenRoot(filepath.Dir(target))
	if err != nil {
		return result, err
	}
	defer dir.Close()
	name := filepath.Base(target)
	if _, err := dir.Lstat(name); err == nil {
		return result, os.ErrExist
	} else if !errors.Is(err, os.ErrNotExist) {
		return result, err
	}

	folder, err := dir.Open(".")
	if err != nil {
		return result, err
	}
	defer folder.Close()
	budget, err := m.beginUpload(folder, size)
	if err != nil {
		return result, err
	}
	defer func() { budget.release(budget.pending) }()
	f, tmp, err := createUpload(dir, folder)
	if err != nil {
		return result, err
	}
	if tmp != "" {
		defer dir.Remove(tmp)
	}
	defer f.Close()
	budget.dst = f
	hash := sha256.New()
	bufPtr := uploadBufPool.Get().(*[]byte)
	defer uploadBufPool.Put(bufPtr)
	n, err := io.CopyBuffer(io.MultiWriter(budget, hash), io.LimitReader(src, MaxUploadBytes+1), *bufPtr)
	if err == nil {
		switch {
		case n > MaxUploadBytes:
			err = ErrTooLarge
		case size >= 0 && n != size:
			err = io.ErrUnexpectedEOF
		case ctx.Err() != nil:
			err = ctx.Err()
		default:
			err = f.Sync()
		}
	}
	if err != nil {
		return result, err
	}
	if err := budget.check(0); err != nil {
		return result, err
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	// Dua unggahan dapat lolos dari Lstat bersamaan. Hanya satu boleh berhasil.
	if err := publishUpload(folder, f, tmp, name); err != nil {
		return result, err
	}
	return UploadResult{Path: norm, SizeBytes: n, SHA256: hex.EncodeToString(hash.Sum(nil))}, nil
}

func namedUpload(dir *os.Root) (*os.File, string, error) {
	tmp := StagingPrefix + rand.Text()
	f, err := dir.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	return f, tmp, err
}
