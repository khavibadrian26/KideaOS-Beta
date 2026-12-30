// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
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
	"strings"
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

type mockFirstbootApplier struct {
	calls      []string
	hostname   string
	timezone   string
	sshKeys    []string
	wifi       *FirstbootWiFi
	serverName string
	failOn     string
	failErr    error
}

func (m *mockFirstbootApplier) SetHostname(_ context.Context, h string) error {
	m.calls = append(m.calls, "hostname")
	if m.failOn == "hostname" {
		return m.failErr
	}
	m.hostname = h
	return nil
}

func (m *mockFirstbootApplier) SetTimezone(_ context.Context, tz string) error {
	m.calls = append(m.calls, "timezone")
	if m.failOn == "timezone" {
		return m.failErr
	}
	m.timezone = tz
	return nil
}

func (m *mockFirstbootApplier) InstallSSHKeys(_ context.Context, keys []string) error {
	m.calls = append(m.calls, "ssh")
	if m.failOn == "ssh" {
		return m.failErr
	}
	m.sshKeys = append([]string(nil), keys...)
	return nil
}

func (m *mockFirstbootApplier) ConfigureWiFi(_ context.Context, wifi FirstbootWiFi) error {
	m.calls = append(m.calls, "wifi")
	if m.failOn == "wifi" {
		return m.failErr
	}
	cp := wifi
	m.wifi = &cp
	return nil
}

func (m *mockFirstbootApplier) SetServerName(name string) error {
	m.calls = append(m.calls, "serverName")
	if m.failOn == "serverName" {
		return m.failErr
	}
	m.serverName = name
	return nil
}

func sampleValidSSHKey() string {
	keyBytes := bytes.Repeat([]byte{0x42}, 51)
	return "ssh-ed25519 " + base64.StdEncoding.EncodeToString(keyBytes) + " owner@kidea"
}

func TestFirstbootValidationRejectsInvalidInputs(t *testing.T) {
	validKey := sampleValidSSHKey()
	tooManyKeys := make([]string, MaxFirstbootSSHKeys+1)
	for i := range tooManyKeys {
		tooManyKeys[i] = validKey
	}
	tooManyKeysJSON, _ := json.Marshal(map[string]any{"sshAuthorizedKeys": tooManyKeys})
	oversized := bytes.Repeat([]byte(" "), MaxFirstbootFileBytes+1)
	oversized[0] = '{'
	oversized[len(oversized)-1] = '}'

	cases := []struct {
		name string
		raw  []byte
	}{
		{"empty file", []byte{}},
		{"empty object", []byte(`{}`)},
		{"unknown field", []byte(`{"hostname":"nas-01","evil":true}`)},
		{"trailing garbage", []byte(`{"hostname":"nas-01"} {"x":1}`)},
		{"oversized", oversized},
		{"bad schemaVersion", []byte(`{"schemaVersion":9,"hostname":"nas-01"}`)},
		{"hostname leading dash", []byte(`{"hostname":"-bad"}`)},
		{"hostname trailing dash", []byte(`{"hostname":"bad-"}`)},
		{"hostname dot", []byte(`{"hostname":"a.b"}`)},
		{"hostname localhost", []byte(`{"hostname":"LocalHost"}`)},
		{"hostname shell chars", []byte(`{"hostname":"nas;rm"}`)},
		{"hostname too long", []byte(`{"hostname":"` + strings.Repeat("a", 64) + `"}`)},
		{"serverName whitespace", []byte(`{"serverName":" NAS Rumah "}`)},
		{"serverName control char", []byte(`{"serverName":"NAS\nRumah"}`)},
		{"timezone traversal", []byte(`{"timezone":"../etc/passwd"}`)},
		{"timezone leading slash", []byte(`{"timezone":"/UTC"}`)},
		{"timezone shell chars", []byte(`{"timezone":"Asia/Jakarta;id"}`)},
		{"ssh disallowed type", []byte(`{"sshAuthorizedKeys":["ssh-dss ` + base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1}, 40)) + `"]}`)},
		{"ssh command option prefix", []byte(`{"sshAuthorizedKeys":["command=\"id\" ` + validKey + `"]}`)},
		{"ssh newline injection", []byte(`{"sshAuthorizedKeys":["` + validKey + `\n` + validKey + `"]}`)},
		{"ssh bad base64", []byte(`{"sshAuthorizedKeys":["ssh-ed25519 !!!notbase64!!!"]}`)},
		{"ssh short blob", []byte(`{"sshAuthorizedKeys":["ssh-ed25519 ` + base64.StdEncoding.EncodeToString([]byte("short")) + `"]}`)},
		{"ssh too many keys", tooManyKeysJSON},
		{"wifi empty ssid", []byte(`{"wifi":{"ssid":""}}`)},
		{"wifi ssid 33 bytes", []byte(`{"wifi":{"ssid":"` + strings.Repeat("W", 33) + `"}}`)},
		{"wifi ssid newline", []byte(`{"wifi":{"ssid":"Home\nWifi"}}`)},
		{"wifi password 7 chars", []byte(`{"wifi":{"ssid":"Home","password":"short12"}}`)},
		{"wifi password 64 chars", []byte(`{"wifi":{"ssid":"Home","password":"` + strings.Repeat("p", 64) + `"}}`)},
		{"wifi password control char", []byte(`{"wifi":{"ssid":"Home","password":"ValidPass\t12"}}`)},
		{"wifi invalid country", []byte(`{"wifi":{"ssid":"Home","country":"id"}}`)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dataDir := t.TempDir()
			fbPath := filepath.Join(dataDir, FirstbootFileName)
			if err := os.WriteFile(fbPath, tc.raw, 0o600); err != nil {
				t.Fatal(err)
			}
			applier := &mockFirstbootApplier{}
			if _, err := ApplyFirstbootFile(context.Background(), fbPath, dataDir, applier); err == nil {
				t.Fatalf("expected error for invalid case %s", tc.name)
			}
			if len(applier.calls) != 0 {
				t.Fatalf("expected zero applier calls on invalid input, got %v", applier.calls)
			}
		})
	}

	t.Run("symlink rejected", func(t *testing.T) {
		dataDir := t.TempDir()
		realFile := filepath.Join(dataDir, "real.json")
		if err := os.WriteFile(realFile, []byte(`{"hostname":"nas-01"}`), 0o600); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(dataDir, FirstbootFileName)
		if err := os.Symlink(realFile, link); err != nil {
			t.Skip("symlink requires elevated permission on this host:", err)
		}
		applier := &mockFirstbootApplier{}
		if _, err := ApplyFirstbootFile(context.Background(), link, dataDir, applier); err == nil {
			t.Fatal("expected symlink to be rejected")
		}
		if len(applier.calls) != 0 {
			t.Fatalf("expected zero applier calls on symlink, got %v", applier.calls)
		}
	})
}

