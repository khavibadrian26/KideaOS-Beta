// SPDX-License-Identifier: Apache-2.0

package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
)

func buildHTTPTestBundleBytes(t *testing.T, version, arch string) ([]byte, string) {
	t.Helper()
	makeELF := func(label string) []byte {
		h := make([]byte, 64)
		copy(h[0:4], []byte{0x7f, 'E', 'L', 'F'})
		h[4], h[5], h[6] = 2, 1, 1
		binary.LittleEndian.PutUint16(h[16:18], 2)
		if arch == "arm64" {
			binary.LittleEndian.PutUint16(h[18:20], 183)
		} else {
			binary.LittleEndian.PutUint16(h[18:20], 62)
		}
		return append(h, []byte(label)...)
	}

	manifestJSON, _ := json.Marshal(map[string]any{
		"version": version,
		"commit":  "cafebabe1234",
		"builtAt": "2027-01-01T00:00:00Z",
		"arch":    arch,
	})
	files := map[string][]byte{
		"kidead":         makeELF("kidead-" + version),
		"kidea-helper":   makeELF("helper-" + version),
		"VERSION":        []byte(version + "\n"),
		"web/index.html": []byte("<h1>" + version + "</h1>"),
		"manifest.json":  manifestJSON,
	}
	var sums bytes.Buffer
	for _, rel := range []string{"kidead", "kidea-helper", "VERSION", "web/index.html", "manifest.json"} {
		s := sha256.Sum256(files[rel])
		fmt.Fprintf(&sums, "%s  %s\n", hex.EncodeToString(s[:]), rel)
	}
	files["SHA256SUMS"] = sums.Bytes()

	var buf bytes.Buffer
	gzw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gzw)
	for rel, data := range files {
		hdr := &tar.Header{Name: "kidea-os/" + rel, Mode: 0o755, Size: int64(len(data)), Typeflag: tar.TypeReg}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	_ = tw.Close()
	_ = gzw.Close()
	outer := sha256.Sum256(buf.Bytes())
	return buf.Bytes(), hex.EncodeToString(outer[:])
}

func TestSystemUpdateHTTPFlowAndAuth(t *testing.T) {
	authMgr, adminTok, viewerTok := setupPowerTestAuth(t)
	helper := &fakeHelperClient{}
	svc := newSystemUpdateService(t.TempDir(), authMgr, helper, nil)

	// Non-admin viewer must be rejected (403)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/system/update/status", nil)
	req.AddCookie(&http.Cookie{Name: "kidea_session", Value: viewerTok})
	svc.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for viewer, got %d", rec.Code)
	}

	// Admin status succeeds
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/system/update/status", nil)
	req.AddCookie(&http.Cookie{Name: "kidea_session", Value: adminTok})
	svc.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for admin status, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Upload offline verified bundle for current runtime.GOARCH (skip if unusual arch)
	if runtime.GOARCH == "amd64" || runtime.GOARCH == "arm64" {
		bundleBytes, bundleSHA := buildHTTPTestBundleBytes(t, "1.0.0", runtime.GOARCH)
		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodPost, "/api/system/update/upload?sha256="+bundleSHA, bytes.NewReader(bundleBytes))
		req.AddCookie(&http.Cookie{Name: "kidea_session", Value: adminTok})
		svc.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for verified offline upload, got %d (%s)", rec.Code, rec.Body.String())
		}

		// Apply with wrong admin password -> 401
		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodPost, "/api/system/update/apply", strings.NewReader(`{"password":"WrongPassword","useStaged":true}`))
		req.AddCookie(&http.Cookie{Name: "kidea_session", Value: adminTok})
		svc.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 for wrong password, got %d", rec.Code)
		}

		// Apply with valid admin password -> 200 and calls system.update.apply
		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodPost, "/api/system/update/apply", strings.NewReader(`{"password":"AdminPass9","useStaged":true}`))
		req.AddCookie(&http.Cookie{Name: "kidea_session", Value: adminTok})
		svc.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for apply, got %d (%s)", rec.Code, rec.Body.String())
		}

		// Rollback with valid admin password -> 200 and calls system.update.rollback
		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodPost, "/api/system/update/rollback", strings.NewReader(`{"password":"AdminPass9"}`))
		req.AddCookie(&http.Cookie{Name: "kidea_session", Value: adminTok})
		svc.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for rollback, got %d (%s)", rec.Code, rec.Body.String())
		}
	}
}
