// SPDX-License-Identifier: Apache-2.0

package helper

import "testing"

func TestParseTailscaleStatusJSON(t *testing.T) {
	t.Run("running node with ipv4 ipv6 and dns", func(t *testing.T) {
		raw := `{
			"Version": "1.78.1",
			"BackendState": "Running",
			"Self": {
				"TailscaleIPs": ["fd7a:115c:a1e0::1", "100.88.12.5"],
				"DNSName": "kidea-nas.tail1234.ts.net."
			},
			"CurrentTailnet": { "Name": "keluarga.ts.net" }
		}`
		got, err := ParseTailscaleStatusJSON([]byte(raw))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !got.Installed || !got.Running || !got.LoggedIn || got.BackendState != "Running" {
			t.Fatalf("unexpected state: %+v", got)
		}
		if got.SelfIP != "100.88.12.5" || len(got.SelfIPs) != 2 {
			t.Fatalf("expected IPv4 prioritized as SelfIP, got %+v", got)
		}
		if got.DNSName != "kidea-nas.tail1234.ts.net" || got.TailnetName != "keluarga.ts.net" {
			t.Fatalf("unexpected names: %+v", got)
		}
	})

	t.Run("needs login with authUrl", func(t *testing.T) {
		raw := `{
			"Version": "1.78.1",
			"BackendState": "NeedsLogin",
			"AuthURL": "https://login.tailscale.com/a/abc123def",
			"Self": { "TailscaleIPs": [], "DNSName": "" }
		}`
		got, err := ParseTailscaleStatusJSON([]byte(raw))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !got.Installed || got.Running || got.LoggedIn || got.AuthURL == "" {
			t.Fatalf("expected NeedsLogin state, got %+v", got)
		}
	})

	t.Run("stopped and malformed", func(t *testing.T) {
		got, err := ParseTailscaleStatusJSON([]byte(`{"BackendState":"Stopped"}`))
		if err != nil || !got.Installed || got.Running || got.BackendState != "Stopped" {
			t.Fatalf("unexpected stopped result: %+v err=%v", got, err)
		}
		if _, err := ParseTailscaleStatusJSON([]byte(`not-json`)); err == nil {
			t.Fatalf("expected error on invalid JSON")
		}
	})
}

func TestExtractTailscaleAuthURL(t *testing.T) {
	out := "To authenticate, visit:\n\n\thttps://login.tailscale.com/a/12345abcde\n"
	if got := ExtractTailscaleAuthURL(out); got != "https://login.tailscale.com/a/12345abcde" {
		t.Fatalf("got %q", got)
	}
	if got := ExtractTailscaleAuthURL("Success."); got != "" {
		t.Fatalf("expected empty authUrl, got %q", got)
	}
}
