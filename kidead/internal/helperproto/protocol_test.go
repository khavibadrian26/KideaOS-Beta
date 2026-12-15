// SPDX-License-Identifier: Apache-2.0

package helperproto

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestDecodeAndValidateRequestValid(t *testing.T) {
	cases := []struct {
		name     string
		payload  string
		wantAct  string
		wantUnit string
	}{
		{"ping no params", `{"action":"helper.ping"}`, ActionHelperPing, ""},
		{"ping empty params", `{"action":"helper.ping","params":{}}`, ActionHelperPing, ""},
		{"ping null params", `{"action":"helper.ping","params":null}`, ActionHelperPing, ""},
		{"privileged info", `{"action":"system.info.privileged"}`, ActionSystemInfoPrivileged, ""},
		{"reboot", `{"action":"power.reboot"}`, ActionPowerReboot, ""},
		{"shutdown", `{"action":"power.shutdown"}`, ActionPowerShutdown, ""},
		{"restart kidead", `{"action":"service.restart","params":{"unit":"kidead"}}`, ActionServiceRestart, "kidead"},
		{"restart smbd", `{"action":"service.restart","params":{"unit":"smbd"}}`, ActionServiceRestart, "smbd"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := DecodeAndValidateRequest(strings.NewReader(tc.payload))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.Action != tc.wantAct || got.Unit != tc.wantUnit {
				t.Fatalf("got %+v, want action=%s unit=%s", got, tc.wantAct, tc.wantUnit)
			}
		})
	}
}

func TestDecodeAndValidateRequestRejections(t *testing.T) {
	oversized := `{"action":"helper.ping","pad":"` + strings.Repeat("a", MaxRequestBytes+10) + `"}`
	cases := []struct {
		name    string
		payload string
	}{
		{"empty body", ""},
		{"non-object json", `["helper.ping"]`},
		{"unknown action", `{"action":"shell.exec","params":{"cmd":"id"}}`},
		{"empty action", `{"action":""}`},
		{"unknown root field", `{"action":"helper.ping","extra":1}`},
		{"unknown param field on ping", `{"action":"helper.ping","params":{"cmd":"whoami"}}`},
		{"array param on reboot", `{"action":"power.reboot","params":["now"]}`},
		{"unknown param field on service.restart", `{"action":"service.restart","params":{"unit":"kidead","shell":"sh"}}`},
		{"trailing garbage", `{"action":"helper.ping"}{"action":"power.reboot"}`},
		{"oversized request", oversized},
		{"missing params for service.restart", `{"action":"service.restart"}`},
		{"null params for service.restart", `{"action":"service.restart","params":null}`},
		{"empty unit", `{"action":"service.restart","params":{"unit":""}}`},
		{"unit not allowlisted", `{"action":"service.restart","params":{"unit":"ssh"}}`},
		{"unit with .service suffix", `{"action":"service.restart","params":{"unit":"kidead.service"}}`},
		{"unit uppercase bypass", `{"action":"service.restart","params":{"unit":"KIDEAD"}}`},
		{"unit leading space", `{"action":"service.restart","params":{"unit":" kidead"}}`},
		{"unit trailing space", `{"action":"service.restart","params":{"unit":"kidead "}}`},
		{"unit semicolon injection", `{"action":"service.restart","params":{"unit":"kidead;reboot"}}`},
		{"unit newline injection", `{"action":"service.restart","params":{"unit":"kidead\nreboot"}}`},
		{"unit subshell injection", `{"action":"service.restart","params":{"unit":"smbd && id"}}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got, err := DecodeAndValidateRequest(strings.NewReader(tc.payload)); err == nil {
				t.Fatalf("expected error for %s, got %+v", tc.name, got)
			}
		})
	}
}

func TestEncodeResponse(t *testing.T) {
	b, err := EncodeResponse(true, PingData{Version: "0.3.0", Commit: "abc", ServerTime: "2026-01-01T00:00:00Z"}, "")
	if err != nil {
		t.Fatal(err)
	}
	var resp Response
	if err := json.Unmarshal(bytes.TrimSpace(b), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.OK || resp.Error != "" || len(resp.Data) == 0 {
		t.Fatalf("unexpected response: %+v", resp)
	}
}
