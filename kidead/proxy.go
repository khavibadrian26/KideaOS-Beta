// SPDX-License-Identifier: Apache-2.0

package main

import (
	"crypto/tls"
	"fmt"
	"kidead/internal/apps"
	"kidead/internal/auth"
	"kidead/internal/remote"
	"net/http"
	"net/http/httputil"
	"net/url"
	"regexp"
	"strings"
)

type appLookupFunc func(id string) (apps.AppItem, bool)

var proxyAppIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

var loopbackProxyTransport = &http.Transport{
	TLSClientConfig: &tls.Config{
		// Only used for container-local self-signed certs on 127.0.0.1:<appPort>.
		InsecureSkipVerify: true, //nolint:gosec
	},
}

func appStoreLookup(store *apps.Store) appLookupFunc {
	return func(id string) (apps.AppItem, bool) {
		if store == nil {
			return apps.AppItem{}, false
		}
		for _, item := range store.List() {
			if item.ID == id {
				return item, true
			}
		}
		return apps.AppItem{}, false
	}
}

func filterProxyCookies(cookies []*http.Cookie) string {
	var kept []string
	for _, c := range cookies {
		if c == nil || c.Name == "kidea_session" || c.Name == "kos_session" {
			continue
		}
		kept = append(kept, c.Name+"="+c.Value)
	}
	return strings.Join(kept, "; ")
}

func parseProxyPath(urlPath string) (appID string, subPath string, hasSlash bool, ok bool) {
	if !strings.HasPrefix(urlPath, "/app-proxy/") {
		return "", "", false, false
	}
	trimmed := strings.TrimPrefix(urlPath, "/app-proxy/")
	if trimmed == "" {
		return "", "", false, false
	}
	if idx := strings.IndexByte(trimmed, '/'); idx >= 0 {
		appID = trimmed[:idx]
		subPath = "/" + strings.TrimPrefix(trimmed[idx+1:], "/")
		hasSlash = true
	} else {
		appID = trimmed
		subPath = "/"
		hasSlash = false
	}
	if !proxyAppIDPattern.MatchString(appID) {
		return "", "", false, false
	}
	return appID, subPath, hasSlash, true
}

func newAppProxyHandler(authMgr *auth.Manager, remoteMgr *remote.Manager, lookup appLookupFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user := authMgr.CurrentUserFromRequest(r)
		if user == nil {
			if r.Method == http.MethodGet && strings.Contains(r.Header.Get("Accept"), "text/html") {
				http.Redirect(w, r, "/", http.StatusFound)
				return
			}
			writeErr(w, http.StatusUnauthorized, "authentication required")
			return
		}
		if user.Role != "admin" {
			writeErr(w, http.StatusForbidden, "administrator required")
			return
		}
		if remoteMgr != nil && !remoteMgr.ProxyEnabled() {
			writeErr(w, http.StatusServiceUnavailable, "Reverse proxy aplikasi sedang dinonaktifkan oleh administrator.")
			return
		}

		appID, subPath, hasSlash, ok := parseProxyPath(r.URL.Path)
		if !ok {
			writeErr(w, http.StatusBadRequest, "ID aplikasi proxy tidak valid")
			return
		}
		if !hasSlash {
			loc := "/app-proxy/" + appID + "/"
			if r.URL.RawQuery != "" {
				loc += "?" + r.URL.RawQuery
			}
			http.Redirect(w, r, loc, http.StatusTemporaryRedirect)
			return
		}

		app, found := lookup(appID)
		if !found || !app.Installed {
			writeErr(w, http.StatusNotFound, "Aplikasi tidak ditemukan atau belum terpasang.")
			return
		}
		if app.Status != "running" {
			writeErr(w, http.StatusServiceUnavailable, "Aplikasi sedang tidak berjalan. Nyalakan aplikasi terlebih dahulu.")
			return
		}
		if strings.EqualFold(strings.TrimSpace(app.Scheme), "tcp") || app.Port <= 0 || app.Port > 65535 {
			writeErr(w, http.StatusBadRequest, "Aplikasi ini bukan layanan web HTTP/HTTPS.")
			return
		}

		scheme := "http"
		if strings.EqualFold(strings.TrimSpace(app.Scheme), "https") {
			scheme = "https"
		}
		targetURL, err := url.Parse(fmt.Sprintf("%s://127.0.0.1:%d", scheme, app.Port))
		if err != nil {
			writeErr(w, http.StatusBadRequest, "Target proxy aplikasi tidak valid")
			return
		}

		extProto := requestScheme(r)
		extHost := r.Host
		prefix := "/app-proxy/" + appID

		proxy := &httputil.ReverseProxy{
			FlushInterval: -1,
			Transport:     loopbackProxyTransport,
			Director: func(req *http.Request) {
				filteredCookies := filterProxyCookies(req.Cookies())
				req.URL.Scheme = targetURL.Scheme
				req.URL.Host = targetURL.Host
				req.URL.Path = subPath
				req.URL.RawPath = ""
				req.Host = targetURL.Host
				req.Header.Set("X-Forwarded-Prefix", prefix)
				if extProto != "" {
					req.Header.Set("X-Forwarded-Proto", extProto)
				}
				if extHost != "" {
					req.Header.Set("X-Forwarded-Host", extHost)
				}
				if filteredCookies == "" {
					req.Header.Del("Cookie")
				} else {
					req.Header.Set("Cookie", filteredCookies)
				}
			},
			ModifyResponse: func(resp *http.Response) error {
				loc := resp.Header.Get("Location")
				if strings.HasPrefix(loc, "/") && !strings.HasPrefix(loc, "//") &&
					!strings.HasPrefix(loc, prefix+"/") && loc != prefix {
					resp.Header.Set("Location", prefix+loc)
				}
				return nil
			},
			ErrorHandler: func(rw http.ResponseWriter, req *http.Request, perr error) {
				writeErr(rw, http.StatusBadGateway, "Aplikasi target tidak merespons melalui reverse proxy.")
			},
		}
		proxy.ServeHTTP(w, r)
	}
}
