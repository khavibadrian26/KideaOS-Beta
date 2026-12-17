// SPDX-License-Identifier: Apache-2.0

package helperproto

import (
	"strings"
	"testing"
)

func TestDecodeAndValidateTailscaleRequests(t *testing.T) {
	t.Run("status and down empty params", func(t *testing.T) {
		for _, act := range []string{ActionTailscaleStatus, ActionTailscaleDown} {
			req, err := DecodeAndValidateRequest(strings.NewReader(`{"action":"` + act + `"}`))
			if err != nil {
				t.Fatalf("%s failed: %v", act, err)
			}
			if req.Action != act {
				t.Fatalf("got action %q, want %q", req.Action, act)
			}
		}
	})

	t.Run("up with valid key and hostname redacts key in summary", func(t *testing.T) {
		secret := "tskey-auth-kSecret999-AbCdEf123456"
		payload := `{"action":"remote.tailscale.up","params":{"authKey":"` + secret + `","hostname":"kidea-nas-01","acceptDns":true}}`
		req, err := DecodeAndValidateRequest(strings.NewReader(payload))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if req.TailscaleUp == nil || req.TailscaleUp.AuthKey != secret || req.TailscaleUp.Hostname != "kidea-nas-01" {
			t.Fatalf("unexpected parsed TailscaleUp: %+v", req.TailscaleUp)
		}
		sum := SummarizeParams(req)
		if strings.Contains(sum, secret) || !strings.Contains(sum, "authKey=set") || !strings.Contains(sum, "hostname=kidea-nas-01") {
			t.Fatalf("summary leaked or malformed: %q", sum)
		}
	})

	t.Run("up allows empty params", func(t *testing.T) {
		req, err := DecodeAndValidateRequest(strings.NewReader(`{"action":"remote.tailscale.up"}`))
		if err != nil || req.TailscaleUp == nil {
			t.Fatalf("expected empty tailscale.up to succeed, got %+v err=%v", req, err)
		}
	})

	t.Run("rejects unknown fields and injections", func(t *testing.T) {
		bad := []string{
			`{"action":"remote.tailscale.up","params":{"extra":"x"}}`,
			`{"action":"remote.tailscale.up","params":{"authKey":"invalid-prefix-123456"}}`,
			`{"action":"remote.tailscale.up","params":{"authKey":"tskey-auth-bad"}}`,
			`{"action":"remote.tailscale.up","params":{"authKey":"tskey-auth-abc;rm -rf /"}}`,
			`{"action":"remote.tailscale.up","params":{"authKey":"tskey-auth-abc def123456"}}`,
			`{"action":"remote.tailscale.up","params":{"hostname":"-badhost"}}`,
			`{"action":"remote.tailscale.up","params":{"hostname":"bad_host"}}`,
			`{"action":"remote.tailscale.status","params":{"authKey":"nope"}}`,
		}
		for _, raw := range bad {
			if _, err := DecodeAndValidateRequest(strings.NewReader(raw)); err == nil {
				t.Fatalf("expected error for invalid payload: %s", raw)
			}
		}
	})
}
