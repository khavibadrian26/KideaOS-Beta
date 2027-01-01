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
	"kidead/internal/system"
	"net/http"
	"strings"
)

// NFSRuntimeStatus reports whether kidea-helper and nfs-kernel-server are available on this host.
type NFSRuntimeStatus struct {
	HelperAvailable bool     `json:"helperAvailable"`
	Installed       bool     `json:"installed"`
	Running         bool     `json:"running"`
	ExportCount     int      `json:"exportCount"`
	ActiveExports   []string `json:"activeExports,omitempty"`
	Detail          string   `json:"detail"`
}

func queryNFSStatus(ctx context.Context, client helperclient.Client) NFSRuntimeStatus {
	if client == nil {
		return NFSRuntimeStatus{
			HelperAvailable: false,
			Detail:          helperUnavailableMessage,
		}
	}
	st, err := client.NFSStatus(ctx)
	if err != nil {
		if errors.Is(err, helperclient.ErrUnavailable) {
			return NFSRuntimeStatus{
				HelperAvailable: false,
				Detail:          helperUnavailableMessage,
			}
		}
		return NFSRuntimeStatus{
			HelperAvailable: true,
			Detail:          err.Error(),
		}
	}
	return NFSRuntimeStatus{
		HelperAvailable: true,
		Installed:       st.Installed,
		Running:         st.Running,
		ExportCount:     st.ExportCount,
		ActiveExports:   st.ActiveExports,
		Detail:          st.Detail,
	}
}

func isNFSProtocol(protocol string) bool {
	return strings.Contains(strings.ToUpper(strings.TrimSpace(protocol)), "NFS")
}

func buildNFSExportSpecs(shares []storage.ShareConfig) []helperproto.NFSExportSpec {
	specs := make([]helperproto.NFSExportSpec, 0, len(shares))
	for _, s := range shares {
		if !isNFSProtocol(s.Protocol) {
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
		clients := make([]string, 0, len(s.NFSClients))
		seen := make(map[string]bool)
		for _, c := range s.NFSClients {
			cl := strings.TrimSpace(c)
			if helperproto.ValidateNFSClient(cl) != nil || seen[cl] {
				continue
			}
			seen[cl] = true
			clients = append(clients, cl)
		}
		specs = append(specs, helperproto.NFSExportSpec{
			ID:             s.ID,
			Name:           s.Name,
			Path:           s.Path,
			Access:         access,
			AllowedClients: clients,
			Enabled:        s.Enabled && len(clients) > 0,
		})
	}
	return specs
}

func syncNFSSharesToHelper(ctx context.Context, client helperclient.Client, nasMgr *storage.Manager) (helperproto.NFSSyncResult, error) {
	if client == nil {
		return helperproto.NFSSyncResult{}, helperclient.ErrUnavailable
	}
	specs := buildNFSExportSpecs(nasMgr.GetShares())
	return client.NFSSync(ctx, helperproto.NFSSyncParams{Exports: specs})
}

func newNFSSyncHandler(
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
		res, err := syncNFSSharesToHelper(r.Context(), helperClient, nasMgr)
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, helperclient.ErrUnavailable) {
				status = http.StatusServiceUnavailable
			}
			writeErr(w, status, err.Error())
			return
		}
		addLog("INFO", "storage-nfs", fmt.Sprintf("Sinkronisasi NFS berhasil (%d ekspor aktif)", res.AppliedCount))
		writeJSON(w, http.StatusOK, res)
	}
}

func newStoragePoolsHandler(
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
		if r.Method == http.MethodGet {
			writeJSON(w, http.StatusOK, map[string]any{
				"pools": nasMgr.GetPools(),
			})
			return
		}
		if user.Role != "admin" {
			writeErr(w, http.StatusForbidden, "administrator required")
			return
		}
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "GET or POST required")
			return
		}
		var req struct {
			Name           string   `json:"name"`
			RaidLevel      string   `json:"raidLevel"`
			Filesystem     string   `json:"filesystem"`
			Devices        []string `json:"devices"`
			ConfirmDestroy bool     `json:"confirmDestroy"`
			Password       string   `json:"password"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "format JSON tidak valid")
			return
		}
		if strings.TrimSpace(req.Password) == "" {
			writeErr(w, http.StatusBadRequest, "kata sandi admin wajib diisi untuk membuat storage pool")
			return
		}
		if err := authMgr.VerifyPassword(user.Username, req.Password); err != nil {
			writeErr(w, http.StatusUnauthorized, "kata sandi admin tidak cocok")
			return
		}
		params := helperproto.PoolCreateParams{
			Name:           req.Name,
			RaidLevel:      req.RaidLevel,
			Filesystem:     req.Filesystem,
			Devices:        req.Devices,
			ConfirmDestroy: req.ConfirmDestroy,
		}
		if err := helperproto.ValidatePoolCreateParams(params); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		res, err := helperClient.PoolCreate(r.Context(), params)
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, helperclient.ErrUnavailable) {
				status = http.StatusServiceUnavailable
			}
			writeErr(w, status, err.Error())
			return
		}
		system.InvalidatePhysicalDrivesCache()
		addLog("WARN", "storage-pool", fmt.Sprintf("Storage pool %s (%s/%s, %d disk) dibuat di %s", res.Name, res.RaidLevel, res.Filesystem, len(params.Devices), res.MountPath))
		writeJSON(w, http.StatusOK, res)
	}
}

func newStoragePoolReplaceHandler(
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
			ArrayDevice    string `json:"arrayDevice"`
			RemoveDevice   string `json:"removeDevice"`
			AddDevice      string `json:"addDevice"`
			ConfirmDestroy bool   `json:"confirmDestroy"`
			Password       string `json:"password"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "format JSON tidak valid")
			return
		}
		if strings.TrimSpace(req.Password) == "" {
			writeErr(w, http.StatusBadRequest, "kata sandi admin wajib diisi untuk mengganti disk pool")
			return
		}
		if err := authMgr.VerifyPassword(user.Username, req.Password); err != nil {
			writeErr(w, http.StatusUnauthorized, "kata sandi admin tidak cocok")
			return
		}
		params := helperproto.PoolReplaceDiskParams{
			ArrayDevice:    req.ArrayDevice,
			RemoveDevice:   req.RemoveDevice,
			AddDevice:      req.AddDevice,
			ConfirmDestroy: req.ConfirmDestroy,
		}
		if err := helperproto.ValidatePoolReplaceDiskParams(params); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		res, err := helperClient.PoolReplaceDisk(r.Context(), params)
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, helperclient.ErrUnavailable) {
				status = http.StatusServiceUnavailable
			}
			writeErr(w, status, err.Error())
			return
		}
		system.InvalidatePhysicalDrivesCache()
		addLog("WARN", "storage-pool", fmt.Sprintf("Penggantian disk %s pada %s dijalankan", params.AddDevice, params.ArrayDevice))
		writeJSON(w, http.StatusOK, res)
	}
}
