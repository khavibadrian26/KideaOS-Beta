// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"kidead/internal/buildinfo"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/skip2/go-qrcode"
)

const (
	// FirstbootFileName is the configuration filename read from KIDEA-BOOT FAT partition.
	FirstbootFileName = "kidea-firstboot.json"
	// FirstbootAppliedReceipt stores a non-secret summary after successful firstboot apply.
	FirstbootAppliedReceipt = "firstboot-applied.json"
	// MaxFirstbootFileBytes bounds kidea-firstboot.json to prevent oversized inputs.
	MaxFirstbootFileBytes = 16384
	// MaxFirstbootSSHKeys bounds the number of SSH authorized keys per firstboot file.
	MaxFirstbootSSHKeys = 16
	// MaxFirstbootSSHKeyBytes bounds each SSH authorized key line length.
	MaxFirstbootSSHKeyBytes = 2048
)

// FirstbootConfig holds optional first-boot provisioning values from kidea-firstboot.json.
type FirstbootConfig struct {
	SchemaVersion     int            `json:"schemaVersion,omitempty"`
	Hostname          string         `json:"hostname,omitempty"`
	ServerName        string         `json:"serverName,omitempty"`
	Timezone          string         `json:"timezone,omitempty"`
	SSHAuthorizedKeys []string       `json:"sshAuthorizedKeys,omitempty"`
	WiFi              *FirstbootWiFi `json:"wifi,omitempty"`
}

// FirstbootWiFi holds optional Wi-Fi credentials for headless first-boot onboarding.
type FirstbootWiFi struct {
	SSID     string `json:"ssid"`
	Password string `json:"password,omitempty"`
	Country  string `json:"country,omitempty"`
	Hidden   bool   `json:"hidden,omitempty"`
}

// FirstbootReceipt is a sanitized audit summary persisted after firstboot finishes.
// It must never contain Wi-Fi passwords or raw SSH key material.
type FirstbootReceipt struct {
	AppliedAt          string `json:"appliedAt"`
	SourcePath         string `json:"sourcePath"`
	Hostname           string `json:"hostname,omitempty"`
	ServerName         string `json:"serverName,omitempty"`
	Timezone           string `json:"timezone,omitempty"`
	SSHKeyCount        int    `json:"sshKeyCount,omitempty"`
	WiFiSSID           string `json:"wifiSsid,omitempty"`
	WiFiConfigured     bool   `json:"wifiConfigured,omitempty"`
	CredentialsRemoved bool   `json:"credentialsRemoved"`
}

// FirstbootApplier executes validated first-boot changes against the host OS and settings.
type FirstbootApplier interface {
	SetHostname(ctx context.Context, hostname string) error
	SetTimezone(ctx context.Context, tz string) error
	InstallSSHKeys(ctx context.Context, keys []string) error
	ConfigureWiFi(ctx context.Context, wifi FirstbootWiFi) error
	SetServerName(name string) error
}

var (
	firstbootHostnameRe = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)
	firstbootTimezoneRe = regexp.MustCompile(`^(UTC|Etc/UTC|Etc/GMT([+-](1[0-4]|[0-9]))?|[A-Z][A-Za-z0-9_+-]{0,23}(/[A-Za-z0-9_+-]{1,32}){1,2})$`)
	firstbootCountryRe  = regexp.MustCompile(`^[A-Z]{2}$`)
	firstbootSSHKeyTypes = map[string]bool{
		"ssh-ed25519":                        true,
		"ssh-rsa":                            true,
		"ecdsa-sha2-nistp256":                true,
		"ecdsa-sha2-nistp384":                true,
		"ecdsa-sha2-nistp521":                true,
		"sk-ssh-ed25519@openssh.com":         true,
		"sk-ecdsa-sha2-nistp256@openssh.com": true,
	}
)

func hasControlChar(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			return true
		}
	}
	return false
}

func isPrintableASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7e {
			return false
		}
	}
	return true
}

