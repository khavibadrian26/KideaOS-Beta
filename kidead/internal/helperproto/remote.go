// SPDX-License-Identifier: Apache-2.0

package helperproto

import (
	"errors"
	"fmt"
	"strings"
)

const (
	ActionTailscaleStatus = "remote.tailscale.status"
	ActionTailscaleUp     = "remote.tailscale.up"
	ActionTailscaleDown   = "remote.tailscale.down"
)

// TailscaleUpParams holds optional connection parameters for remote.tailscale.up.
type TailscaleUpParams struct {
	AuthKey   string `json:"authKey,omitempty"`
	Hostname  string `json:"hostname,omitempty"`
	AcceptDNS *bool  `json:"acceptDns,omitempty"`
}

// TailscaleStatusData reports Tailscale node state on the host.
type TailscaleStatusData struct {
	Installed    bool     `json:"installed"`
	Running      bool     `json:"running"`
	LoggedIn     bool     `json:"loggedIn"`
	BackendState string   `json:"backendState"`
	SelfIP       string   `json:"selfIp,omitempty"`
	SelfIPs      []string `json:"selfIps,omitempty"`
	DNSName      string   `json:"dnsName,omitempty"`
	TailnetName  string   `json:"tailnetName,omitempty"`
	AuthURL      string   `json:"authUrl,omitempty"`
	Version      string   `json:"version,omitempty"`
	Detail       string   `json:"detail,omitempty"`
}

// TailscaleActionResult reports the outcome of remote.tailscale.up / down.
type TailscaleActionResult struct {
	Connected    bool   `json:"connected"`
	BackendState string `json:"backendState"`
	AuthURL      string `json:"authUrl,omitempty"`
	SelfIP       string `json:"selfIp,omitempty"`
	DNSName      string `json:"dnsName,omitempty"`
	Detail       string `json:"detail,omitempty"`
}

// ValidateTailscaleUpParams enforces strict non-shell characters on authKey and hostname.
func ValidateTailscaleUpParams(p *TailscaleUpParams) error {
	if p == nil {
		return nil
	}
	if p.AuthKey != "" {
		if !strings.HasPrefix(p.AuthKey, "tskey-auth-") {
			return errors.New("authKey Tailscale harus diawali 'tskey-auth-'")
		}
		if len(p.AuthKey) < 16 || len(p.AuthKey) > 160 {
			return errors.New("panjang authKey Tailscale harus 16–160 karakter")
		}
		for i := 0; i < len(p.AuthKey); i++ {
			b := p.AuthKey[i]
			if b < 0x21 || b > 0x7E {
				return errors.New("authKey Tailscale tidak boleh berisi spasi atau karakter kontrol")
			}
			switch b {
			case ';', '|', '&', '$', '`', '<', '>', '\\', '"', '\'':
				return fmt.Errorf("authKey Tailscale mengandung karakter terlarang %q", b)
			}
		}
	}
	if p.Hostname != "" {
		if len(p.Hostname) > 63 {
			return errors.New("hostname maksimal 63 karakter")
		}
		if p.Hostname[0] == '-' || p.Hostname[len(p.Hostname)-1] == '-' {
			return errors.New("hostname tidak boleh diawali atau diakhiri '-'")
		}
		for i := 0; i < len(p.Hostname); i++ {
			b := p.Hostname[i]
			isAlphaNum := (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
			if !isAlphaNum && b != '-' {
				return fmt.Errorf("hostname mengandung karakter tidak valid %q", b)
			}
		}
	}
	return nil
}
