// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"kidead/internal/storage"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestConsoleChecksProtocolAndIdentity(t *testing.T) {
	dir := t.TempDir()
	pair, err := serverCertificate(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/auth/status" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `{"setupRequired":false}`)
	})
	https := httptest.NewUnstartedServer(ok)
	https.TLS = &tls.Config{Certificates: []tls.Certificate{pair}}
	https.StartTLS()
	defer https.Close()
	port := https.Listener.Addr().(*net.TCPAddr).Port
	scheme, hash, err := consoleStatus(dir, port, false)
	if err != nil || scheme != "https" || len(hash) != 64 {
		t.Fatalf("HTTPS console: %q %q %v", scheme, hash, err)
	}
	other := t.TempDir()
	if _, err := serverCertificate(other, nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err := consoleStatus(other, port, false); err == nil {
		t.Fatal("unrelated certificate accepted")
	}
	plain := httptest.NewServer(ok)
	defer plain.Close()
	port = plain.Listener.Addr().(*net.TCPAddr).Port
	scheme, hash, err = consoleStatus(dir, port, true)
	if err != nil || scheme != "http" || hash != "" {
		t.Fatalf("HTTP console: %q %q %v", scheme, hash, err)
	}
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "<html></html>")
	}))
	defer bad.Close()
	if _, _, err := consoleStatus(dir, bad.Listener.Addr().(*net.TCPAddr).Port, true); err == nil {
		t.Fatal("unexpected response accepted")
	}
}

func TestServerChild(t *testing.T) {
	if os.Getenv("KIDEA_TEST_CHILD") != "yes" {
		t.SkipNow()
	}
	flag.CommandLine = flag.NewFlagSet("kidead", flag.ExitOnError)
	os.Args = []string{"kidead", "--bind", "127.0.0.1", "--data-dir", os.Getenv("TEST_DATA"), "--https", "--port", os.Getenv("TEST_PORT")}
	main()
}