func validateFirstbootSSHKey(key string) error {
	if len(key) == 0 || len(key) > MaxFirstbootSSHKeyBytes {
		return fmt.Errorf("panjang kunci SSH harus 1–%d byte", MaxFirstbootSSHKeyBytes)
	}
	if strings.ContainsAny(key, "\r\n") || hasControlChar(key) {
		return errors.New("kunci SSH tidak boleh mengandung karakter kontrol atau baris baru")
	}
	parts := strings.SplitN(key, " ", 3)
	if len(parts) < 2 {
		return errors.New("format kunci SSH tidak valid (harus '<tipe> <base64> [komentar]')")
	}
	if !firstbootSSHKeyTypes[parts[0]] {
		return fmt.Errorf("tipe kunci SSH tidak diizinkan: %q", parts[0])
	}
	decoded, err := base64.StdEncoding.DecodeString(parts[1])
	if err != nil || len(decoded) < 32 {
		return errors.New("payload base64 kunci SSH tidak valid atau terlalu pendek")
	}
	if len(parts) == 3 {
		if len(parts[2]) > 128 || !isPrintableASCII(parts[2]) {
			return errors.New("komentar kunci SSH maksimal 128 karakter ASCII tercetak")
		}
	}
	return nil
}

// ValidateFirstbootConfig validates every field strictly before any change is applied.
func ValidateFirstbootConfig(cfg FirstbootConfig) error {
	if cfg.SchemaVersion != 0 && cfg.SchemaVersion != 1 {
		return fmt.Errorf("schemaVersion tidak didukung: %d (harus 0 atau 1)", cfg.SchemaVersion)
	}
	if cfg.Hostname == "" && cfg.ServerName == "" && cfg.Timezone == "" && len(cfg.SSHAuthorizedKeys) == 0 && cfg.WiFi == nil {
		return errors.New("konfigurasi kidea-firstboot.json kosong")
	}
	if cfg.Hostname != "" {
		if !firstbootHostnameRe.MatchString(cfg.Hostname) || strings.EqualFold(cfg.Hostname, "localhost") {
			return fmt.Errorf("hostname tidak valid: %q (RFC 1123 label tunggal, bukan localhost)", cfg.Hostname)
		}
	}
	if cfg.ServerName != "" {
		if cfg.ServerName != strings.TrimSpace(cfg.ServerName) {
			return errors.New("serverName tidak boleh diawali atau diakhiri spasi")
		}
		if hasControlChar(cfg.ServerName) {
			return errors.New("serverName tidak boleh mengandung karakter kontrol")
		}
		if n := utf8.RuneCountInString(cfg.ServerName); n < 1 || n > 64 {
			return errors.New("panjang serverName harus 1–64 karakter")
		}
	}
	if cfg.Timezone != "" {
		if strings.Contains(cfg.Timezone, "..") || strings.HasPrefix(cfg.Timezone, "/") || strings.HasSuffix(cfg.Timezone, "/") || !firstbootTimezoneRe.MatchString(cfg.Timezone) {
			return fmt.Errorf("zona waktu IANA tidak valid: %q", cfg.Timezone)
		}
	}
	if len(cfg.SSHAuthorizedKeys) > MaxFirstbootSSHKeys {
		return fmt.Errorf("jumlah kunci SSH melebihi batas maksimal %d", MaxFirstbootSSHKeys)
	}
	for i, key := range cfg.SSHAuthorizedKeys {
		if err := validateFirstbootSSHKey(key); err != nil {
			return fmt.Errorf("sshAuthorizedKeys[%d]: %w", i, err)
		}
	}
	if cfg.WiFi != nil {
		if len(cfg.WiFi.SSID) < 1 || len(cfg.WiFi.SSID) > 32 || hasControlChar(cfg.WiFi.SSID) {
			return errors.New("SSID Wi-Fi harus 1–32 byte tanpa karakter kontrol")
		}
		if cfg.WiFi.Password != "" {
			if len(cfg.WiFi.Password) < 8 || len(cfg.WiFi.Password) > 63 || !isPrintableASCII(cfg.WiFi.Password) {
				return errors.New("kata sandi Wi-Fi harus 8–63 karakter ASCII tercetak")
			}
		}
		if cfg.WiFi.Country != "" && !firstbootCountryRe.MatchString(cfg.WiFi.Country) {
			return fmt.Errorf("kode negara Wi-Fi tidak valid: %q (harus 2 huruf kapital ISO 3166-1)", cfg.WiFi.Country)
		}
	}
	return nil
}

