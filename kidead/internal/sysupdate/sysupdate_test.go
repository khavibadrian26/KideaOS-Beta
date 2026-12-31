// SPDX-License-Identifier: Apache-2.0

package sysupdate

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func makeSyntheticELF(arch string, marker string) []byte {
	hdr := make([]byte, 64)
	copy(hdr[0:4], []byte{0x7f, 'E', 'L', 'F'})
	hdr[4] = 2 // 64-bit
	hdr[5] = 1 // little-endian
	hdr[6] = 1
	binary.LittleEndian.PutUint16(hdr[16:18], 2) // ET_EXEC
	if arch == "arm64" {
		binary.LittleEndian.PutUint16(hdr[18:20], 183)
	} else {
		binary.LittleEndian.PutUint16(hdr[18:20], 62)
	}
	return append(hdr, []byte(marker)...)
}

func buildTestReleaseTarball(t *testing.T, dir, version, commit, arch string, tamperHTML bool) (string, string) {
	t.Helper()
	kideadBin := makeSyntheticELF(arch, "kidead-"+version)
	helperBin := makeSyntheticELF(arch, "helper-"+version)
	indexHTML := []byte("<!doctype html><h1>KideaOS " + version + "</h1>\n")
	versionTxt := []byte(version + "\n")
	manifestJSON, _ := json.MarshalIndent(map[string]any{
		"version": version,
		"commit":  commit,
		"builtAt": "2027-01-01T00:00:00Z",
		"arch":    arch,
	}, "", "  ")

	files := map[string][]byte{
		"kidead":         kideadBin,
		"kidea-helper":   helperBin,
		"VERSION":        versionTxt,
		"web/index.html": indexHTML,
		"manifest.json":  manifestJSON,
	}

	var sums bytes.Buffer
	for _, rel := range []string{"kidead", "kidea-helper", "VERSION", "web/index.html", "manifest.json"} {
		sum := sha256.Sum256(files[rel])
		fmt.Fprintf(&sums, "%s  %s\n", hex.EncodeToString(sum[:]), rel)
	}
	if tamperHTML {
		files["web/index.html"] = []byte("<h1>TAMPERED</h1>")
	}
	files["SHA256SUMS"] = sums.Bytes()

	var buf bytes.Buffer
	gzw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gzw)
	for rel, data := range files {
		mode := int64(0o644)
		if rel == "kidead" || rel == "kidea-helper" {
			mode = 0o755
		}
		hdr := &tar.Header{
			Name:     "kidea-os/" + rel,
			Mode:     mode,
			Size:     int64(len(data)),
			Typeflag: tar.TypeReg,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gzw.Close(); err != nil {
		t.Fatal(err)
	}

	suffix := ""
	if tamperHTML {
		suffix = "-tampered"
	}
	outPath := filepath.Join(dir, fmt.Sprintf("kidea-os-linux-%s-%s%s.tar.gz", arch, version, suffix))
	if err := os.WriteFile(outPath, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	outer := sha256.Sum256(buf.Bytes())
	return outPath, hex.EncodeToString(outer[:])
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.4.0-beta.1", "0.5.0-beta.1", -1},
		{"0.5.0-beta.1", "0.5.0-beta.2", -1},
		{"0.5.0-beta.2", "0.5.0", -1},
		{"v0.5.0", "0.5.0", 0},
		{"1.0.0", "0.5.0", 1},
		{"0.5.0-beta.10", "0.5.0-beta.2", 1},
	}
	for _, tc := range cases {
		if got := CompareVersions(tc.a, tc.b); got != tc.want {
			t.Fatalf("CompareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestInspectAndExtractVerifiedBundle(t *testing.T) {
	tmp := t.TempDir()
	tarPath, outerSHA := buildTestReleaseTarball(t, tmp, "0.6.0", "abc123456789", "amd64", false)

	manifest, err := InspectAndVerifyBundle(tarPath, outerSHA, "amd64")
	if err != nil {
		t.Fatalf("expected valid bundle, got error: %v", err)
	}
	if manifest.Version != "0.6.0" || manifest.Commit != "abc123456789" || manifest.Arch != "amd64" {
		t.Fatalf("unexpected manifest: %+v", manifest)
	}

	// Reject wrong arch
	if _, err := InspectAndVerifyBundle(tarPath, outerSHA, "arm64"); err == nil {
		t.Fatal("expected error for wrong ELF architecture")
	}

	// Reject wrong outer SHA-256
	if _, err := InspectAndVerifyBundle(tarPath, "0000000000000000000000000000000000000000000000000000000000000000", "amd64"); err == nil {
		t.Fatal("expected error for mismatched outer SHA-256")
	}

	// Reject tampered internal file against SHA256SUMS
	tamperedPath, tamperedOuter := buildTestReleaseTarball(t, tmp, "0.6.0", "abc123456789", "amd64", true)
	if _, err := InspectAndVerifyBundle(tamperedPath, tamperedOuter, "amd64"); err == nil {
		t.Fatal("expected error for tampered internal file")
	}

	// Extract verified bundle
	extractDir := filepath.Join(tmp, "extracted")
	if _, err := ExtractVerifiedBundle(tarPath, outerSHA, "amd64", extractDir); err != nil {
		t.Fatalf("ExtractVerifiedBundle failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(extractDir, "kidea-os", "web", "index.html")); err != nil {
		t.Fatalf("extracted web/index.html missing: %v", err)
	}
}

func TestCheckAndDownloadReleaseOverLoopback(t *testing.T) {
	tmp := t.TempDir()
	tarPath, outerSHA := buildTestReleaseTarball(t, tmp, "0.6.0", "deadbeef1234", "amd64", false)
	tarBytes, err := os.ReadFile(tarPath)
	if err != nil {
		t.Fatal(err)
	}

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases":
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{
					"tag_name":         "v0.6.0",
					"draft":            false,
					"prerelease":       false,
					"published_at":     "2027-01-01T00:00:00Z",
					"html_url":         srv.URL + "/releases/tag/v0.6.0",
					"target_commitish": "deadbeef1234",
					"assets": []map[string]any{
						{
							"name":                 "kidea-os-linux-amd64.tar.gz",
							"browser_download_url": srv.URL + "/download/kidea-os-linux-amd64.tar.gz",
							"size":                 len(tarBytes),
						},
						{
							"name":                 "kidea-os-linux-amd64.tar.gz.sha256",
							"browser_download_url": srv.URL + "/download/kidea-os-linux-amd64.tar.gz.sha256",
							"size":                 96,
						},
					},
				},
			})
		case "/download/kidea-os-linux-amd64.tar.gz":
			_, _ = w.Write(tarBytes)
		case "/download/kidea-os-linux-amd64.tar.gz.sha256":
			_, _ = fmt.Fprintf(w, "%s  kidea-os-linux-amd64.tar.gz\n", outerSHA)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cand, avail, err := CheckLatestRelease(context.Background(), srv.Client(), srv.URL+"/releases", "0.5.0-beta.1", "98aa677970d4", "amd64", true)
	if err != nil {
		t.Fatalf("CheckLatestRelease failed: %v", err)
	}
	if !avail || cand == nil || cand.Version != "0.6.0" || cand.ExpectedSHA256 != outerSHA {
		t.Fatalf("unexpected candidate: avail=%v cand=%+v", avail, cand)
	}

	updatesDir := filepath.Join(tmp, "updates")
	stagedName, manifest, err := DownloadAndStageRelease(context.Background(), srv.Client(), *cand, updatesDir, true)
	if err != nil {
		t.Fatalf("DownloadAndStageRelease failed: %v", err)
	}
	if stagedName == "" || manifest.Version != "0.6.0" || manifest.OuterSHA256 != outerSHA {
		t.Fatalf("unexpected staged result: name=%q manifest=%+v", stagedName, manifest)
	}
}

func TestWriteAndReadDaemonReadyMarker(t *testing.T) {
	tmp := t.TempDir()
	if err := WriteDaemonReadyMarker(tmp, "0.6.0", "abc12345", "https", 8088); err != nil {
		t.Fatalf("WriteDaemonReadyMarker failed: %v", err)
	}
	m, err := ReadDaemonReadyMarker(filepath.Join(tmp, ReadyMarkerFilename))
	if err != nil {
		t.Fatalf("ReadDaemonReadyMarker failed: %v", err)
	}
	if m.Version != "0.6.0" || m.Port != 8088 || m.PID != os.Getpid() || m.ReadyAtUnixNano <= 0 {
		t.Fatalf("unexpected marker: %+v", m)
	}
}
