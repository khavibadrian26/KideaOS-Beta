// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/json"
	"io"
	"kidead/internal/auth"
	"kidead/internal/storage"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"testing"
)

func newLoginClient(t *testing.T, baseURL, username, password string) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Jar: jar}
	body, _ := json.Marshal(map[string]string{"username": username, "password": password})
	res, err := client.Post(baseURL+"/api/auth/login", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(res.Body)
		t.Fatalf("login %s failed: %d %s", username, res.StatusCode, string(raw))
	}
	return client
}

func doReq(t *testing.T, c *http.Client, method, target, contentType string, body []byte) (*http.Response, []byte) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, target, rd)
	if err != nil {
		t.Fatal(err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	return res, raw
}

func TestMemberRoleMultiClientPermissions(t *testing.T) {
	dataDir := t.TempDir()
	authMgr, err := auth.Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer authMgr.Close()

	if err := authMgr.Activate(authMgr.SetupCode(), "admin1", "AdminPass9"); err != nil {
		t.Fatal(err)
	}
	if _, err := authMgr.CreateUser("budi", "Budi", "member", "MemberPass9"); err != nil {
		t.Fatal(err)
	}
	if _, err := authMgr.CreateUser("tamu", "Tamu", "viewer", "ViewerPass9"); err != nil {
		t.Fatal(err)
	}

	nasMgr := storage.NewManager(dataDir)
	nasMgr.AddShareWithUsers("Keluarga", "/Keluarga", "SMB", "Read/Write", "Folder bersama", []string{"admin1", "budi"})
	nasMgr.AddShareWithUsers("Arsip", "/Arsip", "SMB", "Read-Only", "Arsip baca saja", []string{"budi"})
	nasMgr.AddShareWithUsers("Privat", "/Privat", "SMB", "Read/Write", "Khusus admin", []string{"admin1"})
	if err := nasMgr.WriteFile("/Arsip/doc.txt", "dokumen-arsip"); err != nil {
		t.Fatal(err)
	}
	if err := nasMgr.WriteFile("/Privat/rahasia.txt", "rahasia-admin"); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, 400, "invalid json")
			return
		}
		tok, u, err := authMgr.Login(req.Username, req.Password)
		if err != nil {
			writeErr(w, 401, err.Error())
			return
		}
		authMgr.SetSessionCookie(w, tok, false)
		writeJSON(w, 200, map[string]any{"ok": true, "user": u})
	})
	noopLog := func(_, _, _ string) {}
	mux.HandleFunc("/api/system/metrics", requireRoleAuth(authMgr, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("/api/auth/users", requireRoleAuth(authMgr, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("/api/storage/shares", requireRoleAuth(authMgr, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("/api/apps", requireRoleAuth(authMgr, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("/api/backups/jobs", requireRoleAuth(authMgr, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("/api/system/power", requireRoleAuth(authMgr, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("/api/settings", requireRoleAuth(authMgr, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("/api/storage/files", requireRoleAuth(authMgr, newStorageFilesHandler(authMgr, nasMgr, noopLog)))
	mux.HandleFunc("/api/storage/transfer", requireRoleAuth(authMgr, transferHandler(authMgr, nasMgr, noopLog)))

	srv := httptest.NewServer(mux)
	defer srv.Close()

	// Three separate clients (separate cookie jars).
	ownerClient := newLoginClient(t, srv.URL, "admin1", "AdminPass9")
	memberClient := newLoginClient(t, srv.URL, "budi", "MemberPass9")
	viewerClient := newLoginClient(t, srv.URL, "tamu", "ViewerPass9")

	// 1. Member root listing shows only Keluarga and Arsip with readOnly=true.
	res, raw := doReq(t, memberClient, http.MethodGet, srv.URL+"/api/storage/files?path=/", "", nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("member root list failed: %d %s", res.StatusCode, string(raw))
	}
	var rootResp struct {
		Path     string             `json:"path"`
		ReadOnly bool               `json:"readOnly"`
		Items    []storage.FileItem `json:"items"`
	}
	if err := json.Unmarshal(raw, &rootResp); err != nil {
		t.Fatal(err)
	}
	if !rootResp.ReadOnly || len(rootResp.Items) != 2 || rootResp.Items[0].Name != "Arsip" || rootResp.Items[1].Name != "Keluarga" {
		t.Fatalf("unexpected member root listing: %+v", rootResp)
	}

	// 2. Member uploads to /Keluarga (RW); both owner (client 1) and member (client 2) download identical content.
	payload := []byte("foto-keluarga-liburan-2026")
	res, raw = doReq(t, memberClient, http.MethodPut, srv.URL+"/api/storage/transfer?path="+url.QueryEscape("/Keluarga/foto.bin"), "application/octet-stream", payload)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("member upload to /Keluarga failed: %d %s", res.StatusCode, string(raw))
	}
	for name, cli := range map[string]*http.Client{"owner": ownerClient, "member": memberClient} {
		dRes, dRaw := doReq(t, cli, http.MethodGet, srv.URL+"/api/storage/transfer?path="+url.QueryEscape("/Keluarga/foto.bin"), "", nil)
		if dRes.StatusCode != http.StatusOK || !bytes.Equal(dRaw, payload) {
			t.Fatalf("%s download mismatch: status=%d body=%q", name, dRes.StatusCode, string(dRaw))
		}
	}

	// 3. Member mkdir, write, and delete inside /Keluarga succeed, but deleting share root /Keluarga is forbidden.
	res, raw = doReq(t, memberClient, http.MethodPost, srv.URL+"/api/storage/files", "application/json", []byte(`{"action":"mkdir","path":"/Keluarga/Album"}`))
	if res.StatusCode != http.StatusOK {
		t.Fatalf("member mkdir failed: %d %s", res.StatusCode, string(raw))
	}
	res, raw = doReq(t, memberClient, http.MethodPost, srv.URL+"/api/storage/files", "application/json", []byte(`{"action":"write","path":"/Keluarga/Album/note.txt","content":"catatan"}`))
	if res.StatusCode != http.StatusOK {
		t.Fatalf("member write failed: %d %s", res.StatusCode, string(raw))
	}
	res, raw = doReq(t, memberClient, http.MethodDelete, srv.URL+"/api/storage/files?path="+url.QueryEscape("/Keluarga/Album/note.txt"), "", nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("member delete inside RW share failed: %d %s", res.StatusCode, string(raw))
	}
	res, _ = doReq(t, memberClient, http.MethodDelete, srv.URL+"/api/storage/files?path="+url.QueryEscape("/Keluarga"), "", nil)
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 deleting share root /Keluarga, got %d", res.StatusCode)
	}

	// 4. Member can read/download /Arsip (Read-Only), but cannot upload/mkdir/write/delete there.
	res, raw = doReq(t, memberClient, http.MethodGet, srv.URL+"/api/storage/files?path=/Arsip", "", nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("member list /Arsip failed: %d %s", res.StatusCode, string(raw))
	}
	res, raw = doReq(t, memberClient, http.MethodGet, srv.URL+"/api/storage/transfer?path="+url.QueryEscape("/Arsip/doc.txt"), "", nil)
	if res.StatusCode != http.StatusOK || string(raw) != "dokumen-arsip" {
		t.Fatalf("member download /Arsip/doc.txt failed: %d %q", res.StatusCode, string(raw))
	}
	for _, tc := range []struct {
		method, target, ct string
		body               []byte
	}{
		{http.MethodPut, srv.URL + "/api/storage/transfer?path=" + url.QueryEscape("/Arsip/x.bin"), "application/octet-stream", []byte("x")},
		{http.MethodPost, srv.URL + "/api/storage/files", "application/json", []byte(`{"action":"mkdir","path":"/Arsip/sub"}`)},
		{http.MethodPost, srv.URL + "/api/storage/files", "application/json", []byte(`{"action":"write","path":"/Arsip/new.txt","content":"no"}`)},
		{http.MethodDelete, srv.URL + "/api/storage/files?path=" + url.QueryEscape("/Arsip/doc.txt"), "", nil},
	} {
		res, _ = doReq(t, memberClient, tc.method, tc.target, tc.ct, tc.body)
		if res.StatusCode != http.StatusForbidden {
			t.Fatalf("expected 403 on Read-Only /Arsip %s %s, got %d", tc.method, tc.target, res.StatusCode)
		}
	}

	// 5. Member is blocked from /Privat and all admin endpoints.
	for _, tc := range []struct {
		method, target, ct string
		body               []byte
	}{
		{http.MethodGet, srv.URL + "/api/storage/files?path=/Privat", "", nil},
		{http.MethodGet, srv.URL + "/api/storage/transfer?path=" + url.QueryEscape("/Privat/rahasia.txt"), "", nil},
		{http.MethodPut, srv.URL + "/api/storage/transfer?path=" + url.QueryEscape("/Privat/x.bin"), "application/octet-stream", []byte("x")},
		{http.MethodPost, srv.URL + "/api/storage/files", "application/json", []byte(`{"action":"read","path":"/Privat/rahasia.txt"}`)},
		{http.MethodDelete, srv.URL + "/api/storage/files?path=" + url.QueryEscape("/Privat/rahasia.txt"), "", nil},
		{http.MethodGet, srv.URL + "/api/auth/users", "", nil},
		{http.MethodGet, srv.URL + "/api/storage/shares", "", nil},
		{http.MethodGet, srv.URL + "/api/apps", "", nil},
		{http.MethodGet, srv.URL + "/api/backups/jobs", "", nil},
		{http.MethodPost, srv.URL + "/api/system/power", "application/json", []byte(`{"action":"reboot"}`)},
		{http.MethodPost, srv.URL + "/api/settings", "application/json", []byte(`{}`)},
	} {
		res, _ = doReq(t, memberClient, tc.method, tc.target, tc.ct, tc.body)
		if res.StatusCode != http.StatusForbidden {
			t.Fatalf("expected 403 for member on %s %s, got %d", tc.method, tc.target, res.StatusCode)
		}
	}

	// 6. Viewer can read metrics, but cannot access any files or transfer endpoints.
	res, _ = doReq(t, viewerClient, http.MethodGet, srv.URL+"/api/system/metrics", "", nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("viewer metrics failed: %d", res.StatusCode)
	}
	for _, tc := range []struct {
		method, target, ct string
		body               []byte
	}{
		{http.MethodGet, srv.URL + "/api/storage/files?path=/", "", nil},
		{http.MethodGet, srv.URL + "/api/storage/files?path=/Keluarga", "", nil},
		{http.MethodGet, srv.URL + "/api/storage/transfer?path=" + url.QueryEscape("/Keluarga/foto.bin"), "", nil},
		{http.MethodPut, srv.URL + "/api/storage/transfer?path=" + url.QueryEscape("/Keluarga/v.bin"), "application/octet-stream", []byte("v")},
	} {
		res, _ = doReq(t, viewerClient, tc.method, tc.target, tc.ct, tc.body)
		if res.StatusCode != http.StatusForbidden {
			t.Fatalf("expected 403 for viewer on %s %s, got %d", tc.method, tc.target, res.StatusCode)
		}
	}
}
