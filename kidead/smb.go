// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"kidead/internal/auth"
	"kidead/internal/helperclient"
	"kidead/internal/helperproto"
	"kidead/internal/storage"
	"net/http"
	"strings"
)

// SMBRuntimeStatus reports whether kidea-helper and Samba are genuinely available on this host.
type SMBRuntimeStatus struct {
	HelperAvailable bool     `json:"helperAvailable"`
	Installed       bool     `json:"installed"`
	Running         bool     `json:"running"`
	ShareCount      int      `json:"shareCount"`
	ActiveShares    []string `json:"activeShares,omitempty"`
	SMBUsers        []string `json:"smbUsers,omitempty"`
	Detail          string   `json:"detail"`
}

func querySMBStatus(ctx context.Context, client helperclient.Client) SMBRuntimeStatus {
	if client == nil {
		return SMBRuntimeStatus{
			HelperAvailable: false,
			Detail:          helperUnavailableMessage,
		}
	}
	st, err := client.SMBStatus(ctx)
	if err != nil {
		if errors.Is(err, helperclient.ErrUnavailable) {
			return SMBRuntimeStatus{
				HelperAvailable: false,
				Detail:          helperUnavailableMessage,
			}
		}
		return SMBRuntimeStatus{
			HelperAvailable: true,
			Detail:          err.Error(),
		}
	}
	return SMBRuntimeStatus{
		HelperAvailable: true,
		Installed:       st.Installed,
		Running:         st.Running,
		ShareCount:      st.ShareCount,
		ActiveShares:    st.ActiveShares,
		SMBUsers:        st.SMBUsers,
		Detail:          st.Detail,
	}
}

func isSMBProtocol(protocol string) bool {
	upper := strings.ToUpper(strings.TrimSpace(protocol))
	return upper == "" || strings.Contains(upper, "SMB")
}

func buildSMBShareSpecs(shares []storage.ShareConfig) []helperproto.SMBShareSpec {
	specs := make([]helperproto.SMBShareSpec, 0, len(shares))
	for _, s := range shares {
		if !isSMBProtocol(s.Protocol) {
			continue
		}
		if helperproto.ValidateSMBShareID(s.ID) != nil ||
			helperproto.ValidateSMBShareName(s.Name) != nil ||
			helperproto.ValidateSMBSharePath(s.Path) != nil {
			continue
		}
		access := s.Access
		if helperproto.ValidateSMBShareAccess(access) != nil {
			access = "Read/Write"
		}
		allowed := make([]string, 0, len(s.AllowedUsers))
		seen := make(map[string]struct{}, len(s.AllowedUsers))
		for _, u := range s.AllowedUsers {
			if helperproto.ValidateSMBUsername(u) != nil {
				continue
			}
			if _, ok := seen[u]; ok {
				continue
			}
			seen[u] = struct{}{}
			allowed = append(allowed, u)
		}
		comment := s.Description
		if helperproto.ValidateSMBComment(comment) != nil {
			comment = ""
		}
		// Never expose an enabled Samba share unless at least one valid user is allowed.
		specs = append(specs, helperproto.SMBShareSpec{
			ID:           s.ID,
			Name:         s.Name,
			Path:         s.Path,
			Access:       access,
			Enabled:      s.Enabled && len(allowed) > 0,
			AllowedUsers: allowed,
			Comment:      comment,
		})
	}
	return specs
}

func syncSharesToHelper(ctx context.Context, client helperclient.Client, nasMgr *storage.Manager) (helperproto.SMBSyncResult, error) {
	if client == nil {
		return helperproto.SMBSyncResult{}, helperclient.ErrUnavailable
	}
	specs := buildSMBShareSpecs(nasMgr.GetShares())
	return client.SMBSync(ctx, helperproto.SMBSyncParams{Shares: specs})
}

type shareWithSyncStatus struct {
	storage.ShareConfig
	SMBSynced bool   `json:"smbSynced"`
	SMBError  string `json:"smbError,omitempty"`
	NFSSynced bool   `json:"nfsSynced,omitempty"`
	NFSError  string `json:"nfsError,omitempty"`
}

func syncBestEffortMessage(err error) (bool, string) {
	if err == nil {
		return true, ""
	}
	if errors.Is(err, helperclient.ErrUnavailable) {
		return false, helperUnavailableMessage
	}
	return false, err.Error()
}

