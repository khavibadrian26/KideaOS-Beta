// SPDX-License-Identifier: Apache-2.0

package backup

// BackupJob defines a scheduled or manual backup task managed by KideaOS.
type BackupJob struct {
	ID                  string   `json:"id"`
	Name                string   `json:"name"`
	SourceFolders       []string `json:"sourceFolders"`
	TargetPath          string   `json:"targetPath"`
	RequireExternalDisk bool     `json:"requireExternalDisk,omitempty"`
	TargetVolumeUUID    string   `json:"targetVolumeUUID,omitempty"`
	IncludeSystemState  bool     `json:"includeSystemState,omitempty"`
	IncludeApps         []string `json:"includeApps,omitempty"`
	Engine              string   `json:"engine"`    // "native" | "restic" | "rclone"
	Schedule            string   `json:"schedule"`  // "manual" | "daily" | "weekly"
	Hour                int      `json:"hour"`      // 0-23 local time
	DayOfWeek           int      `json:"dayOfWeek"` // 0 (Minggu) - 6 (Sabtu)
	KeepLast            int      `json:"keepLast"`  // retention count (1-90)
	Encrypted           bool     `json:"encrypted"`
	HasPassphrase       bool     `json:"hasPassphrase"`
	Enabled             bool     `json:"enabled"`
	LastRunAt           string   `json:"lastRunAt,omitempty"`
	LastStatus          string   `json:"lastStatus,omitempty"` // "" | "running" | "success" | "error"
	LastError           string   `json:"lastError,omitempty"`
}

// BackupJobRequest represents create/update input from the API; keeps Passphrase out of public BackupJob.
type BackupJobRequest struct {
	ID                  string   `json:"id,omitempty"`
	Name                string   `json:"name"`
	SourceFolders       []string `json:"sourceFolders"`
	TargetPath          string   `json:"targetPath"`
	RequireExternalDisk bool     `json:"requireExternalDisk,omitempty"`
	TargetVolumeUUID    string   `json:"targetVolumeUUID,omitempty"`
	IncludeSystemState  bool     `json:"includeSystemState,omitempty"`
	IncludeApps         []string `json:"includeApps,omitempty"`
	Engine              string   `json:"engine"`
	Schedule            string   `json:"schedule"`
	Hour                int      `json:"hour"`
	DayOfWeek           int      `json:"dayOfWeek"`
	KeepLast            int      `json:"keepLast"`
	Encrypted           bool     `json:"encrypted"`
	Passphrase          string   `json:"passphrase,omitempty"`
	ClearPassphrase     bool     `json:"clearPassphrase,omitempty"`
	Enabled             bool     `json:"enabled"`
}

// BackupSnapshot describes a verifiable point-in-time backup artifact or external snapshot.
type BackupSnapshot struct {
	ID                   string `json:"id"`
	JobID                string `json:"jobId"`
	JobName              string `json:"jobName"`
	CreatedAt            string `json:"createdAt"`
	Engine               string `json:"engine"`
	ArchivePath          string `json:"archivePath"`
	ResticSnapshotID     string `json:"resticSnapshotId,omitempty"`
	FileCount            int    `json:"fileCount"`
	SizeBytes            int64  `json:"sizeBytes"`
	SHA256               string `json:"sha256,omitempty"`
	Encrypted            bool   `json:"encrypted"`
	SeparateDevice       bool   `json:"separateDevice"`   // different filesystem from all source folders
	DeviceVerifiable     bool   `json:"deviceVerifiable"` // filesystem comparison is conclusive
	SeparatePhysicalDisk bool     `json:"separatePhysicalDisk,omitempty"`
	TargetVolumeUUID     string   `json:"targetVolumeUUID,omitempty"`
	IncludesSystemState  bool     `json:"includesSystemState,omitempty"`
	IncludedApps         []string `json:"includedApps,omitempty"`
	TargetPath           string   `json:"targetPath"`
	VerifiedRestoreAt    string `json:"verifiedRestoreAt,omitempty"`
	VerifiedRestorePath  string `json:"verifiedRestorePath,omitempty"`
	VerifiedRestoreScope string `json:"verifiedRestoreScope,omitempty"`
	RestoreBlockedReason string `json:"restoreBlockedReason,omitempty"`
	Status               string `json:"status"` // "completed" | "failed"
	Error                string `json:"error,omitempty"`
}

// BackupToolStatus summarizes installed backup engines on the host.
type BackupToolStatus struct {
	NativeAvailable bool   `json:"nativeAvailable"`
	ResticAvailable bool   `json:"resticAvailable"`
	ResticVersion   string `json:"resticVersion,omitempty"`
	RcloneAvailable bool   `json:"rcloneAvailable"`
	RcloneVersion   string `json:"rcloneVersion,omitempty"`
}

// RestoreResult reports the outcome of a verified non-destructive restore.
type RestoreResult struct {
	SnapshotID    string `json:"snapshotId"`
	RestoredPath  string `json:"restoredPath"`
	FilesRestored int    `json:"filesRestored"`
	SampleFile    string `json:"sampleFile,omitempty"`
	VerifiedAt    string `json:"verifiedAt"`
}

type persistedJob struct {
	BackupJob
	Passphrase string `json:"passphrase,omitempty"`
}

type persistedState struct {
	Jobs      []persistedJob   `json:"jobs"`
	Snapshots []BackupSnapshot `json:"snapshots"`
}
