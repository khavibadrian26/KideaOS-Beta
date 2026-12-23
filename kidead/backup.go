// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"kidead/internal/auth"
	"kidead/internal/backup"
	"net/http"
	"strings"
)

func requireAdminOrSetupCode(authMgr *auth.Manager, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if user := authMgr.CurrentUserFromRequest(r); user != nil {
			if user.Role != "admin" {
				writeErr(w, http.StatusForbidden, "administrator required")
				return
			}
			h(w, r)
			return
		}
		if authMgr.SetupCode() != "" && authMgr.VerifySetupCode(r.Header.Get("X-Kidea-Activation-Code")) {
			h(w, r)
			return
		}
		writeErr(w, http.StatusUnauthorized, "autentikasi admin atau kode aktivasi yang valid diperlukan")
	}
}

func newBackupsStatusHandler(mgr *backup.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeErr(w, http.StatusMethodNotAllowed, "GET required")
			return
		}
		writeJSON(w, http.StatusOK, mgr.Status(r.Context()))
	}
}

func newBackupJobsHandler(mgr *backup.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, http.StatusOK, mgr.ListJobs())
		case http.MethodPost:
			var req backup.BackupJobRequest
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024)).Decode(&req); err != nil {
				writeErr(w, http.StatusBadRequest, "invalid json")
				return
			}
			job, err := mgr.UpsertJob(req)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, job)
		case http.MethodDelete:
			id := strings.TrimSpace(r.URL.Query().Get("id"))
			if id == "" {
				writeErr(w, http.StatusBadRequest, "parameter id wajib diisi")
				return
			}
			if err := mgr.DeleteJob(id); err != nil {
				writeErr(w, http.StatusNotFound, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		default:
			writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	}
}

func newBackupRunHandler(mgr *backup.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		var req struct {
			JobID string `json:"jobId"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		snap, err := mgr.RunJob(r.Context(), req.JobID)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"ok":       false,
				"error":    err.Error(),
				"snapshot": snap,
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":       true,
			"snapshot": snap,
		})
	}
}

func newBackupRestoreHandler(mgr *backup.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		var req struct {
			SnapshotID string `json:"snapshotId"`
			Passphrase string `json:"passphrase"`
			SampleOnly bool   `json:"sampleOnly"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		res, err := mgr.RestoreSnapshot(r.Context(), req.SnapshotID, req.Passphrase, req.SampleOnly)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":     true,
			"result": res,
		})
	}
}

func newBackupSnapshotsHandler(mgr *backup.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			writeErr(w, http.StatusMethodNotAllowed, "DELETE required")
			return
		}
		id := strings.TrimSpace(r.URL.Query().Get("snapshotId"))
		if id == "" {
			writeErr(w, http.StatusBadRequest, "parameter snapshotId wajib diisi")
			return
		}
		if err := mgr.DeleteSnapshot(id); err != nil {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

func newRecoveryScanHandler(mgr *backup.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		archives, err := mgr.ListRecoveryArchives(r.URL.Query().Get("folder"))
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, archives)
	}
}

func newRecoveryRestoreHandler(mgr *backup.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req backup.ArchiveRestoreRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768)).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "Permintaan pemulihan tidak valid.")
			return
		}
		result, err := mgr.RestoreArchive(r.Context(), req)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, result)
	}
}

func newRecoveryResticScanHandler(mgr *backup.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Folder     string `json:"folder"`
			Passphrase string `json:"passphrase"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "Permintaan pemindaian Restic tidak valid.")
			return
		}
		snaps, err := mgr.ListResticRecoverySnapshots(r.Context(), req.Folder, req.Passphrase)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, snaps)
	}
}

func newRecoveryResticRestoreHandler(mgr *backup.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Folder     string `json:"folder"`
			SnapshotID string `json:"snapshotId"`
			Passphrase string `json:"passphrase"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "Permintaan pemulihan Restic tidak valid.")
			return
		}
		result, err := mgr.RestoreResticRecoverySnapshot(r.Context(), req.Folder, req.SnapshotID, req.Passphrase)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, result)
	}
}