func TestFirstbootApplyValidAndScrubsCredentials(t *testing.T) {
	dataDir := t.TempDir()
	fbPath := filepath.Join(dataDir, FirstbootFileName)
	const secretPass = "SuperSecretWifiPass99!"
	validKey := sampleValidSSHKey()
	payload := map[string]any{
		"schemaVersion":     1,
		"hostname":          "kidea-rumah-01",
		"serverName":        "NAS Keluarga",
		"timezone":          "Asia/Jakarta",
		"sshAuthorizedKeys": []string{validKey},
		"wifi": map[string]any{
			"ssid":     "WiFiRumah",
			"password": secretPass,
			"country":  "ID",
			"hidden":   false,
		},
	}
	raw, _ := json.Marshal(payload)
	if err := os.WriteFile(fbPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	applier := &mockFirstbootApplier{}
	receipt, err := ApplyFirstbootFile(context.Background(), fbPath, dataDir, applier)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if applier.hostname != "kidea-rumah-01" || applier.serverName != "NAS Keluarga" || applier.timezone != "Asia/Jakarta" {
		t.Fatalf("unexpected applied values: %+v", applier)
	}
	if len(applier.sshKeys) != 1 || applier.sshKeys[0] != validKey {
		t.Fatalf("unexpected ssh keys: %v", applier.sshKeys)
	}
	if applier.wifi == nil || applier.wifi.SSID != "WiFiRumah" || applier.wifi.Password != secretPass || applier.wifi.Country != "ID" {
		t.Fatalf("unexpected wifi config: %+v", applier.wifi)
	}
	if !receipt.CredentialsRemoved || !receipt.WiFiConfigured || receipt.SSHKeyCount != 1 {
		t.Fatalf("unexpected receipt: %+v", receipt)
	}
	if _, err := os.Stat(fbPath); !os.IsNotExist(err) {
		t.Fatalf("expected kidea-firstboot.json to be deleted, stat err=%v", err)
	}
	receiptBytes, err := os.ReadFile(filepath.Join(dataDir, FirstbootAppliedReceipt))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(receiptBytes, []byte(secretPass)) || bytes.Contains(receiptBytes, []byte(validKey)) {
		t.Fatal("receipt leaked sensitive credential material")
	}
	if found := DiscoverFirstbootFile("", dataDir); found != "" {
		t.Fatalf("expected idempotent discovery after apply, got %q", found)
	}
}

func TestFirstbootPartialFailurePreservesFileAndRedactsSecret(t *testing.T) {
	dataDir := t.TempDir()
	fbPath := filepath.Join(dataDir, FirstbootFileName)
	const secretPass = "UltraSecretLeakCheck12!"
	raw, _ := json.Marshal(map[string]any{
		"hostname": "kidea-nas-02",
		"timezone": "Asia/Jakarta",
		"wifi": map[string]any{
			"ssid":     "OfficeWiFi",
			"password": secretPass,
		},
	})
	if err := os.WriteFile(fbPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	applier := &mockFirstbootApplier{failOn: "timezone", failErr: errors.New("tz unavailable")}
	if _, err := ApplyFirstbootFile(context.Background(), fbPath, dataDir, applier); err == nil {
		t.Fatal("expected timezone error")
	}
	for _, c := range applier.calls {
		if c == "wifi" {
			t.Fatal("wifi must not be configured after earlier step fails")
		}
	}
	if _, err := os.Stat(fbPath); err != nil {
		t.Fatalf("expected firstboot file to be preserved on failure, got %v", err)
	}

	applier2 := &mockFirstbootApplier{failOn: "wifi", failErr: errors.New("nmcli failed for " + secretPass)}
	_, err := ApplyFirstbootFile(context.Background(), fbPath, dataDir, applier2)
	if err == nil {
		t.Fatal("expected wifi error")
	}
	if strings.Contains(err.Error(), secretPass) {
		t.Fatalf("error leaked wifi password: %v", err)
	}
}

func TestRPiFirstbootExampleJSONValid(t *testing.T) {
	examplePath := filepath.Join("..", "images", "arm64", "rpi", "kidea-firstboot.example.json")
	raw, err := os.ReadFile(examplePath)
	if err != nil {
		t.Fatalf("failed to read %s: %v", examplePath, err)
	}
	cfg, err := ParseAndValidateFirstbootJSON(raw)
	if err != nil {
		t.Fatalf("kidea-firstboot.example.json failed strict validation: %v", err)
	}
	if cfg.Hostname == "" || cfg.Timezone == "" || len(cfg.SSHAuthorizedKeys) == 0 || cfg.WiFi == nil {
		t.Fatalf("expected complete example config, got %+v", cfg)
	}
}
