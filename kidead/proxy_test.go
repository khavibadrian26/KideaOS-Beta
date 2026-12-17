// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/json"
	"kidead/internal/apps"
	"kidead/internal/remote"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

func TestAppProxyGuardsAndForwarding(t *testing.T) {
	authMgr, adminTok, viewerTok := setupPowerTestAuth(t)
	remoteMgr := remote.NewManager(t.TempDir(), 8088, false, nil, nil)

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect-me" {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"path":   r.URL.Path,
			"query":  r.URL.RawQuery,
			"prefix": r.Header.Get("X-Forwarded-Prefix"),
			"cookie": r.Header.Get("Cookie"),
		})
	}))
	defer upstream.Close()

	uParsed, _ := url.Parse(upstream.URL)
	upstreamPort, _ := strconv.Atoi(uParsed.Port())

	catalog := map[string]apps.AppItem{
		"demo": {
			ID:        "demo",
			Name:      "Demo App",
			Scheme:    "http",
			Port:      upstreamPort,
			Installed: true,
			Status:    "running",
		},
		"stopped": {
			ID:        "stopped",
			Name:      "Stopped App",
			Scheme:    "http",
			Port:      upstreamPort,
			Installed: true,
			Status:    "stopped",
		},
		"mqtt": {
			ID:        "mqtt",
			Name:      "Mosquitto",
			Scheme:    "tcp",
			Port:      1883,
			Installed: true,
			Status:    "running",
		},
	}

	h := newAppProxyHandler(authMgr, remoteMgr, func(id string) (apps.AppItem, bool) {
		a, ok := catalog[id]
		return a, ok
	})

	// 1. Unauthenticated JSON -> 401; HTML GET -> 302 redirect to /
	req := httptest.NewRequest(http.MethodGet, "/app-proxy/demo/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/app-proxy/demo/", nil)
	req.Header.Set("Accept", "text/html")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/" {
		t.Fatalf("expected 302 / for unauthenticated HTML browser, got %d %q", rec.Code, rec.Header().Get("Location"))
	}

	// 2. Viewer forbidden (403)
	req = httptest.NewRequest(http.MethodGet, "/app-proxy/demo/", nil)
	req.AddCookie(&http.Cookie{Name: "kidea_session", Value: viewerTok})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for viewer, got %d", rec.Code)
	}

	// 3. Unknown, stopped, TCP rejected; missing trailing slash redirects 307
	for _, tc := range []struct {
		path string
		want int
	}{
		{"/app-proxy/demo?a=1", http.StatusTemporaryRedirect},
		{"/app-proxy/unknown/", http.StatusNotFound},
		{"/app-proxy/stopped/", http.StatusServiceUnavailable},
		{"/app-proxy/mqtt/", http.StatusBadRequest},
		{"/app-proxy/../../etc/passwd", http.StatusBadRequest},
	} {
		req = httptest.NewRequest(http.MethodGet, tc.path, nil)
		req.AddCookie(&http.Cookie{Name: "kidea_session", Value: adminTok})
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Fatalf("path %s: expected status %d, got %d (%s)", tc.path, tc.want, rec.Code, rec.Body.String())
		}
	}

	// 4. Authenticated forwarding strips kidea_session/kos_session while preserving app cookie + rewrites Location
	req = httptest.NewRequest(http.MethodGet, "/app-proxy/demo/api/items?page=2", nil)
	req.Host = "nas.tail.ts.net:8088"
	req.AddCookie(&http.Cookie{Name: "kidea_session", Value: adminTok})
	req.AddCookie(&http.Cookie{Name: "kos_session", Value: "legacy-secret"})
	req.AddCookie(&http.Cookie{Name: "app_pref", Value: "dark"})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 proxied response, got %d (%s)", rec.Code, rec.Body.String())
	}
	var got struct {
		Path   string `json:"path"`
		Query  string `json:"query"`
		Prefix string `json:"prefix"`
		Cookie string `json:"cookie"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Path != "/api/items" || got.Query != "page=2" || got.Prefix != "/app-proxy/demo" {
		t.Fatalf("unexpected forwarded request fields: %+v", got)
	}
	if strings.Contains(got.Cookie, adminTok) || strings.Contains(got.Cookie, "kidea_session") || strings.Contains(got.Cookie, "kos_session") {
		t.Fatalf("KideaOS session cookie leaked upstream: %q", got.Cookie)
	}
	if !strings.Contains(got.Cookie, "app_pref=dark") {
		t.Fatalf("expected upstream app cookie preserved, got %q", got.Cookie)
	}

	req = httptest.NewRequest(http.MethodGet, "/app-proxy/demo/redirect-me", nil)
	req.AddCookie(&http.Cookie{Name: "kidea_session", Value: adminTok})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/app-proxy/demo/login" {
		t.Fatalf("expected rewritten redirect /app-proxy/demo/login, got %d %q", rec.Code, rec.Header().Get("Location"))
	}

	// 5. Disabled reverse proxy returns 503
	if _, err := remoteMgr.UpdateConfig(remote.Config{PreferredMethod: "auto", ProxyEnabled: false}); err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodGet, "/app-proxy/demo/", nil)
	req.AddCookie(&http.Cookie{Name: "kidea_session", Value: adminTok})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when proxy disabled, got %d", rec.Code)
	}
}

func TestRemoteEndpointsAndQRAllowlist(t *testing.T) {
	authMgr, adminTok, viewerTok := setupPowerTestAuth(t)
	remoteMgr := remote.NewManager(t.TempDir(), 8088, false, nil, nil)
	tmpData := t.TempDir()
	appStore := apps.NewStore(tmpData, false, nil)

	mux := http.NewServeMux()
	requireAuth := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			u := authMgr.CurrentUserFromRequest(r)
			if u == nil {
				writeErr(w, 401, "auth")
				return
			}
			if u.Role != "admin" && (r.Method != "GET" || !viewerRead(r.URL.Path)) {
				writeErr(w, 403, "admin")
				return
			}
			h(w, r)
		}
	}
	mux.HandleFunc("/api/remote/status", requireAuth(newRemoteStatusHandler(remoteMgr, appStore)))
	mux.HandleFunc("/api/remote/config", requireAuth(newRemoteConfigHandler(remoteMgr, func(string, string, string) {})))
	mux.HandleFunc("/api/remote/qr", requireAuth(newRemoteQRHandler(remoteMgr, appStore)))

	// Viewer allowed on GET /api/remote/status, forbidden on POST /api/remote/config
	req := httptest.NewRequest(http.MethodGet, "/api/remote/status", nil)
	req.Host = "192.168.1.20:8088"
	req.AddCookie(&http.Cookie{Name: "kidea_session", Value: viewerTok})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("viewer GET /api/remote/status expected 200, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/remote/config", bytes.NewBufferString(`{"preferredMethod":"lan","proxyEnabled":true}`))
	req.AddCookie(&http.Cookie{Name: "kidea_session", Value: viewerTok})
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("viewer POST /api/remote/config expected 403, got %d", rec.Code)
	}

	// QR rejects arbitrary evil URL, generates PNG for current host
	req = httptest.NewRequest(http.MethodGet, "/api/remote/qr?url=https://evil.example.com", nil)
	req.Host = "192.168.1.20:8088"
	req.AddCookie(&http.Cookie{Name: "kidea_session", Value: adminTok})
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for non-server QR URL, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/remote/qr?url="+url.QueryEscape("http://192.168.1.20:8088"), nil)
	req.Host = "192.168.1.20:8088"
	req.AddCookie(&http.Cookie{Name: "kidea_session", Value: viewerTok})
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" || !bytes.HasPrefix(rec.Body.Bytes(), []byte{0x89, 'P', 'N', 'G'}) {
		t.Fatalf("expected PNG QR output, got %d content-type=%q len=%d", rec.Code, rec.Header().Get("Content-Type"), rec.Body.Len())
	}
}
