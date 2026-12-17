// SPDX-License-Identifier: Apache-2.0

//go:build linux

package helper

import (
	"context"
	"fmt"
	"kidead/internal/helperproto"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func (e *LinuxExecutor) findTailscaleBin() (string, bool, error) {
	if strings.TrimSpace(e.TailscalePath) != "" {
		if !filepath.IsAbs(e.TailscalePath) {
			return "", false, fmt.Errorf("path tailscale harus absolut: %q", e.TailscalePath)
		}
		info, err := os.Stat(e.TailscalePath)
		if err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
			return "", false, nil
		}
		return e.TailscalePath, true, nil
	}
	for _, cand := range []string{"/usr/bin/tailscale", "/usr/local/bin/tailscale", "/bin/tailscale"} {
		if info, err := os.Stat(cand); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return cand, true, nil
		}
	}
	return "", false, nil
}

func (e *LinuxExecutor) TailscaleStatus(ctx context.Context) (helperproto.TailscaleStatusData, error) {
	bin, ok, err := e.findTailscaleBin()
	if err != nil {
		return helperproto.TailscaleStatusData{}, err
	}
	if !ok {
		return helperproto.TailscaleStatusData{
			Installed:    false,
			BackendState: "NotInstalled",
			Detail:       "Tailscale belum terpasang di perangkat ini.",
		}, nil
	}

	cmd := exec.CommandContext(ctx, bin, "status", "--json")
	cmd.Env = cleanEnv()
	out, runErr := cmd.CombinedOutput()
	if parsed, perr := ParseTailscaleStatusJSON(out); perr == nil {
		return parsed, nil
	}
	msg := strings.TrimSpace(string(out))
	low := strings.ToLower(msg)
	if runErr != nil && (strings.Contains(low, "failed to connect") || strings.Contains(low, "tailscaled") || strings.Contains(low, "stopped")) {
		return helperproto.TailscaleStatusData{
			Installed:    true,
			Running:      false,
			BackendState: "Stopped",
			Detail:       "Daemon tailscaled belum berjalan. Aktifkan tailscaled.service terlebih dahulu.",
		}, nil
	}
	if runErr != nil {
		return helperproto.TailscaleStatusData{
			Installed:    true,
			Running:      false,
			BackendState: "Unknown",
			Detail:       fmt.Sprintf("Gagal membaca status Tailscale: %s", msg),
		}, nil
	}
	return helperproto.TailscaleStatusData{
		Installed:    true,
		BackendState: "Unknown",
		Detail:       "Respons status Tailscale tidak dikenali.",
	}, nil
}

func (e *LinuxExecutor) TailscaleUp(ctx context.Context, params helperproto.TailscaleUpParams) (helperproto.TailscaleActionResult, error) {
	if err := helperproto.ValidateTailscaleUpParams(&params); err != nil {
		return helperproto.TailscaleActionResult{}, err
	}
	bin, ok, err := e.findTailscaleBin()
	if err != nil {
		return helperproto.TailscaleActionResult{}, err
	}
	if !ok {
		return helperproto.TailscaleActionResult{}, fmt.Errorf("Tailscale belum terpasang di sistem host")
	}

	args := []string{"up", "--timeout=8s"}
	if params.AuthKey != "" {
		args = append(args, "--auth-key="+params.AuthKey)
	}
	if params.Hostname != "" {
		args = append(args, "--hostname="+params.Hostname)
	}
	if params.AcceptDNS != nil {
		if *params.AcceptDNS {
			args = append(args, "--accept-dns=true")
		} else {
			args = append(args, "--accept-dns=false")
		}
	}

	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = cleanEnv()
	out, runErr := cmd.CombinedOutput()
	output := strings.TrimSpace(string(out))

	// Interactive login frequently returns non-zero when --timeout elapses while printing login URL.
	authURL := ExtractTailscaleAuthURL(output)
	st, _ := e.TailscaleStatus(ctx)
	if authURL == "" {
		authURL = st.AuthURL
	}
	if st.Running {
		return helperproto.TailscaleActionResult{
			Connected:    true,
			BackendState: st.BackendState,
			SelfIP:       st.SelfIP,
			DNSName:      st.DNSName,
			Detail:       "Tailscale berhasil terhubung.",
		}, nil
	}
	if authURL != "" {
		return helperproto.TailscaleActionResult{
			Connected:    false,
			BackendState: "NeedsLogin",
			AuthURL:      authURL,
			Detail:       "Buka tautan otentikasi Tailscale untuk menyelesaikan koneksi perangkat ini.",
		}, nil
	}
	if runErr != nil {
		// Never include authKey if anything echoed back (CLI normally doesn't echo --auth-key, strip conservatively).
		safeMsg := output
		if params.AuthKey != "" {
			safeMsg = strings.ReplaceAll(safeMsg, params.AuthKey, "***")
		}
		if safeMsg != "" {
			return helperproto.TailscaleActionResult{}, fmt.Errorf("gagal menyambungkan Tailscale: %w (%s)", runErr, safeMsg)
		}
		return helperproto.TailscaleActionResult{}, fmt.Errorf("gagal menyambungkan Tailscale: %w", runErr)
	}
	return helperproto.TailscaleActionResult{
		Connected:    st.Running,
		BackendState: st.BackendState,
		SelfIP:       st.SelfIP,
		DNSName:      st.DNSName,
		Detail:       st.Detail,
	}, nil
}

func (e *LinuxExecutor) TailscaleDown(ctx context.Context) (helperproto.TailscaleActionResult, error) {
	bin, ok, err := e.findTailscaleBin()
	if err != nil {
		return helperproto.TailscaleActionResult{}, err
	}
	if !ok {
		return helperproto.TailscaleActionResult{}, fmt.Errorf("Tailscale belum terpasang di sistem host")
	}
	cmd := exec.CommandContext(ctx, bin, "down")
	cmd.Env = cleanEnv()
	out, runErr := cmd.CombinedOutput()
	if runErr != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return helperproto.TailscaleActionResult{}, fmt.Errorf("gagal memutus koneksi Tailscale: %w (%s)", runErr, msg)
		}
		return helperproto.TailscaleActionResult{}, fmt.Errorf("gagal memutus koneksi Tailscale: %w", runErr)
	}
	return helperproto.TailscaleActionResult{
		Connected:    false,
		BackendState: "Stopped",
		Detail:       "Koneksi Tailscale diputuskan.",
	}, nil
}
