// SPDX-License-Identifier: Apache-2.0

//go:build linux

package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"kidead/internal/settings"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

type systemFirstbootApplier struct {
	settingsMgr *settings.Manager
}

func newSystemFirstbootApplier(settingsMgr *settings.Manager) FirstbootApplier {
	return &systemFirstbootApplier{settingsMgr: settingsMgr}
}

func requireRootForFirstboot(op string) error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("%s memerlukan hak root (jalankan kidead --apply-firstboot sebagai root)", op)
	}
	return nil
}

func (a *systemFirstbootApplier) SetHostname(ctx context.Context, hostname string) error {
	if err := requireRootForFirstboot("mengatur hostname"); err != nil {
		return err
	}
	if _, err := exec.LookPath("hostnamectl"); err == nil {
		cmd := exec.CommandContext(ctx, "hostnamectl", "set-hostname", "--", hostname)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("hostnamectl gagal: %v (%s)", err, strings.TrimSpace(string(out)))
		}
		return nil
	}
	return os.WriteFile("/etc/hostname", []byte(hostname+"\n"), 0o644)
}

func (a *systemFirstbootApplier) SetTimezone(ctx context.Context, tz string) error {
	if err := requireRootForFirstboot("mengatur zona waktu"); err != nil {
		return err
	}
	zoneRoot := "/usr/share/zoneinfo"
	zonePath := filepath.Clean(filepath.Join(zoneRoot, tz))
	if !strings.HasPrefix(zonePath, zoneRoot+string(filepath.Separator)) {
		return errors.New("path zona waktu keluar dari zoneinfo")
	}
	info, err := os.Stat(zonePath)
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("berkas zona waktu tidak ditemukan: %s", tz)
	}
	if _, err := exec.LookPath("timedatectl"); err == nil {
		cmd := exec.CommandContext(ctx, "timedatectl", "set-timezone", "--", tz)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("timedatectl gagal: %v (%s)", err, strings.TrimSpace(string(out)))
		}
		return nil
	}
	_ = os.Remove("/etc/localtime")
	if err := os.Symlink(zonePath, "/etc/localtime"); err != nil {
		return err
	}
	return os.WriteFile("/etc/timezone", []byte(tz+"\n"), 0o644)
}

type passwdEntry struct {
	name string
	uid  int
	gid  int
	home string
}

func findFirstbootSSHUser() (passwdEntry, error) {
	preferred := strings.TrimSpace(os.Getenv("KIDEA_SSH_USER"))
	f, err := os.Open("/etc/passwd")
	if err != nil {
		return passwdEntry{}, err
	}
	defer f.Close()

	var fallback *passwdEntry
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, ":")
		if len(fields) < 6 {
			continue
		}
		uid, err := strconv.Atoi(fields[2])
		if err != nil {
			continue
		}
		gid, err := strconv.Atoi(fields[3])
		if err != nil {
			continue
		}
		entry := passwdEntry{name: fields[0], uid: uid, gid: gid, home: fields[5]}
		if preferred != "" && entry.name == preferred {
			return entry, nil
		}
		if fallback == nil && uid >= 1000 && entry.name != "nobody" && entry.name != "kidea-svc" && entry.home != "" && entry.home != "/nonexistent" {
			cp := entry
			fallback = &cp
		}
	}
	if err := scanner.Err(); err != nil {
		return passwdEntry{}, err
	}
	if preferred != "" {
		return passwdEntry{}, fmt.Errorf("pengguna SSH %q tidak ditemukan", preferred)
	}
	if fallback != nil {
		return *fallback, nil
	}
	return passwdEntry{name: "root", uid: 0, gid: 0, home: "/root"}, nil
}

func (a *systemFirstbootApplier) InstallSSHKeys(_ context.Context, keys []string) error {
	if err := requireRootForFirstboot("memasang kunci SSH"); err != nil {
		return err
	}
	user, err := findFirstbootSSHUser()
	if err != nil {
		return err
	}
	sshDir := filepath.Join(user.home, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		return err
	}
	_ = os.Chown(sshDir, user.uid, user.gid)
	authPath := filepath.Join(sshDir, "authorized_keys")
	existingBytes, _ := os.ReadFile(authPath)
	existing := map[string]bool{}
	var lines []string
	for _, line := range strings.Split(string(existingBytes), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			existing[trimmed] = true
			lines = append(lines, trimmed)
		}
	}
	for _, k := range keys {
		if !existing[k] {
			existing[k] = true
			lines = append(lines, k)
		}
	}
	content := strings.Join(lines, "\n") + "\n"
	tmp := authPath + ".tmp"
	if err := os.WriteFile(tmp, []byte(content), 0o600); err != nil {
		return err
	}
	_ = os.Chown(tmp, user.uid, user.gid)
	if err := os.Rename(tmp, authPath); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func escapeINIValue(v string) string {
	r := strings.NewReplacer("\\", "\\\\", ";", "\\;", "\n", "", "\r", "")
	return r.Replace(v)
}

