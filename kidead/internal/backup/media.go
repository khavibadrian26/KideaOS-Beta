// SPDX-License-Identifier: Apache-2.0

package backup

import (
	"context"
	"errors"
	"fmt"
	"kidead/internal/helperproto"
	"kidead/internal/storage"
	"kidead/internal/system"
	"os"
	"path"
	"strings"
)

type BackupMedia struct {
	MountPoint   string `json:"mountPoint"`
	Label        string `json:"label"`
	UUID         string `json:"uuid"`
	FreeBytes    uint64 `json:"freeBytes"`
	ReadOnly     bool   `json:"readOnly"`
	SeparateDisk bool   `json:"separateDisk"`
}

func isMediaPath(path string) bool {
	return strings.HasPrefix(path, "/mnt/") || strings.HasPrefix(path, "/media/") || strings.HasPrefix(path, "/run/media/")
}

// Each lsblk branch represents a physical parent. LVM and RAID devices can
// appear under several parents, so a match on any branch means shared storage.
type diskIndex struct {
	parents map[string]map[string]bool
	mounts  map[string]system.BlockDevice
}

func indexDisks(drives []system.Drive) diskIndex {
	index := diskIndex{parents: make(map[string]map[string]bool), mounts: make(map[string]system.BlockDevice)}
	var visit func(system.BlockDevice, string)
	visit = func(node system.BlockDevice, diskID string) {
		if node.ID != "" && diskID != "" {
			if index.parents[node.ID] == nil {
				index.parents[node.ID] = make(map[string]bool)
			}
			index.parents[node.ID][diskID] = true
			for _, mp := range node.Mounts {
				if isMediaPath(mp) {
					index.mounts[mp] = node
				}
			}
		}
		for _, child := range node.Children {
			visit(child, diskID)
		}
	}
	for _, disk := range drives {
		visit(disk.BlockDevice, disk.ID)
	}
	return index
}

func (d diskIndex) separate(target string, sources []string) bool {
	if len(d.parents[target]) == 0 || len(sources) == 0 {
		return false
	}
	for _, source := range sources {
		if len(d.parents[source]) == 0 {
			return false
		}
		for disk := range d.parents[source] {
			if d.parents[target][disk] {
				return false
			}
		}
	}
	return true
}

func sourceDeviceIDs(nasRoot string, sources []namedDir) []string {
	dirs := []string{"/", nasRoot}
	for _, source := range sources {
		dirs = append(dirs, source.HostPath)
	}
	var ids []string
	for _, dir := range dirs {
		f, err := os.Open(dir)
		if err != nil {
			return nil
		}
		v, err := storage.InspectVolume(f)
		f.Close()
		if err != nil {
			return nil
		}
		ids = append(ids, v.DeviceID)
	}
	return ids
}

func (d diskIndex) inspect(f *os.File, sources []string) (BackupMedia, error) {
	volume, err := storage.InspectVolume(f)
	if err != nil {
		return BackupMedia{}, err
	}
	node, ok := d.mounts[volume.MountPoint]
	if !ok || node.ID != volume.DeviceID || volume.MountPoint != f.Name() {
		return BackupMedia{}, errors.New("identitas mount media cadangan tidak dapat diverifikasi")
	}
	return BackupMedia{
		MountPoint: volume.MountPoint, Label: node.Label, UUID: node.UUID,
		FreeBytes: volume.FreeBytes, ReadOnly: volume.ReadOnly,
		SeparateDisk: d.separate(node.ID, sources),
	}, nil
}

func (m *Manager) RecoveryMedia(ctx context.Context) []BackupMedia {
	index := indexDisks(system.PhysicalDrivesFresh(ctx))
	media := []BackupMedia{}
	if len(index.mounts) == 0 {
		return media
	}
	sources := sourceDeviceIDs(m.nasRoot, nil)
	for mount := range index.mounts {
		f, err := os.Open(mount)
		if err != nil {
			continue
		}
		item, err := index.inspect(f, sources)
		f.Close()
		if err == nil {
			media = append(media, item)
		}
	}
	return media
}

func (d diskIndex) targetMount(target string) string {
	for dir := path.Clean(target); isMediaPath(dir); dir = path.Dir(dir) {
		if _, ok := d.mounts[dir]; ok {
			if strings.HasPrefix(target, helperproto.DefaultUSBMountRoot+"/") && helperproto.ValidateUSBMountPoint(dir) != nil {
				return ""
			}
			return dir
		}
	}
	return ""
}

func (media BackupMedia) validate(job BackupJob) error {
	if media.ReadOnly {
		return errors.New("media cadangan hanya bisa dibaca")
	}
	if job.TargetVolumeUUID != "" && !strings.EqualFold(job.TargetVolumeUUID, media.UUID) {
		return errors.New("UUID volume berbeda. Sambungkan kembali media yang dipilih untuk tugas ini")
	}
	if job.RequireExternalDisk && (!media.SeparateDisk || job.TargetVolumeUUID == "") {
		return errors.New("disk fisik terpisah dari sistem dan sumber cadangan belum dapat dipastikan")
	}
	return nil
}

// Hold the mount open for the lifetime of the write so a normal unmount
// cannot expose a fallback directory on the system disk during the job.
func (m *Manager) checkBackupMedia(ctx context.Context, target string, job BackupJob, sources []namedDir) (BackupMedia, *os.File, error) {
	index := indexDisks(system.PhysicalDrivesFresh(ctx))
	mount := index.targetMount(target)
	if mount == "" {
		return BackupMedia{}, nil, errors.New("media cadangan belum terpasang atau tidak terdeteksi. Periksa sambungan drive")
	}
	for dir := path.Clean(target); dir != mount; dir = path.Dir(dir) {
		info, err := os.Lstat(dir)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || !info.IsDir() {
			return BackupMedia{}, nil, fmt.Errorf("folder tujuan tidak valid: %s", dir)
		}
	}
	f, err := os.Open(mount)
	if err != nil {
		return BackupMedia{}, nil, err
	}
	media, err := index.inspect(f, sourceDeviceIDs(m.nasRoot, sources))
	if err == nil {
		err = media.validate(job)
	}
	if err != nil {
		f.Close()
		return BackupMedia{}, nil, err
	}
	return media, f, nil
}
