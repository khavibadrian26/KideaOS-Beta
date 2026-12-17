// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"kidead/internal/notify"
	"net/http"
)

func newNotificationsConfigHandler(mgr *notify.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, http.StatusOK, mgr.GetPublicConfig())
		case http.MethodPost:
			var req notify.UpdateConfigRequest
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024)).Decode(&req); err != nil {
				writeErr(w, http.StatusBadRequest, "invalid json")
				return
			}
			pub, err := mgr.UpdateConfig(req)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, pub)
		default:
			writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	}
}

func newNotificationsTestHandler(mgr *notify.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		var req struct {
			Channel string `json:"channel"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		ch := req.Channel
		if ch == "" {
			ch = "all"
		}
		results := mgr.TestChannel(r.Context(), ch)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"results": results,
		})
	}
}
