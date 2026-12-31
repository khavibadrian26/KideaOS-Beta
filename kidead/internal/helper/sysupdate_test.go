// SPDX-License-Identifier: Apache-2.0

package helper

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"kidead/internal/helperproto"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakeServiceController struct {
	failHealthForVersion string
	restartCalls         int
	helperRestartCalls   int
}

func (f *fakeServiceController) RestartKidead(ctx context.Context) error {
	f.restartCalls++
	return nil
}

func (f *fakeServiceController) WaitKideadHealthy(ctx context.Context, cutoverUnixNano int64, expectedVersion string) error {
	if f.failHealthForVersion != "" && expectedVersion == f.failHealthForVersion {
		return errors.New("simulasi daemon baru gagal mengikat port 8088")
	}
	return nil
}

func (f *fakeServiceController) ScheduleHelperRestart() {
	f.helperRestartCalls++
}

func syntheticELFBytes(arch, payload string) []byte {
	hdr := make([]byte, 64)
	copy(hdr[0:4], []byte{0x7f, 'E', 'L', 'F'})
	hdr[4] = 2
	hdr[5] = 1
	hdr[6] = 1
	binary.LittleEndian.PutUint16(hdr[16:18], 2)
	if arch == "arm64" {
		binary.LittleEndian.PutUint16(hdr[18:20], 183)
	} else {
		binary.LittleEndian.PutUint16(hdr[18:20], 62)
	}
	return append(hdr, []byte(payload)...)
}

