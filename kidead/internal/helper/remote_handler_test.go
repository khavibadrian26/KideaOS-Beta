// SPDX-License-Identifier: Apache-2.0

package helper

import (
	"context"
	"encoding/json"
	"kidead/internal/helperproto"
	"strings"
	"testing"
)

func TestHandlerRemoteTailscaleActionsAndAuditRedaction(t *testing.T) {
	exec := &fakeExecutor{}

	resp, _ := runHandlerRoundTrip(t, exec, false, `{"action":"remote.tailscale.status"}`)
	if !resp.OK {
		t.Fatalf("remote.tailscale.status failed: %s", resp.Error)
	}
	var st helperproto.TailscaleStatusData
	if err := json.Unmarshal(resp.Data, &st); err != nil || !st.Running || st.SelfIP == "" {
		t.Fatalf("unexpected tailscale status data: %s (%v)", string(resp.Data), err)
	}

	secretKey := "tskey-auth-SecretToken1234567890"
	upPayload := `{"action":"remote.tailscale.up","params":{"authKey":"` + secretKey + `","hostname":"nas-kantor"}}`
	resp, entries := runHandlerRoundTrip(t, exec, false, upPayload)
	if !resp.OK {
		t.Fatalf("remote.tailscale.up failed: %s", resp.Error)
	}
	if len(entries) != 1 || entries[0].ParamSummary != "authKey=set hostname=nas-kantor" ||
		strings.Contains(entries[0].ParamSummary+entries[0].Error, secretKey) {
		t.Fatalf("authKey leaked or audit summary wrong: %+v", entries)
	}

	resp, _ = runHandlerRoundTrip(t, exec, false, `{"action":"remote.tailscale.down"}`)
	if !resp.OK {
		t.Fatalf("remote.tailscale.down failed: %s", resp.Error)
	}

	dry := &DryRunExecutor{}
	drySt, err := dry.TailscaleStatus(context.Background())
	if err != nil || drySt.Installed || drySt.Running {
		t.Fatalf("dry-run TailscaleStatus unexpected: %+v err=%v", drySt, err)
	}
	if _, err := dry.TailscaleUp(context.Background(), helperproto.TailscaleUpParams{AuthKey: secretKey}); err != nil {
		t.Fatalf("dry-run TailscaleUp failed: %v", err)
	}
	if _, err := dry.TailscaleDown(context.Background()); err != nil {
		t.Fatalf("dry-run TailscaleDown failed: %v", err)
	}
}