func escapeWPAString(v string) string {
	r := strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "\n", "", "\r", "")
	return r.Replace(v)
}

func randomUUIDv4() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b[:])
	return fmt.Sprintf("%s-%s-%s-%s-%s", h[0:8], h[8:12], h[12:16], h[16:20], h[20:32]), nil
}

func (a *systemFirstbootApplier) ConfigureWiFi(ctx context.Context, wifi FirstbootWiFi) error {
	if err := requireRootForFirstboot("mengatur Wi-Fi"); err != nil {
		return err
	}
	nmDir := "/etc/NetworkManager/system-connections"
	if info, err := os.Stat(nmDir); err == nil && info.IsDir() {
		uuid, err := randomUUIDv4()
		if err != nil {
			return err
		}
		var b strings.Builder
		b.WriteString("[connection]\n")
		b.WriteString("id=kidea-firstboot\n")
		fmt.Fprintf(&b, "uuid=%s\n", uuid)
		b.WriteString("type=wifi\n")
		b.WriteString("autoconnect=true\n\n")
		b.WriteString("[wifi]\n")
		b.WriteString("mode=infrastructure\n")
		fmt.Fprintf(&b, "ssid=%s\n", escapeINIValue(wifi.SSID))
		if wifi.Hidden {
			b.WriteString("hidden=true\n")
		}
		b.WriteString("\n")
		if wifi.Password != "" {
			b.WriteString("[wifi-security]\n")
			b.WriteString("key-mgmt=wpa-psk\n")
			fmt.Fprintf(&b, "psk=%s\n\n", escapeINIValue(wifi.Password))
		}
		b.WriteString("[ipv4]\nmethod=auto\n\n[ipv6]\nmethod=auto\n")
		nmPath := filepath.Join(nmDir, "kidea-firstboot.nmconnection")
		tmp := nmPath + ".tmp"
		if err := os.WriteFile(tmp, []byte(b.String()), 0o600); err != nil {
			return err
		}
		if err := os.Rename(tmp, nmPath); err != nil {
			_ = os.Remove(tmp)
			return err
		}
		if _, err := exec.LookPath("nmcli"); err == nil {
			_ = exec.CommandContext(ctx, "nmcli", "connection", "reload").Run()
		}
		return nil
	}

	wpaDir := "/etc/wpa_supplicant"
	if err := os.MkdirAll(wpaDir, 0o700); err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString("ctrl_interface=DIR=/var/run/wpa_supplicant GROUP=netdev\n")
	b.WriteString("update_config=1\n")
	if wifi.Country != "" {
		fmt.Fprintf(&b, "country=%s\n", wifi.Country)
	}
	b.WriteString("\nnetwork={\n")
	fmt.Fprintf(&b, "\tssid=\"%s\"\n", escapeWPAString(wifi.SSID))
	if wifi.Hidden {
		b.WriteString("\tscan_ssid=1\n")
	}
	if wifi.Password != "" {
		fmt.Fprintf(&b, "\tpsk=\"%s\"\n", escapeWPAString(wifi.Password))
	} else {
		b.WriteString("\tkey_mgmt=NONE\n")
	}
	b.WriteString("}\n")
	wpaPath := filepath.Join(wpaDir, "wpa_supplicant-kidea.conf")
	tmp := wpaPath + ".tmp"
	if err := os.WriteFile(tmp, []byte(b.String()), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, wpaPath); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func (a *systemFirstbootApplier) SetServerName(name string) error {
	if a.settingsMgr == nil {
		return errors.New("pengelola pengaturan tidak tersedia")
	}
	cur := a.settingsMgr.Get()
	cur.ServerName = name
	a.settingsMgr.Update(cur)
	return nil
}
