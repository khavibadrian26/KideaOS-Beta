// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"kidead/internal/auth"
	"kidead/internal/helperclient"
	"kidead/internal/helperproto"
	"net/http"
	"time"
)

const helperUnavailableMessage = "Fitur ini hanya tersedia pada instalasi KIDEA OS"

type powerActionRequest struct {
	Action   string `json:"action"`
	Password string `json:"password"`
	Unit     string `json:"unit,omitempty"`
}

func newPowerHandler(authMgr *auth.Manager, client helperclient.Client, addLog func(level, source, message string)) http.HandlerFunc {
	if addLog == nil {
		addLog = func(string, string, string) {}
	}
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
			if client == nil {
				writeJSON(w, http.StatusOK, map[string]any{
					"available": false,
					"reason":    helperUnavailableMessage,
				})
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 750*time.Millisecond)
			defer cancel()
			ping, err := client.Ping(ctx)
			if err != nil {
				writeJSON(w, http.StatusOK, map[string]any{
					"available": false,
					"reason":    helperUnavailableMessage,
				})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"available": true,
				"version":   ping.Version,
				"commit":    ping.Commit,
			})

		case http.MethodPost:
			dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
			dec.DisallowUnknownFields()
			var req powerActionRequest
			if err := dec.Decode(&req); err != nil {
				writeErr(w, http.StatusBadRequest, "permintaan JSON tidak valid")
				return
			}
			var extra any
			if err := dec.Decode(&extra); err != io.EOF {
				writeErr(w, http.StatusBadRequest, "permintaan mengandung data tambahan yang tidak valid")
				return
			}

			switch req.Action {
			case "reboot", "shutdown":
				if req.Unit != "" {
					writeErr(w, http.StatusBadRequest, "parameter unit hanya untuk restart-service")
					return
				}
			case "restart-service":
				if req.Unit == "" {
					req.Unit = helperproto.UnitKidead
				}
				if err := helperproto.ValidateServiceUnit(req.Unit); err != nil {
					writeErr(w, http.StatusBadRequest, err.Error())
					return
				}
			default:
				writeErr(w, http.StatusBadRequest, "aksi daya tidak dikenal (pilih reboot, shutdown, atau restart-service)")
				return
			}

			if req.Password == "" {
				writeErr(w, http.StatusBadRequest, "password admin wajib diisi untuk konfirmasi")
				return
			}

			if err := authMgr.VerifyPassword(user.Username, req.Password); err != nil {
				if errors.Is(err, auth.ErrRateLimited) {
					addLog("WARN", "power", fmt.Sprintf("Rate limit re-autentikasi aksi daya (%s) tercapai untuk admin %s", req.Action, user.Username))
					writeErr(w, http.StatusTooManyRequests, err.Error())
					return
				}
				addLog("WARN", "power", fmt.Sprintf("Verifikasi password gagal untuk aksi daya (%s) oleh %s", req.Action, user.Username))
				writeErr(w, http.StatusUnauthorized, "Password admin salah.")
				return
			}

			if client == nil {
				addLog("WARN", "power", fmt.Sprintf("Aksi daya (%s) ditolak: %s", req.Action, helperUnavailableMessage))
				writeErr(w, http.StatusServiceUnavailable, helperUnavailableMessage)
				return
			}

			ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
			defer cancel()

			var (
				res     any
				msg     string
				execErr error
			)
			switch req.Action {
			case "reboot":
				res, execErr = client.Reboot(ctx)
				msg = "Server sedang dijadwalkan untuk dimulai ulang dalam 2 detik."
			case "shutdown":
				res, execErr = client.Shutdown(ctx)
				msg = "Server akan dimatikan dalam 2 detik. Anda harus menyalakannya secara manual."
			case "restart-service":
				res, execErr = client.RestartService(ctx, req.Unit)
				msg = fmt.Sprintf("Layanan %s sedang dimulai ulang.", req.Unit)
			}

			if execErr != nil {
				if errors.Is(execErr, helperclient.ErrUnavailable) {
					addLog("WARN", "power", fmt.Sprintf("Aksi daya (%s) oleh %s gagal: helper tidak tersedia", req.Action, user.Username))
					writeErr(w, http.StatusServiceUnavailable, helperUnavailableMessage)
					return
				}
				addLog("ERROR", "power", fmt.Sprintf("Aksi daya (%s) oleh %s gagal: %v", req.Action, user.Username, execErr))
				writeErr(w, http.StatusBadGateway, execErr.Error())
				return
			}

			detail := req.Action
			if req.Action == "restart-service" {
				detail += ":" + req.Unit
			}
			addLog("INFO", "power", fmt.Sprintf("Admin %s mengeksekusi aksi daya (%s)", user.Username, detail))
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":      true,
				"action":  req.Action,
				"message": msg,
				"result":  res,
			})

		default:
			writeErr(w, http.StatusMethodNotAllowed, "GET atau POST diperlukan")
		}
	}
}
