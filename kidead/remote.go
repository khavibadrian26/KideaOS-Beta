// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"kidead/internal/apps"
	"kidead/internal/helperclient"
	"kidead/internal/helperproto"
	"kidead/internal/remote"
	"net/http"
	"strings"
	"time"

	"github.com/skip2/go-qrcode"
)

func requestScheme(r *http.Request) string {
	if r.TLS != nil {
		return "https"
	}
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https") {
		return "https"
	}
	return "http"
}

func newRemoteStatusHandler(remoteMgr *remote.Manager, appStore *apps.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeErr(w, http.StatusMethodNotAllowed, "GET required")
			return
		}
		st := remoteMgr.Status(r.Context(), lanAddresses(), appStore.List(), r.Host)
		writeJSON(w, http.StatusOK, st)
	}
}

func newRemoteConfigHandler(remoteMgr *remote.Manager, addLog func(level, source, msg string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		var req remote.Config
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "permintaan JSON tidak valid")
			return
		}
		updated, err := remoteMgr.UpdateConfig(req)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		addLog("INFO", "remote", "Pengaturan akses jarak jauh diperbarui (metode="+updated.PreferredMethod+")")
		writeJSON(w, http.StatusOK, updated)
	}
}

func newRemoteTailscaleHandler(remoteMgr *remote.Manager, helperClient helperclient.Client, addLog func(level, source, msg string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		if helperClient == nil {
			writeErr(w, http.StatusServiceUnavailable, "Layanan kontrol Tailscale tidak tersedia di mode ini.")
			return
		}
		var req struct {
			Action    string `json:"action"` // up | down
			AuthKey   string `json:"authKey"`
			Hostname  string `json:"hostname"`
			AcceptDNS *bool  `json:"acceptDns"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "permintaan JSON tidak valid")
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()

		switch strings.ToLower(strings.TrimSpace(req.Action)) {
		case "up":
			params := helperproto.TailscaleUpParams{
				AuthKey:   strings.TrimSpace(req.AuthKey),
				Hostname:  strings.TrimSpace(req.Hostname),
				AcceptDNS: req.AcceptDNS,
			}
			if err := helperproto.ValidateTailscaleUpParams(&params); err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			res, err := helperClient.TailscaleUp(ctx, params)
			if err != nil {
				if errors.Is(err, helperclient.ErrUnavailable) {
					writeErr(w, http.StatusServiceUnavailable, "kidea-helper belum aktif. Fitur sambung/putus Tailscale memerlukan KIDEA OS Linux.")
					return
				}
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			addLog("INFO", "remote", "Menjalankan penyambungan Tailscale ("+res.BackendState+")")
			writeJSON(w, http.StatusOK, res)
		case "down":
			res, err := helperClient.TailscaleDown(ctx)
			if err != nil {
				if errors.Is(err, helperclient.ErrUnavailable) {
					writeErr(w, http.StatusServiceUnavailable, "kidea-helper belum aktif. Fitur sambung/putus Tailscale memerlukan KIDEA OS Linux.")
					return
				}
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			addLog("INFO", "remote", "Memutus koneksi Tailscale")
			writeJSON(w, http.StatusOK, res)
		default:
			writeErr(w, http.StatusBadRequest, "aksi Tailscale tidak dikenal (gunakan 'up' atau 'down')")
		}
	}
}

func newRemoteQRHandler(remoteMgr *remote.Manager, appStore *apps.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeErr(w, http.StatusMethodNotAllowed, "GET required")
			return
		}
		target := strings.TrimSpace(r.URL.Query().Get("url"))
		st := remoteMgr.Status(r.Context(), lanAddresses(), appStore.List(), r.Host)
		if target == "" {
			target = st.RecommendedMobileURL
		}
		allowed := remote.AllowedQRURLs(st, requestScheme(r), r.Host)
		if !allowed[target] {
			writeErr(w, http.StatusBadRequest, "URL QR hanya diizinkan untuk alamat resmi server KideaOS ini.")
			return
		}
		png, err := qrcode.Encode(target, qrcode.Medium, 256)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "gagal membuat gambar QR")
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(png)
	}
}
