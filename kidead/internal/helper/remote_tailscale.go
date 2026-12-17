// SPDX-License-Identifier: Apache-2.0

package helper

import (
	"context"
	"encoding/json"
	"fmt"
	"kidead/internal/helperproto"
	"net/netip"
	"os/exec"
	"regexp"
	"strings"
)

type rawTailscaleStatus struct {
	Version      string `json:"Version"`
	BackendState string `json:"BackendState"`
	AuthURL      string `json:"AuthURL"`
	Self         *struct {
		TailscaleIPs []string `json:"TailscaleIPs"`
		DNSName      string   `json:"DNSName"`
	} `json:"Self"`
	CurrentTailnet *struct {
		Name string `json:"Name"`
	} `json:"CurrentTailnet"`
}

var tailscaleLoginURLPattern = regexp.MustCompile(`https://login\.tailscale\.com/[^\s"'<>]+`)

// ParseTailscaleStatusJSON decodes `tailscale status --json` output into TailscaleStatusData.
func ParseTailscaleStatusJSON(raw []byte) (helperproto.TailscaleStatusData, error) {
	var parsed rawTailscaleStatus
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return helperproto.TailscaleStatusData{}, fmt.Errorf("gagal membaca JSON status Tailscale: %w", err)
	}
	state := strings.TrimSpace(parsed.BackendState)
	if state == "" {
		state = "Unknown"
	}
	out := helperproto.TailscaleStatusData{
		Installed:    true,
		Running:      state == "Running",
		LoggedIn:     state == "Running" || state == "Starting",
		BackendState: state,
		AuthURL:      strings.TrimSpace(parsed.AuthURL),
		Version:      strings.TrimSpace(parsed.Version),
	}
	if parsed.CurrentTailnet != nil {
		out.TailnetName = strings.TrimSpace(parsed.CurrentTailnet.Name)
	}
	if parsed.Self != nil {
		out.DNSName = strings.TrimSuffix(strings.TrimSpace(parsed.Self.DNSName), ".")
		for _, ipStr := range parsed.Self.TailscaleIPs {
			trimmed := strings.TrimSpace(ipStr)
			if trimmed == "" {
				continue
			}
			out.SelfIPs = append(out.SelfIPs, trimmed)
			if out.SelfIP == "" {
				if addr, err := netip.ParseAddr(trimmed); err == nil && addr.Is4() {
					out.SelfIP = trimmed
				}
			}
		}
		if out.SelfIP == "" && len(out.SelfIPs) > 0 {
			out.SelfIP = out.SelfIPs[0]
		}
	}
	switch state {
	case "Running":
		out.Detail = "Tailscale terhubung dan siap diakses dari jarak jauh."
	case "NeedsLogin":
		out.Detail = "Tailscale membutuhkan otentikasi akun melalui tautan login."
	case "Stopped":
		out.Detail = "Layanan Tailscale terpasang tetapi sedang berhenti."
	}
	return out, nil
}

// ExtractTailscaleAuthURL returns the first Tailscale interactive login URL in CLI output, if any.
func ExtractTailscaleAuthURL(output string) string {
	return tailscaleLoginURLPattern.FindString(output)
}

// ProbeTailscaleLocal performs a read-only status check using a host tailscale CLI if present.
// Used as fallback when kidea-helper is unavailable.
func ProbeTailscaleLocal(ctx context.Context) helperproto.TailscaleStatusData {
	bin, err := exec.LookPath("tailscale")
	if err != nil || bin == "" {
		return helperproto.TailscaleStatusData{
			Installed:    false,
			BackendState: "NotInstalled",
			Detail:       "Tailscale belum terpasang di perangkat ini.",
		}
	}
	cmd := exec.CommandContext(ctx, bin, "status", "--json")
	out, runErr := cmd.CombinedOutput()
	if parsed, perr := ParseTailscaleStatusJSON(out); perr == nil {
		return parsed
	}
	if runErr != nil {
		msg := strings.TrimSpace(string(out))
		low := strings.ToLower(msg)
		if strings.Contains(low, "failed to connect") || strings.Contains(low, "tailscaled") || strings.Contains(low, "stopped") {
			return helperproto.TailscaleStatusData{
				Installed:    true,
				Running:      false,
				BackendState: "Stopped",
				Detail:       "Daemon tailscaled belum aktif atau tidak dapat dihubungi.",
			}
		}
		return helperproto.TailscaleStatusData{
			Installed:    true,
			Running:      false,
			BackendState: "Unknown",
			Detail:       fmt.Sprintf("Gagal memeriksa status Tailscale: %s", msg),
		}
	}
	return helperproto.TailscaleStatusData{
		Installed:    true,
		BackendState: "Unknown",
		Detail:       "Respons status Tailscale tidak dapat diparse.",
	}
}
