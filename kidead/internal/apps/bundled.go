// SPDX-License-Identifier: Apache-2.0

package apps

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
)

//go:embed bundled_assets.zip
var bundledAssetsZip []byte

var bundledZipFiles = indexBundledZip()

func indexBundledZip() map[string]*zip.File {
	zr, err := zip.NewReader(bytes.NewReader(bundledAssetsZip), int64(len(bundledAssetsZip)))
	if err != nil {
		panic(fmt.Errorf("gagal membuka bundled_assets.zip: %w", err))
	}
	idx := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		idx[f.Name] = f
	}
	return idx
}

func readBundledFile(name string) ([]byte, error) {
	zf, ok := bundledZipFiles[name]
	if !ok {
		return nil, io.EOF
	}
	rc, err := zf.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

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
	raw, err := readBundledFile("catalog.json")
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
	raw, err := readBundledFile("verification_index.json")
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

func iconETagMatches(ifNoneMatch, etag string) bool {
	if ifNoneMatch == "" {
		return false
	}
	for _, part := range strings.Split(ifNoneMatch, ",") {
		cand := strings.TrimSpace(part)
		cand = strings.TrimPrefix(cand, "W/")
		if cand == "*" || cand == etag {
			return true
		}
	}
	return false
}

// Serve only image files. Never let a publisher's SVG execute in the admin origin.
func ServeIcon(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/catalog-icons/")
	mime := map[string]string{".svg": "image/svg+xml", ".png": "image/png", ".ico": "image/x-icon"}[path.Ext(name)]
	if name != path.Base(name) || mime == "" {
		http.NotFound(w, r)
		return
	}
	zf, ok := bundledZipFiles[name]
	if !ok {
		http.NotFound(w, r)
		return
	}
	etag := fmt.Sprintf("\"%08x-%d\"", zf.CRC32, zf.UncompressedSize64)
	w.Header().Set("Content-Type", mime)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Header().Set("ETag", etag)
	if iconETagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	rc, err := zf.Open()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer rc.Close()
	_, _ = io.Copy(w, rc)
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
