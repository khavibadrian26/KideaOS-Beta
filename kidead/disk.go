// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"kidead/internal/helperclient"
	"kidead/internal/helperproto"
	"kidead/internal/system"
	"net/http"
	"strings"
	"time"
)

func newSmartHandler(helperClient helperclient.Client, onFailAlert func(helperproto.DiskSMARTData)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeErr(w, http.StatusMethodNotAllowed, "GET required")
			return
		}
		devFilter := strings.TrimSpace(r.URL.Query().Get("device"))
		if devFilter != "" {
			if err := helperproto.ValidateBlockDeviceName(devFilter); err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
		}

		if helperClient == nil {
			writeJSON(w, http.StatusOK, map[string]any{
				"helperAvailable": false,
				"items":           []helperproto.DiskSMARTData{},
				"detail":          "Layanan helper S.M.A.R.T tidak tersedia di lingkungan ini.",
			})
			return
		}

		var targets []string
		if devFilter != "" {
			targets = []string{devFilter}
		} else {
			drives := system.PhysicalDrives(r.Context())
			seen := make(map[string]bool, len(drives))
			for _, d := range drives {
				if d.Name != "" && !seen[d.Name] && helperproto.ValidateBlockDeviceName(d.Name) == nil {
					seen[d.Name] = true
					targets = append(targets, d.Name)
				}
			}
		}

		items := make([]helperproto.DiskSMARTData, 0, len(targets))
		helperAvailable := true
		detail := ""

		for _, dev := range targets {
			pctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			res, err := helperClient.DiskSMART(pctx, helperproto.DiskSMARTParams{Device: dev})
			cancel()
			if err != nil {
				if errors.Is(err, helperclient.ErrUnavailable) {
					helperAvailable = false
					detail = "Helper host tidak aktif (jalankan di instalasi Linux KideaOS untuk telemetri S.M.A.R.T nyata)."
					items = append(items, helperproto.DiskSMARTData{
						Device:    dev,
						Available: false,
						Status:    "unavailable",
						Detail:    detail,
					})
					break
				}
				items = append(items, helperproto.DiskSMARTData{
					Device:    dev,
					Available: false,
					Status:    "unavailable",
					Detail:    err.Error(),
				})
				continue
			}
			items = append(items, res)
			if res.Status == "failing" || (res.Healthy != nil && !*res.Healthy) {
				if onFailAlert != nil {
					onFailAlert(res)
				}
			}
		}

		if len(targets) == 0 {
			if !helperClient.Available(r.Context()) {
				helperAvailable = false
				detail = "Helper host tidak aktif."
			} else {
				detail = "Tidak ada disk fisik terdeteksi untuk diperiksa."
			}
		}

		writeJSON(w, http.StatusOK, map[string]any{
			"helperAvailable": helperAvailable,
			"items":           items,
			"detail":          detail,
		})
	}
}

func newUSBMountHandler(helperClient helperclient.Client, addLog func(level, source, msg string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		var req helperproto.USBMountParams
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		if err := helperproto.ValidateBlockDeviceName(req.Device); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := helperproto.ValidateUSBLabel(req.Label); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if helperClient == nil {
			writeErr(w, http.StatusServiceUnavailable, "Layanan pemasangan USB hanya tersedia pada instalasi Linux KideaOS.")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
		defer cancel()
		res, err := helperClient.USBMount(ctx, req)
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, helperclient.ErrUnavailable) {
				status = http.StatusServiceUnavailable
			}
			writeErr(w, status, err.Error())
			return
		}
		system.InvalidatePhysicalDrivesCache()
		if addLog != nil {
			addLog("INFO", "storage-usb", "Mounted removable USB "+res.Device+" at "+res.MountPoint)
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func newUSBUnmountHandler(helperClient helperclient.Client, addLog func(level, source, msg string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		var req helperproto.USBUnmountParams
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		if err := helperproto.ValidateUSBMountPoint(req.MountPoint); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if helperClient == nil {
			writeErr(w, http.StatusServiceUnavailable, "Layanan pelepasan USB hanya tersedia pada instalasi Linux KideaOS.")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
		defer cancel()
		res, err := helperClient.USBUnmount(ctx, req)
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, helperclient.ErrUnavailable) {
				status = http.StatusServiceUnavailable
			}
			writeErr(w, status, err.Error())
			return
		}
		system.InvalidatePhysicalDrivesCache()
		if addLog != nil {
			addLog("INFO", "storage-usb", "Unmounted removable USB from "+res.MountPoint)
		}
		writeJSON(w, http.StatusOK, res)
	}
}
