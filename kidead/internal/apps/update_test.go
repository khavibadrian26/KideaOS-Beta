// SPDX-License-Identifier: Apache-2.0

package apps

import (
	"context"
	"errors"
	"kidead/internal/helperproto"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func waitJobDone(t *testing.T, s *Store, jobID string) AppJobSnapshot {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		for _, j := range s.Jobs().List() {
			if j.JobID == jobID && (j.Status == "done" || j.Status == "error") {
				return j
			}
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for job %s", jobID)
	return AppJobSnapshot{}
}

func TestControlledUpdateAppliesCandidateDigestHealthcheckAndManualRollback(t *testing.T) {
	dataDir := t.TempDir()
	store := NewStore(dataDir, false, nil)
	store.healthTimeout = 3 * time.Second
	store.healthInterval = 15 * time.Millisecond

	mock := &mockDockerHelper{
		status: helperproto.AppDockerStatusData{
			DockerAvailable:  true,
			ComposeAvailable: true,
		},
		execRes: helperproto.AppComposeExecResult{ExitCode: 0, Output: "ok"},
	}
	if !store.SetHelperClient(mock) {
		t.Fatal("expected helper docker mode enabled")
	}

	// Real HTTP server returning 503 on first 2 probes, then 200 on the 3rd.
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	_, portStr, _ := net.SplitHostPort(u.Host)
	port, _ := strconv.Atoi(portStr)

	const (
		oldImg = "louislam/uptime-kuma:1.0.0@sha256:1111111111111111111111111111111111111111111111111111111111111111"
		newImg = "louislam/uptime-kuma:2.5.13"
	)

	// Install uptime-kuma pinned to oldImg with a custom port.
	oldYAML := "services:\n  uptime-kuma:\n    image: " + oldImg + "\n    ports:\n      - \"" + portStr + ":3001\"\n"
	stackDir := filepath.Join(store.dataDir, "uptime-kuma")
	if err := os.MkdirAll(stackDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stackDir, "docker-compose.yml"), []byte(oldYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	appDataPath := filepath.Join(store.appDataDir, "uptime-kuma")
	if err := os.MkdirAll(appDataPath, 0o755); err != nil {
		t.Fatal(err)
	}
	const txV1 = `{"saldo":100000,"versi":1}`
	if err := os.WriteFile(filepath.Join(appDataPath, "transaksi.json"), []byte(txV1), 0o644); err != nil {
		t.Fatal(err)
	}

	store.mu.Lock()
	app, _ := store.findOrPromoteAppLocked("uptime-kuma")
	app.Installed = true
	app.Status = "running"
	app.Image = oldImg
	app.Port = port
	app.Scheme = "http"
	app.IndexPath = "/"
	app.ComposeYAML = oldYAML
	store.state[app.ID] = *app
	store.saveStateLocked()
	store.mu.Unlock()

	// List() exposes installed vs candidate image.
	var found *AppItem
	for _, it := range store.List() {
		if it.ID == "uptime-kuma" {
			cp := it
			found = &cp
			break
		}
	}
	if found == nil || !found.UpdateAvailable || found.InstalledImage != oldImg || found.CandidateImage != newImg {
		t.Fatalf("expected update metadata for uptime-kuma, got %+v", found)
	}

	jobID, err := store.StartUpdateJobWithOptions(UpdateRequest{ID: "uptime-kuma"})
	if err != nil {
		t.Fatalf("StartUpdateJobWithOptions err: %v", err)
	}
	snap := waitJobDone(t, store, jobID)
	if snap.Status != "done" {
		t.Fatalf("expected update job done, got %+v", snap)
	}
	if hits.Load() < 3 {
		t.Fatalf("expected healthcheck retry until 200 (at least 3 probes), got %d", hits.Load())
	}

	updatedYAML, err := os.ReadFile(filepath.Join(stackDir, "docker-compose.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(updatedYAML), newImg) || !strings.Contains(string(updatedYAML), portStr+":3001") {
		t.Fatalf("expected candidate image applied while preserving custom port, got:\n%s", string(updatedYAML))
	}

	// Verify rollback metadata is exposed after successful update.
	found = nil
	for _, it := range store.List() {
		if it.ID == "uptime-kuma" {
			cp := it
			found = &cp
			break
		}
	}
	if found == nil || !found.RollbackAvailable || found.RollbackTargetImage != oldImg {
		t.Fatalf("expected RollbackAvailable=true target=%s, got %+v", oldImg, found)
	}

	// Mutate AppData under v2 and add an extra file, then roll back manually.
	if err := os.WriteFile(filepath.Join(appDataPath, "transaksi.json"), []byte(`{"saldo":999999,"versi":2}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(appDataPath, "v2-extra.db"), []byte("new-schema"), 0o644); err != nil {
		t.Fatal(err)
	}

	rbJobID, err := store.StartRollbackJob("uptime-kuma")
	if err != nil {
		t.Fatalf("StartRollbackJob err: %v", err)
	}
	rbSnap := waitJobDone(t, store, rbJobID)
	if rbSnap.Status != "done" {
		t.Fatalf("expected rollback job done, got %+v", rbSnap)
	}

	restoredTx, err := os.ReadFile(filepath.Join(appDataPath, "transaksi.json"))
	if err != nil || string(restoredTx) != txV1 {
		t.Fatalf("expected restored transaksi.json=%s, got %q err=%v", txV1, string(restoredTx), err)
	}
	if _, err := os.Stat(filepath.Join(appDataPath, "v2-extra.db")); !os.IsNotExist(err) {
		t.Fatalf("expected v2-extra.db removed on rollback, stat err=%v", err)
	}
	restoredYAML, _ := os.ReadFile(filepath.Join(stackDir, "docker-compose.yml"))
	if !strings.Contains(string(restoredYAML), oldImg) {
		t.Fatalf("expected restored compose to use oldImg, got:\n%s", string(restoredYAML))
	}
	if store.readRollbackManifest("uptime-kuma") != nil {
		t.Fatal("expected rollback snapshot cleaned after manual rollback")
	}
}

func TestControlledUpdateAutoRollbackOnFailedHealthcheck(t *testing.T) {
	dataDir := t.TempDir()
	store := NewStore(dataDir, false, nil)
	store.healthTimeout = 120 * time.Millisecond
	store.healthInterval = 20 * time.Millisecond

	const (
		oldImg = "example/app:1.0.0@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		badImg = "example/app:2.0.0@sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	)

	mock := &mockDockerHelper{
		status:  helperproto.AppDockerStatusData{DockerAvailable: true, ComposeAvailable: true},
		execRes: helperproto.AppComposeExecResult{ExitCode: 0, Output: "ok"},
	}
	store.SetHelperClient(mock)

	store.healthCheck = func(ctx context.Context, app AppItem) error {
		if app.Image == badImg {
			return errors.New("HTTP 502 bad gateway")
		}
		return nil
	}

	stackDir := filepath.Join(store.dataDir, "my-app")
	if err := os.MkdirAll(stackDir, 0o755); err != nil {
		t.Fatal(err)
	}
	oldYAML := "services:\n  my-app:\n    image: " + oldImg + "\n    ports:\n      - \"8899:80\"\n"
	if err := os.WriteFile(filepath.Join(stackDir, "docker-compose.yml"), []byte(oldYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	appDataPath := filepath.Join(store.appDataDir, "my-app")
	if err := os.MkdirAll(appDataPath, 0o755); err != nil {
		t.Fatal(err)
	}
	const txOrig = `{"doc":"asli-v1"}`
	if err := os.WriteFile(filepath.Join(appDataPath, "transaksi.json"), []byte(txOrig), 0o644); err != nil {
		t.Fatal(err)
	}

	store.mu.Lock()
	store.state["my-app"] = AppItem{
		ID:          "my-app",
		Name:        "My App",
		Custom:      true,
		Installed:   true,
		Status:      "running",
		Image:       oldImg,
		Port:        8899,
		ComposeYAML: oldYAML,
	}
	store.saveStateLocked()
	store.mu.Unlock()

	jobID, err := store.StartUpdateJobWithOptions(UpdateRequest{ID: "my-app", TargetImage: badImg})
	if err != nil {
		t.Fatal(err)
	}
	snap := waitJobDone(t, store, jobID)
	if snap.Status != "error" || !strings.Contains(snap.Error, "dipulihkan otomatis") {
		t.Fatalf("expected error with auto-rollback message, got %+v", snap)
	}

	curCompose, _ := os.ReadFile(filepath.Join(stackDir, "docker-compose.yml"))
	if !strings.Contains(string(curCompose), oldImg) {
		t.Fatalf("expected compose auto-rolled back to %s, got:\n%s", oldImg, string(curCompose))
	}
	curTx, _ := os.ReadFile(filepath.Join(appDataPath, "transaksi.json"))
	if string(curTx) != txOrig {
		t.Fatalf("expected transaksi.json intact=%s, got %q", txOrig, string(curTx))
	}
}
