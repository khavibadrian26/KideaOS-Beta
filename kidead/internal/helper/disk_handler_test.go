// SPDX-License-Identifier: Apache-2.0

package helper

import (
	"context"
	"encoding/json"
	"kidead/internal/helperproto"
	"testing"
)

func TestHandlerDiskActionsAndDryRun(t *testing.T) {
	exec := &fakeExecutor{}

	resp, entries := runHandlerRoundTrip(t, exec, false, `{"action":"disk.smart","params":{"device":"sda"}}`)
	if !resp.OK {
		t.Fatalf("disk.smart failed: %s", resp.Error)
	}
	var smart helperproto.DiskSMARTData
	if err := json.Unmarshal(resp.Data, &smart); err != nil || !smart.Available || smart.Status != "healthy" {
		t.Fatalf("unexpected disk.smart data: %s (%v)", string(resp.Data), err)
	}
	if len(entries) != 1 || entries[0].ParamSummary != "device=sda" {
		t.Fatalf("unexpected audit entry: %+v", entries)
	}

	resp, _ = runHandlerRoundTrip(t, exec, false, `{"action":"disk.usb.mount","params":{"device":"sdb1","label":"backup_usb"}}`)
	if !resp.OK {
		t.Fatalf("disk.usb.mount failed: %s", resp.Error)
	}
	var mRes helperproto.USBMountResult
	if err := json.Unmarshal(resp.Data, &mRes); err != nil || !mRes.Mounted || mRes.MountPoint != "/mnt/kidea-usb/backup_usb" {
		t.Fatalf("unexpected mount data: %s (%v)", string(resp.Data), err)
	}

	resp, _ = runHandlerRoundTrip(t, exec, false, `{"action":"disk.usb.unmount","params":{"mountPoint":"/mnt/kidea-usb/backup_usb"}}`)
	if !resp.OK {
		t.Fatalf("disk.usb.unmount failed: %s", resp.Error)
	}

	dry := &DryRunExecutor{}
	drySmart, err := dry.DiskSMART(context.Background(), helperproto.DiskSMARTParams{Device: "sda"})
	if err != nil || drySmart.Available || drySmart.Status != "unavailable" || drySmart.Healthy != nil {
		t.Fatalf("dry run SMART must honestly report unavailable: %+v err=%v", drySmart, err)
	}
}
