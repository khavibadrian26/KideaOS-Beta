// SPDX-License-Identifier: Apache-2.0

package apps

import (
	"embed"
	"encoding/json"
	"net/http"
	"path"
	"strings"
)

//go:embed bundled/*
var catalogFiles embed.FS

type localCatalog struct {
	Apps  []AppItem         `json:"apps"`
	Icons map[string]string `json:"icons"`
}

func readLocalCatalog() localCatalog {
	raw, err := catalogFiles.ReadFile("bundled/catalog.json")
	if err != nil {
		panic(err)
	}
	var catalog localCatalog
	if err = json.Unmarshal(raw, &catalog); err != nil {
		panic(err)
	}
	return catalog
}

var local = readLocalCatalog()

// Serve only image files. Never let a publisher's SVG execute in the admin origin.
func ServeIcon(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/catalog-icons/")
	mime := map[string]string{".svg": "image/svg+xml", ".png": "image/png", ".ico": "image/x-icon"}[path.Ext(name)]
	if name != path.Base(name) || mime == "" {
		http.NotFound(w, r)
		return
	}
	data, err := catalogFiles.ReadFile("bundled/" + name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(data)
}

func needsSecret(id string) bool {
	for _, app := range local.Apps {
		if app.ID == id {
			return strings.Contains(app.ComposeYAML, "${KIDEA_SECRET:")
		}
	}
	return false
}

func needsSecret32(id string) bool {
	for _, app := range local.Apps {
		if app.ID == id {
			return strings.Contains(app.ComposeYAML, "${KIDEA_SECRET_32:")
		}
	}
	return false
}
