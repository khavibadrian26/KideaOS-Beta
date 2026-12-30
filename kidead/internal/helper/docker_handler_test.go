// SPDX-License-Identifier: Apache-2.0

package helper

import (
	"encoding/json"
	"kidead/internal/helperproto"
	"testing"
)

func TestHandlerAppDockerActionsAndDryRun(t *testing.T) {
	fe := &fakeExecutor{}
	resp, audits := runHandlerRoundTrip(t, fe, false, `{"action":"app.docker.status"}`)
	if !resp.OK {
		t.Fatalf("expected app.docker.status OK, got %+v", resp)
	}
	var st helperproto.AppDockerStatusData
	if err := json.Unmarshal(resp.Data, &st); err != nil || !st.DockerAvailable || len(st.Containers) != 1 {
		t.Fatalf("unexpected docker status response: %s %v", string(resp.Data), err)
	}
	if len(audits) != 1 || audits[0].Action != helperproto.ActionAppDockerStatus || !audits[0].OK {
		t.Fatalf("unexpected audit: %+v", audits)
	}

	resp, audits = runHandlerRoundTrip(t, fe, false, `{"action":"app.compose.exec","params":{"appId":"demo-app","operation":"up","removeOrphans":true}}`)
	if !resp.OK {
		t.Fatalf("expected app.compose.exec OK, got %+v", resp)
	}
	if len(audits) != 1 || audits[0].ParamSummary != "app=demo-app op=up" {
		t.Fatalf("unexpected compose audit: %+v", audits)
	}

	resp, _ = runHandlerRoundTrip(t, fe, false, `{"action":"app.compose.exec","params":{"appId":"demo-app","operation":"exec"}}`)
	if resp.OK {
		t.Fatal("expected unallowlisted compose operation rejected")
	}

	dry := &DryRunExecutor{}
	resp, _ = runHandlerRoundTrip(t, dry, true, `{"action":"app.compose.exec","params":{"appId":"demo-app","operation":"pull"}}`)
	if !resp.OK {
		t.Fatalf("expected dry-run compose pull OK, got %+v", resp)
	}
	var res helperproto.AppComposeExecResult
	if err := json.Unmarshal(resp.Data, &res); err != nil || res.AppID != "demo-app" || res.Operation != helperproto.ComposeOpPull {
		t.Fatalf("unexpected dry-run result: %s %v", string(resp.Data), err)
	}
}
