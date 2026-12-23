// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"errors"
	"kidead/internal/auth"
	"kidead/internal/storage"
	"net/http"
)

func memberAllowed(method, path string) bool {
	if method == http.MethodGet && viewerRead(path) {
		return true
	}
	switch path {
	case "/api/storage/files":
		return method == http.MethodGet || method == http.MethodPost || method == http.MethodDelete
	case "/api/storage/transfer":
		return method == http.MethodGet || method == http.MethodHead || method == http.MethodPut
	default:
		return false
	}
}

func requireRoleAuth(authMgr *auth.Manager, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user := authMgr.CurrentUserFromRequest(r)
		if user == nil {
			writeErr(w, http.StatusUnauthorized, "authentication required")
			return
		}
		switch user.Role {
		case "admin":
			h(w, r)
		case "member":
			if !memberAllowed(r.Method, r.URL.Path) {
				writeErr(w, http.StatusForbidden, "administrator required")
				return
			}
			h(w, r)
		default:
			if r.Method != http.MethodGet || !viewerRead(r.URL.Path) {
				writeErr(w, http.StatusForbidden, "administrator required")
				return
			}
			h(w, r)
		}
	}
}

func newStorageFilesHandler(
	authMgr *auth.Manager,
	nasMgr *storage.Manager,
	addLog func(level, source, message string),
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user := authMgr.CurrentUserFromRequest(r)
		if user == nil {
			writeErr(w, http.StatusUnauthorized, "authentication required")
			return
		}
		if user.Role != "admin" && user.Role != "member" {
			writeErr(w, http.StatusForbidden, "administrator required")
			return
		}
		isMember := user.Role == "member"

		switch r.Method {
		case http.MethodGet:
			p := r.URL.Query().Get("path")
			if isMember {
				norm, items, readOnly, err := nasMgr.ListDirForUser(user.Username, p)
				if err != nil {
					if errors.Is(err, storage.ErrForbidden) {
						writeErr(w, http.StatusForbidden, err.Error())
						return
					}
					writeErr(w, http.StatusBadRequest, err.Error())
					return
				}
				var vol any
				if norm != "/" {
					vol = nasMgr.VolumeFor(norm)
				}
				writeJSON(w, http.StatusOK, map[string]any{"path": norm, "items": items, "volume": vol, "readOnly": readOnly})
				return
			}
			norm, items, err := nasMgr.ListDir(p)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"path": norm, "items": items, "volume": nasMgr.VolumeFor(norm), "readOnly": false})

		case http.MethodPost:
			var req struct {
				Action  string `json:"action"` // mkdir, write, read
				Path    string `json:"path"`
				Content string `json:"content"`
			}
			// Izinkan escape JSON untuk 128 KiB teks. Transfer biner memakai PUT.
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
				writeErr(w, http.StatusBadRequest, "Permintaan editor tidak valid atau terlalu besar.")
				return
			}
			if isMember {
				needWrite := req.Action == "mkdir" || req.Action == "write"
				if req.Action == "read" || needWrite {
					_, allowed, err := nasMgr.CheckUserPathAccess(user.Username, req.Path, needWrite)
					if err != nil {
						writeErr(w, http.StatusBadRequest, err.Error())
						return
					}
					if !allowed {
						writeErr(w, http.StatusForbidden, storage.ErrForbidden.Error())
						return
					}
				}
			}
			switch req.Action {
			case "mkdir":
				if err := nasMgr.CreateFolder(req.Path); err != nil {
					writeErr(w, http.StatusBadRequest, err.Error())
					return
				}
				addLog("INFO", "storage-nas", "Created NAS folder "+req.Path)
				writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
			case "write":
				if err := nasMgr.WriteFile(req.Path, req.Content); err != nil {
					writeErr(w, http.StatusBadRequest, err.Error())
					return
				}
				addLog("INFO", "storage-nas", "Saved NAS file "+req.Path)
				writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
			case "read":
				content, err := nasMgr.ReadFile(req.Path)
				if err != nil {
					writeErr(w, http.StatusBadRequest, err.Error())
					return
				}
				writeJSON(w, http.StatusOK, map[string]string{"content": content})
			default:
				writeErr(w, http.StatusBadRequest, "unknown action")
			}

		case http.MethodDelete:
			p := r.URL.Query().Get("path")
			if isMember {
				_, allowed, err := nasMgr.CanUserDeletePath(user.Username, p)
				if err != nil {
					writeErr(w, http.StatusBadRequest, err.Error())
					return
				}
				if !allowed {
					writeErr(w, http.StatusForbidden, storage.ErrForbidden.Error())
					return
				}
			}
			if err := nasMgr.DeletePath(p); err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			addLog("WARN", "storage-nas", "Deleted NAS path "+p)
			writeJSON(w, http.StatusOK, map[string]bool{"ok": true})

		default:
			writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	}
}