func writeReleaseBundle(t *testing.T, updatesDir, version, commit, arch string) (string, string) {
	t.Helper()
	files := map[string][]byte{
		"kidead":         syntheticELFBytes(arch, "kidead-bin-"+version),
		"kidea-helper":   syntheticELFBytes(arch, "helper-bin-"+version),
		"VERSION":        []byte(version + "\n"),
		"web/index.html": []byte("<h1>KideaOS " + version + "</h1>\n"),
	}
	manifestJSON, _ := json.Marshal(map[string]any{
		"version": version,
		"commit":  commit,
		"builtAt": "2027-01-01T00:00:00Z",
		"arch":    arch,
	})
	files["manifest.json"] = manifestJSON

	var sums bytes.Buffer
	for _, rel := range []string{"kidead", "kidea-helper", "VERSION", "web/index.html", "manifest.json"} {
		h := sha256.Sum256(files[rel])
		fmt.Fprintf(&sums, "%s  %s\n", hex.EncodeToString(h[:]), rel)
	}
	files["SHA256SUMS"] = sums.Bytes()

	var buf bytes.Buffer
	gzw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gzw)
	for rel, data := range files {
		hdr := &tar.Header{
			Name:     "kidea-os/" + rel,
			Mode:     0o755,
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
	_ = tw.Close()
	_ = gzw.Close()

	outer := sha256.Sum256(buf.Bytes())
	shaHex := hex.EncodeToString(outer[:])
	archiveName := fmt.Sprintf("kidea-os-linux-%s-%s.tar.gz", arch, shaHex[:12])
	if err := os.MkdirAll(updatesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(updatesDir, archiveName), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return archiveName, shaHex
}

func setupTestInstallRoot(t *testing.T, arch string) (InstallLayout, string) {
	t.Helper()
	root := t.TempDir()
	binDir := filepath.Join(root, "bin")
	optDir := filepath.Join(root, "opt-kidea")
	etcRel := filepath.Join(root, "etc", "kidea-release")
	dataDir := filepath.Join(root, "var-lib-kidea")
	updatesDir := filepath.Join(dataDir, "system-updates")

	for _, d := range []string{binDir, filepath.Join(optDir, "web"), filepath.Dir(etcRel), updatesDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.WriteFile(filepath.Join(binDir, "kidead"), syntheticELFBytes(arch, "kidead-bin-0.5.0-beta.1"), 0o755)
	_ = os.WriteFile(filepath.Join(binDir, "kidea-helper"), syntheticELFBytes(arch, "helper-bin-0.5.0-beta.1"), 0o755)
	_ = os.WriteFile(filepath.Join(optDir, "web", "index.html"), []byte("<h1>KideaOS 0.5.0-beta.1</h1>\n"), 0o644)
	_ = writeEtcReleaseAtomic(etcRel, "0.5.0-beta.1", "98aa677970d4", "2026-12-31T00:00:00Z")

	// User data files that MUST remain 100% untouched across all upgrade & rollback cycles!
	_ = os.WriteFile(filepath.Join(dataDir, "kidea.db"), []byte("SQLITE-ACCOUNTS-MARKER"), 0o600)
	_ = os.WriteFile(filepath.Join(dataDir, "shares.json"), []byte(`[{"name":"Keluarga"}]`), 0o600)

	layout := InstallLayout{
		BinDir:         binDir,
		OptKideaDir:    optDir,
		EtcReleasePath: etcRel,
		UpdatesDir:     updatesDir,
		ReadyFilePath:  filepath.Join(dataDir, "daemon-ready.json"),
		ExpectedArch:   arch,
		CutoverDelay:   1,
	}
	return layout, dataDir
}

func TestSystemUpdateThreeCyclesAndAutoRollback(t *testing.T) {
	layout, dataDir := setupTestInstallRoot(t, "amd64")
	svc := &fakeServiceController{}
	coord := NewUpdateCoordinator(layout, svc)

	assertUserDataIntact := func() {
		t.Helper()
		db, err := os.ReadFile(filepath.Join(dataDir, "kidea.db"))
		if err != nil || string(db) != "SQLITE-ACCOUNTS-MARKER" {
			t.Fatalf("kidea.db terganggu setelah operasi update/rollback: %q (%v)", string(db), err)
		}
		sh, err := os.ReadFile(filepath.Join(dataDir, "shares.json"))
		if err != nil || string(sh) != `[{"name":"Keluarga"}]` {
			t.Fatalf("shares.json terganggu setelah operasi update/rollback: %q (%v)", string(sh), err)
		}
	}

	// Cycle 1, 2, 3: upgrade + rollback preserving user data
	for _, cycle := range []struct {
		targetVer string
		commit    string
	}{
		{"0.5.0", "111111111111"},
		{"0.5.1", "222222222222"},
		{"1.0.0", "333333333333"},
	} {
		archiveName, sha := writeReleaseBundle(t, layout.UpdatesDir, cycle.targetVer, cycle.commit, "amd64")
		_, err := coord.PrepareAndScheduleApply(helperproto.SystemUpdateApplyParams{
			ArchiveName:    archiveName,
			ExpectedSHA256: sha,
			TargetVersion:  cycle.targetVer,
		}, true)
		if err != nil {
			t.Fatalf("upgrade to %s failed: %v", cycle.targetVer, err)
		}
		st := coord.Status()
		if st.ActiveReleaseVersion != cycle.targetVer || st.LastResult != "ok" || !st.RollbackAvailable {
			t.Fatalf("unexpected status after upgrade to %s: %+v", cycle.targetVer, st)
		}
		html, _ := os.ReadFile(filepath.Join(layout.OptKideaDir, "web", "index.html"))
		if !strings.Contains(string(html), cycle.targetVer) {
			t.Fatalf("web/index.html not updated to %s: %q", cycle.targetVer, string(html))
		}
		assertUserDataIntact()

		// Manual rollback back to 0.5.0-beta.1
		if _, err := coord.PrepareAndScheduleRollback(true); err != nil {
			t.Fatalf("rollback from %s failed: %v", cycle.targetVer, err)
		}
		stRb := coord.Status()
		if stRb.ActiveReleaseVersion != "0.5.0-beta.1" || stRb.LastAction != "rollback" || stRb.LastResult != "ok" {
			t.Fatalf("unexpected status after rollback from %s: %+v", cycle.targetVer, stRb)
		}
		assertUserDataIntact()
	}

	// Simulate broken release -> MUST trigger automatic rollback!
	svc.failHealthForVersion = "1.0.1-broken"
	badArchive, badSHA := writeReleaseBundle(t, layout.UpdatesDir, "1.0.1-broken", "bad000000000", "amd64")
	_, err := coord.PrepareAndScheduleApply(helperproto.SystemUpdateApplyParams{
		ArchiveName:    badArchive,
		ExpectedSHA256: badSHA,
		TargetVersion:  "1.0.1-broken",
	}, true)
	if err != nil {
		t.Fatalf("pre-cutover apply should succeed before watchdog triggers auto-rollback: %v", err)
	}
	stAuto := coord.Status()
	if stAuto.ActiveReleaseVersion != "0.5.0-beta.1" {
		t.Fatalf("auto-rollback did not restore 0.5.0-beta.1: got %q", stAuto.ActiveReleaseVersion)
	}
	if stAuto.LastAction != "auto-rollback" || stAuto.LastResult != "auto-rolled-back" {
		t.Fatalf("expected auto-rollback status, got: %+v", stAuto)
	}
	html, _ := os.ReadFile(filepath.Join(layout.OptKideaDir, "web", "index.html"))
	if !strings.Contains(string(html), "0.5.0-beta.1") {
		t.Fatalf("web/index.html was not restored by auto-rollback: %q", string(html))
	}
	assertUserDataIntact()
}
