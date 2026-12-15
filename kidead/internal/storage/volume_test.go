// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDestinationCapacity(t *testing.T) {
	m := NewManager(t.TempDir())
	if m.VolumeFor("/../") != nil || m.VolumeFor("/missing") != nil {
		t.Fatal("invalid folder")
	}
	v := m.VolumeFor("/Media")
	if v == nil || v.MountPoint == "" || v.TotalBytes == 0 || v.FreeBytes < v.UploadBytes || v.ReserveBytes > 512<<20 {
		t.Fatalf("destination metadata: %+v", v)
	}
	t.Logf("volume: %+v", v)
	if os.Getenv("KIDEA_TEST_QEMU") == "1" && (v.Filesystem != "tmpfs" || v.MountPoint != "/tmp" || v.TotalBytes != 96<<20) {
		t.Fatal("not using the test mount")
	}
}

func TestUploadReservations(t *testing.T) {
	m := NewManager(t.TempDir())
	m.probe = func(*os.File) (Volume, error) {
		return Volume{TotalBytes: 1000, FreeBytes: 250, DeviceID: "disk-1"}, nil
	}
	folder, err := os.Open(m.RootDir())
	if err != nil {
		t.Fatal(err)
	}
	defer folder.Close()
	b, err := m.beginUpload(folder, 175)
	if err != nil {
		t.Fatal(err)
	}
	if v := m.VolumeFor("/Media"); v == nil || v.UploadBytes != 25 || v.ReserveBytes != 50 {
		t.Fatalf("wrong remaining capacity: %+v", v)
	}
	for _, size := range []int64{26, -1} {
		_, err := m.Upload(t.Context(), "/Media/second", strings.NewReader(strings.Repeat("x", 26)), size)
		if !errors.Is(err, ErrNoSpace) {
			t.Fatalf("concurrent upload size=%d: %v", size, err)
		}
	}
	b.release(b.pending)
	if v := m.VolumeFor("/Media"); v == nil || v.UploadBytes != 200 {
		t.Fatalf("reservation leaked: %+v", v)
	}
	if _, err := m.Upload(t.Context(), "/Media/exact", strings.NewReader(strings.Repeat("x", 200)), 200); err != nil {
		t.Fatal(err)
	}
	if len(m.reserved) != 0 {
		t.Fatal(m.reserved)
	}
}

func TestCapacityLostDuringTransfer(t *testing.T) {
	m := NewManager(t.TempDir())
	calls := 0
	m.probe = func(*os.File) (Volume, error) {
		calls++
		v := Volume{TotalBytes: 4 << 30, FreeBytes: 1 << 30, DeviceID: "one"}
		if calls > 1 {
			v.FreeBytes = 1
		}
		return v, nil
	}
	if _, err := m.Upload(t.Context(), "/Media/partial", strings.NewReader("complete"), 8); !errors.Is(err, ErrNoSpace) {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(m.RootDir(), "Media"))
	if err != nil || len(entries) != 0 || len(m.reserved) != 0 {
		t.Fatalf("leftover reservation or file: %v %v %v", entries, m.reserved, err)
	}
}

func TestUnknownAndReadOnlyVolume(t *testing.T) {
	m := NewManager(t.TempDir())
	m.probe = func(*os.File) (Volume, error) { return Volume{}, os.ErrPermission }
	if _, err := m.Upload(t.Context(), "a", strings.NewReader("x"), 1); !errors.Is(err, ErrCapacity) {
		t.Fatal(err)
	}
	if m.VolumeFor("/") != nil {
		t.Fatal("unknown capacity presented as zero")
	}
	m.probe = func(*os.File) (Volume, error) {
		return Volume{DeviceID: "x", TotalBytes: 1 << 40, FreeBytes: 1 << 39, ReadOnly: true}, nil
	}
	v := m.VolumeFor("/")
	if v.UploadBytes != 0 || v.ReserveBytes != 512<<20 {
		t.Fatal(v)
	}
	if _, err := m.Upload(t.Context(), "b", strings.NewReader("x"), 1); !errors.Is(err, ErrReadOnly) {
		t.Fatal(err)
	}
}