// ParseAndValidateFirstbootJSON decodes kidea-firstboot.json strictly and rejects unknown fields or trailing data.
func ParseAndValidateFirstbootJSON(raw []byte) (FirstbootConfig, error) {
	if len(raw) == 0 {
		return FirstbootConfig{}, errors.New("berkas kidea-firstboot.json kosong")
	}
	if len(raw) > MaxFirstbootFileBytes {
		return FirstbootConfig{}, fmt.Errorf("ukuran kidea-firstboot.json melebihi batas %d byte", MaxFirstbootFileBytes)
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return FirstbootConfig{}, errors.New("kidea-firstboot.json harus berupa objek JSON")
	}
	var cfg FirstbootConfig
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return FirstbootConfig{}, fmt.Errorf("gagal mengurai kidea-firstboot.json: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return FirstbootConfig{}, errors.New("data tambahan tidak diizinkan setelah objek JSON")
	}
	if err := ValidateFirstbootConfig(cfg); err != nil {
		return FirstbootConfig{}, err
	}
	return cfg, nil
}

// LoadFirstbootFile safely reads a regular (non-symlink) bounded kidea-firstboot.json file.
func LoadFirstbootFile(path string) (FirstbootConfig, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return FirstbootConfig{}, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return FirstbootConfig{}, errors.New("symlink tidak diizinkan untuk kidea-firstboot.json")
	}
	if !info.Mode().IsRegular() {
		return FirstbootConfig{}, errors.New("kidea-firstboot.json harus berupa berkas biasa")
	}
	if info.Size() > MaxFirstbootFileBytes {
		return FirstbootConfig{}, fmt.Errorf("ukuran kidea-firstboot.json melebihi batas %d byte", MaxFirstbootFileBytes)
	}
	f, err := os.Open(path)
	if err != nil {
		return FirstbootConfig{}, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, MaxFirstbootFileBytes+1))
	if err != nil {
		return FirstbootConfig{}, err
	}
	return ParseAndValidateFirstbootJSON(raw)
}

func scrubAndRemoveFirstbootFile(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return errors.New("menolak menghapus kidea-firstboot.json yang bukan berkas biasa")
	}
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	remaining := info.Size()
	if remaining > 0 {
		zeros := make([]byte, 4096)
		for remaining > 0 {
			n := int64(len(zeros))
			if remaining < n {
				n = remaining
			}
			written, werr := f.Write(zeros[:n])
			if werr != nil {
				_ = f.Close()
				return fmt.Errorf("gagal menghapus isi kredensial firstboot: %w", werr)
			}
			remaining -= int64(written)
		}
		if serr := f.Sync(); serr != nil {
			_ = f.Close()
			return serr
		}
	}
	if cerr := f.Close(); cerr != nil {
		return cerr
	}
	return os.Remove(path)
}

