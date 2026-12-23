// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"io"
	"kidead/internal/auth"
	"kidead/internal/storage"
	"mime"
	"net/http"
	"os"
	"syscall"
)

func transferHandler(authMgr *auth.Manager, nas *storage.Manager, logEvent func(string, string, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		path := r.URL.Query().Get("path")
		if authMgr != nil {
			if user := authMgr.CurrentUserFromRequest(r); user != nil && user.Role != "admin" {
				if user.Role != "member" {
					writeErr(w, http.StatusForbidden, "akses transfer berkas tidak diizinkan")
					return
				}
				needWrite := r.Method == http.MethodPut
				_, allowed, err := nas.CheckUserPathAccess(user.Username, path, needWrite)
				if err != nil {
					transferError(w, err)
					return
				}
				if !allowed {
					if needWrite {
						writeErr(w, http.StatusForbidden, "Anda tidak memiliki izin mengunggah ke folder ini.")
					} else {
						writeErr(w, http.StatusForbidden, "Anda tidak memiliki izin mengakses berkas di folder ini.")
					}
					return
				}
			}
		}
		switch r.Method {
		case http.MethodPut:
			mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if mediaType != "application/octet-stream" {
				writeErr(w, 415, "Gunakan application/octet-stream untuk mengunggah berkas.")
				return
			}
			result, err := nas.Upload(r.Context(), path, r.Body, r.ContentLength)
			if err != nil {
				transferError(w, err)
				return
			}
			logEvent("INFO", "storage-nas", "Unggahan selesai "+result.Path)
			writeJSON(w, http.StatusCreated, result)
		case http.MethodGet, http.MethodHead:
			file, info, err := nas.OpenFile(path)
			if err != nil {
				transferError(w, err)
				return
			}
			defer file.Close()
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": info.Name()}))
			http.ServeContent(w, r, info.Name(), info.ModTime(), file)
		default:
			w.Header().Set("Allow", "GET, HEAD, PUT")
			writeErr(w, 405, "Metode transfer tidak didukung.")
		}
	}
}

func transferError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, storage.ErrCapacity):
		writeErr(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, storage.ErrReadOnly):
		writeErr(w, http.StatusForbidden, err.Error())
	case errors.Is(err, storage.ErrTooLarge):
		writeErr(w, 413, err.Error())
	case errors.Is(err, storage.ErrInvalidPath), errors.Is(err, io.ErrUnexpectedEOF):
		writeErr(w, 400, "Jalur berkas tidak valid atau transfer terputus.")
	case errors.Is(err, os.ErrExist):
		writeErr(w, 409, "Nama sudah digunakan. Ubah nama berkas lalu unggah kembali.")
	case errors.Is(err, os.ErrNotExist):
		writeErr(w, 404, "Berkas atau folder tidak ditemukan.")
	case errors.Is(err, storage.ErrNoSpace), errors.Is(err, syscall.ENOSPC):
		writeErr(w, http.StatusInsufficientStorage, storage.ErrNoSpace.Error())
	default:
		writeErr(w, 500, "Transfer gagal. Periksa penyimpanan dan izin folder.")
	}
}
