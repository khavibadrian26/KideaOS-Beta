// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"errors"
	"io"
	"os"
	"path/filepath"
)

// FreeBytes mengikuti kapasitas yang bisa dipakai oleh akun layanan.
// UploadBytes juga memperhitungkan ruang pengaman dan unggahan lain.
type Volume struct {
	DeviceID     string `json:"deviceId"`
	MountPoint   string `json:"mountPoint"`
	Device       string `json:"device"`
	Filesystem   string `json:"filesystem"`
	TotalBytes   uint64 `json:"totalBytes"`
	FreeBytes    uint64 `json:"freeBytes"`
	ReserveBytes uint64 `json:"reserveBytes"`
	UploadBytes  uint64 `json:"uploadBytes"`
	ReadOnly     bool   `json:"readOnly"`
}

var (
	ErrCapacity = errors.New("Kapasitas folder tujuan tidak dapat diperiksa. Muat ulang folder dan coba lagi.")
	ErrNoSpace  = errors.New("Ruang untuk unggahan tidak cukup setelah menyisakan ruang pengaman.")
	ErrReadOnly = errors.New("Volume tujuan hanya bisa dibaca.")
)

// InspectVolume reads the live filesystem and mount identity of an open directory.
func InspectVolume(folder *os.File) (Volume, error) {
	v, err := probeVolume(folder)
	if err != nil {
		return Volume{}, err
	}
	describeVolume(folder, &v)
	return v, nil
}

func (m *Manager) spaceLocked(folder *os.File) (Volume, error) {
	v, err := m.probe(folder)
	if err != nil || v.TotalBytes == 0 || v.DeviceID == "" {
		return Volume{}, ErrCapacity
	}
	v.ReserveBytes = min(v.TotalBytes/20, 512<<20)
	if !v.ReadOnly && v.FreeBytes > v.ReserveBytes {
		remaining := v.FreeBytes - v.ReserveBytes
		if held := m.reserved[v.DeviceID]; held < remaining {
			v.UploadBytes = remaining - held
		}
	}
	return v, nil
}

// VolumeFor mengembalikan nil bila kapasitas tidak diketahui. Daftar berkas
// dan unduhan tetap tersedia walau unggahan harus ditunda.
func (m *Manager) VolumeFor(rel string) *Volume {
	_, norm, err := m.safePath(rel)
	if err != nil {
		return nil
	}
	folder, err := os.OpenInRoot(m.rootDir, filepath.Clean(filepath.FromSlash(norm[1:])))
	if err != nil {
		return nil
	}
	defer folder.Close()
	m.spaceMu.Lock()
	v, err := m.spaceLocked(folder)
	m.spaceMu.Unlock()
	if err != nil {
		return nil
	}
	describeVolume(folder, &v)
	return &v
}

// Ukuran yang diketahui dipesan sebelum membaca badan HTTP. Untuk aliran
// tanpa Content-Length pesan sedikit demi sedikit, sesuai ruang tersisa.
type uploadBudget struct {
	manager    *Manager
	folder     *os.File
	device     string
	pending    uint64
	known      bool
	sinceProbe uint64
	dst        io.Writer
}

const probeInterval = 4 << 20

func (m *Manager) beginUpload(folder *os.File, size int64) (*uploadBudget, error) {
	m.spaceMu.Lock()
	defer m.spaceMu.Unlock()
	v, err := m.spaceLocked(folder)
	if err != nil {
		return nil, err
	}
	if v.ReadOnly {
		return nil, ErrReadOnly
	}
	need := uint64(max(size, 0))
	if need > v.UploadBytes || v.FreeBytes <= v.ReserveBytes {
		return nil, ErrNoSpace
	}
	m.reserved[v.DeviceID] += need
	return &uploadBudget{manager: m, folder: folder, device: v.DeviceID, pending: need, known: size >= 0}, nil
}

func (b *uploadBudget) release(n uint64) {
	m := b.manager
	m.spaceMu.Lock()
	defer m.spaceMu.Unlock()
	b.pending -= n
	m.reserved[b.device] -= n
	if m.reserved[b.device] == 0 {
		delete(m.reserved, b.device)
	}
}

func (b *uploadBudget) check(need uint64) error {
	m := b.manager
	m.spaceMu.Lock()
	defer m.spaceMu.Unlock()
	v, err := m.spaceLocked(b.folder)
	if err != nil || v.DeviceID != b.device {
		return ErrCapacity
	}
	if v.ReadOnly {
		return ErrReadOnly
	}
	if v.FreeBytes < v.ReserveBytes || v.FreeBytes-v.ReserveBytes < m.reserved[b.device] {
		return ErrNoSpace
	}
	if need > b.pending {
		if b.known {
			return io.ErrUnexpectedEOF
		}
		extra := need - b.pending
		if extra > v.UploadBytes {
			return ErrNoSpace
		}
		add := min(v.UploadBytes, max(extra, uint64(probeInterval)))
		m.reserved[b.device] += add
		b.pending += add
	}
	b.sinceProbe = 0
	return nil
}

func (b *uploadBudget) Write(p []byte) (int, error) {
	if uint64(len(p)) > b.pending || b.sinceProbe >= probeInterval {
		if err := b.check(uint64(len(p))); err != nil {
			return 0, err
		}
	}
	n, err := b.dst.Write(p)
	b.release(uint64(n))
	b.sinceProbe += uint64(n)
	return n, err
}