func TestHTTPSOnboarding(t *testing.T) {
	dir := t.TempDir()
	if _, err := os.Stat("../web/dist/index.html"); err != nil {
		t.Skip("build web/dist for integration test")
	}
	pair, err := serverCertificate(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	trust := x509.NewCertPool()
	trust.AddCert(leaf)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Timeout: 8 * time.Second, Jar: jar, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: trust}}}
	if os.Getenv("KIDEA_TEST_QEMU") == "1" {
		client.Timeout = time.Minute
	}
	defer client.CloseIdleConnections()
	var base string
	start := func() func() {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		port := fmt.Sprint(l.Addr().(*net.TCPAddr).Port)
		l.Close()
		base = "https://127.0.0.1:" + port
		cmd := exec.Command(os.Args[0], "-test.run=^TestServerChild$")
		cmd.Env = append(os.Environ(), "KIDEA_TEST_CHILD=yes", "TEST_DATA="+dir, "TEST_PORT="+port)
		if os.Getenv("KIDEA_TEST_QEMU") == "1" && os.Getenv("KIDEA_TEST_BUNDLE") == "1" {
			cmd = exec.Command("./bundle-kidead", "--bind", "127.0.0.1", "--data-dir", dir, "--https", "--port", port)
			t.Log("Menjalankan daemon dari paket Debian")
		}
		cmd.Stderr = os.Stderr
		if err = cmd.Start(); err != nil {
			t.Fatal(err)
		}
		stop := func() {
			if cmd.ProcessState == nil {
				cmd.Process.Kill()
				cmd.Wait()
			}
		}
		t.Cleanup(stop)
		for i := 0; i < 160; i++ {
			res, e := client.Get(base + "/api/auth/status")
			if e == nil {
				res.Body.Close()
				return stop
			}
			err = e
			time.Sleep(150 * time.Millisecond)
		}
		t.Fatal(err)
		return nil
	}
	call := func(path string, body any, status int) []byte {
		t.Helper()
		method := "GET"
		if body != nil {
			method = "POST"
		}
		payload, _ := json.Marshal(body)
		req, _ := http.NewRequest(method, base+path, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "Mozilla/5.0 (Linux; Android 14; Mobile)")
		res, e := client.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		if res.StatusCode != status {
			t.Fatalf("%s got %d expected %d", path, res.StatusCode, status)
		}
		if path == "/api/auth/login" && (len(res.Cookies()) == 0 || !res.Cookies()[0].Secure) {
			t.Fatal("missing secure cookie")
		}
		return b
	}
	stop := start()
	if !bytes.Contains(call("/", nil, 200), []byte("viewport")) {
		t.Fatal("mobile HTML missing")
	}
	call("/api/system/metrics", nil, 401)
	if os.Getenv("KIDEA_TEST_BUNDLE") != "1" {
		call("/api/backups/recovery/media", nil, 401)
		call("/api/backups/recovery/scan?folder=/Backups", nil, 401)
		call("/api/backups/recovery/restore", map[string]string{}, 401)
	}
	checkTransferAccess(t, client, base, 401)
	codePath := filepath.Join(dir, "activation-code")
	code, err := os.ReadFile(codePath)
	if err != nil {
		t.Fatal(err)
	}
	data := map[string]string{"username": "owner", "password": "SampleOnly924", "code": string(bytes.TrimSpace(code))}
	call("/api/auth/activate", data, 200)
	if _, err = os.Stat(codePath); !os.IsNotExist(err) {
		t.Fatal("activation code retained")
	}
	call("/api/auth/activate", data, 400)
	delete(data, "code")
	call("/api/auth/login", data, 200)
	var overview struct {
		NASVolume *storage.Volume `json:"nasVolume"`
	}
	if json.Unmarshal(call("/api/storage/overview", nil, 200), &overview) != nil || overview.NASVolume == nil {
		t.Fatal("missing NAS volume")
	}
	var listing struct {
		Volume *storage.Volume `json:"volume"`
	}
	if json.Unmarshal(call("/api/storage/files?path=/Media", nil, 200), &listing) != nil || listing.Volume == nil ||
		listing.Volume.DeviceID != overview.NASVolume.DeviceID || listing.Volume.UploadBytes == 0 {
		t.Fatal("missing destination volume")
	}
	if os.Getenv("KIDEA_TEST_QEMU") == "1" {
		req := transferRequest(t, base, "PUT", io.LimitReader(infiniteZeros{}, 100<<20))
		req.ContentLength = 100 << 20
		req.Header.Set("Expect", "100-continue")
		transferResponse(t, client, req, 507).Body.Close()
		t.Log("HTTP 507 pada volume uji 96 MiB")
	}
	for _, path := range []string{"/api/settings", "/api/system/metrics", "/api/apps", "/api/fleet/nodes", "/api/system/logs", "/api/ai/diagnose"} {
		call(path, nil, 200)
	}
	uploaded := uploadFixture(t, client, base)
	stop()
	start()
	call("/api/system/metrics", nil, 401)
	call("/api/auth/login", data, 200)
	call("/api/system/metrics", nil, 200)
	verifyDownload(t, client, base, uploaded)
	if os.Getenv("KIDEA_TEST_BUNDLE") != "1" {
		testRecoveryAPI(t, dir, call)
	}
	viewer := map[string]string{"username": "monitor", "password": "SampleOnly732", "role": "viewer"}
	call("/api/auth/users", viewer, 200)
	call("/api/auth/logout", map[string]string{}, 200)
	call("/api/auth/login", viewer, 200)
	checkTransferAccess(t, client, base, 403)
	if os.Getenv("KIDEA_TEST_BUNDLE") != "1" {
		call("/api/backups/recovery/media", nil, 403)
		call("/api/backups/recovery/scan?folder=/Backups", nil, 403)
		call("/api/backups/recovery/restore", map[string]string{}, 403)
	}
}