func newSharesHandler(
	authMgr *auth.Manager,
	nasMgr *storage.Manager,
	helperClient helperclient.Client,
	addLog func(level, src, msg string),
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user := authMgr.CurrentUserFromRequest(r)
		if user == nil {
			writeErr(w, http.StatusUnauthorized, "authentication required")
			return
		}
		if user.Role != "admin" {
			writeErr(w, http.StatusForbidden, "administrator required")
			return
		}

		switch r.Method {
		case http.MethodGet:
			writeJSON(w, http.StatusOK, nasMgr.GetShares())

		case http.MethodPost:
			var req struct {
				Action       string   `json:"action"`
				ID           string   `json:"id"`
				Name         string   `json:"name"`
				Path         string   `json:"path"`
				Protocol     string   `json:"protocol"`
				Access       string   `json:"access"`
				Description  string   `json:"description"`
				AllowedUsers []string `json:"allowedUsers"`
				NFSClients   []string `json:"nfsClients"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req); err != nil {
				writeErr(w, http.StatusBadRequest, "invalid json")
				return
			}

			if req.Action == "toggle" {
				s, err := nasMgr.ToggleShare(req.ID)
				if err != nil {
					writeErr(w, http.StatusNotFound, err.Error())
					return
				}
				_, syncErr := syncSharesToHelper(r.Context(), helperClient, nasMgr)
				synced, errMsg := syncBestEffortMessage(syncErr)
				nfsSynced, nfsErrMsg := false, ""
				if isNFSProtocol(s.Protocol) {
					_, nErr := syncNFSSharesToHelper(r.Context(), helperClient, nasMgr)
					nfsSynced, nfsErrMsg = syncBestEffortMessage(nErr)
				}
				addLog("INFO", "storage-nas", fmt.Sprintf("Toggled share %s -> enabled=%v (smbSynced=%v, nfsSynced=%v)", s.Name, s.Enabled, synced, nfsSynced))
				writeJSON(w, http.StatusOK, shareWithSyncStatus{
					ShareConfig: *s,
					SMBSynced:   synced,
					SMBError:    errMsg,
					NFSSynced:   nfsSynced,
					NFSError:    nfsErrMsg,
				})
				return
			}

			if req.Action == "update-nfs-clients" {
				for _, c := range req.NFSClients {
					if err := helperproto.ValidateNFSClient(c); err != nil {
						writeErr(w, http.StatusBadRequest, err.Error())
						return
					}
				}
				s, err := nasMgr.UpdateShareNFSClients(req.ID, req.NFSClients)
				if err != nil {
					writeErr(w, http.StatusNotFound, err.Error())
					return
				}
				_, nErr := syncNFSSharesToHelper(r.Context(), helperClient, nasMgr)
				nfsSynced, nfsErrMsg := syncBestEffortMessage(nErr)
				addLog("INFO", "storage-nfs", fmt.Sprintf("Updated NFS clients for share %s (%d clients, nfsSynced=%v)", s.Name, len(s.NFSClients), nfsSynced))
				writeJSON(w, http.StatusOK, shareWithSyncStatus{
					ShareConfig: *s,
					NFSSynced:   nfsSynced,
					NFSError:    nfsErrMsg,
				})
				return
			}

			if req.Action == "update-users" {
				for _, u := range req.AllowedUsers {
					if err := helperproto.ValidateSMBUsername(u); err != nil {
						writeErr(w, http.StatusBadRequest, fmt.Sprintf("pengguna '%s' tidak didukung SMB: %v", u, err))
						return
					}
				}
				s, err := nasMgr.UpdateShareUsers(req.ID, req.AllowedUsers)
				if err != nil {
					writeErr(w, http.StatusNotFound, err.Error())
					return
				}
				_, syncErr := syncSharesToHelper(r.Context(), helperClient, nasMgr)
				synced, errMsg := syncBestEffortMessage(syncErr)
				addLog("INFO", "storage-nas", fmt.Sprintf("Updated allowed users for share %s (%d users, smbSynced=%v)", s.Name, len(s.AllowedUsers), synced))
				writeJSON(w, http.StatusOK, shareWithSyncStatus{
					ShareConfig: *s,
					SMBSynced:   synced,
					SMBError:    errMsg,
				})
				return
			}

			allowed := req.AllowedUsers
			if len(allowed) == 0 && isSMBProtocol(req.Protocol) && helperproto.ValidateSMBUsername(user.Username) == nil {
				allowed = []string{user.Username}
			}
			for _, u := range allowed {
				if err := helperproto.ValidateSMBUsername(u); err != nil {
					writeErr(w, http.StatusBadRequest, fmt.Sprintf("pengguna '%s' tidak didukung SMB: %v", u, err))
					return
				}
			}
			if isNFSProtocol(req.Protocol) {
				for _, c := range req.NFSClients {
					if err := helperproto.ValidateNFSClient(c); err != nil {
						writeErr(w, http.StatusBadRequest, err.Error())
						return
					}
				}
			}
			if (isSMBProtocol(req.Protocol) || isNFSProtocol(req.Protocol)) && strings.TrimSpace(req.Name) != "" {
				if err := helperproto.ValidateSMBShareName(strings.TrimSpace(req.Name)); err != nil {
					writeErr(w, http.StatusBadRequest, err.Error())
					return
				}
			}

			s := nasMgr.AddShareFull(req.Name, req.Path, req.Protocol, req.Access, req.Description, allowed, req.NFSClients)
			synced, errMsg := false, ""
			if isSMBProtocol(s.Protocol) {
				_, syncErr := syncSharesToHelper(r.Context(), helperClient, nasMgr)
				synced, errMsg = syncBestEffortMessage(syncErr)
			}
			nfsSynced, nfsErrMsg := false, ""
			if isNFSProtocol(s.Protocol) {
				_, nErr := syncNFSSharesToHelper(r.Context(), helperClient, nasMgr)
				nfsSynced, nfsErrMsg = syncBestEffortMessage(nErr)
			}
			addLog("INFO", "storage-nas", fmt.Sprintf("Added NAS share %s (%s, smbSynced=%v, nfsSynced=%v)", s.Name, s.Protocol, synced, nfsSynced))
			writeJSON(w, http.StatusOK, shareWithSyncStatus{
				ShareConfig: s,
				SMBSynced:   synced,
				SMBError:    errMsg,
				NFSSynced:   nfsSynced,
				NFSError:    nfsErrMsg,
			})

		case http.MethodDelete:
			id := r.URL.Query().Get("id")
			if err := nasMgr.DeleteShare(id); err != nil {
				writeErr(w, http.StatusNotFound, err.Error())
				return
			}
			_, syncErr := syncSharesToHelper(r.Context(), helperClient, nasMgr)
			synced, errMsg := syncBestEffortMessage(syncErr)
			_, nErr := syncNFSSharesToHelper(r.Context(), helperClient, nasMgr)
			nfsSynced, nfsErrMsg := syncBestEffortMessage(nErr)
			addLog("WARN", "storage-nas", fmt.Sprintf("Removed NAS share %s (smbSynced=%v, nfsSynced=%v)", id, synced, nfsSynced))
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":        true,
				"smbSynced": synced,
				"smbError":  errMsg,
				"nfsSynced": nfsSynced,
				"nfsError":  nfsErrMsg,
			})

		default:
			writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	}
}

func newSMBUsersHandler(
	authMgr *auth.Manager,
	helperClient helperclient.Client,
	addLog func(level, src, msg string),
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user := authMgr.CurrentUserFromRequest(r)
		if user == nil {
			writeErr(w, http.StatusUnauthorized, "authentication required")
			return
		}
		if user.Role != "admin" {
			writeErr(w, http.StatusForbidden, "administrator required")
			return
		}
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST diperlukan")
			return
		}

		var req struct {
			Action   string `json:"action"`
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "format JSON tidak valid")
			return
		}
		if req.Action == "" {
			req.Action = "set"
		}
		if err := helperproto.ValidateSMBUsername(req.Username); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}

		if req.Action == "set" {
			userExists := false
			for _, u := range authMgr.ListUsers() {
				if u.Username == req.Username {
					userExists = true
					break
				}
			}
			if !userExists {
				writeErr(w, http.StatusNotFound, fmt.Sprintf("akun KIDEA '%s' tidak ditemukan", req.Username))
				return
			}
			if err := helperproto.ValidateSMBPassword(req.Password); err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
		} else if req.Action != "remove" {
			writeErr(w, http.StatusBadRequest, "aksi harus 'set' atau 'remove'")
			return
		}

		if helperClient == nil {
			writeErr(w, http.StatusServiceUnavailable, helperUnavailableMessage)
			return
		}

		if req.Action == "set" {
			res, err := helperClient.SMBSetUser(r.Context(), helperproto.SMBUserSetParams{
				Username: req.Username,
				Password: req.Password,
			})
			if err != nil {
				if errors.Is(err, helperclient.ErrUnavailable) {
					writeErr(w, http.StatusServiceUnavailable, helperUnavailableMessage)
					return
				}
				addLog("ERROR", "smb", fmt.Sprintf("Gagal mengatur akses SMB untuk %s oleh admin %s: %v", req.Username, user.Username, err))
				writeErr(w, http.StatusBadGateway, err.Error())
				return
			}
			addLog("INFO", "smb", fmt.Sprintf("Admin %s mengaktifkan/memperbarui kata sandi SMB untuk %s", user.Username, req.Username))
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":        true,
				"result":    res,
				"smbStatus": querySMBStatus(r.Context(), helperClient),
			})
			return
		}

		res, err := helperClient.SMBRemoveUser(r.Context(), helperproto.SMBUserRemoveParams{
			Username: req.Username,
		})
		if err != nil {
			if errors.Is(err, helperclient.ErrUnavailable) {
				writeErr(w, http.StatusServiceUnavailable, helperUnavailableMessage)
				return
			}
			addLog("ERROR", "smb", fmt.Sprintf("Gagal mencabut akses SMB untuk %s oleh admin %s: %v", req.Username, user.Username, err))
			writeErr(w, http.StatusBadGateway, err.Error())
			return
		}
		addLog("WARN", "smb", fmt.Sprintf("Admin %s mencabut akses SMB untuk %s", user.Username, req.Username))
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":        true,
			"result":    res,
			"smbStatus": querySMBStatus(r.Context(), helperClient),
		})
	}
}

func newSharesSyncHandler(
	authMgr *auth.Manager,
	nasMgr *storage.Manager,
	helperClient helperclient.Client,
	addLog func(level, src, msg string),
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user := authMgr.CurrentUserFromRequest(r)
		if user == nil {
			writeErr(w, http.StatusUnauthorized, "authentication required")
			return
		}
		if user.Role != "admin" {
			writeErr(w, http.StatusForbidden, "administrator required")
			return
		}
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST diperlukan")
			return
		}
		res, err := syncSharesToHelper(r.Context(), helperClient, nasMgr)
		if err != nil {
			if errors.Is(err, helperclient.ErrUnavailable) {
				writeErr(w, http.StatusServiceUnavailable, helperUnavailableMessage)
				return
			}
			addLog("ERROR", "smb", fmt.Sprintf("Sinkronisasi SMB gagal oleh %s: %v", user.Username, err))
			writeErr(w, http.StatusBadGateway, err.Error())
			return
		}
		addLog("INFO", "smb", fmt.Sprintf("Admin %s menyinkronkan %d share SMB ke Samba", user.Username, len(res.AppliedShares)))
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":        true,
			"result":    res,
			"smbStatus": querySMBStatus(r.Context(), helperClient),
		})
	}
}

func newSetupStateHandler(authMgr *auth.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user := authMgr.CurrentUserFromRequest(r)
		if user == nil {
			writeErr(w, http.StatusUnauthorized, "authentication required")
			return
		}
		if user.Role != "admin" {
			writeErr(w, http.StatusForbidden, "administrator required")
			return
		}

		switch r.Method {
		case http.MethodGet:
			raw, err := authMgr.GetSetupState()
			if err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
			if raw == nil {
				writeJSON(w, http.StatusOK, map[string]any{"state": nil})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"state": raw})

		case http.MethodPost:
			var raw json.RawMessage
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024)).Decode(&raw); err != nil {
				writeErr(w, http.StatusBadRequest, "format JSON status setup tidak valid")
				return
			}
			// Support either { "state": {...} } wrapper or direct state object.
			var wrapper struct {
				State json.RawMessage `json:"state"`
			}
			if err := json.Unmarshal(raw, &wrapper); err == nil && len(wrapper.State) > 0 && string(wrapper.State) != "null" {
				raw = wrapper.State
			}
			if err := authMgr.SaveSetupState(raw); err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})

		default:
			writeErr(w, http.StatusMethodNotAllowed, "GET atau POST diperlukan")
		}
	}
}