func writeFirstbootReceipt(dataDir string, receipt FirstbootReceipt) error {
	if dataDir == "" {
		return nil
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(receipt, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	dst := filepath.Join(dataDir, FirstbootAppliedReceipt)
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

// DiscoverFirstbootFile returns the first existing kidea-firstboot.json path candidate.
func DiscoverFirstbootFile(explicitPath, dataDir string) string {
	if explicitPath != "" {
		if _, err := os.Lstat(explicitPath); err == nil {
			return explicitPath
		}
		return ""
	}
	candidates := []string{
		filepath.Join("/mnt/kidea-boot", FirstbootFileName),
		filepath.Join("/boot/firmware", FirstbootFileName),
		filepath.Join("/boot/kidea-boot", FirstbootFileName),
	}
	if dataDir != "" {
		candidates = append(candidates, filepath.Join(dataDir, FirstbootFileName))
	}
	for _, p := range candidates {
		if _, err := os.Lstat(p); err == nil {
			return p
		}
	}
	return ""
}

// ApplyFirstbootFile strictly validates filePath before running any applier action,
// wipes in-memory secrets, scrubs and deletes filePath after success, and writes a sanitized receipt.
func ApplyFirstbootFile(ctx context.Context, filePath, dataDir string, applier FirstbootApplier) (*FirstbootReceipt, error) {
	if applier == nil {
		return nil, errors.New("applier firstboot tidak tersedia")
	}
	cfg, err := LoadFirstbootFile(filePath)
	if err != nil {
		return nil, err
	}
	defer func() {
		if cfg.WiFi != nil {
			cfg.WiFi.Password = ""
		}
	}()

	if cfg.Hostname != "" {
		if err := applier.SetHostname(ctx, cfg.Hostname); err != nil {
			return nil, fmt.Errorf("gagal menerapkan hostname: %w", err)
		}
	}
	if cfg.Timezone != "" {
		if err := applier.SetTimezone(ctx, cfg.Timezone); err != nil {
			return nil, fmt.Errorf("gagal menerapkan zona waktu: %w", err)
		}
	}
	if len(cfg.SSHAuthorizedKeys) > 0 {
		if err := applier.InstallSSHKeys(ctx, cfg.SSHAuthorizedKeys); err != nil {
			return nil, fmt.Errorf("gagal memasang kunci SSH: %w", err)
		}
	}
	if cfg.ServerName != "" {
		if err := applier.SetServerName(cfg.ServerName); err != nil {
			return nil, fmt.Errorf("gagal menerapkan serverName: %w", err)
		}
	}

	wifiConfigured := false
	wifiSSID := ""
	if cfg.WiFi != nil {
		wifiSSID = cfg.WiFi.SSID
		if err := applier.ConfigureWiFi(ctx, *cfg.WiFi); err != nil {
			// Never leak cfg.WiFi.Password into returned error messages.
			msg := err.Error()
			if cfg.WiFi.Password != "" {
				msg = strings.ReplaceAll(msg, cfg.WiFi.Password, "[disembunyikan]")
			}
			return nil, fmt.Errorf("gagal menerapkan konfigurasi Wi-Fi: %s", msg)
		}
		wifiConfigured = true
	}

	if err := scrubAndRemoveFirstbootFile(filePath); err != nil {
		return nil, fmt.Errorf("gagal membersihkan berkas firstboot setelah diterapkan: %w", err)
	}

	receipt := FirstbootReceipt{
		AppliedAt:          time.Now().UTC().Format(time.RFC3339),
		SourcePath:         filePath,
		Hostname:           cfg.Hostname,
		ServerName:         cfg.ServerName,
		Timezone:           cfg.Timezone,
		SSHKeyCount:        len(cfg.SSHAuthorizedKeys),
		WiFiSSID:           wifiSSID,
		WiFiConfigured:     wifiConfigured,
		CredentialsRemoved: true,
	}
	if err := writeFirstbootReceipt(dataDir, receipt); err != nil {
		return nil, fmt.Errorf("gagal menulis ringkasan firstboot: %w", err)
	}
	return &receipt, nil
}

func lanAddresses() []net.IP {
	var ips []net.IP
	interfaces, _ := net.Interfaces()
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 || strings.HasPrefix(iface.Name, "docker") || strings.HasPrefix(iface.Name, "br-") || strings.HasPrefix(iface.Name, "veth") {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, addr := range addrs {
			if n, ok := addr.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsGlobalUnicast() {
				ips = append(ips, n.IP)
			}
		}
	}
	return ips
}

// Persist a single combined PEM atomically. Never ship a shared private key in an ISO.
func certCoversLANIPs(leaf *x509.Certificate, ips []net.IP) bool {
	if leaf == nil {
		return false
	}
	for _, want := range ips {
		if want == nil || want.IsLoopback() {
			continue
		}
		covered := false
		for _, have := range leaf.IPAddresses {
			if have.Equal(want) {
				covered = true
				break
			}
		}
		if !covered {
			return false
		}
	}
	return true
}

func serverCertificate(dir string, ips []net.IP) (tls.Certificate, error) {
	path := filepath.Join(dir, "server.pem")
	if pair, err := tls.LoadX509KeyPair(path, path); err == nil {
		leaf, e := x509.ParseCertificate(pair.Certificate[0])
		if e == nil && time.Until(leaf.NotAfter) > 24*time.Hour && certCoversLANIPs(leaf, ips) {
			return pair, nil
		}
	} else if !os.IsNotExist(err) {
		return tls.Certificate{}, err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return tls.Certificate{}, err
	}
	host, _ := os.Hostname()
	sanIPs := make([]net.IP, 0, len(ips)+1)
	sanIPs = append(sanIPs, ips...)
	sanIPs = append(sanIPs, net.IPv4(127, 0, 0, 1))
	tmpl := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "KIDEA OS"}, NotBefore: time.Now().Add(-24 * time.Hour), NotAfter: time.Now().AddDate(1, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, DNSNames: []string{"localhost", host + ".local"}, IPAddresses: sanIPs}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, err
	}
	secret, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return tls.Certificate{}, err
	}
	data := append(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: secret})...)
	if err = os.WriteFile(path+".new", data, 0600); err != nil {
		return tls.Certificate{}, err
	}
	if err = os.Rename(path+".new", path); err != nil {
		return tls.Certificate{}, err
	}
	return tls.X509KeyPair(data, data)
}

