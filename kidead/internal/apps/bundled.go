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

type appVerificationRecord struct {
	CoreTier         bool     `json:"coreTier"`
	TemplateOrigin   string   `json:"templateOrigin"`
	ServiceReadiness string   `json:"serviceReadiness"`
	UserFlowStatus   string   `json:"userFlowStatus"`
	VerifiedArchs    []string `json:"verifiedArchs"`
	ManifestSHA256   string   `json:"manifestSha256"`
	ScannedAt        string   `json:"scannedAt"`
	High             int      `json:"high"`
	Critical         int      `json:"critical"`
	Targets          int      `json:"targets"`
	Response         string   `json:"response"`
}

type verificationIndexData struct {
	SchemaVersion int                              `json:"schemaVersion"`
	CoreAppIDs    []string                         `json:"coreAppIds"`
	Apps          map[string]appVerificationRecord `json:"apps"`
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

func readVerificationIndex() verificationIndexData {
	raw, err := catalogFiles.ReadFile("bundled/verification_index.json")
	if err != nil {
		return verificationIndexData{Apps: map[string]appVerificationRecord{}}
	}
	var idx verificationIndexData
	if err = json.Unmarshal(raw, &idx); err != nil {
		panic(err)
	}
	if idx.Apps == nil {
		idx.Apps = map[string]appVerificationRecord{}
	}
	return idx
}

var (
	local             = readLocalCatalog()
	verificationIndex = readVerificationIndex()
)

func applyVerificationMetadata(app *AppItem) {
	if app == nil {
		return
	}
	if app.Custom {
		app.CoreTier = false
		app.TemplateOrigin = "custom"
		app.ServiceReadiness = "unverified"
		app.UserFlowStatus = "pending-e2e"
		return
	}
	if rec, ok := verificationIndex.Apps[app.ID]; ok {
		app.CoreTier = rec.CoreTier
		if rec.TemplateOrigin != "" {
			app.TemplateOrigin = rec.TemplateOrigin
		} else {
			app.TemplateOrigin = "kidea-curated"
		}
		if rec.ServiceReadiness != "" {
			app.ServiceReadiness = rec.ServiceReadiness
		} else {
			app.ServiceReadiness = "unverified"
		}
		if rec.UserFlowStatus != "" {
			app.UserFlowStatus = rec.UserFlowStatus
		} else {
			app.UserFlowStatus = "pending-e2e"
		}
		if app.Review == nil && rec.ScannedAt != "" {
			app.Review = &ImageReview{
				ScannedAt: rec.ScannedAt,
				High:      rec.High,
				Critical:  rec.Critical,
				Targets:   rec.Targets,
			}
		}
		return
	}
	if app.TemplateOrigin == "" {
		app.TemplateOrigin = "builtin"
	}
	if app.ServiceReadiness == "" {
		app.ServiceReadiness = "unverified"
	}
	if app.UserFlowStatus == "" {
		app.UserFlowStatus = "pending-e2e"
	}
}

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