// Only display a code for a responding KIDEA service. Pin the local public
// certificate so a stale PEM or a different listener cannot be advertised.
func consoleStatus(dir string, port int, plain bool) (string, string, error) {
	scheme, fingerprint := "https", ""
	transport := &http.Transport{DisableKeepAlives: true}
	if plain {
		scheme = "http"
	} else {
		data, err := os.ReadFile(filepath.Join(dir, "server.pem"))
		if err != nil {
			return "", "", err
		}
		block, _ := pem.Decode(data)
		if block == nil || block.Type != "CERTIFICATE" {
			return "", "", fmt.Errorf("missing server certificate")
		}
		leaf, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return "", "", err
		}
		roots := x509.NewCertPool()
		roots.AddCert(leaf)
		transport.TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
		fingerprint = fmt.Sprintf("%X", sha256.Sum256(leaf.Raw))
	}
	client := &http.Client{Transport: transport, Timeout: 2 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get(fmt.Sprintf("%s://127.0.0.1:%d/api/auth/status", scheme, port))
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	var status struct {
		SetupRequired *bool `json:"setupRequired"`
	}
	if resp.StatusCode != 200 || json.NewDecoder(resp.Body).Decode(&status) != nil || status.SetupRequired == nil {
		return "", "", fmt.Errorf("invalid KIDEA response")
	}
	return scheme, fingerprint, nil
}

func console(dir string, port int, plain bool) {
	var last string
	for {
		var b strings.Builder
		fmt.Fprintf(&b, "KIDEA OS %s   |   Ctrl+Alt+F2: login Linux\n", buildinfo.Version)
		ips := lanAddresses()
		scheme, fingerprint, err := consoleStatus(dir, port, plain)
		if len(ips) == 0 {
			fmt.Fprintln(&b, "Menunggu IPv4. Sambungkan kabel LAN ke router.")
		} else if err != nil {
			fmt.Fprintf(&b, "Menunggu KIDEA pada port %d. Periksa layanan dan protokol.\n", port)
		} else {
			url := fmt.Sprintf("%s://%s:%d", scheme, ips[0], port)
			fmt.Fprintln(&b, url, " | Gunakan Wi-Fi pada jaringan yang sama")
			if qr, e := qrcode.New(url, qrcode.Low); e == nil {
				fmt.Fprint(&b, qr.ToSmallString(true))
			}
			if code, e := os.ReadFile(filepath.Join(dir, "activation-code")); e == nil {
				fmt.Fprintf(&b, "Kode pemilik: %s", code)
			} else {
				fmt.Fprintln(&b, "Masuk dengan akun pemilik.")
			}
			if plain {
				fmt.Fprintln(&b, "HTTP tanpa enkripsi. Hanya untuk jaringan uji terisolasi.")
			} else {
				fmt.Fprintf(&b, "TLS SHA256: %s\n", fingerprint)
			}
			for _, ip := range ips[1:] {
				fmt.Fprintf(&b, "%s://%s:%d\n", scheme, ip, port)
			}
		}
		if b.String() != last {
			last = b.String()
			fmt.Print("\033[2J\033[H", last)
		}
		time.Sleep(4 * time.Second)
	}
}
